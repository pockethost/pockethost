package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

// Self-serve account deletion (pocketbrain plans/delete-account.md, Ben 2026-12-21): the user confirms with their
// email and password, the account must have no instances left (they delete those themselves first), every active
// subscription is cancelled at once with no refund, then the user record is deleted. Deleting the record cascades to
// tokens, SSH keys, billing_items, bonus grants and OAuth links. Bulk mail suppressions are kept by email on purpose.
// Lifetime purchases have nothing to cancel; they end with the account.

// lsLiveStatuses are the Lemon Squeezy subscription statuses that can still charge. "cancelled" (ends at period end)
// and "expired" never charge again.
var lsLiveStatuses = map[string]bool{"active": true, "on_trial": true, "past_due": true, "paused": true, "unpaid": true}

// accountBilling cancels a user's subscriptions; swapped out in tests.
type accountBilling struct {
	// stripeSubs lists the user's Billing (Stripe) subscription items that are still active.
	stripeSubs func(ctx context.Context, user *core.Record) ([]string, error)
	// cancelStripe cancels one Billing item now (not at period end).
	cancelStripe func(ctx context.Context, user *core.Record, item string) error
	// cancelLS cancels one Lemon Squeezy subscription by its Lemon Squeezy id.
	cancelLS func(id string) error
}

func liveAccountBilling(app core.App) accountBilling {
	auth := func(u *core.Record) extkit.Auth {
		return extkit.Auth{Kind: "record", ID: u.Id, Collection: u.Collection().Name, RecordID: u.Id, Email: u.Email(), Via: "go"}
	}
	contract := func() (billingv1.Billing, error) {
		b, ok := billingv1.Contract.Of(app)
		if !ok {
			return nil, fmt.Errorf("billing isn't registered")
		}
		return b, nil
	}
	return accountBilling{
		stripeSubs: func(ctx context.Context, u *core.Record) ([]string, error) {
			b, err := contract()
			if err != nil {
				return nil, err
			}
			list, err := b.Items(ctx, auth(u), billingv1.OwnerRef{})
			if err != nil {
				return nil, err
			}
			ids := []string{}
			for _, it := range list.Items {
				if it.Kind == billingv1.KindSubscription && it.Active {
					ids = append(ids, it.ID)
				}
			}
			return ids, nil
		},
		cancelStripe: func(ctx context.Context, u *core.Record, item string) error {
			b, err := contract()
			if err != nil {
				return err
			}
			_, err = b.Cancel(ctx, auth(u), billingv1.CancelInput{Item: item, AtPeriodEnd: false})
			return err
		},
		cancelLS: lsCancelSubscription,
	}
}

func registerAccountDeleteRoutes(e *core.ServeEvent) {
	// POST /api/user/delete {email, password}: deletes the signed-in account.
	e.Router.POST("/api/user/delete", func(re *core.RequestEvent) error {
		var body struct {
			Email    string `json:"email"`
			Password string `json:"password"`
		}
		if err := re.BindBody(&body); err != nil {
			return apis.NewBadRequestError("Couldn't read the request.", nil)
		}
		user, err := re.App.FindRecordById("users", re.Auth.Id)
		if err != nil {
			return apis.NewNotFoundError("Account not found.", nil)
		}
		ctx, done := context.WithTimeout(re.Request.Context(), 60*time.Second)
		defer done()
		if err := deleteAccount(ctx, re.App, user, body.Email, body.Password, liveAccountBilling(re.App)); err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]string{"status": "deleted"})
	}).Bind(apis.RequireAuth("users"))
}

// deleteAccount checks the confirmation and the account, cancels its subscriptions, then deletes it. Nothing is
// deleted if a check or a cancel fails.
func deleteAccount(ctx context.Context, app core.App, user *core.Record, email, password string, billing accountBilling) error {
	if !strings.EqualFold(strings.TrimSpace(email), user.Email()) {
		return apis.NewBadRequestError("The email doesn't match this account's email.", nil)
	}
	if password == "" || !user.ValidatePassword(password) {
		return apis.NewBadRequestError("The password is wrong.", nil)
	}
	n, err := app.CountRecords("instance_owners", dbx.HashExp{"user": user.Id})
	if err != nil {
		return err
	}
	if n > 0 {
		what, them := "instances", "them"
		if n == 1 {
			what, them = "instance", "it"
		}
		return apis.NewBadRequestError(fmt.Sprintf("This account still has %d %s. Delete %s first.", n, what, them), nil)
	}

	fail := func(what string, err error) error {
		app.Logger().Error("account delete: cancel failed; account kept", "user", user.Id, "what", what, "error", err)
		return apis.NewApiError(http.StatusBadGateway,
			"We couldn't cancel your subscription, so your account wasn't deleted. Try again, or email support@pockethost.io.", nil)
	}
	stripe, err := billing.stripeSubs(ctx, user)
	if err != nil {
		return fail("list Billing subscriptions", err)
	}
	for _, id := range stripe {
		if err := billing.cancelStripe(ctx, user, id); err != nil {
			return fail("Billing item "+id, err)
		}
	}
	ls, err := app.FindRecordsByFilter("billing_items",
		"user = {:u} && provider = 'lemonsqueezy' && kind = 'subscription'", "", 0, 0, dbx.Params{"u": user.Id})
	if err != nil {
		return fail("list Lemon Squeezy subscriptions", err)
	}
	lsCancelled := []string{}
	for _, r := range ls {
		if !lsLiveStatuses[r.GetString("status")] {
			continue
		}
		id := r.GetString("external_id")
		if err := billing.cancelLS(id); err != nil {
			return fail("Lemon Squeezy subscription "+id, err)
		}
		lsCancelled = append(lsCancelled, id)
	}

	if err := app.Delete(user); err != nil {
		app.Logger().Error("account delete: delete failed", "user", user.Id, "error", err)
		return err
	}
	app.Logger().Info("account delete: deleted by its owner", "user", user.Id,
		"stripe_cancelled", stripe, "ls_cancelled", lsCancelled)
	return nil
}
