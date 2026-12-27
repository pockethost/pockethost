package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"pocketone.dev/ext/bulkmail"
	billingv1 "pocketone.dev/ext/contracts/billing/v1"
)

// Everything that sets a few fields of a user leaves the ones changed since it loaded the record.
func TestUserSavesKeepConcurrentChanges(t *testing.T) {
	hot := func(t *testing.T) (core.App, *core.Record) {
		app := hotApp(t)
		return app, newUser(t, app, "buyer@example.com")
	}
	for name, c := range map[string]struct {
		app   func(t *testing.T) (core.App, *core.Record)
		run   func(t *testing.T, app core.App, u *core.Record)
		field string
		want  string
	}{
		"billing count": {billingApp, func(t *testing.T, app core.App, u *core.Record) {
			saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
				"sku": "hosting.slot.recurring.month", "quantity": 2, "status": "active"})
			must(t, reconcileBillingUser(app, u.Id))
		}, "subscription_quantity", "2"},
		"guest claim": {func(t *testing.T) (core.App, *core.Record) {
			app, u, _ := guestApp(t)
			return app, u
		}, func(t *testing.T, app core.App, u *core.Record) {
			co := saveItem(t, app, "_billing_checkouts", map[string]any{"claim_hash": "h"})
			must(t, welcomeGuest(app, u.Id, co.Id, u.Email(), false, time.Now()))
		}, "claim_hash", "h"},
		"mail suspension": {ownersApp, func(t *testing.T, app core.App, u *core.Record) {
			must(t, suspendForMail(app, u.Email(), bulkmail.ReasonBounced))
		}, "suspension", suspendedBounced},
		"bonus grant": {hot, func(t *testing.T, app core.App, u *core.Record) {
			saveItem(t, app, "bonus_grants", map[string]any{"user": u.Id, "amount": 3})
		}, "bonus_instances", "3"},
		"suppression": {hot, func(t *testing.T, app core.App, u *core.Record) {
			saveItem(t, app, bulkmailSuppressions, map[string]any{"email": u.Email()})
		}, "unsubscribe", "true"},
		"unsubscribe link": {hot, func(t *testing.T, app core.App, u *core.Record) {
			req := httptest.NewRequest(http.MethodGet, "/api/unsubscribe?e="+u.Id, nil)
			must(t, handleOutpostUnsubscribe(&core.RequestEvent{App: app, Event: router.Event{Request: req, Response: httptest.NewRecorder()}}))
		}, "unsubscribe", "true"},
		"trusted IPs": {ownersApp, func(t *testing.T, app core.App, u *core.Record) {
			users, _ := app.FindCollectionByNameOrId("users")
			users.Fields.Add(&core.TextField{Name: "subscription"})
			must(t, app.Save(users))
			_, err := app.DB().NewQuery("UPDATE users SET subscription = 'premium'").Execute()
			must(t, err)
			u, err = app.FindRecordById("users", u.Id)
			must(t, err)
			r, err := apis.NewRouter(app)
			must(t, err)
			registerPublicRoutes(&core.ServeEvent{App: app, Router: r})
			mux, err := r.BuildMux()
			must(t, err)
			tok, err := u.NewAuthToken()
			must(t, err)
			req := httptest.NewRequest(http.MethodPatch, "/api/user/trusted-ips", strings.NewReader(`{"trusted_ips":["203.0.113.7"]}`))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", tok)
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, req)
			if w.Code != http.StatusOK {
				t.Fatalf("%d %s", w.Code, w.Body)
			}
		}, "trusted_ips", `["203.0.113.7/32"]`},
	} {
		t.Run(name, func(t *testing.T) {
			app, u := c.app(t)
			changeDuringSave(app, "users", "name", "new")
			c.run(t, app, u)
			u, err := app.FindRecordById("users", u.Id)
			must(t, err)
			if got := u.GetString(c.field); got != c.want {
				t.Errorf("%s = %q, want %q", c.field, got, c.want)
			}
			if got := u.GetString("name"); got != "new" {
				t.Errorf("another change to the user was overwritten: name %q", got)
			}
		})
	}
}

// Lemon Squeezy's own webhook can record the cancelled subscription while finishLSMove's cancel call is still open.
func TestLSMoveKeepsWebhookUpdate(t *testing.T) {
	app, u, row := lsMoveApp(t, time.Now())
	users, _ := app.FindCollectionByNameOrId("users")
	item := saveItem(t, app, "_billing_items", map[string]any{"owner_collection": users.Id, "owner": u.Id,
		"processor": "stripe", "kind": "subscription", "sku": "hosting.slot.recurring.month.legacy", "quantity": 2,
		"status": "trialing", "external_id": "sub_1", "data": map[string]any{"metadata": map[string]string{lsMoveKey: "1001"}}})
	it := billingv1.Item{ID: item.Id, Owner: u.Id, Kind: "subscription", Status: "trialing", Active: true}
	must(t, finishLSMove(app, it, func(string) error {
		r, err := app.FindRecordById("billing_items", row.Id)
		if err != nil {
			return err
		}
		r.Set("status", "cancelled")
		r.Set("ends_at", "2027-01-05 00:00:00.000Z")
		r.Set("provider_data", map[string]any{"status": "cancelled", "ends_at": "2027-01-05T00:00:00Z"})
		return app.Save(r)
	}))
	row, err := app.FindRecordById("billing_items", row.Id)
	must(t, err)
	if row.GetDateTime("ends_at").IsZero() || !strings.Contains(row.GetString("provider_data"), "2027-01-05") {
		t.Errorf("the webhook's update was overwritten: ends_at %q, provider_data %s", row.GetString("ends_at"), row.GetString("provider_data"))
	}
}
