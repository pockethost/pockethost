package main

import (
	"net/http"
	"net/mail"
	"os"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
)

// registerMailRoutes is POST /api/mail (superuser: one platform email, skipped for unverified or unsubscribed users).
// SES bounces and complaints go to bulk mail's feedback endpoint (/api/_c/mail.feedback/v1/ses).
func registerMailRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/mail", handleMailSend).Bind(apis.RequireSuperuserAuth())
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
