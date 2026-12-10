package main

import (
	"encoding/json"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// The owner's synced login (instances.superusers: tokenKey and password hash) never reaches a tool's output, for the
// owner or a superuser. The field is visible here (hidden in production) so the user tools are checked too.
func TestMothershipMCPHidesOwnerLogin(t *testing.T) {
	h, _ := adminHarness(t)
	inst, _ := h.app.FindCollectionByNameOrId("instances")
	inst.Fields.Add(&core.JSONField{Name: fieldSuperusers})
	must(t, h.app.Save(inst))
	login := []ownerLogin{{ID: h.a.Id, Email: "a@example.com", TokenKey: "tk-SECRET", PasswordHash: "$2a$10$HASHSECRET"}}
	for _, id := range h.ids {
		rec, _ := h.app.FindRecordById("instances", id)
		rec.Set(fieldSuperusers, login)
		must(t, h.app.Save(rec))
	}

	a, su := h.jwt(h.a), h.superuser()
	for _, c := range []struct {
		token, tool string
		args        map[string]any
	}{
		{a, "pockethost_list_instances", nil},
		{a, "pockethost_get_instance", map[string]any{"id": h.ids[0]}},
		{su, "pockethost_admin_list_instances", map[string]any{}},
		{su, "pockethost_admin_get_instance", map[string]any{"instance": "alpha"}},
		{su, "pockethost_admin_as_user", map[string]any{"user": h.a.Id, "tool": "pockethost_get_instance",
			"arguments": map[string]any{"id": h.ids[0]}}},
		{su, "pb_get_record", map[string]any{"collection": "instances", "id": h.ids[0]}},
		{su, "pb_list_records", map[string]any{"collection": "instances"}},
		{su, "pb_list_records", map[string]any{"collection": "instance_owners", "expand": "instance"}},
		{a, "pb_get_record", map[string]any{"collection": "instances", "id": h.ids[0]}},
		{a, "pb_list_records", map[string]any{"collection": "instances"}},
	} {
		sc, text, failed := h.call(c.token, c.tool, c.args)
		if failed {
			t.Errorf("%s: %s", c.tool, text)
			continue
		}
		raw, _ := json.Marshal(sc)
		for _, leak := range []string{"tk-SECRET", "HASHSECRET", `"superusers"`, "tokenKey", "passwordHash", "s3cret-value"} {
			if strings.Contains(string(raw), leak) || strings.Contains(text, leak) {
				t.Errorf("%s shows %s: %s", c.tool, leak, raw)
			}
		}
	}
}

// Secret names still reach the pockethost_* tools after the values are blanked.
func TestMothershipMCPKeepsSecretNames(t *testing.T) {
	h := newMCPHarness(t)
	sc, text, failed := h.call(h.jwt(h.a), "pockethost_get_instance", map[string]any{"id": h.ids[0]})
	if failed {
		t.Fatal(text)
	}
	raw, _ := json.Marshal(sc["secret_names"])
	if string(raw) != `["API_KEY"]` {
		t.Errorf("secret_names = %s", raw)
	}
	_, text, _ = h.call(h.jwt(h.a), "pb_get_record", map[string]any{"collection": "instances", "id": h.ids[0]})
	if !strings.Contains(text, `"API_KEY"`) || strings.Contains(text, "s3cret-value") {
		t.Errorf("pb_get_record secrets: %s", text)
	}
}
