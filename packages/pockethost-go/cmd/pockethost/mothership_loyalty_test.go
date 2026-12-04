package main

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

// Ported from common/billing/loyalty.test.ts, so the two can't drift while both run.

var loyaltyNow = mustTime("2026-11-14T12:00:00Z")

func mustTime(s string) time.Time {
	if s == "" {
		return time.Time{}
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func lsSub(id, sku, starts, status, ends string) billingItem {
	if status == "" {
		status = "active"
	}
	return billingItem{Provider: "lemonsqueezy", Kind: "subscription", SKU: sku, Quantity: 1, Status: status,
		StartsAt: mustTime(starts), EndsAt: mustTime(ends)}
}

func monthly(starts string, statusEnds ...string) billingItem {
	statusEnds = append(statusEnds, "", "")
	return lsSub("", "hosting.slot.recurring.month", starts, statusEnds[0], statusEnds[1])
}

func annual(starts string, statusEnds ...string) billingItem {
	statusEnds = append(statusEnds, "", "")
	return lsSub("", "hosting.slot.recurring.year", starts, statusEnds[0], statusEnds[1])
}

func lifetime(starts, sku string) billingItem {
	return billingItem{Provider: "lemonsqueezy", Kind: "order", SKU: sku, Quantity: 1, Status: "paid",
		StartsAt: mustTime(starts)}
}

func TestLoyaltySchedule(t *testing.T) {
	var got []int
	for _, n := range []int{0, 1, 2, 3, 4, 5, 6, 7, 9, 10, 12, 13, 40, -3} {
		got = append(got, bonusForRenewals(n))
	}
	if want := []int{0, 1, 1, 1, 2, 2, 2, 3, 3, 4, 4, 5, 5, 0}; !reflect.DeepEqual(got, want) {
		t.Fatalf("bonusForRenewals %v, want %v", got, want)
	}
	for n, want := range map[int]int{0: 1, 1: 4, 3: 4, 4: 7, 12: 13, 13: -1} {
		at, ok := nextBonusAtRenewal(n)
		if !ok {
			at = -1
		}
		if at != want {
			t.Fatalf("nextBonusAtRenewal(%d) = %d, want %d", n, at, want)
		}
	}
	for from, want := range map[string]int{"2026-10-14T12:00:00Z": 1, "2026-10-15T12:00:00Z": 0, "2025-11-14T12:00:00Z": 12} {
		if got := wholeMonthsBetween(mustTime(from), loyaltyNow); got != want {
			t.Fatalf("wholeMonthsBetween(%s) = %d, want %d", from, got, want)
		}
	}
}

func TestLoyaltyBonus(t *testing.T) {
	for _, c := range []struct {
		name     string
		items    []billingItem
		paid     int
		bonus    int
		basis    string
		renewals int // -1: don't check
	}{
		{"starts at the first subscription", []billingItem{monthly("2026-04-14T12:00:00Z")}, 0, 3, "renewals", 7},
		{"a second instance never earns faster", []billingItem{monthly("2026-07-14T12:00:00Z"),
			monthly("2026-07-14T12:00:00Z")}, 0, 2, "renewals", 4},
		{"switching A to B in time keeps the start", []billingItem{
			monthly("2026-04-14T12:00:00Z", "expired", "2026-09-01T00:00:00Z"), monthly("2026-08-20T00:00:00Z")},
			0, 3, "renewals", 7},
		{"a 31-day gap starts a new chain", []billingItem{
			monthly("2026-04-14T12:00:00Z", "expired", "2026-08-14T12:00:00Z"), monthly("2026-09-14T12:00:00Z")},
			0, 1, "renewals", 2},
		{"a 20-day gap holds, gap days don't count", []billingItem{
			monthly("2026-04-14T12:00:00Z", "expired", "2026-08-14T12:00:00Z"), monthly("2026-09-03T12:00:00Z")},
			0, 2, "renewals", 6},
		{"a long lapse starts from 0", []billingItem{
			monthly("2026-01-14T12:00:00Z", "expired", "2026-05-14T12:00:00Z"), monthly("2026-11-01T12:00:00Z")},
			0, 0, "none", 0},
		{"no active subscription", []billingItem{monthly("2026-01-14T12:00:00Z", "expired", "2026-10-01T00:00:00Z")},
			0, 0, "none", 0},
		{"cancelled but paid through counts", []billingItem{
			monthly("2026-04-14T12:00:00Z", "cancelled", "2026-12-14T12:00:00Z")}, 0, 3, "renewals", -1},
		{"annual to monthly keeps the start", []billingItem{
			annual("2025-06-01T00:00:00Z", "expired", "2026-06-01T00:00:00Z"), monthly("2026-05-25T00:00:00Z")},
			0, 5, "renewals", -1},
		{"a webhook just before the anniversary", []billingItem{monthly("2026-10-14T12:05:00Z")}, 0, 1, "renewals", 1},
		{"skips items without a start", []billingItem{monthly("")}, 0, 0, "none", -1},
		{"annual gets 5", []billingItem{annual("2026-11-01T00:00:00Z")}, 0, 5, "upfront", -1},
		{"lifetime gets 5", []billingItem{lifetime("2026-11-01T00:00:00Z", "hosting.slot.lifetime")}, 0, 5, "upfront", -1},
		{"legacy Flounder lifetime gets nothing", []billingItem{
			lifetime("2024-01-01T00:00:00Z", "hosting.slot.lifetime.legacy_flounder")}, 0, 0, "none", -1},
		{"excluded above the cap", []billingItem{monthly("2025-01-01T00:00:00Z")}, 251, 0, "excluded", -1},
		{"annual excluded at 6", []billingItem{annual("2026-11-01T00:00:00Z")}, 6, 0, "excluded", -1},
		{"5 paid is not excluded", []billingItem{monthly("2025-01-01T00:00:00Z")}, 5, 5, "renewals", -1},
		{"ignores manual rows", []billingItem{{Provider: "manual", Kind: "manual", SKU: "hosting.slot.recurring.year",
			Quantity: 1, Status: "active", StartsAt: mustTime("2026-01-01T00:00:00Z")}}, 0, 0, "none", -1},
		// not in loyalty.test.ts: Stripe and Billing purchases count like Lemon Squeezy ones
		{"a Stripe monthly counts", []billingItem{{Provider: "stripe", Kind: "subscription",
			SKU: "hosting.slot.recurring.month", Quantity: 1, Status: "active",
			StartsAt: mustTime("2026-04-14T12:00:00Z")}}, 0, 3, "renewals", 7},
	} {
		r := loyaltyBonus(c.items, loyaltyNow, c.paid)
		if r.Bonus != c.bonus || r.Basis != c.basis || (c.renewals >= 0 && r.Renewals != c.renewals) {
			t.Errorf("%s: got %+v, want bonus %d basis %s renewals %d", c.name, r, c.bonus, c.basis, c.renewals)
		}
	}
}

func TestLoyaltyNote(t *testing.T) {
	if got := loyaltyNote(loyaltyBonus([]billingItem{monthly("2026-10-14T12:00:00Z")}, loyaltyNow, 0)); got != "Loyalty bonus: 1 month subscribed" {
		t.Fatal(got)
	}
	if got := loyaltyNote(loyaltyBonus([]billingItem{annual("2026-11-01T00:00:00Z")}, loyaltyNow, 0)); got != "Loyalty bonus: 5 instances with your annual or lifetime plan" {
		t.Fatal(got)
	}
}

func TestLoyaltyPurchaseEmail(t *testing.T) {
	r := loyaltyBonus([]billingItem{monthly("2026-11-14T10:00:00Z")}, loyaltyNow, 0)
	m := loyaltyPurchaseEmail(r, "hosting.slot.recurring.month", "subscription:a")
	if m == nil || m.Template != "bonus_welcome" || m.Vars["current"] != "0" || m.Vars["date"] != "Dec 14, 2026" ||
		m.Ref != "chain:2026-11-14T10:00:00.000Z:0" {
		t.Fatalf("new monthly chain: %+v", m)
	}
	r = loyaltyBonus([]billingItem{monthly("2026-06-01T00:00:00Z"), monthly("2026-11-14T10:00:00Z")}, loyaltyNow, 0)
	if m := loyaltyPurchaseEmail(r, "hosting.slot.recurring.month", "subscription:b"); m != nil {
		t.Fatalf("second instance on a chain: %+v", m)
	}
	r = loyaltyBonus([]billingItem{annual("2026-11-14T10:00:00Z")}, loyaltyNow, 0)
	if m := loyaltyPurchaseEmail(r, "hosting.slot.recurring.year", "subscription:y"); m == nil || m.Template != "bonus_welcome_annual" {
		t.Fatalf("annual: %+v", m)
	}
	r = loyaltyBonus([]billingItem{lifetime("2026-11-14T10:00:00Z", "hosting.slot.lifetime")}, loyaltyNow, 0)
	if m := loyaltyPurchaseEmail(r, "hosting.slot.lifetime", "order:o1"); m == nil || m.Template != "bonus_welcome_lifetime" {
		t.Fatalf("lifetime: %+v", m)
	}
	r = loyaltyBonus([]billingItem{annual("2026-06-01T00:00:00Z"), monthly("2026-11-14T10:00:00Z")}, loyaltyNow, 0)
	if m := loyaltyPurchaseEmail(r, "hosting.slot.recurring.month", "subscription:m"); m != nil {
		t.Fatalf("monthly on annual: %+v", m)
	}
	r = loyaltyBonus([]billingItem{annual("2026-11-14T10:00:00Z")}, loyaltyNow, 250)
	if m := loyaltyPurchaseEmail(r, "hosting.slot.recurring.year", "subscription:y"); m != nil {
		t.Fatalf("excluded: %+v", m)
	}
}

// loyaltyApp is billingApp plus bonus_grants, notifications, the templates the hook uses, and created on
// _billing_items.
func loyaltyApp(t *testing.T) (core.App, *core.Record) {
	t.Helper()
	app, u := billingApp(t)
	v1, _ := app.FindCollectionByNameOrId("_billing_items")
	v1.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
	grants := core.NewBaseCollection("bonus_grants")
	grants.Fields.Add(&core.TextField{Name: "user"}, &core.TextField{Name: "source"}, &core.NumberField{Name: "amount"},
		&core.TextField{Name: "note"})
	notes := core.NewBaseCollection("notifications")
	notes.Fields.Add(&core.TextField{Name: "user"}, &core.TextField{Name: "channel"},
		&core.TextField{Name: "message_template"}, &core.JSONField{Name: "message_template_vars"},
		&core.JSONField{Name: "payload"})
	tpls := core.NewBaseCollection("message_templates")
	tpls.Fields.Add(&core.TextField{Name: "slug"})
	products := core.NewBaseCollection("_billing_products")
	products.Fields.Add(&core.TextField{Name: "key"}, &core.TextField{Name: "name"})
	for _, c := range []*core.Collection{v1, grants, notes, tpls, products} {
		if err := app.Save(c); err != nil {
			t.Fatal(err)
		}
	}
	for _, s := range []string{"lemon_order_discord", "lemon_cancel_discord", "lemon_refund_discord", "bonus_welcome",
		"bonus_welcome_annual", "bonus_welcome_lifetime"} {
		saveItem(t, app, "message_templates", map[string]any{"slug": s})
	}
	saveItem(t, app, "_billing_products", map[string]any{"key": "hosting.slot.recurring.year", "name": "Annual"})
	return app, u
}

// sentTemplates lists the user's queued notifications as channel:slug, oldest first.
func sentTemplates(t *testing.T, app core.App, userID string) []string {
	t.Helper()
	recs, err := app.FindAllRecords("notifications")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, n := range recs {
		tpl, err := app.FindRecordById("message_templates", n.GetString("message_template"))
		if err != nil {
			t.Fatal(err)
		}
		if n.GetString("user") == userID {
			out = append(out, n.GetString("channel")+":"+tpl.GetString("slug"))
		}
	}
	return out
}

// A Billing annual purchase gets the loyalty grant, one welcome and the Discord sale; cancelling it posts the cancel.
func TestBillingItemChanged(t *testing.T) {
	app, u := loyaltyApp(t)
	rec := saveItem(t, app, "_billing_items", map[string]any{"owner_collection": u.Collection().Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "product": "hosting.slot.recurring.year", "quantity": 1,
		"status": "active", "external_id": "sub_1"})
	after := billingv1.Item{ID: rec.Id, OwnerCollection: u.Collection().Id, Owner: u.Id, Processor: "stripe",
		Kind: "subscription", ExternalID: "sub_1", Product: "hosting.slot.recurring.year", Quantity: 1,
		Status: "active", Active: true}
	ev := &billingv1.ItemEvent{App: app, After: after, Source: "webhook",
		EntitlementsBefore: map[string]int{}, EntitlementsAfter: map[string]int{"instances": 1}}
	for range 2 { // the processor may resend the event
		if err := billingItemChanged(ev, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	grant, err := app.FindFirstRecordByFilter("bonus_grants", "user = {:u} && source = 'loyalty'", map[string]any{"u": u.Id})
	if err != nil || grant.GetInt("amount") != 5 {
		t.Fatalf("loyalty grant: %v %v", grant, err)
	}
	if got, want := sentTemplates(t, app, u.Id), []string{"lemonbot:lemon_order_discord", "email:bonus_welcome_annual",
		"lemonbot:lemon_order_discord"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sent %v, want %v", got, want)
	}
	n, _ := app.FindFirstRecordByFilter("notifications", "channel = 'lemonbot'", nil)
	if !strings.Contains(n.GetString("payload"), `"product_name":"Annual"`) {
		t.Fatalf("discord vars: %s", n.GetString("payload"))
	}

	// cancelled at period end: the cancel notice, the grant kept while it's paid through
	before := after
	after.Status = "cancelling"
	cancel := &billingv1.ItemEvent{App: app, Before: &before, After: after, Source: "action",
		EntitlementsBefore: map[string]int{"instances": 1}, EntitlementsAfter: map[string]int{"instances": 1}}
	if err := billingItemChanged(cancel, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := sentTemplates(t, app, u.Id); got[len(got)-1] != "lemonbot:lemon_cancel_discord" {
		t.Fatalf("after cancel: %v", got)
	}
}
