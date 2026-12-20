package main

import (
	"reflect"
	"testing"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

func renewing(starts, renews string) billingItem {
	i := monthly(starts)
	i.RenewsAt = mustTime(renews)
	return i
}

// Ported from loyalty.test.ts: a renewal counts when it is paid.
func TestLoyaltyCountsPaidRenewals(t *testing.T) {
	for _, c := range []struct {
		name          string
		item          billingItem
		now           string
		renewals, bon int
	}{
		{"PayPal bills a day before the anniversary", renewing("2026-03-03T14:58:32Z", "2027-01-02T10:00:00Z"),
			"2026-12-02T10:19:04Z", 9, 3},
		{"so the Jan 2 payment earns the 4th that day", renewing("2026-03-03T14:58:32Z", "2027-02-02T10:00:00Z"),
			"2027-01-02T10:19:00Z", 10, 4},
		{"billed on the 24th, started on the 3rd", renewing("2025-09-03T16:11:51Z", "2026-12-24T10:00:00Z"),
			"2026-11-24T11:00:56Z", 15, 5},
		{"no payment yet: the anniversary alone doesn't count", renewing("2025-11-21T05:08:25Z", "2026-12-21T05:08:24Z"),
			"2026-12-20T23:00:00Z", 12, 4},
		{"paid Dec 21: the 13th renewal", renewing("2025-11-21T05:08:25Z", "2027-01-21T05:08:24Z"),
			"2026-12-21T05:09:00Z", 13, 5},
		{"cancelled: up to its last paid period", monthly("2025-12-20T20:46:12Z", "cancelled", "2026-12-20T20:46:10Z"),
			"2026-12-20T08:00:00Z", 11, 4},
	} {
		r := loyaltyBonus([]billingItem{c.item}, mustTime(c.now), 1)
		if r.Renewals != c.renewals || r.Bonus != c.bon {
			t.Errorf("%s: renewals %d bonus %d, want %d %d", c.name, r.Renewals, r.Bonus, c.renewals, c.bon)
		}
	}
}

// A Stripe renewal payment that raises the bonus sends the "earned" email once; a card update sends nothing.
func TestStripeRenewalEarnsBonus(t *testing.T) {
	app, u := loyaltyApp(t)
	for _, s := range []string{"bonus_earned", "bonus_first_earned"} {
		saveItem(t, app, "message_templates", map[string]any{"slug": s})
	}
	// the Lemon Squeezy subscription the Migration Hub moved: the chain starts here
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"external_id": "1657026", "sku": "hosting.slot.recurring.month.legacy", "quantity": 1, "status": "active",
		"renews_at": "2026-12-21 05:08:24.000Z", "provider_data": map[string]any{"created_at": "2025-11-21T05:08:25.000000Z"}})
	rec := saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month.legacy", "quantity": 1,
		"status": "active", "external_id": "sub_1", "renews_at": "2026-12-21 05:08:24.000Z"})
	if r, _, err := syncLoyalty(app, u.Id, mustTime("2026-12-20T08:00:00Z")); err != nil || r.Bonus != 4 {
		t.Fatalf("before the payment: %+v %v", r, err)
	}

	item := billingv1.Item{ID: rec.Id, OwnerCollection: u.Collection().Id, Owner: u.Id, Processor: "stripe",
		Kind: "subscription", ExternalID: "sub_1", SKU: "hosting.slot.recurring.month.legacy", Quantity: 1,
		Status: "active", Active: true}
	before := item
	ev := &billingv1.ItemEvent{App: app, Before: &before, After: item, Source: "webhook",
		EntitlementsBefore: map[string]int{"instances": 1}, EntitlementsAfter: map[string]int{"instances": 1}}

	// a card update the day before: no new period, no change
	if err := billingItemChanged(ev, mustTime("2026-12-20T09:00:00Z")); err != nil {
		t.Fatal(err)
	}
	// Stripe charges Dec 21: the next renewal moves to Jan 21
	rec.Set("renews_at", "2027-01-21 05:08:24.000Z")
	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}
	for range 2 { // Stripe may resend
		if err := billingItemChanged(ev, mustTime("2026-12-21T05:09:00Z")); err != nil {
			t.Fatal(err)
		}
	}
	grant, err := app.FindFirstRecordByFilter("bonus_grants", "user = {:u} && source = 'loyalty'", map[string]any{"u": u.Id})
	if err != nil || grant.GetInt("amount") != 5 || grant.GetString("note") != "Loyalty bonus: 13 months subscribed" {
		t.Fatalf("grant: %v %v", grant, err)
	}
	if got, want := sentTemplates(t, app, u.Id), []string{"email:bonus_earned"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
}
