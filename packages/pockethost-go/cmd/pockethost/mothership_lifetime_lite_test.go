package main

import (
	"errors"
	"testing"
	"time"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

var liteNow = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func hackerItem() billingItem {
	return billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 1, Status: "active"}
}

// Who qualifies: no active paid plan, never took Lite, and on the Hacker plan or paid before; until the end of Feb 6
// Pacific.
func TestLiteEligible(t *testing.T) {
	_, u := billingApp(t)
	fields := func(sub string, qty int) { u.Set("subscription", sub); u.Set("subscription_quantity", qty) }
	lite := func(status string) billingItem {
		return billingItem{Provider: "stripe", Kind: "order", SKU: liteSKU, Quantity: 1, Status: status}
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
		{"hacker row", "free", 1, []billingItem{hackerItem()}, liteNow, liteAudienceHacker, nil},
		{"hacker fields, no rows", "free", 1, nil, liteNow, liteAudienceHacker, nil},
		{"lapsed monthly, before come-back opens", "free", 0, []billingItem{monthlySub(1, "expired")}, liteNow, "", errLiteNoMatch},
		{"lapsed monthly", "free", 0, []billingItem{monthlySub(1, "expired")}, liteComebackOpens, liteAudienceComeback, nil},
		{"refunded full lifetime", "free", 0, []billingItem{refunded}, liteComebackOpens, liteAudienceComeback, nil},
		{"lapsed hacker that paid once", "free", 1, []billingItem{hackerItem(), monthlySub(1, "expired")}, liteNow, liteAudienceHacker, nil},
		{"never paid, not hacker", "free", 0, nil, liteNow, "", errLiteNoMatch},
		{"active monthly", "premium", 1, []billingItem{monthlySub(1, "active")}, liteNow, "", errLitePaying},
		{"hacker that subscribed", "free", 1, []billingItem{hackerItem(), monthlySub(1, "active")}, liteNow, "", errLitePaying},
		{"bought Lite", "premium", 1, []billingItem{hackerItem(), lite("paid")}, liteNow, "", errLiteBought},
		{"refunded Lite: once per account", "free", 1, []billingItem{hackerItem(), lite("refunded")}, liteNow, "", errLiteBought},
		{"legacy founder", "founder", 250, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.legacy.founder", Quantity: 250, Status: "active"}}, liteNow, "", errLiteNoMatch},
		{"last minute of Feb 6 Pacific", "free", 1, []billingItem{hackerItem()}, liteEnds.Add(-time.Minute), liteAudienceHacker, nil},
		{"after Feb 6 Pacific", "free", 1, []billingItem{hackerItem()}, liteEnds, "", errLiteEnded},
	}
	for _, c := range cases {
		fields(c.sub, c.qty)
		got, err := liteEligible(u, c.items, c.now)
		if !errors.Is(err, c.want) || got != c.audience {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, err, c.audience, c.want)
		}
	}
}

// Lite checks out only for a signed-in account that qualifies, one instance, while the SKU is on sale; no checkout
// takes a discount; other SKUs pass.
func TestLiteCheckout(t *testing.T) {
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
	if err := liteCheckout(app, a, in(liteSKU, 1, ""), liteNow); err == nil {
		t.Error("Lite passed before it is on sale")
	}
	sku := saveItem(t, app, "_billing_skus", map[string]any{"key": liteSKU, "name": "Lifetime Lite", "active": true})

	if err := liteCheckout(app, a, in("hosting.slot.lifetime", 1, ""), liteNow); err != nil {
		t.Errorf("full lifetime refused: %v", err)
	}
	if err := liteCheckout(app, a, in(liteSKU, 1, ""), liteNow); err != nil {
		t.Errorf("qualifying checkout refused: %v", err)
	}
	if err := liteCheckout(app, a, in("hosting.slot.lifetime", 1, "coupon_any"), liteNow); err == nil {
		t.Error("a discount passed")
	}
	if err := liteCheckout(app, a, in(liteSKU, 2, ""), liteNow); err == nil {
		t.Error("two Lite instances passed")
	}
	if err := liteCheckout(app, extkit.Auth{}, in(liteSKU, 1, ""), liteNow); err == nil {
		t.Error("signed out passed")
	}
	if err := liteCheckout(app, a, in(liteSKU, 1, ""), liteEnds); err == nil {
		t.Error("after Feb 6 passed")
	}

	// once the account has Lite it no longer qualifies
	users, _ := app.FindCollectionByNameOrId("users")
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id, "processor": "stripe",
		"kind": "order", "sku": liteSKU, "quantity": 1, "status": "paid", "external_id": "pi_1"})
	if err := liteCheckout(app, a, in(liteSKU, 1, ""), liteNow); err == nil {
		t.Error("bought twice")
	}

	// off sale: off for everyone
	sku.Set("active", false)
	if err := app.Save(sku); err != nil {
		t.Fatal(err)
	}
	if _, err := liteFor(app, u.Id, liteNow); !errors.Is(err, errLiteOff) {
		t.Errorf("off sale: %v", err)
	}
}
