package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/security"
	"github.com/pockethost/pockethost/packages/pockethost-go/mothershipapp"
	"pocketone.dev/ext/jsvm"
)

// The Lemon Squeezy webhook (JS) loads the user, then writes their items and recounts: a change to the user in between
// stays. It runs the embedded hooks.
func TestLSWebhookKeepsConcurrentChanges(t *testing.T) {
	stubHTTP(t, func(*http.Request) (*http.Response, error) { return nil, errNoNetwork })
	t.Setenv("LS_WEBHOOK_SECRET", "test-secret")
	// the JS migrations register in PocketBase's global list: give the other tests theirs back
	migrations := core.AppMigrations
	core.AppMigrations = core.MigrationsList{}
	core.AppMigrations.Copy(migrations)
	t.Cleanup(func() { core.AppMigrations = migrations })
	dir := filepath.Join(t.TempDir(), "app")
	if _, err := mothershipapp.Export(dir); err != nil {
		t.Fatal(err)
	}
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: filepath.Join(t.TempDir(), "pb_data"), HideStartBanner: true})
	must(t, mothershipSet().Register(app, jsvm.Config{HooksDir: filepath.Join(dir, "pb_hooks"),
		MigrationsDir: filepath.Join(dir, "pb_migrations"), TypesDir: t.TempDir(), HooksPoolSize: 1}))
	must(t, app.Bootstrap())
	t.Cleanup(func() {
		_ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ResetBootstrapState() })
	})
	must(t, app.RunAllMigrations())

	users, err := app.FindCollectionByNameOrId("users")
	must(t, err)
	u := core.NewRecord(users)
	u.SetEmail("buyer@example.com")
	u.SetPassword("password123")
	u.Set("subscription", "free")
	must(t, app.Save(u))
	// a Lemon Squeezy row, so the webhook doesn't sync the account from Lemon Squeezy first
	saveItem(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
		"sku": "hosting.slot.recurring.month", "quantity": 1, "status": "active", "external_id": "1"})

	app.OnRecordAfterCreateSuccess("billing_items").BindFunc(func(e *core.RecordEvent) error {
		if _, err := e.App.DB().Update("users", dbx.Params{"suspension": "abuse"}, dbx.HashExp{"id": u.Id}).Execute(); err != nil {
			return err
		}
		return e.Next()
	})

	r, err := apis.NewRouter(app)
	must(t, err)
	must(t, app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(*core.ServeEvent) error { return nil }))
	mux, err := r.BuildMux()
	must(t, err)
	pv := strings.Split("1192400-1864333", "-")
	body, _ := json.Marshal(map[string]any{
		"meta": map[string]any{"event_name": "subscription_created", "custom_data": map[string]any{"user_id": u.Id}},
		"data": map[string]any{"type": "subscriptions", "id": "2", "attributes": map[string]any{"product_id": pv[0],
			"variant_id": pv[1], "status": "active", "user_email": "buyer@example.com",
			"first_subscription_item": map[string]any{"quantity": 2}}},
	})
	req := httptest.NewRequest(http.MethodPost, "/api/ls", strings.NewReader(string(body)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Signature", security.HS256(string(body), "test-secret"))
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	u, err = app.FindRecordById("users", u.Id)
	must(t, err)
	if q := u.GetInt("subscription_quantity"); q != 3 {
		t.Errorf("%d instances, want 3", q)
	}
	if u.GetString("suspension") != "abuse" {
		t.Error("the suspension was overwritten")
	}
}
