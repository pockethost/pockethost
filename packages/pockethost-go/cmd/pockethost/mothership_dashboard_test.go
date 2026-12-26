package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	livepage "github.com/pockethost/pockethost/packages/pockethost-go/live"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/standard"
	"pocketone.dev/ext/superdash"
)

// The mothership starts with its own set, and its Superdash is for superusers: its users are customers. The Live page's token gets a superuser the live
// topics over PocketBase's realtime API.
func TestMothershipDashboard(t *testing.T) {
	dir := t.TempDir()
	app := pocketbase.NewWithConfig(pocketbase.Config{DefaultDataDir: filepath.Join(dir, "pb_data"), HideStartBanner: true})
	must(t, mothershipSet().Register(app, jsvm.Config{HooksDir: filepath.Join(dir, "pb_hooks"), MigrationsDir: filepath.Join(dir, "pb_migrations"), TypesDir: dir, HooksPoolSize: 1}))
	must(t, app.Bootstrap())
	t.Cleanup(func() {
		_ = app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(e *core.TerminateEvent) error { return e.App.ResetBootstrapState() })
	})
	must(t, app.RunAllMigrations())
	must(t, devusers.Ensure(app))
	registerLiveStats(app)
	r, err := apis.NewRouter(app)
	must(t, err)
	must(t, app.OnServe().Trigger(&core.ServeEvent{App: app, Router: r}, func(*core.ServeEvent) error { return nil }))
	mux, err := r.BuildMux()
	must(t, err)
	do := func(method, path, contentType, body string, set func(*http.Request)) *http.Response {
		req, rec := httptest.NewRequest(method, path, strings.NewReader(body)), httptest.NewRecorder()
		req.Header.Set("Content-Type", contentType)
		if set != nil {
			set(req)
		}
		mux.ServeHTTP(rec, req)
		return rec.Result()
	}
	signIn := func(email string) *http.Response {
		return do("POST", superdash.LoginPath, "application/x-www-form-urlencoded", url.Values{"identity": {email}, "password": {devusers.Password}}.Encode(), nil)
	}

	if res := signIn(devusers.UserEmail); res.Header.Get("Location") == superdash.HomePath {
		t.Error("a customer can sign in to the mothership's dashboard")
	}
	in := signIn(devusers.SuperuserEmail)
	if in.Header.Get("Location") != superdash.HomePath {
		t.Fatalf("a superuser can't sign in: %d", in.StatusCode)
	}
	res := do("POST", "/_/live/token", "", "", func(r *http.Request) {
		for _, c := range in.Cookies() {
			r.AddCookie(c)
		}
	})
	token := struct{ Token string }{}
	must(t, json.NewDecoder(res.Body).Decode(&token))

	topics := []string{livePlatformTopic, liveViewStatsTopic, liveRequestsTopic}
	subscribe := func(token string) (int, *subscriptions.DefaultClient) {
		client := subscriptions.NewDefaultClient()
		app.SubscriptionsBroker().Register(client)
		res := do("POST", "/api/realtime", "application/json", `{"clientId":"`+client.Id()+`","subscriptions":["`+strings.Join(topics, `","`)+`"]}`,
			func(r *http.Request) { r.Header.Set("Authorization", token) })
		return res.StatusCode, client
	}
	if code, client := subscribe(token.Token); code != 204 || !client.HasSubscription(liveRequestsTopic) {
		t.Errorf("a superuser's subscription: %d", code)
	}
	user, err := app.FindAuthRecordByEmail("users", devusers.UserEmail)
	must(t, err)
	userToken, err := user.NewAuthToken()
	must(t, err)
	for _, token := range []string{"", userToken} {
		if code, client := subscribe(token); code < 400 || client.HasSubscription(liveRequestsTopic) {
			t.Errorf("a subscription without a superuser: %d", code)
		}
	}
}

// Instances run the standard set on the edges, and the Live page is the mothership's alone.
func TestLivePageOnlyOnMothership(t *testing.T) {
	has := func(set *standard.Set) bool {
		return slices.ContainsFunc(set.Extensions(), func(e extkit.Extension) bool { return e.Name() == livepage.Name })
	}
	if !has(mothershipSet()) {
		t.Error("the mothership has no Live page")
	}
	if has(standard.New()) {
		t.Error("the standard set has the Live page")
	}
}
