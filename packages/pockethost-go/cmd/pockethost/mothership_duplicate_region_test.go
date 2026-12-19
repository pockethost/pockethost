package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

type copyHarness struct {
	t       *testing.T
	app     *tests.TestApp
	handler http.Handler
	owner   *core.Record
	inst    string
	sfo     string            // edge record ids
	edges   map[string]string // edge_id -> record id
}

func newCopyHarness(t *testing.T) *copyHarness {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	users, _ := app.FindCollectionByNameOrId("users")

	edges := core.NewBaseCollection("edges")
	edges.Fields.Add(&core.TextField{Name: "edge_id"}, &core.TextField{Name: "region"}, &core.TextField{Name: "status"},
		&core.TextField{Name: "internal_url"}, &core.DateField{Name: "last_seen"}, &core.JSONField{Name: "stats"})
	if err := app.Save(edges); err != nil {
		t.Fatal(err)
	}
	inst := core.NewBaseCollection("instances")
	inst.Fields.Add(&core.TextField{Name: "subdomain"}, &core.BoolField{Name: "power"}, &core.TextField{Name: "version"},
		&core.TextField{Name: "status"}, &core.TextField{Name: "suspension"}, &core.TextField{Name: "duplicateStatus"},
		&core.TextField{Name: "edge"}, &core.TextField{Name: "cname"},
		&core.TextField{Name: "duplicateToken", Hidden: true}, &core.AutodateField{Name: "updated", OnCreate: true, OnUpdate: true})
	if err := app.Save(inst); err != nil {
		t.Fatal(err)
	}
	if err := app.Save(ownersCollection(t, app, inst.Id, users.Id)); err != nil {
		t.Fatal(err)
	}
	stats := core.NewBaseCollection("instance_stats")
	stats.Fields.Add(&core.TextField{Name: "instance"}, &core.NumberField{Name: "disk_bytes"}, &core.DateField{Name: "disk_measured"})
	if err := app.Save(stats); err != nil {
		t.Fatal(err)
	}
	rule := "instance_owners_via_instance.user ?= @request.auth.id"
	inst.ListRule, inst.ViewRule, inst.UpdateRule = &rule, &rule, &rule
	if err := app.Save(inst); err != nil {
		t.Fatal(err)
	}

	h := &copyHarness{t: t, app: app, edges: map[string]string{}}
	now := types.NowDateTime()
	for _, e := range []struct {
		id, region string
		free       int64
	}{{"sfo", "sfo", 100 << 30}, {"sjc-1", "sjc", 50 << 30}, {"sjc-2", "sjc", 80 << 30}, {"ams-1", "ams", 1 << 20}} {
		r := core.NewRecord(edges)
		r.Set("edge_id", e.id)
		r.Set("region", e.region)
		r.Set("status", "online")
		r.Set("internal_url", "http://"+e.id+".internal:8080")
		r.Set("last_seen", now)
		r.Set("stats", map[string]any{"requests": 1, "disk_free": e.free})
		if err := app.Save(r); err != nil {
			t.Fatal(err)
		}
		h.edges[e.id] = r.Id
	}
	h.sfo = h.edges["sfo"]

	u := core.NewRecord(users)
	u.SetEmail("owner@example.com")
	u.SetPassword("password123")
	if err := app.Save(u); err != nil {
		t.Fatal(err)
	}
	h.owner = u
	h.inst = saveInstance(t, app, u.Id, false)
	rec, _ := app.FindRecordById("instances", h.inst)
	rec.Set("subdomain", "moving")
	rec.Set("version", "0.43.*")
	rec.Set("status", "idle")
	rec.Set("edge", h.sfo)
	if err := app.Save(rec); err != nil {
		t.Fatal(err)
	}
	sr := core.NewRecord(stats)
	sr.Set("instance", h.inst)
	sr.Set("disk_bytes", 2<<30)
	sr.Set("disk_measured", now)
	if err := app.Save(sr); err != nil {
		t.Fatal(err)
	}

	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	ev := &core.ServeEvent{App: app, Router: r}
	if err := app.OnServe().Trigger(ev, func(e *core.ServeEvent) error {
		registerInstanceRoutes(e)
		mux, err := e.Router.BuildMux()
		h.handler = mux
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *copyHarness) call(method, path, body string) (int, map[string]any) {
	h.t.Helper()
	tok, err := h.owner.NewAuthToken()
	if err != nil {
		h.t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", tok)
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, req)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func (h *copyHarness) rec() *core.Record {
	r, err := h.app.FindRecordById("instances", h.inst)
	if err != nil {
		h.t.Fatal(err)
	}
	return r
}

func (h *copyHarness) set(change func(r *core.Record)) {
	r := h.rec()
	change(r)
	if err := h.app.Save(r); err != nil {
		h.t.Fatal(err)
	}
}

func TestDuplicateOptions(t *testing.T) {
	h := newCopyHarness(t)
	code, out := h.call(http.MethodGet, "/api/instance/"+h.inst+"/duplicate", "")
	if code != 200 || out["region"] != "sfo" {
		t.Fatalf("options: %d %v", code, out)
	}
	regions := out["regions"].(map[string]any)
	if regions["sjc"] != true || regions["ams"] != false || regions["sfo"] != nil {
		t.Fatalf("regions: %v", regions)
	}
	// on a pocker edge with no room: its own region still takes a copy (same disk)
	h.set(func(r *core.Record) { r.Set("edge", h.edges["ams-1"]) })
	_, out = h.call(http.MethodGet, "/api/instance/"+h.inst+"/duplicate", "")
	if regions := out["regions"].(map[string]any); out["region"] != "ams" || regions["ams"] != true {
		t.Fatalf("ams: %v", out)
	}
}

func TestDuplicatePlacement(t *testing.T) {
	h := newCopyHarness(t)
	now := time.Now()
	src := h.rec() // on sfo

	for region, want := range map[string]string{"": "takes no new", "sfo": "takes no new", "ams": "Contact support", "nope": "Unknown region", "Bad!": "Unknown region"} {
		if _, _, err := duplicatePlacement(h.app, src, h.sfo, region, now); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v", region, err)
		}
	}

	// another region: its edge with room and the fewest instances, with a token to pull the files
	edge, token, err := duplicatePlacement(h.app, src, h.sfo, "sjc", now)
	if err != nil {
		t.Fatal(err)
	}
	if edge != h.edges["sjc-1"] && edge != h.edges["sjc-2"] || len(token) != 48 {
		t.Fatalf("sjc: %q %q", edge, token)
	}

	// its own region: beside the original, no token
	h.set(func(r *core.Record) { r.Set("edge", h.edges["sjc-1"]) })
	src = h.rec()
	for _, region := range []string{"", "sjc"} {
		if edge, token, err := duplicatePlacement(h.app, src, h.edges["sjc-1"], region, now); err != nil || edge != h.edges["sjc-1"] || token != "" {
			t.Fatalf("%q: %q %q %v", region, edge, token, err)
		}
	}
}

// Owners don't change an instance's PocketBase version: the update API refuses it and leaves the record alone.
func TestInstanceUpdateRefusesVersion(t *testing.T) {
	h := newCopyHarness(t)
	h.set(func(r *core.Record) { r.Set("power", false) })
	code, out := h.call(http.MethodPut, "/api/instance/"+h.inst, `{"fields":{"version":"0.30.*"}}`)
	if code != 400 || !strings.Contains(fmt.Sprint(out["message"]), "can't be changed") {
		t.Fatalf("version change: %d %v", code, out)
	}
	if v := h.rec().GetString("version"); v != "0.43.*" {
		t.Fatalf("version = %q, want 0.43.*", v)
	}
}
