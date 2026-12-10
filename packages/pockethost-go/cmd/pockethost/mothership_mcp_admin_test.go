package main

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// adminHarness adds what the admin tools read to the MCP harness: edges (instances.edge points at one), bonus
// grants and billing items. a's instances are on edge-1, b's on edge-2.
func adminHarness(t *testing.T) (*mcpHarness, string) {
	t.Helper()
	h := newMCPHarness(t)
	app := h.app
	edges := core.NewBaseCollection("edges")
	edges.Fields.Add(&core.TextField{Name: "edge_id"}, &core.TextField{Name: "label"}, &core.TextField{Name: "status"},
		&core.DateField{Name: "last_seen"})
	must(t, app.Save(edges))
	var edgeIDs []string
	for _, l := range []string{"edge-1", "edge-2"} {
		e := core.NewRecord(edges)
		e.Set("edge_id", l)
		e.Set("label", l)
		e.Set("status", "online")
		must(t, app.Save(e))
		edgeIDs = append(edgeIDs, e.Id)
	}
	inst, _ := app.FindCollectionByNameOrId("instances")
	inst.Fields.Add(&core.RelationField{Name: "edge", CollectionId: edges.Id, MaxSelect: 1},
		&core.AutodateField{Name: "created", OnCreate: true})
	must(t, app.Save(inst))
	for i, id := range h.ids {
		rec, _ := app.FindRecordById("instances", id)
		rec.Set("edge", edgeIDs[i/2])
		must(t, app.Save(rec))
	}

	users, _ := app.FindCollectionByNameOrId("users")
	bonus := core.NewBaseCollection("bonus_grants")
	bonus.Fields.Add(&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1},
		&core.NumberField{Name: "amount"}, &core.TextField{Name: "source"}, &core.TextField{Name: "note"})
	must(t, app.Save(bonus))
	billing := core.NewBaseCollection("_billing_items")
	billing.Fields.Add(&core.TextField{Name: "owner"}, &core.TextField{Name: "processor"}, &core.TextField{Name: "sku"},
		&core.TextField{Name: "status"}, &core.AutodateField{Name: "created", OnCreate: true})
	must(t, app.Save(billing))
	item := core.NewRecord(billing)
	item.Set("owner", h.a.Id)
	item.Set("processor", "stripe")
	item.Set("sku", "pro")
	item.Set("status", "active")
	must(t, app.Save(item))
	return h, edgeIDs[0]
}

func TestMothershipMCPAdminToolLists(t *testing.T) {
	h, _ := adminHarness(t)
	su := h.tools(h.superuser())
	for _, want := range []string{"pockethost_admin_find_user", "pockethost_admin_list_instances", "pockethost_admin_get_instance",
		"pockethost_admin_set_power", "pockethost_admin_suspend_instance", "pockethost_admin_unsuspend_instance",
		"pockethost_admin_fleet_status", "pockethost_admin_grant_bonus", "pockethost_admin_reset_runtime",
		"pockethost_admin_sweep_hostnames", "pockethost_admin_as_user"} {
		if !has(su, want) {
			t.Errorf("superuser doesn't see %s", want)
		}
	}
	a := h.jwt(h.a)
	for _, n := range h.tools(a) {
		if strings.HasPrefix(n, "pockethost_admin_") {
			t.Errorf("user sees %s", n)
		}
	}
	// hidden because certain to fail: each admin tool refuses a user before any request
	for _, c := range []struct {
		tool string
		args map[string]any
	}{
		{"pockethost_admin_list_instances", map[string]any{}},
		{"pockethost_admin_find_user", map[string]any{"user": h.a.Id}},
		{"pockethost_admin_reset_runtime", map[string]any{}},
	} {
		if _, text, failed := h.call(a, c.tool, c.args); !failed || !strings.Contains(text, "only superusers") {
			t.Errorf("user called %s: %v %s", c.tool, failed, text)
		}
	}
}

func TestMothershipMCPAdminTools(t *testing.T) {
	h, edge1 := adminHarness(t)
	su, a := h.superuser(), h.jwt(h.a)

	// find a user: by email, with instance count and billing items, without secrets
	sc, text, failed := h.call(su, "pockethost_admin_find_user", map[string]any{"user": "a@example.com"})
	if failed || sc["id"] != h.a.Id || sc["instance_count"].(float64) != 2 {
		t.Fatalf("find user: %v %s", sc, text)
	}
	if _, ok := sc["tokenKey"]; ok {
		t.Error("find user shows tokenKey")
	}
	if items := sc["billing_items"].([]any); len(items) != 1 || items[0].(map[string]any)["sku"] != "pro" {
		t.Errorf("billing items: %v", sc["billing_items"])
	}
	if _, text, failed = h.call(su, "pockethost_admin_find_user", map[string]any{"user": "nobody@example.com"}); !failed || !strings.Contains(text, "no user") {
		t.Errorf("unknown user: %s", text)
	}

	// list any instances: all, by owner, by edge, suspended
	for _, c := range []struct {
		args map[string]any
		want float64
	}{
		{nil, 3},
		{map[string]any{"user": "b@example.com"}, 1},
		{map[string]any{"user": h.a.Id, "search": "alp"}, 1},
		{map[string]any{"edge": edge1}, 2},
		{map[string]any{"suspended": true}, 0},
	} {
		sc, text, failed := h.call(su, "pockethost_admin_list_instances", c.args)
		if failed || sc["totalItems"].(float64) != c.want {
			t.Errorf("list %v: %v %s", c.args, sc["totalItems"], text)
		}
		if failed {
			continue
		}
		for _, it := range sc["items"].([]any) {
			if _, ok := it.(map[string]any)["secrets"]; ok {
				t.Error("admin list shows secrets")
			}
		}
	}

	// get one by subdomain: owners and edge, secret names only
	sc, text, failed = h.call(su, "pockethost_admin_get_instance", map[string]any{"instance": "gamma"})
	if failed || sc["id"] != h.ids[2] {
		t.Fatalf("get: %v %s", sc, text)
	}
	if owners := sc["owners"].([]any); len(owners) != 1 || owners[0].(map[string]any)["email"] != "b@example.com" {
		t.Errorf("owners: %v", sc["owners"])
	}
	if ei, _ := sc["edge_info"].(map[string]any); ei["label"] != "edge-2" {
		t.Errorf("edge: %v", sc["edge_info"])
	}
	if strings.Contains(text, "s3cret-value") {
		t.Error("get shows a secret value")
	}

	// suspend (turns it off), then lift
	sc, text, failed = h.call(su, "pockethost_admin_suspend_instance", map[string]any{"id": h.ids[2], "reason": "abuse"})
	if failed || sc["suspension"] != "abuse" || sc["power"] != false {
		t.Fatalf("suspend: %v %s", sc, text)
	}
	if sc, _, _ = h.call(su, "pockethost_admin_list_instances", map[string]any{"suspended": true}); sc["totalItems"].(float64) != 1 {
		t.Errorf("suspended list: %v", sc)
	}
	if sc, text, failed = h.call(su, "pockethost_admin_unsuspend_instance", map[string]any{"id": h.ids[2]}); failed || sc["suspension"] != "" {
		t.Errorf("unsuspend: %v %s", sc, text)
	}
	if sc, text, failed = h.call(su, "pockethost_admin_set_power", map[string]any{"id": h.ids[2], "power": true}); failed || sc["power"] != true {
		t.Errorf("power: %v %s", sc, text)
	}

	// fleet: each edge with its instance count
	sc, text, failed = h.call(su, "pockethost_admin_fleet_status", nil)
	if failed {
		t.Fatalf("fleet: %s", text)
	}
	counts := map[string]float64{}
	for _, e := range sc["edges"].([]any) {
		m := e.(map[string]any)
		counts[m["label"].(string)] = m["instances"].(float64)
	}
	if counts["edge-1"] != 2 || counts["edge-2"] != 1 {
		t.Errorf("fleet counts: %v", counts)
	}

	// bonus: a manual grant for the user found by email
	sc, text, failed = h.call(su, "pockethost_admin_grant_bonus", map[string]any{"user": "b@example.com", "amount": 2, "note": "support"})
	if failed || sc["user"] != h.b.Id || sc["amount"].(float64) != 2 || sc["source"] != "manual" {
		t.Fatalf("grant: %v %s", sc, text)
	}
	if _, text, failed = h.call(su, "pockethost_admin_grant_bonus", map[string]any{"user": "b@example.com", "amount": 0}); !failed || !strings.Contains(text, "amount") {
		t.Errorf("zero grant: %s", text)
	}

	// a user calling an admin tool gets the route's refusal
	if _, text, failed = h.call(a, "pockethost_admin_grant_bonus", map[string]any{"user": "a@example.com", "amount": 5}); !failed {
		t.Errorf("user granted a bonus: %s", text)
	}
	if sc, _, _ := h.call(a, "pockethost_admin_list_instances", nil); sc != nil && sc["totalItems"].(float64) != 2 {
		t.Errorf("user's admin list reaches others' instances: %v", sc)
	}
}

func TestMothershipMCPAdminAsUser(t *testing.T) {
	h, _ := adminHarness(t)
	su := h.superuser()

	// as b: b's instances only, and b's account
	sc, text, failed := h.call(su, "pockethost_admin_as_user", map[string]any{"user": "b@example.com", "tool": "pockethost_list_instances"})
	if failed || sc["totalItems"].(float64) != 1 || sc["items"].([]any)[0].(map[string]any)["subdomain"] != "gamma" {
		t.Fatalf("as b, list: %v %s", sc, text)
	}
	sc, text, failed = h.call(su, "pockethost_admin_as_user", map[string]any{"user": h.a.Id, "tool": "pockethost_get_instance",
		"arguments": map[string]any{"id": h.ids[0]}})
	if failed || sc["subdomain"] != "alpha" {
		t.Fatalf("as a, get: %v %s", sc, text)
	}
	// as a, b's instance stays hidden
	if _, text, failed = h.call(su, "pockethost_admin_as_user", map[string]any{"user": h.a.Id, "tool": "pockethost_get_instance",
		"arguments": map[string]any{"id": h.ids[2]}}); !failed {
		t.Errorf("as a, b's instance: %s", text)
	}
	// a change runs as the user, through the user's route
	sc, text, failed = h.call(su, "pockethost_admin_as_user", map[string]any{"user": "a@example.com", "tool": "pockethost_set_power",
		"arguments": map[string]any{"id": h.ids[1], "power": false}})
	if failed || sc["power"] != false {
		t.Fatalf("as a, power: %v %s", sc, text)
	}

	for _, c := range []struct {
		name  string
		token string
		args  map[string]any
		want  string
	}{
		{"admin tools aren't run as a user", su, map[string]any{"user": "a@example.com", "tool": "pockethost_admin_find_user"}, "not an admin tool"},
		{"unknown user", su, map[string]any{"user": "nobody@example.com", "tool": "pockethost_list_instances"}, "no user"},
		{"unknown tool", su, map[string]any{"user": "a@example.com", "tool": "nope"}, "unknown tool"},
		{"a user can't act as another", h.jwt(h.a), map[string]any{"user": "b@example.com", "tool": "pockethost_list_instances"}, ""},
	} {
		_, text, failed := h.call(c.token, "pockethost_admin_as_user", c.args)
		if !failed || !strings.Contains(text, c.want) {
			t.Errorf("%s: %s", c.name, text)
		}
	}
}
