package main

import (
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
)

// After Billing writes an item (a webhook, a cancel or refund, a grant): what the mothership's Lemon Squeezy and Stripe
// webhooks do after theirs. The instance count is already recounted (registerBillingCount); this syncs the loyalty
// bonus, sends the loyalty welcome on a new purchase, and posts the sale, cancel or refund to Discord. All best effort:
// the item is saved, so a failure here is logged and never fails Billing's webhook.

// lsCancel cancels a Lemon Squeezy subscription; tests replace it.
var lsCancel = lsCancelSubscription

func registerBillingItems(app core.App) {
	billingv1.OnItemChanged(app).BindFunc(func(e *billingv1.ItemEvent) error {
		if err := billingItemChanged(e, time.Now()); err != nil {
			e.App.Logger().Error("billing: after item change", "item", e.After.ID, "owner", e.After.Owner,
				"error", err)
		}
		return e.Next()
	})
}

func billingItemChanged(e *billingv1.ItemEvent, now time.Time) error {
	app, it := e.App, e.After
	users, err := app.FindCachedCollectionByNameOrId("users")
	if err != nil {
		return err
	}
	if it.OwnerCollection != users.Id {
		return nil
	}
	user, err := app.FindRecordById("users", it.Owner)
	if err != nil {
		return err
	}
	// a Stripe subscription that replaces a Lemon Squeezy PayPal one: cancel the Lemon Squeezy one
	if err := finishLSMove(app, it, lsCancel); err != nil {
		app.Logger().Error("billing: finish a Lemon Squeezy move", "item", it.ID, "owner", it.Owner, "error", err)
	}

	ctx := map[string]any{
		"product_name": it.SKU, "variant_name": it.SKU, "quantity": it.Quantity,
		"user_email": user.Email(), "resource_id": it.ExternalID, "event_name": e.EventKind,
		"provider": it.Processor, "slots_before": e.EntitlementsBefore["instances"],
		"slots_after": e.EntitlementsAfter["instances"],
	}
	if p, err := app.FindFirstRecordByData("_billing_skus", "key", it.SKU); err == nil && p.GetString("name") != "" {
		ctx["product_name"] = p.GetString("name")
	}

	r, before, lerr := syncLoyalty(app, user.Id, now)
	if lerr == nil {
		ctx["bonus_before"], ctx["bonus_after"] = before, r.Bonus
	} else {
		app.Logger().Error("billing: loyalty sync", "user", user.Id, "error", lerr)
	}

	if tpl := billingNotice(e); tpl != "" {
		if err := notifyWith(app, "lemonbot", tpl, user.Id, ctx); err != nil {
			app.Logger().Error("billing: discord notice", "template", tpl, "error", err)
		}
	}
	if lerr == nil && e.Before != nil {
		// a Stripe renewal payment that raised the monthly bonus
		if err := sendLoyaltyEarnedEmail(app, user.Id, r, before); err != nil {
			app.Logger().Error("billing: loyalty earned email", "user", user.Id, "error", err)
		}
	}
	if lerr == nil && e.Before == nil && it.Active {
		if m := loyaltyPurchaseEmail(r, it.SKU, "billing:"+it.Kind+":"+it.ExternalID); m != nil {
			return sendLoyaltyEmail(app, user.Id, m)
		}
	}
	return nil
}

// billingNotice is the Discord template for this change, or "": a new purchase, a subscription that stops renewing or
// ends, an order refunded.
func billingNotice(e *billingv1.ItemEvent) string {
	a := e.After
	if a.Kind == billingv1.KindManual {
		return ""
	}
	if e.Before == nil {
		if a.Active {
			return "lemon_order_discord"
		}
		return ""
	}
	b := e.Before
	if b.Status == a.Status {
		return ""
	}
	stopped := func(s string) bool { return s == paymentsv1.Cancelling || s == paymentsv1.Ended }
	switch {
	case a.Kind == billingv1.KindOrder && (a.Status == paymentsv1.Refunded || a.Status == paymentsv1.PartiallyRefunded):
		return "lemon_refund_discord"
	case a.Kind == billingv1.KindSubscription && stopped(a.Status) && !stopped(b.Status):
		return "lemon_cancel_discord"
	}
	return ""
}

// sendLoyaltyEmail queues a loyalty email once per ref (the processor may resend the event).
func sendLoyaltyEmail(app core.App, userID string, m *loyaltyEmail) error {
	tpl, err := app.FindFirstRecordByData("message_templates", "slug", m.Template)
	if err != nil {
		return err
	}
	sent, err := app.FindRecordsByFilter("notifications", "user = {:u} && message_template = {:t} && payload ~ {:ref}",
		"", 1, 0, dbx.Params{"u": userID, "t": tpl.Id, "ref": `"loyalty_ref":"` + m.Ref + `"`})
	if err != nil || len(sent) > 0 {
		return err
	}
	vars := map[string]any{"loyalty_ref": m.Ref}
	for k, v := range m.Vars {
		vars[k] = v
	}
	return notifyWith(app, "email", m.Template, userID, vars)
}
