package main

import (
	"encoding/json"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

// hubSub is the Stripe subscription Lemon Squeezy's Migration Hub makes: its own price, no owner, a current period
// that ends on the Lemon Squeezy renewal.
func hubSub(t *testing.T, app core.App, id, email string, periodEnd time.Time, metadata map[string]string) *billingv1.UnmatchedEvent {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"id": id, "metadata": metadata,
		"items": map[string]any{"data": []map[string]any{{"current_period_end": periodEnd.Unix()}}}})
	return &billingv1.UnmatchedEvent{App: app, Processor: "stripe", Kind: billingv1.KindSubscription, ID: id,
		Customer: "cus_" + id, Email: email, Price: "price_hub_" + id, Quantity: 1, Metadata: metadata, Raw: raw}
}

func lsCard(t *testing.T, app core.App, user, id, email, status string, renews time.Time) *core.Record {
	t.Helper()
	return saveItem(t, app, "billing_items", map[string]any{"user": user, "provider": "lemonsqueezy",
		"kind": "subscription", "sku": "hosting.slot.recurring.month", "quantity": 1, "status": status,
		"external_id": id, "renews_at": renews, "provider_data": map[string]any{"status": status,
			"payment_processor": "stripe", "user_email": email, "renews_at": renews.Format(time.RFC3339)}})
}

// A Hub-made Stripe subscription is placed on the user whose Lemon Squeezy card subscription it replaces (by the
// billing email, which may differ from the account's, and the renewal date); stored with the note, the old row
// stops counting from the Stripe start, so the count doesn't double and the loyalty chain runs on.
func TestLSHubMove(t *testing.T) {
	now := time.Now().UTC()
	app, u := billingApp(t)
	registerLSHubMoves(app)
	renews := now.Add(9 * 24 * time.Hour).Truncate(time.Second)
	lsCard(t, app, u.Id, "2001", "Billing@Pay.example", "active", renews)
	lsCard(t, app, u.Id, "2002", "billing@pay.example", "active", renews.Add(15*24*time.Hour)) // another plan, same email
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"sku": "hosting.slot.recurring.month", "quantity": 1, "status": "active", "external_id": "2003",
		"renews_at": renews, "provider_data": map[string]any{"status": "active", "payment_processor": "paypal",
			"user_email": "billing@pay.example"}}) // PayPal: never the Hub's
	if err := reconcileBillingUser(app, u.Id); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := userCount(t, app, u.Id); q != 3 {
		t.Fatalf("before: %d", q)
	}

	e := hubSub(t, app, "sub_h1", "billing@pay.example", renews.Add(2*time.Hour), nil)
	if err := billingv1.OnUnmatched(app).Trigger(e); err != nil {
		t.Fatal(err)
	}
	users, _ := app.FindCollectionByNameOrId("users")
	if e.Owner != u.Id || e.OwnerCollection != users.Id || e.SKU != "hosting.slot.recurring.month" || lsHubMovedFrom(e.Note) != "2001" {
		t.Fatalf("placed: %+v", e)
	}

	// what Billing then stores: the count stays 3, and 2001 is replaced
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id, "processor": "stripe",
		"kind": "subscription", "sku": e.SKU, "quantity": 1, "status": "active", "external_id": e.ID, "note": e.Note,
		"data": map[string]any{"metadata": map[string]string{}}})
	if q, _, _ := userCount(t, app, u.Id); q != 3 {
		t.Fatalf("after the move: %d instances, want 3", q)
	}
	if r, _ := lsReplacements(app, u.Id); len(r) != 1 || r["2001"].IsZero() {
		t.Fatalf("replacements: %v", r)
	}
	items, _ := loadAllBillingItems(app, u.Id)
	if s, _ := loyaltyChainStart(items, now); s.IsZero() {
		t.Fatal("the loyalty chain broke")
	}

	// the second plan moves later: 2001 is taken, so 2002 is the only one left even without a date match
	e2 := hubSub(t, app, "sub_h2", "BILLING@pay.example", time.Time{}, nil)
	if err := billingv1.OnUnmatched(app).Trigger(e2); err != nil || lsHubMovedFrom(e2.Note) != "2002" {
		t.Fatalf("second: %+v %v", e2, err)
	}
}

// Without a unique fit the subscription is left unplaced (logged), never given to a guess.
func TestLSHubMoveAmbiguousOrUnknown(t *testing.T) {
	now := time.Now().UTC()
	app, u := billingApp(t)
	registerLSHubMoves(app)
	renews := now.Add(5 * 24 * time.Hour)
	lsCard(t, app, u.Id, "3001", "two@pay.example", "active", renews)
	lsCard(t, app, u.Id, "3002", "two@pay.example", "active", renews.Add(time.Hour))
	for _, c := range []*billingv1.UnmatchedEvent{
		hubSub(t, app, "sub_a", "two@pay.example", renews, nil),      // two renew that day
		hubSub(t, app, "sub_b", "two@pay.example", time.Time{}, nil), // two live, no date
		hubSub(t, app, "sub_c", "nobody@pay.example", renews, nil),   // no such email
		hubSub(t, app, "sub_d", "", renews, nil),                     // no email
	} {
		if err := billingv1.OnUnmatched(app).Trigger(c); err != nil || c.Owner != "" || c.Note != "" {
			t.Errorf("%s placed: %+v %v", c.ID, c, err)
		}
	}
	// an id in the metadata wins over everything
	m := hubSub(t, app, "sub_m", "other@pay.example", time.Time{}, map[string]string{"lemon_squeezy_subscription_id": "3002"})
	if err := billingv1.OnUnmatched(app).Trigger(m); err != nil || m.Owner != u.Id || lsHubMovedFrom(m.Note) != "3002" {
		t.Fatalf("metadata: %+v %v", m, err)
	}
	// other processors and purchases that already have an owner are left alone
	o := hubSub(t, app, "sub_o", "two@pay.example", renews, nil)
	o.Processor = "paddle"
	if err := billingv1.OnUnmatched(app).Trigger(o); err != nil || o.Owner != "" {
		t.Fatalf("paddle: %+v", o)
	}
}

func TestLSHubMovedFrom(t *testing.T) {
	for note, want := range map[string]string{
		"ls_subscription_id=123 (Lemon Squeezy Migration Hub)": "123",
		"ls_subscription_id=9":                                 "9",
		"granted by support":                                   "",
		"":                                                     "",
	} {
		if got := lsHubMovedFrom(note); got != want {
			t.Errorf("%q: %q", note, got)
		}
	}
}
