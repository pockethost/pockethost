package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	apitokens "pocketone.dev/ext/api-tokens"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	"pocketone.dev/ext/mcp"
	oauthserver "pocketone.dev/ext/oauth-server"
	"pocketone.dev/ext/scopes"
)

// mcpHarness is a test app set up as the mothership sets up /mcp: its tokens, MCP config and tools, the instances
// and instance_owners collections with the owner rule, and the dashboard's instance routes.
type mcpHarness struct {
	t       *testing.T
	app     *tests.TestApp
	handler http.Handler
	a, b    *core.Record
	ids     []string // a, a, b
}

func newMCPHarness(t *testing.T) *mcpHarness {
	t.Helper()
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	extkit.MustRegister(app, kv.New())
	extkit.MustRegister(app, scopes.New())
	apitokens.MustRegister(app, mothershipTokens)
	oauthserver.MustRegister(app, oauthserver.Config{})
	registerTokens(app)
	if err := apitokens.EnsureSchema(app); err != nil {
		t.Fatal(err)
	}
	mcp.MustRegister(app, mothershipMCP)
	registerMCPTools(app)

	users, _ := app.FindCollectionByNameOrId("users")
	inst := core.NewBaseCollection("instances")
	inst.Fields.Add(&core.TextField{Name: "subdomain"}, &core.BoolField{Name: "power"}, &core.TextField{Name: "version"},
		&core.JSONField{Name: "secrets"}, &core.TextField{Name: "cname"}, &core.TextField{Name: "status"},
		&core.TextField{Name: "suspension"}, &core.TextField{Name: "duplicateStatus"}, &core.JSONField{Name: "webhooks"},
		&core.BoolField{Name: "dev"}, &core.BoolField{Name: "autoVacuum"})
	if err := app.Save(inst); err != nil {
		t.Fatal(err)
	}
	if err := app.Save(ownersCollection(t, app, inst.Id, users.Id)); err != nil {
		t.Fatal(err)
	}
	rule := "instance_owners_via_instance.user ?= @request.auth.id"
	inst.ListRule, inst.ViewRule = &rule, &rule
	if err := app.Save(inst); err != nil {
		t.Fatal(err)
	}
	h := &mcpHarness{t: t, app: app}
	mk := func(email string) *core.Record {
		u := core.NewRecord(users)
		u.SetEmail(email)
		u.SetPassword("password123")
		if err := app.Save(u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	h.a, h.b = mk("a@example.com"), mk("b@example.com")
	for i, uid := range []string{h.a.Id, h.a.Id, h.b.Id} {
		id := saveInstance(t, app, uid, false)
		rec, _ := app.FindRecordById("instances", id)
		rec.Set("subdomain", []string{"alpha", "beta", "gamma"}[i])
		rec.Set("power", true)
		rec.Set("secrets", map[string]string{"API_KEY": "s3cret-value"})
		if err := app.Save(rec); err != nil {
			t.Fatal(err)
		}
		h.ids = append(h.ids, id)
	}

	r, err := apis.NewRouter(app)
	if err != nil {
		t.Fatal(err)
	}
	ev := &core.ServeEvent{App: app, Router: r}
	if err := app.OnServe().Trigger(ev, func(e *core.ServeEvent) error {
		registerInstanceRoutes(e)
		registerSignupRoutes(e)
		guardInstanceValues(e)
		mux, err := e.Router.BuildMux()
		h.handler = mux
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *mcpHarness) jwt(rec *core.Record) string {
	tok, err := rec.NewAuthToken()
	if err != nil {
		h.t.Fatal(err)
	}
	return tok
}

func (h *mcpHarness) superuser() string {
	su, err := h.app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	if err != nil {
		h.t.Fatal(err)
	}
	return h.jwt(su)
}

func (h *mcpHarness) rpc(token, method string, params any) map[string]any {
	h.t.Helper()
	b, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(string(b)))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.handler.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		h.t.Fatalf("%s: HTTP %d %s", method, w.Code, w.Body.String())
	}
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	res, ok := out["result"].(map[string]any)
	if !ok {
		h.t.Fatalf("%s: no result: %s", method, w.Body.String())
	}
	return res
}

func (h *mcpHarness) tools(token string) []string {
	var names []string
	for _, t := range h.rpc(token, "tools/list", nil)["tools"].([]any) {
		names = append(names, t.(map[string]any)["name"].(string))
	}
	return names
}

// call runs a tool; it returns the structured result (or the error text) and whether it failed.
func (h *mcpHarness) call(token, tool string, args map[string]any) (map[string]any, string, bool) {
	h.t.Helper()
	res := h.rpc(token, "tools/call", map[string]any{"name": tool, "arguments": args})
	text := ""
	if c, ok := res["content"].([]any); ok && len(c) > 0 {
		text, _ = c[0].(map[string]any)["text"].(string)
	}
	sc, _ := res["structuredContent"].(map[string]any)
	return sc, text, res["isError"] == true
}

func has(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func TestMothershipMCPToolLists(t *testing.T) {
	h := newMCPHarness(t)
	user := h.tools(h.jwt(h.a))
	for _, want := range []string{"pockethost_list_instances", "pockethost_get_instance", "pockethost_create_instance",
		"pockethost_set_power", "pockethost_delete_instance", "pockethost_get_account"} {
		if !has(user, want) {
			t.Errorf("user doesn't see %s: %v", want, user)
		}
	}
	// owners don't choose or change PocketBase versions
	for _, gone := range []string{"pockethost_list_versions", "pockethost_set_version"} {
		if has(user, gone) {
			t.Errorf("user sees %s", gone)
		}
	}
	// listed unless certain to be refused: record tools for everyone, superuser-only groups for superusers only
	for _, want := range []string{"pb_list_records", "pb_get_record", "pb_create_record", "pb_update_record", "pb_delete_record"} {
		if !has(user, want) {
			t.Errorf("user doesn't see %s", want)
		}
	}
	for _, hidden := range []string{"pb_run_sql", "pb_list_collections", "pb_get_settings"} {
		if has(user, hidden) {
			t.Errorf("user sees superuser-only %s", hidden)
		}
	}
	su := h.tools(h.superuser())
	// the account and instance write routes refuse superusers; records reads don't
	for _, hidden := range []string{"pockethost_get_account", "pockethost_create_instance", "pockethost_delete_instance",
		"pockethost_set_power", "pockethost_get_trusted_ips"} {
		if has(su, hidden) {
			t.Errorf("superuser sees %s, which refuses superusers", hidden)
		}
	}
	for _, want := range []string{"pockethost_list_instances", "pockethost_get_instance",
		"pb_create_record", "pb_update_record", "pb_run_sql", "pb_list_collections"} {
		if !has(su, want) {
			t.Errorf("superuser doesn't see %s", want)
		}
	}
}

// A superuser creates and edits records in a superuser-only collection (as _bulkmail_campaigns is) through the pb_*
// tools, as in the admin UI; a user's same call is refused by the collection's rules.
func TestMothershipMCPRecordToolsFollowRules(t *testing.T) {
	h := newMCPHarness(t)
	camp := core.NewBaseCollection("_test_campaigns") // nil rules: superusers only
	camp.Fields.Add(&core.TextField{Name: "subject"}, &core.TextField{Name: "status"})
	must(t, h.app.Save(camp))

	su := h.superuser()
	sc, text, failed := h.call(su, "pb_create_record", map[string]any{"collection": "_test_campaigns",
		"data": map[string]any{"subject": "Hacker plan sunset", "status": "draft"}})
	if failed {
		t.Fatalf("superuser create: %s", text)
	}
	id, _ := sc["id"].(string)
	if id == "" {
		t.Fatalf("no id: %v %s", sc, text)
	}
	if _, text, failed := h.call(su, "pb_update_record", map[string]any{"collection": "_test_campaigns", "id": id,
		"data": map[string]any{"subject": "Hacker plan sunset (v2)"}}); failed {
		t.Fatalf("superuser update: %s", text)
	}
	rec, err := h.app.FindRecordById("_test_campaigns", id)
	must(t, err)
	if rec.GetString("subject") != "Hacker plan sunset (v2)" {
		t.Errorf("subject = %q", rec.GetString("subject"))
	}

	a := h.jwt(h.a)
	if _, text, failed := h.call(a, "pb_create_record", map[string]any{"collection": "_test_campaigns",
		"data": map[string]any{"subject": "x"}}); !failed {
		t.Errorf("user created a superuser-only record: %s", text)
	}
	if _, text, failed := h.call(a, "pb_get_record", map[string]any{"collection": "_test_campaigns", "id": id}); !failed {
		t.Errorf("user read a superuser-only record: %s", text)
	}
	// a user reads their own instances through the stock tools, never another user's
	if _, text, failed := h.call(a, "pb_get_record", map[string]any{"collection": "instances", "id": h.ids[0]}); failed {
		t.Errorf("user can't read own instance: %s", text)
	}
	if _, text, failed := h.call(a, "pb_get_record", map[string]any{"collection": "instances", "id": h.ids[2]}); !failed {
		t.Errorf("user read another user's instance: %s", text)
	}
}

func TestMothershipMCPInstanceTools(t *testing.T) {
	h := newMCPHarness(t)
	a, b, su := h.jwt(h.a), h.jwt(h.b), h.superuser()

	// list: each user sees their own, with addresses
	sc, text, failed := h.call(a, "pockethost_list_instances", nil)
	if failed || sc["totalItems"].(float64) != 2 {
		t.Fatalf("owner list: %v %s", sc, text)
	}
	if first := sc["items"].([]any)[0].(map[string]any); first["url"] != "https://alpha.pockethost.io" || first["subdomain"] != "alpha" {
		t.Errorf("list item: %v", first)
	}
	if sc, _, _ = h.call(b, "pockethost_list_instances", nil); sc["totalItems"].(float64) != 1 {
		t.Errorf("other user's list: %v", sc)
	}
	if sc, _, _ = h.call(a, "pockethost_list_instances", map[string]any{"search": "bet"}); sc["totalItems"].(float64) != 1 {
		t.Errorf("search: %v", sc)
	}

	// get: secret names, never values; another user's instance is not found
	sc, text, failed = h.call(a, "pockethost_get_instance", map[string]any{"id": h.ids[0]})
	if failed {
		t.Fatalf("owner get: %s", text)
	}
	if raw, _ := json.Marshal(sc); strings.Contains(string(raw), "s3cret-value") || !strings.Contains(string(raw), `"secret_names":["API_KEY"]`) {
		t.Errorf("get shows secrets: %s", raw)
	}
	if _, text, failed = h.call(b, "pockethost_get_instance", map[string]any{"id": h.ids[0]}); !failed || !strings.Contains(text, "404") {
		t.Errorf("other user got the instance: %s", text)
	}

	// power: the owner may, another user and a superuser may not
	if _, text, failed = h.call(b, "pockethost_set_power", map[string]any{"id": h.ids[0], "power": false}); !failed || !strings.Contains(text, "not found") {
		t.Errorf("other user powered it: %s", text)
	}
	if _, text, failed = h.call(su, "pockethost_set_power", map[string]any{"id": h.ids[0], "power": false}); !failed || !strings.Contains(text, "Only PocketHost users") {
		t.Errorf("superuser powered it: %s", text)
	}
	if sc, text, failed = h.call(a, "pockethost_set_power", map[string]any{"id": h.ids[0], "power": false}); failed || sc["power"] != false {
		t.Errorf("owner power off: %v %s", sc, text)
	}

	// secrets: set one, the value isn't echoed
	sc, text, failed = h.call(a, "pockethost_set_secret", map[string]any{"id": h.ids[0], "name": "OTHER", "value": "v2"})
	if raw, _ := json.Marshal(sc); failed || strings.Contains(string(raw), "v2") || !strings.Contains(string(raw), `"secret_names":["API_KEY","OTHER"]`) {
		t.Errorf("set secret: %s %s", raw, text)
	}

	// delete needs the subdomain typed out; another user can't get that far
	if _, text, failed = h.call(a, "pockethost_delete_instance", map[string]any{"id": h.ids[0], "confirm": "beta"}); !failed || !strings.Contains(text, `must be its subdomain, "alpha"`) {
		t.Errorf("delete with the wrong confirm: %s", text)
	}
	if _, text, failed = h.call(b, "pockethost_delete_instance", map[string]any{"id": h.ids[0], "confirm": "alpha"}); !failed || !strings.Contains(text, "404") {
		t.Errorf("other user's delete: %s", text)
	}
	if _, err := h.app.FindRecordById("instances", h.ids[0]); err != nil {
		t.Errorf("instance gone: %v", err)
	}
}

func TestMothershipMCPAccountTools(t *testing.T) {
	h := newMCPHarness(t)
	sc, text, failed := h.call(h.jwt(h.a), "pockethost_get_account", nil)
	if failed || sc["email"] != "a@example.com" || sc["instance_count"].(float64) != 2 {
		t.Errorf("account: %v %s", sc, text)
	}
	if raw, _ := json.Marshal(sc); strings.Contains(string(raw), "tokenKey") || strings.Contains(string(raw), "password") {
		t.Errorf("account leaks credentials: %s", raw)
	}
}

// A connection limited on the consent page: its token is bound to /mcp with scopes, and tool calls are held to them.
func TestMothershipMCPScopedConnection(t *testing.T) {
	h := newMCPHarness(t)
	tk := apitokens.For(h.app)
	conn := func(scopes ...string) string {
		s, _, err := tk.Create(h.a, apitokens.CreateOptions{Scopes: scopes, Audience: "http://example.com/mcp"})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}

	read := conn("instances:read")
	names := h.tools(read)
	if !has(names, "pockethost_list_instances") || has(names, "pockethost_set_power") || has(names, "pockethost_get_account") {
		t.Errorf("read-only connection lists: %v", names)
	}
	if _, text, failed := h.call(read, "pockethost_set_power", map[string]any{"id": h.ids[0], "power": false}); !failed {
		t.Errorf("read-only connection powered an instance: %s", text)
	}

	one := conn("instances=" + h.ids[1])
	if sc, text, _ := h.call(one, "pockethost_list_instances", nil); sc["totalItems"] != float64(1) {
		t.Errorf("one-instance connection lists: %v %s", sc, text)
	}
	if _, text, failed := h.call(one, "pockethost_set_power", map[string]any{"id": h.ids[0], "power": false}); !failed {
		t.Errorf("one-instance connection changed another instance: %s", text)
	}
	if sc, text, failed := h.call(one, "pockethost_set_power", map[string]any{"id": h.ids[1], "power": false}); failed || sc["power"] != false {
		t.Errorf("one-instance connection on its instance: %v %s", sc, text)
	}

	full := conn() // Full access
	if sc, text, failed := h.call(full, "pockethost_get_account", nil); failed || sc["email"] != "a@example.com" {
		t.Errorf("full-access connection: %v %s", sc, text)
	}
}
