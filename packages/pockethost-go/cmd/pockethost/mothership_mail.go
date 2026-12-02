package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
)

// registerMailRoutes is POST /api/mail (superuser: one platform email, skipped for unverified or unsubscribed users)
// and POST /api/sns (Amazon SNS: SES bounces and complaints stop all platform email to that address).
func registerMailRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/mail", handleMailSend).Bind(apis.RequireSuperuserAuth())
	e.Router.POST("/api/sns", handleSNS)
}

func handleMailSend(re *core.RequestEvent) error {
	var body struct {
		To      string `json:"to"`
		Subject string `json:"subject"`
		Body    string `json:"body"`
	}
	if err := re.BindBody(&body); err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	testEmail := strings.ToLower(strings.TrimSpace(os.Getenv("TEST_EMAIL")))
	isTest := testEmail != "" && strings.ToLower(strings.TrimSpace(body.To)) == testEmail
	// TEST_EMAIL always gets mail (bulk-mail test runs go there), even if that account is unsubscribed or unverified.
	if !isTest {
		if user, err := re.App.FindFirstRecordByData("users", "email", body.To); err == nil {
			if reason := mailSkipReason(user); reason != "" {
				re.App.Logger().Info("mail: skipped", "to", body.To, "reason", reason)
				return re.JSON(http.StatusOK, map[string]any{"status": "skipped", "reason": reason})
			}
		}
	}
	meta := re.App.Settings().Meta
	msg := &mailer.Message{
		From:    mail.Address{Address: meta.SenderAddress, Name: meta.SenderName},
		To:      []mail.Address{{Address: body.To}},
		Subject: body.Subject,
		HTML:    body.Body,
	}
	// copy TEST_EMAIL on real sends; a test send already goes to it
	if t := os.Getenv("TEST_EMAIL"); t != "" && !isTest {
		msg.Bcc = []mail.Address{{Address: t}}
	}
	if err := re.App.NewMailClient().Send(msg); err != nil {
		return err
	}
	re.App.Logger().Info("mail: sent", "to", body.To)
	return re.JSON(http.StatusOK, map[string]any{"status": "ok"})
}

// ---------------------------------------------------------------------------------------------------------------
// SNS

type snsEnvelope struct {
	Type         string `json:"Type"`
	SubscribeURL string `json:"SubscribeURL"`
	Message      string `json:"Message"`
}

type sesEvent struct {
	NotificationType string `json:"notificationType"`
	EventType        string `json:"eventType"`
	Bounce           *struct {
		BounceType        string             `json:"bounceType"`
		BouncedRecipients []sesRecipientJSON `json:"bouncedRecipients"`
	} `json:"bounce"`
	Complaint *struct {
		ComplainedRecipients []sesRecipientJSON `json:"complainedRecipients"`
	} `json:"complaint"`
}

type sesRecipientJSON struct {
	EmailAddress string `json:"emailAddress"`
}

var snsHTTP = &http.Client{Timeout: 15 * time.Second}

func handleSNS(re *core.RequestEvent) error {
	raw, err := io.ReadAll(io.LimitReader(re.Request.Body, 1<<20))
	if err != nil {
		return apis.NewBadRequestError("Could not read the body.", err)
	}
	ok := func() error { return re.JSON(http.StatusOK, map[string]any{"status": "ok"}) }
	var env snsEnvelope
	if err := json.Unmarshal(raw, &env); err != nil {
		return apis.NewBadRequestError("Invalid JSON.", err)
	}
	switch env.Type {
	case "SubscriptionConfirmation":
		if err := confirmSNSSubscription(env.SubscribeURL); err != nil {
			audit(re.App, "SNS_ERR", "subscription confirmation failed: "+err.Error(), map[string]any{"raw": string(raw)})
		}
		return ok()
	case "Notification":
	default:
		audit(re.App, "SNS_ERR", "Unrecognized SNS envelope type "+env.Type, map[string]any{"raw": string(raw)})
		return ok()
	}
	var msg sesEvent
	if err := json.Unmarshal([]byte(env.Message), &msg); err != nil {
		return apis.NewBadRequestError("Invalid SES message.", err)
	}
	typ := msg.NotificationType
	if typ == "" {
		typ = msg.EventType
	}
	switch typ {
	case "Bounce":
		if msg.Bounce == nil {
			audit(re.App, "SNS_ERR", "Bounce event missing bounce object", map[string]any{"raw": string(raw)})
			return ok()
		}
		if msg.Bounce.BounceType != "Permanent" {
			audit(re.App, "SNS_ERR", "Unrecognized bounce type "+msg.Bounce.BounceType, map[string]any{"raw": string(raw)})
			return ok()
		}
		for _, r := range msg.Bounce.BouncedRecipients {
			stopPlatformEmail(re.App, r.EmailAddress, "bounced")
		}
	case "Complaint":
		if msg.Complaint == nil {
			audit(re.App, "SNS_ERR", "Complaint event missing complaint object", map[string]any{"raw": string(raw)})
			return ok()
		}
		for _, r := range msg.Complaint.ComplainedRecipients {
			stopPlatformEmail(re.App, r.EmailAddress, "complained")
		}
	default:
		audit(re.App, "SNS_ERR", "Unrecognized SES event type "+typ, map[string]any{"raw": string(raw)})
	}
	return ok()
}

// confirmSNSSubscription visits the SubscribeURL Amazon sends, only when it is an https amazonaws.com URL.
func confirmSNSSubscription(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !strings.HasSuffix(u.Hostname(), ".amazonaws.com") {
		return fmt.Errorf("not an Amazon SNS URL: %q", raw)
	}
	res, err := snsHTTP.Get(u.String())
	if err != nil {
		return err
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", res.StatusCode)
	}
	return nil
}

// stopPlatformEmail handles a permanent bounce or a complaint: the address goes on the bulk mail suppression list,
// and its user (if any) is unverified and unsubscribed.
func stopPlatformEmail(app core.App, email, reason string) {
	if err := suppressEmail(app, email, reason, "ses", ""); err != nil {
		app.Logger().Error("sns: bulk mail suppression failed", "email", email, "error", err)
	}
	event, okNote, errEvent := "PBOUNCE", "User %s has been disabled", "PBOUNCE_ERR"
	if reason == "complained" {
		event, okNote, errEvent = "COMPLAINT", "User %s has been unsubscribed", "COMPLAINT_ERR"
	}
	ctx := map[string]any{"email": email}
	user, err := app.FindFirstRecordByData("users", "email", email)
	if err == nil {
		ctx["user"] = user.Id
		user.SetVerified(false)
		user.Set("unsubscribe", true)
		err = app.Save(user)
	}
	if err != nil {
		note := err.Error()
		if reason == "complained" {
			note = email + " is not in the system."
		}
		audit(app, errEvent, note, ctx)
		return
	}
	audit(app, event, fmt.Sprintf(okNote, email), ctx)
}

// suppressEmail adds or updates an address on the bulk mail suppression list.
func suppressEmail(app core.App, email, reason, source, campaign string) error {
	e := normalizeEmail(email)
	if e == "" {
		return nil
	}
	rec, err := app.FindFirstRecordByData(bulkmailSuppressions, "email", e)
	if err != nil {
		col, err := app.FindCollectionByNameOrId(bulkmailSuppressions)
		if err != nil {
			return err
		}
		rec = core.NewRecord(col)
		rec.Set("email", e)
	}
	rec.Set("reason", reason)
	rec.Set("source", source)
	rec.Set("campaign", campaign)
	return app.Save(rec)
}
