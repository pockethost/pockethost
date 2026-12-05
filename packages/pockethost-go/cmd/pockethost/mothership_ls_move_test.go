package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
)

// fakeStripe is a payments/v1 processor named stripe that only knows which price sells which SKU.
type fakeStripe struct {
	paymentsv1.Processor
	skus paymentsv1.SKUMap
}

func (*fakeStripe) Name() string { return "stripe" }
func (f *fakeStripe) PriceFor(ctx context.Context, in paymentsv1.SKURef) (paymentsv1.PriceRef, error) {
	return f.skus.PriceFor(ctx, in)
}
func (f *fakeStripe) SetSKU(ctx context.Context, in paymentsv1.SKUPrice) (paymentsv1.SKUPrice, error) {
	return f.skus.SetSKU(ctx, in)
}

func TestLSFirstCharge(t *testing.T) {
	now := time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC)
	renews := now.Add(10*24*time.Hour + time.Minute)
	cases := []struct {
		status string
		renews time.Time
		want   bool // charged later, on renews
	}{
		{"active", renews, true},               // the first charge is Lemon Squeezy's renewal, to the second
		{"active", now.Add(-time.Hour), false}, // renewal already due: charged now
		{"past_due", renews, false},            // not paid up
		{"suspended", renews, false},           //
		{"active", time.Time{}, false},
	}
	for _, c := range cases {
		got := lsFirstCharge(c.status, c.renews, now)
		if (got != nil) != c.want || (got != nil && !got.Equal(c.renews)) {
			t.Errorf("%s %v: got %v", c.status, c.renews, got)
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
	saveItem(t, app, "_billing_skus", map[string]any{"key": "hosting.slot.recurring.month.legacy",
		"name": "PocketHost Instance (legacy)"})
	stripe := &fakeStripe{}
	stripe.SetSKU(t.Context(), paymentsv1.SKUPrice{SKU: "hosting.slot.recurring.month.legacy", Price: "price_legacy", Sells: true})
	paymentsv1.Contract.Provide(app, stripe)
	return app, u, paypal
}

// The PayPal subscription is listed with its first charge date; the card one isn't. Once a Stripe subscription names it, it's no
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
	if m.Item != paypal.Id || m.Quantity != 2 || m.FirstChargeAt == nil || m.FirstChargeAt.Before(now.Add(11*24*time.Hour)) || !m.Available || m.Name != "PocketHost Instance (legacy)" {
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
		"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month.legacy", "quantity": 2,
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

	// Stripe's webhooks arrive together: concurrent runs cancel once
	paypal.Set("provider_data", map[string]any{"status": "active", "payment_processor": "paypal"})
	paypal.Set("status", "active")
	if err := app.Save(paypal); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	calls := 0
	slow := func(string) error { mu.Lock(); calls++; mu.Unlock(); time.Sleep(20 * time.Millisecond); return nil }
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); _ = finishLSMove(app, it, slow) }()
	}
	wg.Wait()
	if calls != 1 {
		t.Fatalf("concurrent moves cancelled %d times, want 1", calls)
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
	stripe, _ := paymentsv1.Contract.Get(app, "stripe")
	stripe.SetSKU(t.Context(), paymentsv1.SKUPrice{SKU: "hosting.slot.recurring.month.legacy", Price: "price_legacy"})
	subs, err := lsMovableFor(app, u.Id, now)
	if err != nil || len(subs) != 1 || subs[0].Available {
		t.Fatalf("%+v %v", subs, err)
	}
	if _, err := startLSMove(t.Context(), app, u, subs[0].Item, "", "", now); err == nil {
		t.Fatal("moved a plan with no price")
	}
}

// The move checks out Lemon Squeezy's own quantity. A legacy unlimited row stores its 250-instance allowance as its
// quantity, but the customer pays for one unit.
func TestLSMoveQuantityIsLemonSqueezys(t *testing.T) {
	now := time.Now()
	app, u, _ := lsMoveApp(t, now)
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"sku": "hosting.legacy.unlimited.month", "quantity": 250, "status": "active", "external_id": "1003",
		"provider_data": map[string]any{"status": "active", "payment_processor": "paypal",
			"first_subscription_item": map[string]any{"quantity": 1}}})
	subs, err := lsMovableFor(app, u.Id, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, s := range subs {
		got[s.SKU] = s.Quantity
	}
	// the legacy slot row has no first_subscription_item, so its own quantity stands
	if got["hosting.legacy.unlimited.month"] != 1 || got["hosting.slot.recurring.month.legacy"] != 2 {
		t.Fatalf("quantities %v, want unlimited 1 and legacy slots 2", got)
	}
}
