package main

import (
	"errors"
	"testing"
	"time"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

var ltdNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func hackerItem() billingItem {
	return billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 1, Status: "active"}
}

// Who qualifies: no active paid plan, never took Hacker LTD, and on the Hacker plan (now or before it retired) or paid
// before; until March 1 Pacific.
func TestLtdEligible(t *testing.T) {
	_, u := billingApp(t)
	fields := func(sub string, qty int) { u.Set("subscription", sub); u.Set("subscription_quantity", qty) }
	ltd := func(status string) billingItem {
		return billingItem{Provider: "stripe", Kind: "order", SKU: ltdSKU, Quantity: 1, Status: status}
	}
	refunded := billingItem{Provider: "stripe", Kind: "order", SKU: "hosting.slot.lifetime", Quantity: 1, Status: "refunded"}
	cases := []struct {
		name     string
		sub      string
		qty      int
		items    []billingItem
		owns     bool
		now      time.Time
		audience string
		want     error
	}{
		{"hacker row", "free", 1, []billingItem{hackerItem()}, false, ltdNow, ltdAudienceHacker, nil},
		{"hacker fields, no rows", "free", 1, nil, false, ltdNow, ltdAudienceHacker, nil},
		{"hacker after the plan retired", "free", 0, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 0, Status: "ended"}}, false, ltdEnds.Add(-time.Hour), ltdAudienceHacker, nil},
		{"lapsed monthly", "free", 0, []billingItem{monthlySub(1, "expired")}, false, ltdNow, ltdAudienceComeback, nil},
		{"refunded full lifetime", "free", 0, []billingItem{refunded}, false, ltdNow, ltdAudienceComeback, nil},
		{"lapsed hacker that paid once", "free", 1, []billingItem{hackerItem(), monthlySub(1, "expired")}, false, ltdNow, ltdAudienceHacker, nil},
		{"never paid, not hacker, no instance", "free", 0, nil, false, ltdNow, "", errLtdNoMatch},
		{"never paid, not hacker, owns an instance", "free", 0, nil, true, ltdNow, ltdAudienceHacker, nil},
		{"paying, owns an instance", "premium", 1, []billingItem{monthlySub(1, "active")}, true, ltdNow, "", errLtdPaying},
		{"active monthly", "premium", 1, []billingItem{monthlySub(1, "active")}, false, ltdNow, "", errLtdPaying},
		{"hacker that subscribed", "free", 1, []billingItem{hackerItem(), monthlySub(1, "active")}, false, ltdNow, "", errLtdPaying},
		{"bought Hacker LTD", "premium", 1, []billingItem{hackerItem(), ltd("paid")}, false, ltdNow, "", errLtdBought},
		{"refunded Hacker LTD: once per account", "free", 1, []billingItem{hackerItem(), ltd("refunded")}, false, ltdNow, "", errLtdBought},
		{"legacy founder", "founder", 250, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.legacy.founder", Quantity: 250, Status: "active"}}, false, ltdNow, "", errLtdNoMatch},
		{"last minute of Feb 28 Pacific", "free", 1, []billingItem{hackerItem()}, false, ltdEnds.Add(-time.Minute), ltdAudienceHacker, nil},
		{"March 1 Pacific", "free", 1, []billingItem{hackerItem()}, false, ltdEnds, "", errLtdEnded},
	}
	for _, c := range cases {
		fields(c.sub, c.qty)
		got, err := ltdEligible(u, c.items, c.owns, c.now)
		if !errors.Is(err, c.want) || got != c.audience {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, err, c.audience, c.want)
		}
	}
}

// Hacker LTD checks out only for a signed-in account that qualifies, one instance, while the SKU is on sale; no checkout
// takes a discount; other SKUs pass.
func TestLtdCheckout(t *testing.T) {
	app, u := billingApp(t)
	u.Set("subscription", "free")
	u.Set("subscription_quantity", 1)
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	a := extkit.Auth{Kind: "record", ID: u.Id, Collection: "users", RecordID: u.Id}
	in := func(sku string, qty int, discount string) *billingv1.CheckoutInput {
		return &billingv1.CheckoutInput{SKU: sku, Quantity: qty, Discount: discount}
	}
	if err := ltdCheckout(app, a, in(ltdSKU, 1, ""), ltdNow); err == nil {
		t.Error("Hacker LTD passed before it is on sale")
	}
	sku := saveItem(t, app, "_billing_skus", map[string]any{"key": ltdSKU, "name": "Hacker LTD", "active": true})

	if err := ltdCheckout(app, a, in("hosting.slot.lifetime", 1, ""), ltdNow); err != nil {
		t.Errorf("full lifetime refused: %v", err)
	}
	if err := ltdCheckout(app, a, in(ltdSKU, 1, ""), ltdNow); err != nil {
		t.Errorf("qualifying checkout refused: %v", err)
	}
	if err := ltdCheckout(app, a, in("hosting.slot.lifetime", 1, "coupon_any"), ltdNow); err == nil {
		t.Error("a discount passed")
	}
	if err := ltdCheckout(app, a, in(ltdSKU, 2, ""), ltdNow); err == nil {
		t.Error("two Hacker LTD instances passed")
	}
	if err := ltdCheckout(app, extkit.Auth{}, in(ltdSKU, 1, ""), ltdNow); err == nil {
		t.Error("signed out passed")
	}
	if err := ltdCheckout(app, a, in(ltdSKU, 1, ""), ltdEnds); err == nil {
		t.Error("March 1 passed")
	}

	// once the account has Hacker LTD it no longer qualifies
	users, _ := app.FindCollectionByNameOrId("users")
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id, "processor": "stripe",
		"kind": "order", "sku": ltdSKU, "quantity": 1, "status": "paid", "external_id": "pi_1"})
	if err := ltdCheckout(app, a, in(ltdSKU, 1, ""), ltdNow); err == nil {
		t.Error("bought twice")
	}

	// off sale: off for everyone
	sku.Set("active", false)
	if err := app.Save(sku); err != nil {
		t.Fatal(err)
	}
	if _, err := ltdFor(app, u.Id, ltdNow); !errors.Is(err, errLtdOff) {
		t.Errorf("off sale: %v", err)
	}
}
