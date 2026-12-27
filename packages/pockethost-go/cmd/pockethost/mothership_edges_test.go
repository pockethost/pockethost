package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

func TestNormalizeTrustedIPs(t *testing.T) {
	got, err := normalizeTrustedIPs([]any{" 1.2.3.4 ", "1.2.3.4/32", "10.0.0.0/8", "2001:db8::1", "2001:db8::/32"})
	if err != nil {
		t.Fatal(err)
	}
	if want := "1.2.3.4/32,10.0.0.0/8,2001:db8::1/128,2001:db8::/32"; strings.Join(got, ",") != want {
		t.Errorf("got %v", got)
	}
	for in, want := range map[string]string{
		"0.0.0.0/0":  "Unrestricted",
		"::/0":       "Unrestricted",
		"1.2.3.4/33": "Invalid CIDR prefix",
		"1.2.3.256":  "Invalid IP or CIDR",
		"bad":        "Invalid IP or CIDR",
	} {
		if _, err := normalizeTrustedIPs([]any{in}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", in, err)
		}
	}
	if _, err := normalizeTrustedIPs([]any{map[string]any{}}); err == nil {
		t.Error("an object entry")
	}
	if _, err := normalizeTrustedIPs("1.2.3.4"); err == nil {
		t.Error("not a list")
	}
	if got, _ := normalizeTrustedIPs(nil); len(got) != 0 {
		t.Error("nil is an empty list")
	}
	if _, err := validateTrustedIPs([]any{"1.2.3.4"}, ""); err == nil || !strings.Contains(err.Error(), "Account required") {
		t.Errorf("no subscription: %v", err)
	}
	six := []any{"1.1.1.1", "1.1.1.2", "1.1.1.3", "1.1.1.4", "1.1.1.5", "1.1.1.6"}
	if _, err := validateTrustedIPs(six, "free"); err == nil || !strings.Contains(err.Error(), "at most 5") {
		t.Errorf("six: %v", err)
	}
}

func edgesApp(t *testing.T) core.App {
	t.Helper()
	app := hotApp(t)
	edges := core.NewBaseCollection("edges")
	edges.Fields.Add(&core.TextField{Name: "edge_id"}, &core.TextField{Name: "status"}, &core.DateField{Name: "last_seen"})
	must(t, app.Save(edges))
	inst, _ := app.FindCollectionByNameOrId("instances")
	inst.Fields.Add(&core.BoolField{Name: "power"})
	must(t, app.Save(inst))
	return app
}

func TestMarkStaleEdges(t *testing.T) {
	app := edgesApp(t)
	col, _ := app.FindCollectionByNameOrId("edges")
	now := time.Now()
	ids := map[string]string{}
	for name, ago := range map[string]time.Duration{"fresh": 5 * time.Second, "stale": 45 * time.Second, "gone": 5 * time.Minute} {
		r := core.NewRecord(col)
		r.Set("edge_id", name)
		r.Set("status", "online")
		d, _ := types.ParseDateTime(now.Add(-ago))
		r.Set("last_seen", d)
		must(t, app.Save(r))
		ids[name] = r.Id
	}
	must(t, markStaleEdges(app, now))
	for name, want := range map[string]string{"fresh": "online", "stale": "stale", "gone": "offline"} {
		r, _ := app.FindRecordById("edges", ids[name])
		if got := r.GetString("status"); got != want {
			t.Errorf("%s: %s, want %s", name, got, want)
		}
	}
}

func TestApplyLiveInstancesAndReset(t *testing.T) {
	app := edgesApp(t)
	col, _ := app.FindCollectionByNameOrId("instances")
	mk := func(power bool) string {
		r := core.NewRecord(col)
		r.Set("version", "0.40.*")
		r.Set("status", "idle")
		r.Set("power", power)
		must(t, app.Save(r))
		return r.Id
	}
	on, off := mk(true), mk(false)
	n, err := applyLiveInstances(app, []map[string]any{
		{"id": on, "status": "running"},
		{"id": off, "status": "running"},  // powered off: ignored
		{"id": on, "status": "vacuuming"}, // only starting/running
		{"id": "nope", "status": "running"},
		{"status": "running"},
	})
	must(t, err)
	if n != 1 {
		t.Fatalf("updated %d", n)
	}
	r, _ := app.FindRecordById("instances", on)
	if r.GetString("status") != "running" {
		t.Fatal("not running")
	}
	n, err = resetInstancesIdle(app)
	must(t, err)
	r, _ = app.FindRecordById("instances", on)
	if n != 1 || r.GetString("status") != "idle" {
		t.Fatalf("reset %d, status %s", n, r.GetString("status"))
	}
}

// changeDuringSave writes value to field of every record in collection while an update of one is under way: after the
// updater loaded it, before its own write.
func changeDuringSave(app core.App, collection, field, value string) {
	app.OnRecordUpdate(collection).BindFunc(func(e *core.RecordEvent) error {
		if _, err := e.App.DB().Update(collection, dbx.Params{field: value}, nil).Execute(); err != nil {
			return err
		}
		return e.Next()
	})
}

func TestInstanceStatusSavesKeepConcurrentChanges(t *testing.T) {
	for name, c := range map[string]struct {
		from, to string
		run      func(app core.App, id string) (int, error)
	}{
		"applyLiveInstances": {"idle", "running", func(app core.App, id string) (int, error) {
			return applyLiveInstances(app, []map[string]any{{"id": id, "status": "running"}})
		}},
		"resetInstancesIdle": {"running", "idle", func(app core.App, _ string) (int, error) {
			return resetInstancesIdle(app)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			app := edgesApp(t)
			col, _ := app.FindCollectionByNameOrId("instances")
			r := core.NewRecord(col)
			r.Set("version", "0.40.*")
			r.Set("status", c.from)
			r.Set("power", true)
			r.Set("cname", "old.example.com")
			must(t, app.Save(r))
			changeDuringSave(app, "instances", "cname", "new.example.com")
			n, err := c.run(app, r.Id)
			must(t, err)
			r, err = app.FindRecordById("instances", r.Id)
			must(t, err)
			if n != 1 || r.GetString("status") != c.to {
				t.Errorf("updated %d, status %s, want %s", n, r.GetString("status"), c.to)
			}
			if got := r.GetString("cname"); got != "new.example.com" {
				t.Errorf("the owner's change was overwritten: cname %s", got)
			}
		})
	}
}

func TestEdgeSavesKeepConcurrentChanges(t *testing.T) {
	for name, c := range map[string]struct {
		status string
		run    func(app core.App) error
	}{
		"markStaleEdges": {"offline", func(app core.App) error { return markStaleEdges(app, time.Now()) }},
		"heartbeat": {"online", func(app core.App) error {
			req := httptest.NewRequest(http.MethodPost, "/api/edge/heartbeat", strings.NewReader(`{"edge_id":"e1"}`))
			req.Header.Set("Content-Type", "application/json")
			return handleEdgeHeartbeat(&core.RequestEvent{App: app, Event: router.Event{Request: req, Response: httptest.NewRecorder()}})
		}},
	} {
		t.Run(name, func(t *testing.T) {
			app := edgesApp(t)
			col, _ := app.FindCollectionByNameOrId("edges")
			col.Fields.Add(&core.TextField{Name: "label"}, &core.JSONField{Name: "stats"})
			must(t, app.Save(col))
			r := core.NewRecord(col)
			r.Set("edge_id", "e1")
			r.Set("label", "old")
			r.Set("status", "stale")
			seen, _ := types.ParseDateTime(time.Now().Add(-5 * time.Minute))
			r.Set("last_seen", seen)
			must(t, app.Save(r))
			changeDuringSave(app, "edges", "label", "new")
			must(t, c.run(app))
			r, err := app.FindRecordById("edges", r.Id)
			must(t, err)
			if got := r.GetString("status"); got != c.status {
				t.Errorf("status %s, want %s", got, c.status)
			}
			if got := r.GetString("label"); got != "new" {
				t.Errorf("the superuser's change was overwritten: label %s", got)
			}
		})
	}
}

func TestSetEdgeOutgoing(t *testing.T) {
	col := core.NewBaseCollection("edges")
	col.Fields.Add(&core.TextField{Name: "outgoing_ipv4"}, &core.TextField{Name: "outgoing_ipv6"})
	rec := core.NewRecord(col)
	p := func(s string) *string { return &s }
	for _, c := range []struct {
		what, want4, want6 string
		v4, v6             *string
	}{
		{"reported", "203.0.113.7", "2001:db8::7", p("203.0.113.7"), p("2001:db8::7")},
		{"an older edge says nothing", "203.0.113.7", "2001:db8::7", nil, nil},
		{"not public, or the wrong kind", "203.0.113.7", "2001:db8::7", p("10.0.0.4"), p("203.0.113.8")},
		{"not an address", "203.0.113.7", "2001:db8::7", p("<b>"), p("fe80::1%eth0")},
		{"replaced, now without IPv6", "203.0.113.9", "", p("203.0.113.9"), p("")},
	} {
		setEdgeOutgoing(rec, c.v4, c.v6)
		if a, b := rec.GetString("outgoing_ipv4"), rec.GetString("outgoing_ipv6"); a != c.want4 || b != c.want6 {
			t.Errorf("%s: %q %q", c.what, a, b)
		}
	}
}
