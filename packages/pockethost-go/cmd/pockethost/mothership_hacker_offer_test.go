package main

import (
	"errors"
	"testing"
	"time"

	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	"pocketone.dev/ext/extkit"
)

var hackerOfferNow = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

func hackerItem() billingItem {
	return billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 1, Status: "active"}
}

// Who qualifies: on the Hacker plan, paying for nothing, before the end of Feb 6 Pacific, with the coupon set.
func TestHackerOfferEligible(t *testing.T) {
	t.Setenv(hackerOfferCouponEnv, "coupon_hacker")
	_, u := billingApp(t)
	free := func(qty int) { u.Set("subscription", "free"); u.Set("subscription_quantity", qty) }
	lifetime := billingItem{Provider: "stripe", Kind: "order", SKU: "hosting.slot.lifetime", Quantity: 1, Status: "paid"}
	cases := []struct {
		name  string
		qty   int
		items []billingItem
		now   time.Time
		want  error
	}{
		{"hacker row", 1, []billingItem{hackerItem()}, hackerOfferNow, nil},
		{"hacker fields, no rows", 1, nil, hackerOfferNow, nil},
		{"free at 0, no rows (signed up after the paywall)", 0, nil, hackerOfferNow, errHackerOfferNotFree},
		{"lapsed paid account", 0, []billingItem{monthlySub(1, "expired")}, hackerOfferNow, errHackerOfferNotFree},
		{"hacker that subscribed monthly", 1, []billingItem{hackerItem(), monthlySub(1, "active")}, hackerOfferNow, errHackerOfferPaying},
		{"hacker that already bought the offer", 1, []billingItem{hackerItem(), lifetime}, hackerOfferNow, errHackerOfferPaying},
		{"legacy founder", 1, []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.legacy.founder", Quantity: 250, Status: "active"}}, hackerOfferNow, errHackerOfferNotFree},
		{"last minute of Feb 6 Pacific", 1, []billingItem{hackerItem()}, hackerOfferEnds.Add(-time.Minute), nil},
		{"Jan 1 Pacific", 1, []billingItem{hackerItem()}, hackerOfferEnds, errHackerOfferEnded},
	}
	for _, c := range cases {
		free(c.qty)
		if got := hackerOfferEligible(u, c.items, c.now); !errors.Is(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}

	t.Setenv(hackerOfferCouponEnv, "")
	free(1)
	if got := hackerOfferEligible(u, []billingItem{hackerItem()}, hackerOfferNow); !errors.Is(got, errHackerOfferOff) {
		t.Errorf("no coupon: %v", got)
	}
}

// Only a qualifying signed-in Hacker account can check out with the coupon, and only for one lifetime instance; any
// other discount is refused; a checkout with no discount is left alone.
func TestHackerOfferCheckout(t *testing.T) {
	t.Setenv(hackerOfferCouponEnv, "coupon_hacker")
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
	if err := hackerOfferCheckout(app, a, in("hosting.slot.recurring.month", 3, ""), hackerOfferNow); err != nil {
		t.Errorf("plain checkout refused: %v", err)
	}
	if err := hackerOfferCheckout(app, a, in(hackerOfferSKU, 1, "coupon_hacker"), hackerOfferNow); err != nil {
		t.Errorf("qualifying checkout refused: %v", err)
	}
	if err := hackerOfferCheckout(app, a, in(hackerOfferSKU, 1, "coupon_other"), hackerOfferNow); err == nil {
		t.Error("another coupon passed")
	}
	if err := hackerOfferCheckout(app, a, in(hackerOfferSKU, 2, "coupon_hacker"), hackerOfferNow); err == nil {
		t.Error("two lifetime instances passed")
	}
	if err := hackerOfferCheckout(app, a, in("hosting.slot.recurring.month", 1, "coupon_hacker"), hackerOfferNow); err == nil {
		t.Error("the coupon on monthly passed")
	}
	if err := hackerOfferCheckout(app, extkit.Auth{}, in(hackerOfferSKU, 1, "coupon_hacker"), hackerOfferNow); err == nil {
		t.Error("signed out passed")
	}
	if err := hackerOfferCheckout(app, a, in(hackerOfferSKU, 1, "coupon_hacker"), hackerOfferEnds); err == nil {
		t.Error("after Feb 6 passed")
	}

	// once the account pays for something it no longer qualifies
	users, _ := app.FindCollectionByNameOrId("users")
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id, "processor": "stripe",
		"kind": "order", "sku": hackerOfferSKU, "quantity": 1, "status": "paid", "external_id": "pi_1"})
	if err := hackerOfferCheckout(app, a, in(hackerOfferSKU, 1, "coupon_hacker"), hackerOfferNow); err == nil {
		t.Error("bought twice")
	}
}
