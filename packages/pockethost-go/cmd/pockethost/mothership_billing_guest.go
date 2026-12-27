package main

import (
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

// Pay-first signup through Billing: a visitor buys without an account, and Billing ties the purchase to the account
// with the checkout email. When there's none, Billing asks (OnOwnerNeeded) and PocketHost makes the buyer's account the
// way the Lemon Squeezy webhook does (createBuyerAccount in accountClaimStore.ts): unverified, on no plan yet, with an
// open claim whose hash is the checkout's claim token's, which the browser that paid holds. After the purchase is
// saved (OnGuestPurchase) the billing email gets a signed claim link, or, for an existing account, a note that the
// purchase was added.

const (
	claimSite          = "https://pockethost.io"
	emailClaimTTL      = 7 * 24 * time.Hour
	claimNotifyBccAddr = "pockethost+notifications@benallfree.com"
)

// emailClaimToken is `userId.expiry.sig`, the format parseEmailClaimToken (common/billing/accountClaim.ts) accepts.
func emailClaimToken(secret, userID string, now time.Time) string {
	exp := now.Add(emailClaimTTL).Unix()
	return fmt.Sprintf("%s.%d.%s", userID, exp, security.HS256(fmt.Sprintf("account-claim:%s:%d", userID, exp), secret))
}

// claimSecret signs emailed claim links (claimSecret in accountClaimStore.ts).
func claimSecret() string { return os.Getenv("LS_WEBHOOK_SECRET") }

// maskEmail is `b***@example.com` (maskEmail in accountClaim.ts).
func maskEmail(email string) string {
	name, domain, ok := strings.Cut(email, "@")
	if !ok || domain == "" {
		return "***"
	}
	if name != "" {
		name = name[:1]
	}
	return name + "***@" + domain
}

// sendTemplateEmail mails a message template straight to an address. Platform notifications skip unverified accounts,
// and a buyer's new account is unverified, so this is how they reach it.
func sendTemplateEmail(app core.App, to, slug string, vars map[string]any) error {
	tpl, err := app.FindFirstRecordByData("message_templates", "slug", slug)
	if err != nil {
		return fmt.Errorf("template %s not found", slug)
	}
	meta := app.Settings().Meta
	return app.NewMailClient().Send(&mailer.Message{
		From:    mail.Address{Address: meta.SenderAddress, Name: meta.SenderName},
		To:      []mail.Address{{Address: to}},
		Bcc:     []mail.Address{{Address: claimNotifyBccAddr}},
		Subject: interpolate(tpl.GetString("subject"), vars),
		HTML:    interpolate(tpl.GetString("body_html"), vars),
	})
}

// registerBillingGuests makes a pay-first buyer's account and welcomes them: a new account gets the account_claim
// email; an existing one gets the browser's claim (so /claim can say where the purchase went) and
// account_purchase_added.
func registerBillingGuests(app core.App) {
	billingv1.OnOwnerNeeded(app).BindFunc(func(e *billingv1.OwnerEvent) error {
		if e.Collection.Name != "users" {
			return e.Next()
		}
		id, err := createBuyerAccount(e.App, e.Collection, e.Email, e.Checkout)
		if err != nil {
			return err // Billing fails the webhook and the processor sends it again
		}
		e.Owner = id
		return e.Next()
	})
	billingv1.OnGuestPurchase(app).BindFunc(func(e *billingv1.GuestEvent) error {
		if err := welcomeGuest(e.App, e.Item.Owner, e.Checkout, e.Email, e.Created, time.Now()); err != nil {
			// the purchase is saved; a failed welcome must not fail the webhook (the processor would resend it)
			e.App.Logger().Error("billing: welcome the pay-first buyer", "user", e.Item.Owner, "checkout", e.Checkout,
				"error", err)
		}
		return e.Next()
	})
}

// createBuyerAccount makes the account for a buyer whose email has none, in the purchase's transaction: unverified,
// a random password, the starting plan fields of /api/signup (the count follows from the purchase), and an open claim
// for the browser that paid.
func createBuyerAccount(tx core.App, users *core.Collection, email, checkoutID string) (string, error) {
	checkout, err := tx.FindRecordById("_billing_checkouts", checkoutID)
	if err != nil {
		return "", err
	}
	u := core.NewRecord(users)
	u.SetEmail(strings.ToLower(strings.TrimSpace(email)))
	u.SetRandomPassword()
	u.SetVerified(false)
	u.Set("subscription", "free")
	u.Set("subscription_quantity", 0)
	u.Set("subscription_status", "lapsed")
	u.Set("claim_open", true)
	u.Set("claim_hash", checkout.GetString("claim_hash"))
	if err := tx.Save(u); err != nil {
		return "", fmt.Errorf("create the buyer's account: %w", err)
	}
	return u.Id, nil
}

func welcomeGuest(app core.App, userID, checkoutID, email string, created bool, now time.Time) error {
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return err
	}
	checkout, err := app.FindRecordById("_billing_checkouts", checkoutID)
	if err != nil {
		return err
	}
	hash := checkout.GetString("claim_hash")
	if created { // createBuyerAccount already put the claim on it
		t := emailClaimToken(claimSecret(), user.Id, now)
		return sendTemplateEmail(app, email, "account_claim", map[string]any{
			"claim_url": claimSite + "/claim?t=" + url.QueryEscape(t),
			"login_url": claimSite + "/login",
		})
	}
	if hash == "" || user.GetString("claim_hash") == hash {
		return nil // already told (the processor resent the event)
	}
	user.Set("claim_hash", hash)
	if err := app.SaveNoValidate(user.IgnoreUnchangedFields(true)); err != nil {
		return err
	}
	if user.GetBool("claim_open") {
		return nil // an unclaimed pay-first account already has its claim email
	}
	return sendTemplateEmail(app, email, "account_purchase_added", map[string]any{
		"account_email": maskEmail(user.Email()),
		"login_url":     claimSite + "/login",
	})
}
