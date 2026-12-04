package main

import (
	"net/url"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
)

// guestApp is billingApp plus what welcomeGuest touches: the claim fields, Billing's checkouts, the two templates, and
// a mailer that records instead of sending.
func guestApp(t *testing.T) (core.App, *core.Record, *[]*mailer.Message) {
	t.Helper()
	app, u := billingApp(t)
	users, _ := app.FindCollectionByNameOrId("users")
	users.Fields.Add(&core.BoolField{Name: "claim_open"}, &core.TextField{Name: "claim_hash"})
	checkouts := core.NewBaseCollection("_billing_checkouts")
	checkouts.Fields.Add(&core.TextField{Name: "claim_hash"})
	tpls := core.NewBaseCollection("message_templates")
	tpls.Fields.Add(&core.TextField{Name: "slug"}, &core.TextField{Name: "subject"}, &core.TextField{Name: "body_html"})
	for _, c := range []*core.Collection{users, checkouts, tpls} {
		if err := app.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	saveItem(t, app, "message_templates", map[string]any{"slug": "account_claim", "subject": "ready",
		"body_html": `<a href="{$CLAIM_URL}">claim</a> or {$LOGIN_URL}`})
	saveItem(t, app, "message_templates", map[string]any{"slug": "account_purchase_added", "subject": "added",
		"body_html": "added to {$ACCOUNT_EMAIL}"})
	var sent []*mailer.Message
	app.OnMailerSend().BindFunc(func(e *core.MailerEvent) error {
		sent = append(sent, e.Message)
		return nil // don't send
	})
	t.Setenv("LS_WEBHOOK_SECRET", "test-secret")
	u, _ = app.FindRecordById("users", u.Id)
	return app, u, &sent
}

// A new buyer's account is unverified, on no plan yet, with the browser's open claim; then the claim email has a signed
// link the JS accepts.
func TestWelcomeGuestCreated(t *testing.T) {
	app, _, sent := guestApp(t)
	co := saveItem(t, app, "_billing_checkouts", map[string]any{"claim_hash": security.SHA256("browser-token")})
	users, _ := app.FindCollectionByNameOrId("users")
	id, err := createBuyerAccount(app, users, " New@Example.com ", co.Id)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := app.FindRecordById("users", id)
	if u.Email() != "new@example.com" || u.Verified() || !u.GetBool("claim_open") ||
		u.GetString("claim_hash") != security.SHA256("browser-token") || u.GetString("subscription") != "free" ||
		u.GetString("subscription_status") != "lapsed" {
		t.Fatalf("new account: %v", u.PublicExport())
	}
	now := time.Unix(1796345000, 0)
	if err := welcomeGuest(app, u.Id, co.Id, "New@Example.com", true, now); err != nil {
		t.Fatal(err)
	}
	if len(*sent) != 1 || (*sent)[0].To[0].Address != "New@Example.com" || (*sent)[0].Subject != "ready" {
		t.Fatalf("sent: %+v", *sent)
	}
	html := (*sent)[0].HTML
	start := strings.Index(html, "/claim?t=") + len("/claim?t=")
	tok, _ := url.QueryUnescape(html[start:strings.Index(html, `">`)])
	// parseEmailClaimToken's check: userId.exp.hs256("account-claim:userId:exp", secret)
	parts := strings.Split(tok, ".")
	if len(parts) != 3 || parts[0] != u.Id ||
		parts[2] != security.HS256("account-claim:"+u.Id+":"+parts[1], "test-secret") {
		t.Fatalf("token %q", tok)
	}
	if !strings.Contains(html, "https://pockethost.io/login") {
		t.Fatalf("login url missing: %s", html)
	}
}

// An existing account gets the browser's claim and one purchase-added email, even if the event comes again.
func TestWelcomeGuestExisting(t *testing.T) {
	app, u, sent := guestApp(t)
	co := saveItem(t, app, "_billing_checkouts", map[string]any{"claim_hash": security.SHA256("browser-token")})
	for range 2 {
		if err := welcomeGuest(app, u.Id, co.Id, "buyer@example.com", false, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	u, _ = app.FindRecordById("users", u.Id)
	if u.GetBool("claim_open") || u.GetString("claim_hash") != security.SHA256("browser-token") {
		t.Fatalf("claim fields: open=%v hash=%q", u.GetBool("claim_open"), u.GetString("claim_hash"))
	}
	if len(*sent) != 1 || (*sent)[0].Subject != "added" || !strings.Contains((*sent)[0].HTML, "b***@example.com") {
		t.Fatalf("sent: %+v", *sent)
	}
}
