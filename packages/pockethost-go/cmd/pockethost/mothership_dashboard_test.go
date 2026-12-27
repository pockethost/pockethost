package main

import (
	"encoding/json"
	"io"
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

	"github.com/pockethost/pockethost/packages/pockethost-go/live/platform"
	"github.com/pockethost/pockethost/packages/pockethost-go/live/stats"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/jsvm"
	"pocketone.dev/ext/standard"
	"pocketone.dev/ext/superdash"
)

// The mothership starts with its own set, and its Superdash is for superusers: its users are customers. The live pages' token gets a superuser their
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
	registerLiveRequests(app)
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
	home := do("GET", "/_/platform/", "", "", func(r *http.Request) {
		for _, c := range in.Cookies() {
			r.AddCookie(c)
		}
	})
	page, _ := io.ReadAll(home.Body)
	at := -1
	for _, tab := range []string{`href="/_/fleet-map/">Map`, `href="/_/platform/" aria-current="page">Platform`, `href="/_/platform-stats/">Stats`} {
		i := strings.LastIndex(string(page), tab)
		if i <= at {
			t.Errorf("tab %s is at %d, after %d", tab, i, at)
		}
		at = i
	}
	res := do("POST", "/_/live/token", "", "", func(r *http.Request) {
		for _, c := range in.Cookies() {
			r.AddCookie(c)
		}
	})
	token := struct{ Token string }{}
	must(t, json.NewDecoder(res.Body).Decode(&token))

	topics := []string{platform.Topic, stats.Topic, liveRequestsTopic}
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

// Instances run the standard set on the edges, and the live pages are the mothership's alone.
func TestLivePagesOnlyOnMothership(t *testing.T) {
	names := func(set *standard.Set) (out []string) {
		for _, e := range set.Extensions() {
			out = append(out, e.Name())
		}
		return out
	}
	mothership, instance := names(mothershipSet()), names(standard.New())
	for _, page := range []string{"fleet-map", platform.Name, stats.Name} {
		if !slices.Contains(mothership, page) {
			t.Errorf("the mothership has no %s", page)
		}
		if slices.Contains(instance, page) {
			t.Errorf("the standard set has %s", page)
		}
	}
}
