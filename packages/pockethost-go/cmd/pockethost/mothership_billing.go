package main

import (
	"encoding/json"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A user's instance count comes from two tables while PocketHost moves to PocketOne's Billing: the mothership's own
// billing_items (Lemon Squeezy, the mothership's Stripe, manual rows) and Billing's _billing_items. The JS
// (reconcileEntitlement in common/billing/billingItems.ts, reconcileUser in billingStore.ts) recomputes the user after
// its own writes; this does the same after Billing writes an item. Both sum the same items with the same rules, so
// either one leaves the same users fields. A Billing item's product key is the SKU.

// billingSKU is what a SKU sets on the user (PRODUCT_CATALOG in common/billing/productCatalog.ts).
type billingSKU struct {
	legacySubscription string
	interval           string
	paid               bool // statusWhenActive "active"; otherwise "grandfathered"
}

var billingSKUs = map[string]billingSKU{
	"hosting.slot.recurring.month.legacy":   {"premium", "month", true},
	"hosting.slot.recurring.month":          {"premium", "month", true},
	"hosting.slot.recurring.year":           {"premium", "year", true},
	"hosting.slot.lifetime.legacy_flounder": {"flounder", "life", true},
	"hosting.slot.lifetime":                 {"flounder", "life", true},
	"hosting.slot.lifetime.hacker":          {"premium", "life", true}, // $99 offer; per-instance storage
	"hosting.legacy.unlimited.month":        {"premium", "month", true},
	"hosting.legacy.unlimited.year":         {"premium", "year", true},
	"hosting.legacy.founder.year":           {"founder", "year", true},
	"hosting.legacy.flounder.year":          {"flounder", "year", true},
	"hosting.legacy.founder":                {"founder", "", false},
	"hosting.legacy.legacy":                 {"legacy", "", false},
	"hosting.grandfathered.hacker":          {"free", "", false},
}

// billingSKUPriority picks the SKU that drives the plan fields when a user holds several (SKU_PRIORITY): recurring
// monthly first, so the in-app cancel stays reachable.
var billingSKUPriority = []string{
	"hosting.slot.recurring.month",
	"hosting.slot.recurring.month.legacy",
	"hosting.slot.recurring.year",
	"hosting.legacy.unlimited.month",
	"hosting.legacy.unlimited.year",
	"hosting.legacy.founder.year",
	"hosting.legacy.flounder.year",
	"hosting.slot.lifetime",
	"hosting.slot.lifetime.hacker",
	"hosting.slot.lifetime.legacy_flounder",
	"hosting.legacy.founder",
	"hosting.legacy.legacy",
	"hosting.grandfathered.hacker",
}

// unlimitedSlots is the legacy "unlimited" count (int32 max); totals stop there.
const unlimitedSlots = 2147483647

// billingV1Status maps Billing's statuses (payments/v1) to the Lemon Squeezy words the rules below read, so a Billing
// item counts exactly when Billing counts it (BILLING_V1_STATUS in billingStore.ts). Anything else has ended.
var billingV1Status = map[string]map[string]string{
	"subscription": {"trialing": "on_trial", "active": "active", "past_due": "past_due", "cancelling": "cancelled"},
	"order":        {"paid": "paid", "partially_refunded": "partial_refund"},
	"manual":       {"active": "active"},
}

type billingItem struct {
	Provider string
	Kind     string
	SKU      string
	Quantity int
	Status   string
	StartsAt time.Time // when the purchase started (zero: unknown)
	EndsAt   time.Time
	RenewsAt time.Time // next renewal of a subscription (zero: unknown or not renewing)
}

// billingItemActive is isBillingItemActive in billingItems.ts.
func billingItemActive(i billingItem, now time.Time) bool {
	stillOn := i.EndsAt.IsZero() || i.EndsAt.After(now)
	switch i.Kind {
	case "subscription":
		switch i.Status {
		case "on_trial", "active", "past_due":
			return true
		case "cancelled":
			return stillOn
		}
	case "order":
		return i.Status == "paid" || i.Status == "partial_refund"
	case "manual":
		return i.Status == "active" && stillOn
	}
	return false
}

// billingEntitlement is the users fields the items set (ReconciledEntitlement).
type billingEntitlement struct {
	ProductSKU   string
	Subscription string
	Interval     string
	Quantity     int
	Status       string
}

var lapsedEntitlement = billingEntitlement{Subscription: "free", Status: "lapsed"}

// reconcileEntitlement sums every active item (reconcileEntitlement in billingItems.ts).
func reconcileEntitlement(items []billingItem, now time.Time) billingEntitlement {
	var active []billingItem
	for _, i := range items {
		if _, ok := billingSKUs[i.SKU]; ok && i.Quantity > 0 && billingItemActive(i, now) {
			active = append(active, i)
		}
	}
	if len(active) == 0 {
		return lapsedEntitlement
	}
	primary, rank := "", len(billingSKUPriority)
	sum, anyPaid := 0, false
	for _, i := range active {
		for r, sku := range billingSKUPriority {
			if sku == i.SKU && r < rank {
				primary, rank = sku, r
			}
		}
		sum = min(sum+i.Quantity, unlimitedSlots)
		anyPaid = anyPaid || billingSKUs[i.SKU].paid
	}
	t := billingSKUs[primary]
	status := "grandfathered"
	if anyPaid {
		status = "active"
	}
	return billingEntitlement{ProductSKU: primary, Subscription: t.legacySubscription, Interval: t.interval,
		Quantity: sum, Status: status}
}

// loadAllBillingItems is the user's billing_items rows and Billing's _billing_items, in that order, with each Lemon
// Squeezy subscription moved to Stripe ended when its Stripe subscription started (endReplacedLSItems).
func loadAllBillingItems(app core.App, userID string) ([]billingItem, error) {
	var out []billingItem
	old, err := app.FindRecordsByFilter("billing_items", "user = {:u}", "", 0, 0, dbx.Params{"u": userID})
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, r := range old {
		out = append(out, billingItem{Provider: r.GetString("provider"), Kind: r.GetString("kind"),
			SKU: r.GetString("sku"), Quantity: r.GetInt("quantity"), Status: r.GetString("status"),
			StartsAt: storedCreatedAt(r), EndsAt: r.GetDateTime("ends_at").Time(),
			RenewsAt: r.GetDateTime("renews_at").Time()})
		ids = append(ids, r.GetString("external_id"))
	}
	// a Lemon Squeezy subscription moved to Stripe stops counting when its Stripe subscription starts
	replaced, err := lsReplacements(app, userID)
	if err != nil {
		return nil, err
	}
	endReplacedLSItems(out, ids, replaced)
	users, err := app.FindCachedCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	// Billing stores the owner's collection by id (the users collection's is "systemprofiles0" on the mothership)
	v1, err := app.FindRecordsByFilter("_billing_items", "owner_collection = {:c} && owner = {:u}", "", 0, 0,
		dbx.Params{"c": users.Id, "u": userID})
	if err != nil {
		return nil, err
	}
	for _, r := range v1 {
		provider := r.GetString("processor")
		if provider == "" {
			provider = "manual"
		}
		kind := r.GetString("kind")
		status := billingV1Status[kind][r.GetString("status")]
		if status == "" {
			status = "ended"
		}
		sku := r.GetString("sku")
		out = append(out, billingItem{Provider: provider, Kind: kind, SKU: sku,
			Quantity: r.GetInt("quantity") * skuInstances(app, sku), Status: status, StartsAt: r.GetDateTime("created").Time(),
			EndsAt: r.GetDateTime("ends_at").Time(), RenewsAt: r.GetDateTime("renews_at").Time()})
	}
	return out, nil
}

// storedCreatedAt is when a billing_items purchase started, from its stored provider payload: Lemon Squeezy's
// created_at, or Stripe's created (unix seconds) (storedCreatedAt in billingStore.ts).
func storedCreatedAt(r *core.Record) time.Time {
	var data struct {
		CreatedAt string  `json:"created_at"`
		Created   float64 `json:"created"`
	}
	if json.Unmarshal([]byte(r.GetString("provider_data")), &data) != nil {
		return time.Time{}
	}
	if data.CreatedAt != "" {
		t, _ := time.Parse(time.RFC3339Nano, data.CreatedAt)
		return t
	}
	if data.Created > 0 {
		return time.Unix(int64(data.Created), 0).UTC()
	}
	return time.Time{}
}

// reconcileBillingUser recomputes the user's instance count and plan fields from both tables and saves them
// (reconcileUser in billingStore.ts). A user that no longer exists is skipped. It runs in a transaction, so of two
// recounts at once the later one reads what the earlier one saved.
func reconcileBillingUser(app core.App, userID string) error {
	return app.RunInTransaction(func(tx core.App) error { return recountBillingUser(tx, userID) })
}

func recountBillingUser(app core.App, userID string) error {
	user, err := app.FindRecordById("users", userID)
	if err != nil {
		return nil
	}
	items, err := loadAllBillingItems(app, userID)
	if err != nil {
		return err
	}
	e := reconcileEntitlement(items, time.Now())
	user.Set("subscription", e.Subscription)
	user.Set("subscription_interval", e.Interval)
	user.Set("subscription_quantity", e.Quantity)
	user.Set("product_sku", e.ProductSKU)
	user.Set("subscription_status", e.Status)
	// Lemon Squeezy wins while an account has any: its subscriptions still renew there until they migrate.
	provider := ""
	for _, i := range items {
		if i.Provider == "lemonsqueezy" {
			provider = "lemonsqueezy"
			break
		}
		if i.Provider == "stripe" {
			provider = "stripe"
		}
	}
	if provider != "" {
		user.Set("billing_provider", provider)
	}
	// only billing fields change, so a legacy row with e.g. an invalid email still gets its count
	return app.SaveNoValidate(user.IgnoreUnchangedFields(true))
}

// registerBillingCount recomputes a user's instance count whenever Billing creates, changes or deletes one of their
// items (and the previous owner's, when an item moves).
func registerBillingCount(app core.App) {
	recount := func(e *core.RecordEvent) error {
		users, err := e.App.FindCachedCollectionByNameOrId("users")
		if err != nil {
			return err
		}
		owners := map[string]bool{}
		for _, r := range []*core.Record{e.Record, e.Record.Original()} {
			// Billing stores the owner's collection by id
			if r != nil && r.GetString("owner_collection") == users.Id && r.GetString("owner") != "" {
				owners[r.GetString("owner")] = true
			}
		}
		for id := range owners {
			if err := reconcileBillingUser(e.App, id); err != nil {
				e.App.Logger().Error("billing: recount the user's instances", "user", id, "item", e.Record.Id, "error", err)
			}
		}
		return e.Next()
	}
	app.OnRecordAfterCreateSuccess("_billing_items").BindFunc(recount)
	app.OnRecordAfterUpdateSuccess("_billing_items").BindFunc(recount)
	app.OnRecordAfterDeleteSuccess("_billing_items").BindFunc(recount)
}

// skuInstances is how many instances one unit of a Billing SKU gives: its `grants.instances` in `_billing_skus` (250
// for a legacy unlimited plan, sold at one unit), or 1 when the SKU or its grant isn't there.
func skuInstances(app core.App, sku string) int {
	r, err := app.FindFirstRecordByData("_billing_skus", "key", sku)
	if err != nil {
		return 1
	}
	var grants map[string]int
	if err := r.UnmarshalJSONField("grants", &grants); err != nil {
		return 1
	}
	if n, ok := grants["instances"]; ok {
		return n
	}
	return 1
}
