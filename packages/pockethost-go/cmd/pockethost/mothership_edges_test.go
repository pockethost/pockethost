package main

import (
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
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
