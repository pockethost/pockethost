package main

import (
	"encoding/json"
	"slices"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

// liveInstanceFields is the mothership's instances collection as it is live (GET /api/collections/instances,
// 2026-12-19, plus duplicateFindings, duplicateCheck and extensions). A migration that adds a field adds it here and to duplicateCopied or duplicateNotCopied.
var liveInstanceFields = map[string]string{
	"id": "text", "subdomain": "text", "status": "text", "version": "text", "secrets": "json", "power": "bool",
	"dev": "bool", "suspension": "text", "idleTtl": "number", "cname": "text", "cname_active": "bool",
	"webhooks": "json", "notes": "text", "created": "autodate", "updated": "autodate", "autoVacuum": "bool",
	"firewall": "json", "edge": "relation", "duplicateOf": "text", "duplicateStatus": "text",
	"duplicateError": "text", "blocked": "json", "superusers": "json", "trusted_ips": "json", "owners": "json",
	"duplicateToken": "text", "duplicateFindings": "json", "duplicateCheck": "text",
	"extensions": "json",
}

func TestDuplicateCoversEveryField(t *testing.T) {
	for f := range liveInstanceFields {
		copied := slices.Contains(duplicateCopied, f)
		_, notCopied := duplicateNotCopied[f]
		if copied == notCopied {
			t.Errorf("%s: in duplicateCopied %v, in duplicateNotCopied %v: want exactly one", f, copied, notCopied)
		}
	}
	for _, f := range duplicateCopied {
		if _, ok := liveInstanceFields[f]; !ok {
			t.Errorf("duplicateCopied names %s, which instances doesn't have", f)
		}
	}
	for f := range duplicateNotCopied {
		if _, ok := liveInstanceFields[f]; !ok {
			t.Errorf("duplicateNotCopied names %s, which instances doesn't have", f)
		}
	}
}

// A copy keeps every duplicateCopied field of its source, rate-limit overrides and notes included, and takes none of
// the others.
func TestDuplicateCopiesFields(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	col := core.NewBaseCollection("instances")
	for name, kind := range liveInstanceFields {
		switch kind {
		case "json":
			col.Fields.Add(&core.JSONField{Name: name})
		case "bool":
			col.Fields.Add(&core.BoolField{Name: name})
		case "number":
			col.Fields.Add(&core.NumberField{Name: name})
		case "text", "relation": // relation as text: no edges collection here
			if name != "id" {
				col.Fields.Add(&core.TextField{Name: name})
			}
		}
	}
	if err := app.Save(col); err != nil {
		t.Fatal(err)
	}

	src := core.NewRecord(col)
	values := map[string]any{
		"subdomain": "overture", "status": "idle", "version": "0.42.0", "power": false, "dev": true,
		"suspension": "", "idleTtl": 300000, "cname": "app.example.com", "cname_active": true, "autoVacuum": true,
		"secrets":    map[string]any{"PB_ENCRYPTION_KEY": "k", "API": "v"},
		"webhooks":   []any{map[string]any{"endpoint": "/cron", "value": "* * * * *"}},
		"firewall":   map[string]any{"ip_hourly": 5000, "instance_hourly": 100000, "ip_concurrent": 50, "instance_concurrent": 500},
		"notes":      "orchestras behind one IP",
		"extensions": map[string]any{"mcp": map[string]any{"enabled": false}},
		"edge":       "sfo", "duplicateOf": "older", "duplicateStatus": "ready", "duplicateError": "x", "duplicateToken": "t",
		"blocked": map[string]any{"status": 402}, "superusers": []any{"s"}, "trusted_ips": []any{"1.2.3.4/32"},
		"owners": []any{"u1"},
	}
	for k, v := range values {
		src.Set(k, v)
	}
	if err := app.Save(src); err != nil {
		t.Fatal(err)
	}

	dst := core.NewRecord(col)
	copyDuplicateFields(dst, src)
	enc := func(v any) string { b, _ := json.Marshal(v); return string(b) }
	empty := core.NewRecord(col)
	for name := range liveInstanceFields {
		if name == "id" || name == "created" || name == "updated" {
			continue
		}
		got, from, zero := enc(dst.Get(name)), enc(src.Get(name)), enc(empty.Get(name))
		if slices.Contains(duplicateCopied, name) {
			if got != from {
				t.Errorf("%s: copy has %s, source %s", name, got, from)
			}
		} else if got != zero {
			t.Errorf("%s: copy has %s, want it unset (%s)", name, got, duplicateNotCopied[name])
		}
	}
}

// Check again runs only on a finished copy.
func TestDuplicateCheckError(t *testing.T) {
	for _, c := range []struct {
		of, status, suspension string
		ok                     bool
	}{
		{"", "", "", false},
		{"src", "copying", "", false},
		{"src", "failed", "", false},
		{"src", "ready", "suspended", false},
		{"src", "ready", "", true},
	} {
		if got := duplicateCheckError(c.of, c.status, c.suspension); (got == "") != c.ok {
			t.Errorf("%+v: %q", c, got)
		}
	}
}
