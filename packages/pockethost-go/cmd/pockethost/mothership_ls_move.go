package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
	paymentsv1 "pocketone.dev/ext/contracts/payments/v1"
	"pocketone.dev/ext/extkit"
)

// Moving a Lemon Squeezy PayPal subscription to Stripe. Lemon Squeezy stops processing on March 31, 2027 and its
// migration can't carry PayPal subscriptions, so each of those customers checks out again through Billing (Stripe):
// the same plan and quantity, charged nothing until the day Lemon Squeezy would have renewed them (a billing cycle
// anchor, not a trial, so Stripe's page doesn't say "Try"), so nobody pays twice. The new Stripe subscription carries the Lemon Squeezy subscription's id in its metadata (lsMoveKey). When it
// arrives, the mothership cancels the Lemon Squeezy subscription (finishLSMove), and from the Stripe subscription's
// start the old row stops counting (endReplacedLSItems), so the instance count never doubles and the loyalty chain
// runs on without a gap.
//
//	GET  /api/billing/ls-move                → {"subscriptions": [lsMovable...]}  the signed-in user's
//	POST /api/billing/ls-move {"item": "<billing_items id>", "successUrl", "cancelUrl"} → {"url": "<Stripe checkout>"}

// lsMoveKey is the metadata key on the Stripe subscription naming the Lemon Squeezy subscription it replaces.
const lsMoveKey = "ls_subscription_id"

// lsMoveStatuses are the Lemon Squeezy statuses still worth moving (the bulk mail audience uses the same ones).
var lsMoveStatuses = map[string]bool{"active": true, "past_due": true, "unpaid": true, "suspended": true}

// lsMovable is one subscription the user can move.
type lsMovable struct {
	Item     string     `json:"item"` // the billing_items row
	SKU      string     `json:"sku"`
	Name     string     `json:"name"`
	Quantity int        `json:"quantity"`
	Status   string     `json:"status"`
	RenewsAt *time.Time `json:"renewsAt,omitempty"`
	// FirstChargeAt is the day of the first Stripe charge (Lemon Squeezy's renewal); nil charges at checkout.
	FirstChargeAt *time.Time `json:"firstChargeAt,omitempty"`
	Available     bool       `json:"available"` // false: no Stripe price for this plan yet (support moves it by hand)
}

// lsProviderData is what this reads of the Lemon Squeezy attributes kept in billing_items.provider_data.
type lsProviderData struct {
	Status           string `json:"status"`
	PaymentProcessor string `json:"payment_processor"`
	RenewsAt         string `json:"renews_at"`
	ProductName      string `json:"product_name"`
	VariantName      string `json:"variant_name"`
	FirstItem        struct {
		Quantity int `json:"quantity"`
	} `json:"first_subscription_item"`
}

// lsQuantity is how many units the Lemon Squeezy subscription bills for, which the Stripe checkout copies.
// billing_items.quantity counts instances instead: for a legacy unlimited plan that's its allowance (250) while the
// customer pays for one unit, so the subscription's own quantity wins when Lemon Squeezy sent it.
func lsQuantity(r *core.Record, d lsProviderData) int {
	if d.FirstItem.Quantity > 0 {
		return d.FirstItem.Quantity
	}
	return max(r.GetInt("quantity"), 1)
}

func readLSData(r *core.Record) lsProviderData {
	var d lsProviderData
	_ = json.Unmarshal([]byte(r.GetString("provider_data")), &d)
	return d
}

// lsFirstCharge is when the Stripe subscription first charges: Lemon Squeezy's next renewal, to the second. A
// subscription that isn't paid up (past due, suspended), or whose renewal is already due, is charged at checkout (nil).
func lsFirstCharge(status string, renewsAt time.Time, now time.Time) *time.Time {
	if status != "active" || !renewsAt.After(now) {
		return nil
	}
	return &renewsAt
}

// lsMovableFor is the user's live Lemon Squeezy PayPal subscriptions that no Billing item replaces yet.
func lsMovableFor(app core.App, userID string, now time.Time) ([]lsMovable, error) {
	rows, err := app.FindRecordsByFilter("billing_items",
		"user = {:u} && provider = 'lemonsqueezy' && kind = 'subscription'", "", 0, 0, dbx.Params{"u": userID})
	if err != nil {
		return nil, err
	}
	replaced, err := lsReplacements(app, userID)
	if err != nil {
		return nil, err
	}
	out := []lsMovable{}
	for _, r := range rows {
		d := readLSData(r)
		if d.PaymentProcessor != "paypal" || !lsMoveStatuses[d.Status] {
			continue
		}
		if _, done := replaced[r.GetString("external_id")]; done {
			continue
		}
		m := lsMovable{Item: r.Id, SKU: r.GetString("sku"), Quantity: lsQuantity(r, d), Status: d.Status,
			Name: strings.TrimSpace(d.ProductName + " " + d.VariantName)}
		renews := r.GetDateTime("renews_at").Time()
		if renews.IsZero() && d.RenewsAt != "" {
			renews, _ = time.Parse(time.RFC3339Nano, d.RenewsAt)
		}
		if !renews.IsZero() {
			m.RenewsAt = &renews
		}
		m.FirstChargeAt = lsFirstCharge(d.Status, renews, now)
		if s, err := app.FindFirstRecordByData("_billing_skus", "key", m.SKU); err == nil && s.GetString("name") != "" {
			m.Name = s.GetString("name")
		}
		if stripe, ok := paymentsv1.Contract.Get(app, "stripe"); ok {
			_, err := stripe.PriceFor(context.Background(), paymentsv1.SKURef{SKU: m.SKU})
			m.Available = err == nil
		}
		out = append(out, m)
	}
	return out, nil
}

// lsReplacements maps each Lemon Squeezy subscription id that one of the user's Billing items replaces to when that
// item started: named in the Stripe subscription's metadata (a PayPal move) or in the item's note (a Hub move).
func lsReplacements(app core.App, userID string) (map[string]time.Time, error) {
	users, err := app.FindCachedCollectionByNameOrId("users")
	if err != nil {
		return nil, err
	}
	recs, err := app.FindRecordsByFilter("_billing_items", "owner_collection = {:c} && owner = {:u} && kind = 'subscription'",
		"", 0, 0, dbx.Params{"c": users.Id, "u": userID})
	if err != nil {
		return nil, err
	}
	out := map[string]time.Time{}
	for _, r := range recs {
		id := billingItemMetadata(r)[lsMoveKey]
		if id == "" {
			id = lsHubMovedFrom(r.GetString("note")) // moved by Lemon Squeezy's Migration Hub
		}
		if id != "" {
			out[id] = r.GetDateTime("created").Time()
		}
	}
	return out, nil
}

// billingItemMetadata is the metadata on a Billing item's processor object (its data field; Stripe's subscription).
func billingItemMetadata(r *core.Record) map[string]string {
	var d struct {
		Metadata map[string]string `json:"metadata"`
	}
	_ = json.Unmarshal([]byte(r.GetString("data")), &d)
	return d.Metadata
}

// endReplacedLSItems ends each Lemon Squeezy subscription a Billing item replaces when that item started, whatever
// Lemon Squeezy still says (a cancelled subscription runs to the end of its paid period there). Same rule as
// endReplacedItems in billingStore.ts.
func endReplacedLSItems(items []billingItem, ids []string, replaced map[string]time.Time) {
	for n := range items {
		i := &items[n]
		at, ok := replaced[ids[n]]
		if !ok || i.Provider != "lemonsqueezy" || i.Kind != "subscription" {
			continue
		}
		i.Status = "cancelled"
		if i.EndsAt.IsZero() || at.Before(i.EndsAt) {
			i.EndsAt = at
		}
	}
}

func registerLSMoveRoutes(e *core.ServeEvent) {
	e.Router.GET("/api/billing/ls-move", func(re *core.RequestEvent) error {
		subs, err := lsMovableFor(re.App, re.Auth.Id, time.Now())
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]any{"subscriptions": subs})
	}).Bind(apis.RequireAuth("users"))

	e.Router.POST("/api/billing/ls-move", func(re *core.RequestEvent) error {
		var body struct {
			Item       string `json:"item"`
			SuccessURL string `json:"successUrl"`
			CancelURL  string `json:"cancelUrl"`
		}
		if err := re.BindBody(&body); err != nil {
			return apis.NewBadRequestError("invalid body", err)
		}
		url, err := startLSMove(re.Request.Context(), re.App, re.Auth, body.Item, body.SuccessURL, body.CancelURL, time.Now())
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]string{"url": url})
	}).Bind(apis.RequireAuth("users"))
}

// startLSMove opens a Stripe checkout for one of the user's movable subscriptions.
func startLSMove(ctx context.Context, app core.App, user *core.Record, item, successURL, cancelURL string, now time.Time) (string, error) {
	subs, err := lsMovableFor(app, user.Id, now)
	if err != nil {
		return "", err
	}
	var m *lsMovable
	for n := range subs {
		if subs[n].Item == item || (item == "" && len(subs) == 1) {
			m = &subs[n]
		}
	}
	if m == nil {
		return "", apis.NewNotFoundError("No PayPal subscription to move on this account", nil)
	}
	if !m.Available {
		return "", apis.NewBadRequestError("This plan can't move by itself yet. Email support@pockethost.io and we'll move it for you.", nil)
	}
	row, err := app.FindRecordById("billing_items", m.Item)
	if err != nil {
		return "", err
	}
	b, ok := billingv1.Contract.Of(app)
	if !ok {
		return "", fmt.Errorf("billing isn't registered")
	}
	a := extkit.Auth{Kind: "record", ID: user.Id, Collection: user.Collection().Name, RecordID: user.Id,
		Email: user.Email(), Via: "go"}
	var firstCharge time.Time
	if m.FirstChargeAt != nil {
		firstCharge = *m.FirstChargeAt
	}
	res, err := b.Checkout(ctx, a, billingv1.CheckoutInput{SKU: m.SKU, Quantity: m.Quantity,
		SuccessURL: successURL, CancelURL: cancelURL, Server: billingv1.CheckoutServer{
			FirstChargeAt:        firstCharge,
			Metadata:             map[string]string{lsMoveKey: row.GetString("external_id")},
			AllowOffSalePurchase: true, // legacy plans are off sale; their customers keep them
		}})
	if err != nil {
		return "", err
	}
	return res.URL, nil
}

// finishLSMove cancels the Lemon Squeezy subscription a Billing item replaces, once the Stripe subscription exists.
// Lemon Squeezy then ends it at the end of its paid period, the day of the first Stripe charge. It runs on every change
// of the item, so a failed cancel is tried again at the next one. A cancel that worked is recorded on the row at once
// (status cancelled), so the item's other events don't cancel again before Lemon Squeezy's own webhook arrives with
// the full subscription.
// lsMoveMu serializes finishLSMove: Stripe sends a new subscription's webhooks together, Billing writes the item for each,
// and two unserialized runs both saw the Lemon Squeezy row still active and both cancelled it (two cancel events, two
// Discord posts, on the first real move, 2026-12-05).
var lsMoveMu sync.Mutex

func finishLSMove(app core.App, it billingv1.Item, cancel func(id string) error) error {
	if it.Kind != billingv1.KindSubscription || !it.Active {
		return nil
	}
	lsMoveMu.Lock()
	defer lsMoveMu.Unlock()
	rec, err := app.FindRecordById("_billing_items", it.ID)
	if err != nil {
		return err
	}
	lsID := billingItemMetadata(rec)[lsMoveKey]
	if lsID == "" {
		return nil
	}
	row, err := app.FindFirstRecordByFilter("billing_items", "provider = 'lemonsqueezy' && kind = 'subscription' && external_id = {:id}",
		dbx.Params{"id": lsID})
	if err != nil {
		return fmt.Errorf("the Lemon Squeezy subscription %s it replaces: %w", lsID, err)
	}
	if row.GetString("user") != it.Owner {
		return fmt.Errorf("Lemon Squeezy subscription %s belongs to another user", lsID)
	}
	switch readLSData(row).Status {
	case "cancelled", "expired":
		return nil
	}
	if err := cancel(lsID); err != nil {
		return fmt.Errorf("cancel Lemon Squeezy subscription %s: %w", lsID, err)
	}
	// the cancel took a while: read the row again, and leave it when Lemon Squeezy's webhook already recorded the cancel
	if row, err = app.FindRecordById("billing_items", row.Id); err != nil {
		return fmt.Errorf("record the cancel of Lemon Squeezy subscription %s: %w", lsID, err)
	}
	switch readLSData(row).Status {
	case "cancelled", "expired":
		return nil
	}
	var data map[string]any
	if json.Unmarshal([]byte(row.GetString("provider_data")), &data) != nil || data == nil {
		data = map[string]any{}
	}
	data["status"] = "cancelled"
	row.Set("provider_data", data)
	row.Set("status", "cancelled")
	if err := app.SaveNoValidate(row.IgnoreUnchangedFields(true)); err != nil {
		return fmt.Errorf("record the cancel of Lemon Squeezy subscription %s: %w", lsID, err)
	}
	app.Logger().Info("billing: moved a Lemon Squeezy subscription to Stripe", "ls_subscription", lsID,
		"item", it.ID, "user", it.Owner)
	return nil
}

// lsCancelSubscription cancels a Lemon Squeezy subscription at the end of its paid period (lsCancelSubscription in
// lsApi.ts). Lemon Squeezy allows cancels after its migration restriction.
func lsCancelSubscription(id string) error {
	key := os.Getenv("LS_API_KEY")
	if key == "" {
		return fmt.Errorf("LS_API_KEY is not set")
	}
	base := os.Getenv("LS_API_BASE")
	if base == "" {
		base = "https://api.lemonsqueezy.com/v1"
	}
	ctx, done := context.WithTimeout(context.Background(), 15*time.Second)
	defer done()
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, base+"/subscriptions/"+url.PathEscape(id), nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/vnd.api+json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		return fmt.Errorf("Lemon Squeezy answered %d: %s", res.StatusCode, msg)
	}
	return nil
}
