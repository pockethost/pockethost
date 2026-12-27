package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/mail"
	"os"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// registerUserHooks keeps users' derived fields and side effects: bonus_instances follows bonus_grants, a user who
// becomes verified gets the welcome email, notifications are delivered as they're created, and users.unsubscribe
// mirrors the bulk mail suppression list both ways.
func registerUserHooks(app core.App) {
	// users.bonus_instances is the sum of the user's bonus_grants (and of the previous user's, when a grant moves)
	bonusGrantChanged := func(e *core.RecordEvent) error {
		uid := e.Record.GetString("user")
		recomputeBonusInstances(e.App, uid)
		if before := e.Record.Original().GetString("user"); before != "" && before != uid {
			recomputeBonusInstances(e.App, before)
		}
		return e.Next()
	}
	app.OnRecordAfterCreateSuccess("bonus_grants").BindFunc(bonusGrantChanged)
	app.OnRecordAfterUpdateSuccess("bonus_grants").BindFunc(bonusGrantChanged)
	app.OnRecordAfterDeleteSuccess("bonus_grants").BindFunc(bonusGrantChanged)

	// Only superusers (and the grants hook) change bonus_instances. Production's users collection has no update rule,
	// so customers can't update their record at all; this keeps it that way if that rule ever opens up.
	app.OnRecordUpdateRequest("users").BindFunc(func(e *core.RecordRequestEvent) error {
		if !e.HasSuperuserAuth() {
			if stored, err := e.App.FindRecordById("users", e.Record.Id); err == nil {
				e.Record.Set("bonus_instances", stored.GetInt("bonus_instances"))
			}
		}
		return e.Next()
	})

	// the welcome email, once the save that verifies a user went through (as the JS hook did, `welcome` is set on the
	// saved record in memory only; nothing reads it)
	app.OnRecordUpdate("users").BindFunc(func(e *core.RecordEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if e.Record.GetBool("verified") && !e.Record.Original().GetBool("verified") {
			if err := notify(e.App, "email", "welcome", e.Record.Id); err != nil {
				audit(e.App, "ERROR", err.Error(), map[string]any{"user": e.Record.Id})
			} else {
				e.Record.Set("welcome", types.NowDateTime())
			}
		}
		return nil
	})

	app.OnRecordAfterCreateSuccess("notifications").BindFunc(func(e *core.RecordEvent) error {
		if err := processNotification(e.App, e.Record); err != nil {
			audit(e.App, "ERROR", err.Error(), map[string]any{"notification": e.Record.Id})
		}
		return e.Next()
	})

	// users.unsubscribe <-> _bulkmail_suppressions. Each side writes only when the other differs, so they settle.
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if err := syncUserToSuppressions(e.App, e.Record); err != nil {
			e.App.Logger().Error("mothership: users.unsubscribe to the suppression list", "user", e.Record.Id, "error", err)
		}
		return e.Next()
	})
	suppressionChanged := func(suppressed bool) func(e *core.RecordEvent) error {
		return func(e *core.RecordEvent) error {
			if err := syncSuppressionToUser(e.App, e.Record, suppressed); err != nil {
				e.App.Logger().Error("mothership: the suppression list to users.unsubscribe", "email", e.Record.GetString("email"), "error", err)
			}
			return e.Next()
		}
	}
	app.OnRecordAfterCreateSuccess(bulkmailSuppressions).BindFunc(suppressionChanged(true))
	app.OnRecordAfterUpdateSuccess(bulkmailSuppressions).BindFunc(suppressionChanged(true))
	app.OnRecordAfterDeleteSuccess(bulkmailSuppressions).BindFunc(suppressionChanged(false))
}

func recomputeBonusInstances(app core.App, uid string) {
	if uid == "" {
		return
	}
	var row struct {
		Total float64 `db:"total"`
	}
	if err := app.DB().NewQuery("SELECT COALESCE(SUM(amount), 0) AS total FROM bonus_grants WHERE user = {:uid}").
		Bind(dbx.Params{"uid": uid}).One(&row); err != nil {
		app.Logger().Error("mothership: sum bonus grants", "user", uid, "error", err)
		return
	}
	total := max(0, int(row.Total))
	user, err := app.FindRecordById("users", uid)
	if err != nil || user.GetInt("bonus_instances") == total {
		return // deleted (its grants cascade), or already right
	}
	user.Set("bonus_instances", total)
	if err := saveChanged(app, user); err != nil {
		app.Logger().Error("mothership: save bonus_instances", "user", uid, "error", err)
		return
	}
	app.Logger().Info("mothership: bonus_instances", "user", uid, "total", total)
}

// notify queues a notification on channel ("email" or "lemonbot") from the message template slug; it's delivered by
// the notifications create hook.
func notify(app core.App, channel, template, uid string) error {
	return notifyWith(app, channel, template, uid, nil)
}

// notifyWith is notify with template vars beside user_id (mkNotifier's context in the JS).
func notifyWith(app core.App, channel, template, uid string, extra map[string]any) error {
	tpl, err := app.FindFirstRecordByData("message_templates", "slug", template)
	if err != nil {
		return fmt.Errorf("template %s not found", template)
	}
	col, err := app.FindCollectionByNameOrId("notifications")
	if err != nil {
		return err
	}
	vars := map[string]any{"user_id": uid}
	for k, v := range extra {
		vars[k] = v
	}
	n := core.NewRecord(col)
	n.Set("user", uid)
	n.Set("channel", channel)
	n.Set("message_template", tpl.Id)
	n.Set("message_template_vars", vars)
	n.Set("payload", vars) // a required JSON field: empty {} counts as blank
	return app.Save(n)
}

// processNotification sends one notification and marks it delivered. (GET /api/process_single_notification, the
// manual resend, is still JS.)
func processNotification(app core.App, n *core.Record) error {
	for _, err := range app.ExpandRecord(n, []string{"message_template", "user"}, nil) {
		return err
	}
	tpl := n.ExpandedOne("message_template")
	if tpl == nil {
		return errors.New("Missing message template")
	}
	user := n.ExpandedOne("user")
	if user == nil {
		return errors.New("Missing user record")
	}
	vars := map[string]any{}
	if err := json.Unmarshal([]byte(n.GetString("message_template_vars")), &vars); err != nil {
		return fmt.Errorf("message_template_vars: %w", err)
	}
	to := user.Email()
	subject := interpolate(tpl.GetString("subject"), vars)
	html := interpolate(tpl.GetString("body_html"), vars)

	switch channel := n.GetString("channel"); channel {
	case "email":
		if reason := mailSkipReason(user); reason != "" {
			app.Logger().Info("mothership: notification email skipped", "to", to, "reason", reason)
			break
		}
		meta := app.Settings().Meta
		msg := &mailer.Message{
			From:    mail.Address{Address: meta.SenderAddress, Name: meta.SenderName},
			To:      []mail.Address{{Address: to}},
			Bcc:     []mail.Address{{Address: "pockethost+notifications@benallfree.com"}},
			Subject: subject,
			HTML:    html,
		}
		if err := app.NewMailClient().Send(msg); err != nil {
			return err
		}
	case "lemonbot":
		if url := os.Getenv("DISCORD_STREAM_CHANNEL_URL"); url != "" {
			// the stream channel is private, so it says who
			if err := postDiscord(url, fmt.Sprintf("%s (%s)", subject, to)); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("Unsupported channel: %s", channel)
	}
	n.Set("delivered", types.NowDateTime())
	return app.Save(n)
}

func postDiscord(url, content string) error {
	body, _ := json.Marshal(map[string]string{"content": content})
	c := &http.Client{Timeout: 5 * time.Second}
	res, err := c.Post(url, "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode >= 300 {
		return fmt.Errorf("discord: %s", res.Status)
	}
	return nil
}

// mailSkipReason is why a user must not get platform email, or "".
func mailSkipReason(u *core.Record) string {
	switch {
	case !u.GetBool("verified"):
		return "unverified"
	case u.GetBool("unsubscribe"):
		return "unsubscribed"
	}
	return ""
}

var templateVarRe = regexp.MustCompile(`\{\$(\w+)\}`)

// interpolate replaces {$name} with vars[lowercase name]; a missing name stays as written, an empty value is "".
func interpolate(s string, vars map[string]any) string {
	return templateVarRe.ReplaceAllStringFunc(s, func(m string) string {
		v, ok := vars[strings.ToLower(templateVarRe.FindStringSubmatch(m)[1])]
		if !ok {
			return m
		}
		switch v := v.(type) {
		case nil:
			return ""
		case bool:
			if !v {
				return ""
			}
		case float64:
			if v == 0 {
				return ""
			}
		}
		return fmt.Sprint(v)
	})
}

// audit records an event in the audit collection.
func audit(app core.App, event, note string, context map[string]any) {
	app.Logger().Error("mothership: audit", "event", event, "note", note, "context", context)
	col, err := app.FindCollectionByNameOrId("audit")
	if err != nil {
		return
	}
	r := core.NewRecord(col)
	r.Set("event", event)
	r.Set("note", note)
	r.Set("context", context)
	if err := app.Save(r); err != nil {
		app.Logger().Error("mothership: save audit", "error", err)
	}
}

const bulkmailSuppressions = "_bulkmail_suppressions"

var emailRe = regexp.MustCompile(`^[^\s@<>(),;:"]+@[^\s@<>(),;:"]+\.[^\s@<>(),;:"]+$`)

func normalizeEmail(s string) string {
	e := strings.ToLower(strings.TrimSpace(s))
	if !emailRe.MatchString(e) {
		return ""
	}
	return e
}

func syncUserToSuppressions(app core.App, user *core.Record) error {
	after := user.GetBool("unsubscribe")
	if after == user.Original().GetBool("unsubscribe") {
		return nil
	}
	email := normalizeEmail(user.Email())
	if email == "" {
		return nil
	}
	existing, _ := app.FindFirstRecordByData(bulkmailSuppressions, "email", email)
	switch {
	case after && existing == nil:
		col, err := app.FindCollectionByNameOrId(bulkmailSuppressions)
		if err != nil {
			return err
		}
		r := core.NewRecord(col)
		r.Set("email", email)
		r.Set("reason", "unsubscribed")
		r.Set("source", "users.unsubscribe")
		r.Set("campaign", "")
		return app.Save(r)
	case !after && existing != nil:
		return app.Delete(existing)
	}
	return nil
}

func syncSuppressionToUser(app core.App, s *core.Record, suppressed bool) error {
	email := normalizeEmail(s.GetString("email"))
	if email == "" {
		return nil
	}
	user, err := app.FindFirstRecordByData("users", "email", email)
	if err != nil {
		// emails are stored as typed; fall back to a case-insensitive match
		user, err = app.FindFirstRecordByFilter("users", "email:lower = {:e}", dbx.Params{"e": email})
		if err != nil {
			return nil
		}
	}
	if user.GetBool("unsubscribe") == suppressed {
		return nil
	}
	user.Set("unsubscribe", suppressed)
	return saveChanged(app, user)
}
