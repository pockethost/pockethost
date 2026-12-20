package main

import (
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

var billingNow = time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)

func monthlySub(qty int, status string, ends ...time.Time) billingItem {
	i := billingItem{Provider: "lemonsqueezy", Kind: "subscription", SKU: "hosting.slot.recurring.month", Quantity: qty, Status: status}
	if len(ends) > 0 {
		i.EndsAt = ends[0]
	}
	return i
}

// The cases of billingItems.test.ts (isBillingItemActive, reconcileEntitlement), so Go and JS agree.
func TestBillingItemActive(t *testing.T) {
	later, earlier := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		item billingItem
		want bool
	}{
		{billingItem{Kind: "subscription", Status: "active"}, true},
		{billingItem{Kind: "subscription", Status: "on_trial"}, true},
		{billingItem{Kind: "subscription", Status: "past_due"}, true},
		{billingItem{Kind: "subscription", Status: "cancelled", EndsAt: later}, true},
		{billingItem{Kind: "subscription", Status: "cancelled", EndsAt: earlier}, false},
		{billingItem{Kind: "subscription", Status: "expired"}, false},
		{billingItem{Kind: "subscription", Status: "unpaid"}, false},
		{billingItem{Kind: "subscription", Status: "paused"}, false},
		{billingItem{Kind: "manual", Status: "active"}, true},
		{billingItem{Kind: "manual", Status: "active", EndsAt: later}, true},
		{billingItem{Kind: "manual", Status: "active", EndsAt: earlier}, false},
		{billingItem{Kind: "manual", Status: "inactive"}, false},
		{billingItem{Kind: "order", Status: "paid"}, true},
		{billingItem{Kind: "order", Status: "refunded"}, false},
	}
	for _, c := range cases {
		if got := billingItemActive(c.item, billingNow); got != c.want {
			t.Errorf("%+v: got %v, want %v", c.item, got, c.want)
		}
	}
}

func TestReconcileEntitlement(t *testing.T) {
	if got := reconcileEntitlement([]billingItem{monthlySub(3, "active"), monthlySub(2, "active")}, billingNow); got.Quantity != 5 ||
		got.Subscription != "premium" || got.Interval != "month" {
		t.Errorf("duplicate subscriptions sum: %+v", got)
	}
	if got := reconcileEntitlement([]billingItem{monthlySub(3, "expired"), monthlySub(2, "active")}, billingNow); got.Quantity != 2 {
		t.Errorf("one expired: %+v", got)
	}
	lifetime := billingItem{Provider: "lemonsqueezy", Kind: "order", SKU: "hosting.slot.lifetime", Quantity: 2, Status: "paid"}
	want := billingEntitlement{ProductSKU: "hosting.slot.recurring.month", Subscription: "premium", Interval: "month",
		Quantity: 3, Status: "active"}
	if got := reconcileEntitlement([]billingItem{lifetime, monthlySub(1, "active")}, billingNow); got != want {
		t.Errorf("lifetime + monthly: %+v", got)
	}
	if got := reconcileEntitlement([]billingItem{lifetime, monthlySub(1, "expired")}, billingNow); got.Quantity != 2 ||
		got.Subscription != "flounder" || got.Interval != "life" {
		t.Errorf("lifetime survives: %+v", got)
	}
	founder := billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.legacy.founder", Quantity: unlimitedSlots, Status: "active"}
	if got := reconcileEntitlement([]billingItem{founder, monthlySub(250, "active")}, billingNow); got.Quantity != unlimitedSlots {
		t.Errorf("unlimited cap: %+v", got)
	}
	if got := reconcileEntitlement([]billingItem{monthlySub(3, "expired")}, billingNow); got != lapsedEntitlement {
		t.Errorf("nothing active: %+v", got)
	}
	if got := reconcileEntitlement(nil, billingNow); got != lapsedEntitlement {
		t.Errorf("no items: %+v", got)
	}
	hacker := billingItem{Provider: "manual", Kind: "manual", SKU: "hosting.grandfathered.hacker", Quantity: 1, Status: "active"}
	if got := reconcileEntitlement([]billingItem{hacker, monthlySub(1, "active")}, billingNow); got.Quantity != 2 || got.Status != "active" {
		t.Errorf("grandfathered + paid: %+v", got)
	}
	if got := reconcileEntitlement([]billingItem{hacker}, billingNow); got.Quantity != 1 || got.Status != "grandfathered" {
		t.Errorf("grandfathered alone: %+v", got)
	}
	unknown := billingItem{Kind: "subscription", SKU: "pro", Quantity: 4, Status: "active"}
	if got := reconcileEntitlement([]billingItem{unknown}, billingNow); got != lapsedEntitlement {
		t.Errorf("unknown SKU counts nothing: %+v", got)
	}
}

// billingApp is a bare app with the users fields, billing_items and Billing's _billing_items that the count reads.
func billingApp(t *testing.T) (core.App, *core.Record) {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.ResetBootstrapState() })
	registerBillingCount(app)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"subscription", "subscription_interval", "product_sku", "subscription_status", "billing_provider"} {
		users.Fields.Add(&core.TextField{Name: f})
	}
	users.Fields.Add(&core.NumberField{Name: "subscription_quantity"})
	old := core.NewBaseCollection("billing_items")
	for _, f := range []string{"user", "provider", "kind", "sku", "status", "external_id"} {
		old.Fields.Add(&core.TextField{Name: f})
	}
	old.Fields.Add(&core.NumberField{Name: "quantity"}, &core.DateField{Name: "ends_at"}, &core.DateField{Name: "renews_at"},
		&core.JSONField{Name: "provider_data"})
	v1 := core.NewBaseCollection("_billing_items")
	for _, f := range []string{"owner_collection", "owner", "processor", "kind", "sku", "status", "external_id", "note"} {
		v1.Fields.Add(&core.TextField{Name: f})
	}
	v1.Fields.Add(&core.NumberField{Name: "quantity"}, &core.DateField{Name: "ends_at"}, &core.DateField{Name: "renews_at"},
		&core.JSONField{Name: "data"},
		&core.AutodateField{Name: "created", OnCreate: true})
	skus := core.NewBaseCollection("_billing_skus")
	skus.Fields.Add(&core.TextField{Name: "key"}, &core.TextField{Name: "name"}, &core.JSONField{Name: "grants"},
		&core.BoolField{Name: "active"})
	for _, c := range []*core.Collection{users, old, v1, skus} {
		if err := app.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	u := core.NewRecord(users)
	u.SetEmail("buyer@example.com")
	u.SetPassword("password123")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	return app, u
}

func saveItem(t *testing.T, app core.App, collection string, fields map[string]any) *core.Record {
	t.Helper()
	c, err := app.FindCollectionByNameOrId(collection)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(c)
	r.Load(fields)
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func userCount(t *testing.T, app core.App, id string) (int, string, string) {
	t.Helper()
	u, err := app.FindRecordById("users", id)
	if err != nil {
		t.Fatal(err)
	}
	return u.GetInt("subscription_quantity"), u.GetString("subscription_status"), u.GetString("billing_provider")
}

// A Billing item adds to the billing_items rows; ending it takes its instances away again.
func TestBillingCountBothTables(t *testing.T) {
	app, u := billingApp(t)
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"sku": "hosting.slot.recurring.month", "quantity": 2, "status": "active", "external_id": "ls1"})
	// billing_items alone doesn't trigger the Go count (the JS recounts after its own writes)
	if q, _, _ := userCount(t, app, u.Id); q != 0 {
		t.Fatalf("billing_items write recounted in Go: %d", q)
	}

	item := saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month", "quantity": 3,
		"status": "active", "external_id": "sub_1"})
	if q, st, p := userCount(t, app, u.Id); q != 5 || st != "active" || p != "lemonsqueezy" {
		t.Fatalf("after a Billing item: %d %s %s, want 5 active lemonsqueezy", q, st, p)
	}

	item.Set("status", "cancelling")
	item.Set("ends_at", billingNow) // in the past
	if err := app.Save(item); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := userCount(t, app, u.Id); q != 2 {
		t.Fatalf("after the Billing item ended: %d, want 2", q)
	}

	if err := app.Delete(item); err != nil {
		t.Fatal(err)
	}
	if q, _, _ := userCount(t, app, u.Id); q != 2 {
		t.Fatalf("after deleting the Billing item: %d, want 2", q)
	}
}

// Billing's statuses map onto the same rules: past_due counts, ended and refunded don't, a manual grant counts.
func TestBillingV1Statuses(t *testing.T) {
	app, u := billingApp(t)
	for i, st := range []string{"past_due", "ended", "refunded"} {
		saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
			"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month", "quantity": 1,
			"status": st, "external_id": "s" + string(rune('a'+i))})
	}
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id, "kind": "manual",
		"sku": "hosting.grandfathered.hacker", "quantity": 1, "status": "active"})
	if q, st, p := userCount(t, app, u.Id); q != 2 || st != "active" || p != "stripe" {
		t.Fatalf("got %d %s %s, want 2 active stripe", q, st, p)
	}
}

// A Billing SKU's grants.instances multiplies its quantity: one unit of the legacy unlimited plan is 250 instances. A
// SKU with no grant counts one instance per unit.
func TestBillingCountUsesSKUGrants(t *testing.T) {
	app, u := billingApp(t)
	saveItem(t, app, "_billing_skus", map[string]any{"key": "hosting.legacy.unlimited.month", "name": "Unlimited",
		"grants": map[string]int{"instances": 250}})
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "sku": "hosting.legacy.unlimited.month", "quantity": 1,
		"status": "active", "external_id": "sub_unlimited"})
	if q, _, _ := userCount(t, app, u.Id); q != 250 {
		t.Fatalf("unlimited: %d instances, want 250", q)
	}
	saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month", "quantity": 2,
		"status": "active", "external_id": "sub_slots"})
	if q, _, _ := userCount(t, app, u.Id); q != 252 {
		t.Fatalf("unlimited plus 2 slots with no grant row: %d instances, want 252", q)
	}
}
