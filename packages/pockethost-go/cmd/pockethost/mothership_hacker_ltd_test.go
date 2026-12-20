package main

import (
	"errors"
	"strings"
	"testing"
	"time"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

var ltdNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func hackerItem() billingItem {
	return billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 1, Status: "active"}
}

// Who qualifies: any account without a paid plan that never took Hacker LTD, until March 1 Pacific. Accounts that paid
// before (and aren't on the Hacker plan now) get the come-back wording.
func TestLtdEligible(t *testing.T) {
	_, u := billingApp(t)
	// sub is "subscription" or "subscription/subscription_status"
	fields := func(sub string, qty int) {
		status := ""
		if k := strings.IndexByte(sub, '/'); k >= 0 {
			sub, status = sub[:k], sub[k+1:]
		}
		u.Set("subscription", sub)
		u.Set("subscription_status", status)
		u.Set("subscription_quantity", qty)
	}
	ltd := func(status string) billingItem {
		return billingItem{Provider: "stripe", Kind: "order", SKU: ltdSKU, Quantity: 1, Status: status}
	}
	refunded := billingItem{Provider: "stripe", Kind: "order", SKU: "hosting.slot.lifetime", Quantity: 1, Status: "refunded"}
	cases := []struct {
		name     string
		sub      string
		qty      int
		items    []billingItem
		now      time.Time
		audience string
		want     error
	}{
		{"hacker row", "free", 1, []billingItem{hackerItem()}, ltdNow, ltdAudienceHacker, nil},
		{"hacker fields, no rows", "free", 1, nil, ltdNow, ltdAudienceHacker, nil},
		{"hacker after the plan retired", "free", 0, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 0, Status: "ended"}}, ltdEnds.Add(-time.Hour), ltdAudienceHacker, nil},
		{"lapsed monthly", "free", 0, []billingItem{monthlySub(1, "expired")}, ltdNow, ltdAudienceComeback, nil},
		{"refunded full lifetime", "free", 0, []billingItem{refunded}, ltdNow, ltdAudienceComeback, nil},
		{"lapsed hacker that paid once", "free", 1, []billingItem{hackerItem(), monthlySub(1, "expired")}, ltdNow, ltdAudienceHacker, nil},
		{"never paid, no Hacker plan, no instance", "free", 0, nil, ltdNow, ltdAudienceHacker, nil},
		{"empty subscription field", "", 0, nil, ltdNow, ltdAudienceHacker, nil},
		{"lapsed per its fields, no billing rows", "free/lapsed", 0, nil, ltdNow, ltdAudienceComeback, nil},
		{"premium in its fields, no rows (comped)", "premium", 1, nil, ltdNow, "", errLtdPaying},
		{"active monthly", "premium", 1, []billingItem{monthlySub(1, "active")}, ltdNow, "", errLtdPaying},
		{"hacker that subscribed", "free", 1, []billingItem{hackerItem(), monthlySub(1, "active")}, ltdNow, "", errLtdPaying},
		{"bought Hacker LTD", "premium", 1, []billingItem{hackerItem(), ltd("paid")}, ltdNow, "", errLtdBought},
		{"refunded Hacker LTD: once per account", "free", 1, []billingItem{hackerItem(), ltd("refunded")}, ltdNow, "", errLtdBought},
		{"legacy founder", "founder", 250, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.legacy.founder", Quantity: 250, Status: "active"}}, ltdNow, "", errLtdPaying},
		{"last minute of Feb 28 Pacific", "free", 1, []billingItem{hackerItem()}, ltdEnds.Add(-time.Minute), ltdAudienceHacker, nil},
		{"March 1 Pacific", "free", 1, []billingItem{hackerItem()}, ltdEnds, "", errLtdEnded},
	}
	for _, c := range cases {
		fields(c.sub, c.qty)
		got, err := ltdEligible(u, c.items, c.now)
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
