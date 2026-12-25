package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kvv1 "pocketone.dev/ext/contracts/kv/v1"
	settingsv1 "pocketone.dev/ext/contracts/settings/v1"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
)

// activityApp serves a fresh hub over HTTP, with two edges up and one offline.
func activityApp(t *testing.T) (core.App, *activityHub, string) {
	t.Helper()
	app := hotApp(t)
	if _, err := extkit.Setup(app, []extkit.Extension{kv.New()}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := app.FindCollectionByNameOrId("edges"); err != nil {
		edges := core.NewBaseCollection("edges")
		edges.Fields.Add(&core.TextField{Name: "edge_id"}, &core.TextField{Name: "status"})
		must(t, app.Save(edges))
	}
	col, _ := app.FindCollectionByNameOrId("edges")
	for id, status := range map[string]string{"lax-1": "online", "sfo": "online", "cdg-1": "offline"} {
		r := core.NewRecord(col)
		r.Set("edge_id", id)
		r.Set("status", status)
		must(t, app.Save(r))
	}
	old := activity
	activity = newActivityHub()
	t.Cleanup(func() { activity.stop(); activity = old })
	router, err := apis.NewRouter(app)
	must(t, err)
	registerActivityRoutes(&core.ServeEvent{App: app, Router: router})
	mux, err := router.BuildMux()
	must(t, err)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return app, activity, srv.URL
}

func (h *activityHub) reread() { h.readMu.Lock(); h.readAt = time.Time{}; h.readMu.Unlock() }

func activityGet(t *testing.T, url, ip string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(http.MethodGet, url, nil)
	req.Header.Set("CF-Connecting-IP", ip)
	req.Header.Set("Accept-Encoding", "gzip") // a stream must not be held back by compression
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	t.Cleanup(func() { res.Body.Close() })
	return res
}

func nextActivity(t *testing.T, r *bufio.Reader) (string, activityJSON) {
	t.Helper()
	line, err := r.ReadString('\n')
	must(t, err)
	_, _ = r.ReadString('\n')
	raw := strings.TrimSpace(strings.TrimPrefix(line, "data: "))
	var m activityJSON
	must(t, json.Unmarshal([]byte(raw), &m))
	return raw, m
}

type activityJSON struct {
	Edges  map[string]activityEdge `json:"edges"`
	Bursts map[string]int          `json:"bursts"`
	Routes [][]any                 `json:"routes"`
}

func TestActivityIsOffUntilSwitchedOn(t *testing.T) {
	app, h, url := activityApp(t)
	for _, p := range []string{"/api/fleet/activity", "/api/fleet/activity/stream"} {
		if res := activityGet(t, url+p, "a"); res.StatusCode != 404 {
			t.Fatalf("%s answered %d while off", p, res.StatusCode)
		}
	}
	must(t, kvv1.SetObject(app, activityKey, true))
	h.reread()
	res := activityGet(t, url+"/api/fleet/activity/stream", "a")
	if res.StatusCode != 200 || res.Header.Get("Content-Encoding") != "" {
		t.Fatalf("on: %d %v", res.StatusCode, res.Header)
	}
	liveWatch.at = time.Time{}
	if !liveRequestsWatched(app) {
		t.Fatal("the edges aren't asked for samples while someone watches")
	}
	must(t, kvv1.SetObject(app, activityKey, false))
	h.reread()
	done := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, res.Body); close(done) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("switching off left the stream open")
	}
	liveWatch.at = time.Time{}
	if liveRequestsWatched(app) {
		t.Fatal("still asking the edges for samples")
	}
}

// The switch in Settings is the one the feed reads, and shows a value saved before there was a page for it.
func TestActivitySettings(t *testing.T) {
	app, h, _ := activityApp(t)
	registerActivitySettings(app)
	x, ok := settingsv1.SectionOf(app, "fleet-activity")
	if !ok {
		t.Fatal("no settings section")
	}
	ctx := context.Background()
	is := func(on bool) {
		t.Helper()
		h.reread()
		got, err := x.Get(ctx)
		must(t, err)
		if want := fmt.Sprintf(`{"public":%v}`, on); string(got) != want || h.enabled(app) != on {
			t.Fatalf("settings %s, feed on %v, want %v", got, h.enabled(app), on)
		}
	}
	is(false)
	must(t, kvv1.SetString(app, activityKey, "true")) // as the key-value store's API stored it
	is(true)
	for _, on := range []bool{false, true} {
		_, err := x.(settingsv1.Saver).Save(ctx, json.RawMessage(fmt.Sprintf(`{"public":%v}`, on)))
		must(t, err)
		is(on)
	}
}

func TestActivitySaysNothingPrivate(t *testing.T) {
	app, h, url := activityApp(t)
	must(t, kvv1.SetObject(app, activityKey, true))
	res := activityGet(t, url+"/api/fleet/activity/stream", "a")
	r := bufio.NewReader(res.Body)
	raw, m := nextActivity(t, r)
	if len(m.Edges) != 3 || !m.Edges["lax-1"].On || m.Edges["cdg-1"].On {
		t.Fatalf("first message %s", raw)
	}

	// a real heartbeat and batch, with everything they can carry
	h.heartbeat("lax-1", map[string]any{"requests": 7431.0, "hosts": []any{[]any{"secret.example.com", 9}}, "ips": []any{[]any{"203.0.113.9", 9}}})
	batch := `{"edge_id":"lax-1","since":1700000000001,"until":1700000001001,"total":7431,"routes":{"lax-1":1,"sfo":4321,"secret-edge":5},
		"events":[{"at":1700000000555,"from":"lax-1","to":"sfo","status":503,"ms":7777,"fwd":6666,"colo":"ZRH","host":"secret.example.com"}]}`
	e, _ := liveRequest(app, batch)
	must(t, handleEdgeLive(e))

	raw, m = nextActivity(t, r)
	if len(m.Routes) != 2 {
		t.Fatalf("routes: %s", raw)
	}
	snap, _ := io.ReadAll(activityGet(t, url+"/api/fleet/activity", "a").Body)
	for _, out := range []string{raw, string(snap)} {
		for _, secret := range []string{"secret", "203.0", "7431", "4321", "503", "7777", "6666", "ZRH", "1700000", "status", "host", "country"} {
			if strings.Contains(out, secret) {
				t.Errorf("%q is in %s", secret, out)
			}
		}
		// numbers are steps of 0 to 4, once edge ids are out
		for _, n := range regexp.MustCompile(`\d+`).FindAllString(regexp.MustCompile(`"[a-z]+(-\d)?"`).ReplaceAllString(out, ""), -1) {
			if n > "4" || len(n) > 1 {
				t.Errorf("a number above 4 (%s) is in %s", n, out)
			}
		}
	}
}

func TestActivityBursts(t *testing.T) {
	for want, n := range map[int]int{0: 3, 1: 7, 2: 14, 3: 60} {
		f := &activityFlow{}
		for range 60 {
			if b := f.burst(2); b != 0 {
				t.Fatalf("steady traffic is a spurt of %d", b)
			}
		}
		if got := f.burst(n); got != want {
			t.Errorf("%d requests after a steady 2: size %d, want %d", n, got, want)
		}
	}
}

func TestActivityStopsBeforeTheDatabaseCloses(t *testing.T) {
	app, h, url := activityApp(t)
	must(t, kvv1.SetObject(app, activityKey, true))
	res := activityGet(t, url+"/api/fleet/activity/stream", "a")
	if res.StatusCode != 200 {
		t.Fatal(res.StatusCode)
	}
	must(t, app.OnTerminate().Trigger(&core.TerminateEvent{App: app}, func(*core.TerminateEvent) error {
		return app.ResetBootstrapState()
	}))
	h.reread() // the next read would reach the closed database
	if _, err := io.ReadAll(res.Body); err != nil {
		t.Fatalf("the stream didn't end cleanly: %v", err)
	}
	time.Sleep(1500 * time.Millisecond) // past the loop's next turn
	if h.watched() || h.enabled(app) {
		t.Fatal("still running")
	}
}

func TestActivityLimits(t *testing.T) {
	app, h, url := activityApp(t)
	must(t, kvv1.SetObject(app, activityKey, true))
	for i := range activityMaxPerIP {
		if res := activityGet(t, url+"/api/fleet/activity/stream", "a"); res.StatusCode != 200 {
			t.Fatalf("stream %d: %d", i, res.StatusCode)
		}
	}
	if res := activityGet(t, url+"/api/fleet/activity/stream", "a"); res.StatusCode != 503 || res.Header.Get("Retry-After") == "" {
		t.Fatalf("over the limit per address: %d", res.StatusCode)
	}
	if res := activityGet(t, url+"/api/fleet/activity/stream", "b"); res.StatusCode != 200 {
		t.Fatalf("another address: %d", res.StatusCode)
	}
	// fill it: these viewers never read, and must not hold anyone up
	for i := activityMaxPerIP + 1; i < activityMax; i++ {
		if _, err := h.join(app, fmt.Sprint("x", i)); err != nil {
			t.Fatalf("viewer %d: %v", i, err)
		}
	}
	if _, err := h.join(app, "y"); err == nil {
		t.Fatal("over the limit")
	}
	if res := activityGet(t, url+"/api/fleet/activity", "y"); res.StatusCode != 200 || res.Header.Get("Cache-Control") != "public, max-age=10" {
		t.Fatalf("snapshot when full: %d", res.StatusCode)
	}
	time.Sleep(6 * time.Second) // more messages than an unread stream holds
	h.mu.Lock()
	n := len(h.viewers)
	h.mu.Unlock()
	if n != activityMax {
		t.Fatalf("%d viewers left", n)
	}
}
