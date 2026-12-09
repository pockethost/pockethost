package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

// The Hacker thank-you offer. PocketHost retires the free Hacker plan on Feb 6, 2027; until the end of Feb 6, 2027
// (Pacific), an account still on it can buy one lifetime instance at a discount: the lifetime SKU with a Stripe coupon
// that takes $149.99 down to $99. Lifetime already gets the full loyalty bonus, so the buyer ends up with 6 instances
// for life. Only accounts on the Hacker plan that pay for nothing yet qualify, once.
//
// The coupon id is PH_HACKER_OFFER_COUPON (a Stripe coupon, never a promotion code, so nobody can type it on the
// checkout page). Unset, the offer is off. Every checkout that carries any discount goes through hackerOfferCheckout,
// so the coupon only ever applies to someone who qualifies.
//
//	GET  /api/billing/hacker-offer                         → {"eligible": bool, "endsAt": "...", "reason": "..."}
//	POST /api/billing/hacker-offer {"successUrl", "cancelUrl"} → {"url": "<Stripe checkout>"}

const (
	hackerOfferSKU       = "hosting.slot.lifetime"
	hackerOfferMetaKey   = "hacker_offer"
	hackerOfferCouponEnv = "PH_HACKER_OFFER_COUPON"
)

// hackerOfferEnds is the end of Feb 6, 2027 in Pacific time (PST, UTC-8), the day the Hacker plan retires.
var hackerOfferEnds = time.Date(2027, 2, 7, 8, 0, 0, 0, time.UTC)

func hackerOfferCoupon() string { return os.Getenv(hackerOfferCouponEnv) }

// Why an account doesn't qualify (shown to it as is).
var (
	errHackerOfferOff     = errors.New("This offer isn't available.")
	errHackerOfferEnded   = errors.New("This offer ended on February 6, 2027.")
	errHackerOfferPaying  = errors.New("This offer is for free Hacker accounts, and this account already has a paid plan.")
	errHackerOfferNotFree = errors.New("This offer is for accounts on the free Hacker plan.")
)

// hackerOfferEligible says whether the user may buy the offer now: the offer is on and running, the account pays for
// nothing (no active paid item at any processor, a bought offer included), and it is on the Hacker plan: an active
// Hacker item, or for an account with no billing rows at all, the Hacker plan fields.
func hackerOfferEligible(user *core.Record, items []billingItem, now time.Time) error {
	if hackerOfferCoupon() == "" {
		return errHackerOfferOff
	}
	if !now.Before(hackerOfferEnds) {
		return errHackerOfferEnded
	}
	anyActive, hacker := false, false
	for _, i := range items {
		if !billingItemActive(i, now) || i.Quantity <= 0 {
			continue
		}
		if loyaltyPaid(i) {
			return errHackerOfferPaying
		}
		anyActive = true
		hacker = hacker || i.SKU == "hosting.grandfathered.hacker"
	}
	if !hacker && (anyActive || user.GetString("subscription") != "free" || user.GetInt("subscription_quantity") < 1) {
		return errHackerOfferNotFree
	}
	return nil
}

// hackerOfferFor loads the user's billing items and checks them.
func hackerOfferFor(app core.App, userID string, now time.Time) error {
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return errHackerOfferNotFree
	}
	items, err := loadAllBillingItems(app, userID)
	if err != nil {
		return err
	}
	return hackerOfferEligible(user, items, now)
}

// hackerOfferCheckout guards every Billing checkout that carries a discount: the only discount PocketHost hands out
// is the Hacker coupon, on one lifetime instance, to a signed-in user who qualifies. Anything else is refused, so a
// coupon id that leaks can't be used by anyone else.
func hackerOfferCheckout(app core.App, a extkit.Auth, in *billingv1.CheckoutInput, now time.Time) error {
	if in.Discount == "" {
		return nil
	}
	coupon := hackerOfferCoupon()
	if coupon == "" || in.Discount != coupon {
		return apis.NewBadRequestError("Unknown discount.", nil)
	}
	if in.SKU != hackerOfferSKU || in.Quantity > 1 {
		return apis.NewBadRequestError("This offer is for one lifetime instance.", nil)
	}
	if a.RecordID == "" || a.Collection != "users" {
		return apis.NewForbiddenError("Sign in to use this offer.", nil)
	}
	if err := hackerOfferFor(app, a.RecordID, now); err != nil {
		return apis.NewForbiddenError(err.Error(), nil)
	}
	return nil
}

func registerHackerOffer(app core.App) {
	billingv1.OnCheckout(app, func(e *extkit.CallEvent, in *billingv1.CheckoutInput) error {
		if err := hackerOfferCheckout(app, e.Auth, in, time.Now()); err != nil {
			return err
		}
		return e.Next()
	})
}

func registerHackerOfferRoutes(e *core.ServeEvent) {
	e.Router.GET("/api/billing/hacker-offer", func(re *core.RequestEvent) error {
		out := map[string]any{"eligible": true, "endsAt": hackerOfferEnds}
		if err := hackerOfferFor(re.App, re.Auth.Id, time.Now()); err != nil {
			out["eligible"], out["reason"] = false, err.Error()
		}
		return re.JSON(http.StatusOK, out)
	}).Bind(apis.RequireAuth("users"))

	e.Router.POST("/api/billing/hacker-offer", func(re *core.RequestEvent) error {
		var body struct {
			SuccessURL string `json:"successUrl"`
			CancelURL  string `json:"cancelUrl"`
		}
		if err := re.BindBody(&body); err != nil {
			return apis.NewBadRequestError("invalid body", err)
		}
		url, err := startHackerOffer(re.Request.Context(), re.App, re.Auth, body.SuccessURL, body.CancelURL, time.Now())
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]string{"url": url})
	}).Bind(apis.RequireAuth("users"))
}

// startHackerOffer opens a Stripe checkout for one lifetime instance with the Hacker coupon.
func startHackerOffer(ctx context.Context, app core.App, user *core.Record, successURL, cancelURL string, now time.Time) (string, error) {
	if err := hackerOfferFor(app, user.Id, now); err != nil {
		return "", apis.NewForbiddenError(err.Error(), nil)
	}
	b, ok := billingv1.Contract.Of(app)
	if !ok {
		return "", fmt.Errorf("billing isn't registered")
	}
	a := extkit.Auth{Kind: "record", ID: user.Id, Collection: user.Collection().Name, RecordID: user.Id,
		Email: user.Email(), Via: "go"}
	in := billingv1.CheckoutInput{SKU: hackerOfferSKU, Quantity: 1, Discount: hackerOfferCoupon(),
		SuccessURL: successURL, CancelURL: cancelURL,
		Server: billingv1.CheckoutServer{Metadata: map[string]string{hackerOfferMetaKey: "1"}}}
	// checked again here in case the call doesn't pass through the checkout hook
	if err := hackerOfferCheckout(app, a, &in, now); err != nil {
		return "", err
	}
	res, err := b.Checkout(ctx, a, in)
	if err != nil {
		return "", err
	}
	return res.URL, nil
}
