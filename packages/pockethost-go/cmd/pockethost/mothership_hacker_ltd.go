package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

// Hacker LTD: one lifetime instance for $99 (1 + 5 loyalty bonus = 6 instances, 10 GB), its own SKU, hidden from
// the pricing page and sold only here until the end of Feb 6, 2027 (Pacific), the day the free Hacker plan retires
// (PocketCon 2027). The full lifetime ($149.99) stays on the pricing page with 11 instances and 25 GB (Ben, 2026-12-20;
// pocketbrain plans/ltd-99.md).
//
// Who qualifies, once per account: no active paid plan, and either on the Hacker plan or, from ltdComebackOpens, paid
// before (come back). Hacker accounts go first (Ben, 2026-12-20); come-back opens with the regions email.
// The offer is on while the Hacker LTD SKU is on sale in Billing (`_billing_skus`, active) and the date hasn't passed.
//
//	GET  /api/billing/hacker-ltd                         → {"eligible", "audience", "endsAt", "reason"}
//	POST /api/billing/hacker-ltd {"successUrl", "cancelUrl"} → {"url": "<Stripe checkout>"}

const ltdSKU = "hosting.slot.lifetime.hacker"

// ltdEnds is the end of Feb 6, 2027 in Pacific time (PST, UTC-8).
var ltdEnds = time.Date(2027, 2, 7, 8, 0, 0, 0, time.UTC)

// ltdComebackOpens is when accounts that paid before (and aren't on the Hacker plan) start to qualify: the start of
// Tue Jan 12, 2027 Pacific, the planned regions email (pocketbrain plans/regions-blast.md). Move it with that send.
var ltdComebackOpens = time.Date(2027, 1, 12, 8, 0, 0, 0, time.UTC)

// Why an account doesn't qualify (shown to it as is).
var (
	errLtdOff     = errors.New("This offer isn't available.")
	errLtdEnded   = errors.New("This offer ended on February 6, 2027.")
	errLtdBought  = errors.New("This account already took this offer.")
	errLtdPaying  = errors.New("This offer is for accounts without a paid plan, and this account has one.")
	errLtdNoMatch = errors.New("This offer is for accounts on the free Hacker plan and accounts that paid before.")
)

// Audiences the dashboard words its notice for.
const (
	ltdAudienceHacker   = "hacker"
	ltdAudienceComeback = "comeback"
)

// ltdEligible says whether the user may buy Hacker LTD now and why (its audience). It doesn't check that the SKU is on
// sale (ltdOn).
func ltdEligible(user *core.Record, items []billingItem, now time.Time) (string, error) {
	if !now.Before(ltdEnds) {
		return "", errLtdEnded
	}
	anyActive, hacker, paidBefore := false, false, false
	for _, i := range items {
		if i.SKU == ltdSKU && i.Provider != "manual" {
			return "", errLtdBought
		}
		active := billingItemActive(i, now) && i.Quantity > 0
		switch {
		case active && loyaltyPaid(i):
			return "", errLtdPaying
		case active:
			anyActive = true
			hacker = hacker || i.SKU == "hosting.grandfathered.hacker"
		case loyaltyPaid(i):
			paidBefore = true
		}
	}
	// an account with no active billing row at all may still carry the Hacker plan in its fields
	hacker = hacker || (!anyActive && user.GetString("subscription") == "free" && user.GetInt("subscription_quantity") > 0)
	switch {
	case hacker:
		return ltdAudienceHacker, nil
	case paidBefore && !now.Before(ltdComebackOpens):
		return ltdAudienceComeback, nil
	}
	return "", errLtdNoMatch
}

// ltdOn says whether the Hacker LTD SKU is on sale in Billing.
func ltdOn(app core.App) bool {
	r, err := app.FindFirstRecordByData("_billing_skus", "key", ltdSKU)
	return err == nil && r.GetBool("active")
}

// ltdFor loads the user's billing items and checks them.
func ltdFor(app core.App, userID string, now time.Time) (string, error) {
	if !ltdOn(app) {
		return "", errLtdOff
	}
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return "", errLtdNoMatch
	}
	items, err := loadAllBillingItems(app, userID)
	if err != nil {
		return "", err
	}
	return ltdEligible(user, items, now)
}

// ltdCheckout guards every Billing checkout: PocketHost hands out no discounts, and Hacker LTD is sold only to a signed-in
// account that qualifies, one at a time. The SKU is on sale in Billing, so this is what keeps it hidden.
func ltdCheckout(app core.App, a extkit.Auth, in *billingv1.CheckoutInput, now time.Time) error {
	if in.Discount != "" {
		return apis.NewBadRequestError("Unknown discount.", nil)
	}
	if in.SKU != ltdSKU {
		return nil
	}
	if in.Quantity > 1 {
		return apis.NewBadRequestError("Hacker LTD is one instance.", nil)
	}
	if a.RecordID == "" || a.Collection != "users" {
		return apis.NewForbiddenError("Sign in to use this offer.", nil)
	}
	if _, err := ltdFor(app, a.RecordID, now); err != nil {
		return apis.NewForbiddenError(err.Error(), nil)
	}
	return nil
}

func registerHackerLtd(app core.App) {
	billingv1.OnCheckout(app, func(e *extkit.CallEvent, in *billingv1.CheckoutInput) error {
		if err := ltdCheckout(app, e.Auth, in, time.Now()); err != nil {
			return err
		}
		return e.Next()
	})
}

func registerHackerLtdRoutes(e *core.ServeEvent) {
	e.Router.GET("/api/billing/hacker-ltd", func(re *core.RequestEvent) error {
		out := map[string]any{"eligible": true, "endsAt": ltdEnds}
		audience, err := ltdFor(re.App, re.Auth.Id, time.Now())
		if err != nil {
			out["eligible"], out["reason"] = false, err.Error()
		} else {
			out["audience"] = audience
		}
		return re.JSON(http.StatusOK, out)
	}).Bind(apis.RequireAuth("users"))

	e.Router.POST("/api/billing/hacker-ltd", func(re *core.RequestEvent) error {
		var body struct {
			SuccessURL string `json:"successUrl"`
			CancelURL  string `json:"cancelUrl"`
		}
		if err := re.BindBody(&body); err != nil {
			return apis.NewBadRequestError("invalid body", err)
		}
		url, err := startHackerLtd(re.Request.Context(), re.App, re.Auth, body.SuccessURL, body.CancelURL, time.Now())
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]string{"url": url})
	}).Bind(apis.RequireAuth("users"))
}

// startHackerLtd opens a Stripe checkout for one Hacker LTD instance.
func startHackerLtd(ctx context.Context, app core.App, user *core.Record, successURL, cancelURL string, now time.Time) (string, error) {
	b, ok := billingv1.Contract.Of(app)
	if !ok {
		return "", fmt.Errorf("billing isn't registered")
	}
	a := extkit.Auth{Kind: "record", ID: user.Id, Collection: user.Collection().Name, RecordID: user.Id,
		Email: user.Email(), Via: "go"}
	in := billingv1.CheckoutInput{SKU: ltdSKU, Quantity: 1, SuccessURL: successURL, CancelURL: cancelURL}
	// checked here too in case the call doesn't pass through the checkout hook
	if err := ltdCheckout(app, a, &in, now); err != nil {
		return "", err
	}
	res, err := b.Checkout(ctx, a, in)
	if err != nil {
		return "", err
	}
	return res.URL, nil
}
