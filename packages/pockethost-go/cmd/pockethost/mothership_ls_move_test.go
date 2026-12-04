package main

import (
	"errors"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

func TestLSTrialDays(t *testing.T) {
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC)
	cases := []struct {
		status string
		renews time.Time
		want   int
	}{
		{"active", now.Add(10*24*time.Hour + time.Minute), 11}, // rounded up: never charged before LS would have
		{"active", now.Add(10 * 24 * time.Hour), 10},
		{"active", now.Add(time.Hour), 1},
		{"active", now.Add(-time.Hour), 0},   // renewal already due: charged now
		{"past_due", now.Add(time.Hour), 0},  // not paid up
		{"suspended", now.Add(time.Hour), 0}, //
		{"active", time.Time{}, 0},
		{"active", now.AddDate(3, 0, 0), 730}, // Stripe's longest trial
	}
	for _, c := range cases {
		if got := lsTrialDays(c.status, c.renews, now); got != c.want {
			t.Errorf("%s %v: got %d, want %d", c.status, c.renews, got, c.want)
		}
	}
}

// lsMoveApp: a user with a Lemon Squeezy PayPal subscription (2 instances, renewing in 12 days), a card one (1
// instance), and a Stripe price for the PayPal one's plan.
func lsMoveApp(t *testing.T, now time.Time) (core.App, *core.Record, *core.Record) {
	t.Helper()
	app, u := billingApp(t)
	renews := now.Add(12 * 24 * time.Hour)
	paypal := saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy",
		"kind": "subscription", "sku": "hosting.slot.recurring.month.legacy", "quantity": 2, "status": "active",
		"external_id": "1001", "renews_at": renews, "provider_data": map[string]any{"status": "active",
			"payment_processor": "paypal", "renews_at": renews.Format(time.RFC3339), "product_name": "PocketHost"}})
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"sku": "hosting.slot.recurring.month", "quantity": 1, "status": "active", "external_id": "1002",
		"provider_data": map[string]any{"status": "active", "payment_processor": "stripe"}})
	saveItem(t, app, "_billing_products", map[string]any{"key": "hosting.slot.recurring.month.legacy",
		"name": "PocketHost Instance (legacy)", "prices": map[string]string{"stripe": "price_legacy"}})
	return app, u, paypal
}

// The PayPal subscription is listed with its trial; the card one isn't. Once a Stripe subscription names it, it's no
// longer listed, it stops counting from the Stripe subscription's start (3 instances, not 5), and the Lemon Squeezy
// subscription is cancelled once, until the Lemon Squeezy webhook records the cancel.
func TestLSMove(t *testing.T) {
	now := time.Now()
	app, u, paypal := lsMoveApp(t, now)
	subs, err := lsMovableFor(app, u.Id, now)
	if err != nil || len(subs) != 1 {
		t.Fatalf("movable: %+v %v", subs, err)
	}
	m := subs[0]
	if m.Item != paypal.Id || m.Quantity != 2 || m.TrialDays != 12 || !m.Available || m.Name != "PocketHost Instance (legacy)" {
		t.Fatalf("movable: %+v", m)
	}

	users, _ := app.FindCollectionByNameOrId("users")
	if err := reconcileBillingUser(app, u.Id); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := userCount(t, app, u.Id); q != 3 {
		t.Fatalf("before the move: %d instances", q)
	}
	item := saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "product": "hosting.slot.recurring.month.legacy", "quantity": 2,
		"status": "trialing", "external_id": "sub_1", "data": map[string]any{"metadata": map[string]string{lsMoveKey: "1001"}}})
	if q, _, _ := userCount(t, app, u.Id); q != 3 {
		t.Fatalf("after the move: %d instances, want 3 (no double count)", q)
	}
	if subs, _ := lsMovableFor(app, u.Id, now); len(subs) != 0 {
		t.Fatalf("still movable: %+v", subs)
	}
	items, _ := loadAllBillingItems(app, u.Id)
	if r, _ := loyaltyChainStart(items, now); r.IsZero() {
		t.Fatal("the loyalty chain broke")
	}

	var cancelled []string
	cancel := func(id string) error { cancelled = append(cancelled, id); return nil }
	it := billingv1.Item{ID: item.Id, Owner: u.Id, Kind: "subscription", Status: "trialing", Active: true}
	if err := finishLSMove(app, it, cancel); err != nil || len(cancelled) != 1 || cancelled[0] != "1001" {
		t.Fatalf("cancel: %v %v", cancelled, err)
	}
	// the cancel is recorded on the row, so the Stripe item's next event doesn't cancel again
	paypal, _ = app.FindRecordById("billing_items", paypal.Id)
	if readLSData(paypal).Status != "cancelled" || paypal.GetString("status") != "cancelled" ||
		readLSData(paypal).PaymentProcessor != "paypal" {
		t.Fatalf("cancel not recorded: %s %s", paypal.GetString("status"), paypal.GetString("provider_data"))
	}
	if err := finishLSMove(app, it, cancel); err != nil || len(cancelled) != 1 {
		t.Fatalf("cancelled again: %v %v", cancelled, err)
	}

	// a failed cancel is reported (and tried again at the item's next change)
	paypal.Set("provider_data", map[string]any{"status": "active", "payment_processor": "paypal"})
	app.Save(paypal)
	if err := finishLSMove(app, it, func(string) error { return errors.New("down") }); err == nil {
		t.Fatal("a failed cancel passed")
	}
	// an item naming someone else's subscription cancels nothing
	it.Owner = "someone-else"
	if err := finishLSMove(app, it, cancel); err == nil || len(cancelled) != 1 {
		t.Fatalf("another user's subscription: %v %v", cancelled, err)
	}
}

// A plan with no Stripe price yet is listed but can't move by itself.
func TestLSMoveUnavailable(t *testing.T) {
	now := time.Now()
	app, u, _ := lsMoveApp(t, now)
	p, _ := app.FindFirstRecordByData("_billing_products", "key", "hosting.slot.recurring.month.legacy")
	app.Delete(p)
	subs, err := lsMovableFor(app, u.Id, now)
	if err != nil || len(subs) != 1 || subs[0].Available {
		t.Fatalf("%+v %v", subs, err)
	}
	if _, err := startLSMove(t.Context(), app, u, subs[0].Item, "", "", now); err == nil {
		t.Fatal("moved a plan with no price")
	}
}
