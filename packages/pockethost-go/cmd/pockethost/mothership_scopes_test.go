package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	apitokens "pocketone.dev/ext/api-tokens"
	"pocketone.dev/ext/extkit"
	"pocketone.dev/ext/kv"
	oauthserver "pocketone.dev/ext/oauth-server"
	"pocketone.dev/ext/scopes"
)

func TestScopeMatchers(t *testing.T) {
	req := func(m, p string) *core.RequestEvent {
		e := &core.RequestEvent{}
		e.Request = httptest.NewRequest(m, p, nil)
		return e
	}
	for _, c := range []struct {
		m, p              string
		read, write, acct bool
	}{
		{"GET", "/api/collections/instances/records", true, true, false},
		{"GET", "/api/collections/instances/records/abc", true, true, false},
		{"PATCH", "/api/collections/instances/records/abc", false, false, false},
		{"GET", "/api/versions", false, false, false},
		{"GET", "/api/signup", true, true, false},
		{"POST", "/api/signup", false, false, false},
		{"POST", "/api/instance", false, true, false},
		{"PUT", "/api/instance/abc", false, true, false},
		{"POST", "/api/instance/abc/duplicate", false, true, false},
		{"DELETE", "/api/instance/abc", false, true, false},
		{"POST", "/api/instances/runtime/reset", false, false, false},
		{"POST", "/api/mail", false, false, false},
		{"GET", "/api/collections/users/records/u1", false, false, true},
		{"PATCH", "/api/collections/users/records/u1", false, false, false},
		{"DELETE", "/api/collections/ssh_keys/records/k1", false, false, true},
		{"POST", "/api/collections/ssh_keys/records", false, false, false},
		{"GET", "/api/_c/api-tokens/v1", false, false, true},
		{"DELETE", "/api/_c/api-tokens/v1/t1", false, false, true},
		{"POST", "/api/_c/api-tokens/v1", false, false, false},
		{"POST", "/api/_c/api-tokens/v1/revoke-all", false, false, false},
		{"PATCH", "/api/user/trusted-ips", false, false, true},
		{"GET", "/api/collections/_billing_items/records", false, false, false},
	} {
		e := req(c.m, c.p)
		if got := matchInstancesRead(e); got != c.read {
			t.Errorf("instances:read %s %s = %v", c.m, c.p, got)
		}
		if got := matchInstances(e); got != c.write {
			t.Errorf("instances %s %s = %v", c.m, c.p, got)
		}
		if got := matchAccount(e); got != c.acct {
			t.Errorf("account %s %s = %v", c.m, c.p, got)
		}
	}
	for aud, want := range map[string]bool{
		"https://pockethost-central.pockethost.io/mcp": true, "https://x.test/mcp/": true,
		"https://x.test/mcpx": false, "https://x.test/api": false, "": false, "/mcp": false,
	} {
		if mcpAudience(aud) != want {
			t.Errorf("mcpAudience(%q) != %v", aud, want)
		}
	}
}

// scopesApp is a test app with the mothership's tokens, an instances collection anyone may read (so the records
// guard's narrowing shows), two users with an instance each, and a probe route under /api/instance/ that runs
// instanceCaller.
func scopesApp(t *testing.T) (*tests.TestApp, *apitokens.Tokens, *core.Record, *core.Record, []string) {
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
	tk := registerTokens(app)
	if err := apitokens.EnsureSchema(app); err != nil {
		t.Fatal(err)
	}
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	inst := core.NewBaseCollection("instances")
	inst.ListRule, inst.ViewRule = new(string), new(string)
	if err := app.Save(inst); err != nil {
		t.Fatal(err)
	}
	if err := app.Save(ownersCollection(t, app, inst.Id, users.Id)); err != nil {
		t.Fatal(err)
	}
	mk := func(email string) *core.Record {
		u := core.NewRecord(users)
		u.SetEmail(email)
		u.SetPassword("password123")
		if err := app.Save(u); err != nil {
			t.Fatal(err)
		}
		return u
	}
	a, b := mk("a@example.com"), mk("b@example.com")
	ids := []string{saveInstance(t, app, a.Id, false), saveInstance(t, app, a.Id, false), saveInstance(t, app, b.Id, false)}
	app.OnServe().BindFunc(func(se *core.ServeEvent) error {
		se.Router.GET("/api/instance/{id}/probe", func(re *core.RequestEvent) error {
			id := re.Request.PathValue("id")
			if id == "new" {
				id = ""
			}
			uid, err := instanceCaller(re, id)
			if err != nil {
				return err
			}
			if id != "" {
				if _, err := ownedInstance(re.App, uid, id); err != nil {
					return err
				}
			}
			return re.String(http.StatusOK, "ok "+uid)
		})
		guardInstanceValues(se)
		return se.Next()
	})
	return app, tk, a, b, ids
}

func TestMothershipScopes(t *testing.T) {
	app, tk, a, b, ids := scopesApp(t)
	tok := func(owner *core.Record, opts apitokens.CreateOptions) string {
		t.Helper()
		s, _, err := tk.Create(owner, opts)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	h := func(s string) map[string]string { return map[string]string{"Authorization": "Bearer " + s} }

	// a token with no scopes: only as an MCP connection
	if _, _, err := tk.Create(a, apitokens.CreateOptions{}); err == nil || !strings.Contains(err.Error(), "choose what the token may do") {
		t.Errorf("scopeless token: %v", err)
	}
	full := tok(a, apitokens.CreateOptions{Audience: "https://pockethost-central.pockethost.io/mcp"})
	su, err := app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := tk.Create(su, apitokens.CreateOptions{Audience: "https://pockethost-central.pockethost.io/mcp"}); err != nil {
		t.Errorf("superuser MCP token: %v", err)
	}
	if _, _, err := tk.Create(a, apitokens.CreateOptions{Scopes: []string{"instances=" + ids[2]}}); err == nil {
		t.Error("a token for another user's instance was made")
	}

	write := tok(a, apitokens.CreateOptions{Scopes: []string{"instances"}})
	read := tok(a, apitokens.CreateOptions{Scopes: []string{"instances:read"}})
	one := tok(a, apitokens.CreateOptions{Scopes: []string{"instances=" + ids[0]}})
	acct := tok(a, apitokens.CreateOptions{Scopes: []string{"account"}})
	other := tok(b, apitokens.CreateOptions{Scopes: []string{"instances"}})
	jwt, _ := a.NewAuthToken()
	suJWT, _ := su.NewAuthToken()

	probe := func(id string) string { return "/api/instance/" + id + "/probe" }
	list := "/api/collections/instances/records"
	factory := func(testing.TB) *tests.TestApp { return app }
	for _, s := range []tests.ApiScenario{
		// instance routes: the owner's session, an instances token, one limited to one instance
		{Name: "session acts on own instance", Method: "GET", URL: probe(ids[1]), Headers: h(jwt), ExpectedStatus: 200, ExpectedContent: []string{"ok " + a.Id}},
		{Name: "instances token acts", Method: "GET", URL: probe(ids[1]), Headers: h(write), ExpectedStatus: 200, ExpectedContent: []string{"ok " + a.Id}},
		{Name: "instances token creates", Method: "GET", URL: probe("new"), Headers: h(write), ExpectedStatus: 200, ExpectedContent: []string{"ok"}},
		{Name: "MCP full access acts", Method: "GET", URL: probe(ids[1]), Headers: h(full), ExpectedStatus: 403, ExpectedContent: []string{"bound to another resource"}},
		{Name: "read token can't reach the write routes", Method: "GET", URL: probe(ids[1]), Headers: h(read), ExpectedStatus: 403, ExpectedContent: []string{"scopes (instances:read)"}},
		{Name: "account token can't reach instances", Method: "GET", URL: probe(ids[1]), Headers: h(acct), ExpectedStatus: 403, ExpectedContent: []string{"scopes (account)"}},
		{Name: "one-instance token: its instance", Method: "GET", URL: probe(ids[0]), Headers: h(one), ExpectedStatus: 200, ExpectedContent: []string{"ok " + a.Id}},
		{Name: "one-instance token: the other", Method: "GET", URL: probe(ids[1]), Headers: h(one), ExpectedStatus: 404, ExpectedContent: []string{"Instance not found"}},
		{Name: "one-instance token can't create", Method: "GET", URL: probe("new"), Headers: h(one), ExpectedStatus: 403, ExpectedContent: []string{"can't create"}},
		{Name: "another user's instance", Method: "GET", URL: probe(ids[0]), Headers: h(other), ExpectedStatus: 404, ExpectedContent: []string{"Instance not found"}},
		{Name: "superuser owns no instances", Method: "GET", URL: probe(ids[0]), Headers: h(suJWT), ExpectedStatus: 403, ExpectedContent: []string{"Only PocketHost users"}},
		// the OAuth server is on: MCP clients find it and the scopes users can pick
		{Name: "OAuth metadata", Method: "GET", URL: "/.well-known/oauth-authorization-server", ExpectedStatus: 200,
			ExpectedContent: []string{`"authorization_endpoint"`, `"account"`, `"instances:read"`}},
		// records API: a limited token sees only its instances
		{Name: "list with full rights", Method: "GET", URL: list, Headers: h(write), ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":3`}},
		{Name: "list narrowed to one", Method: "GET", URL: list, Headers: h(one), ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":1`, ids[0]}, NotExpectedContent: []string{ids[1]}},
		{Name: "list narrowed keeps the caller's filter", Method: "GET", URL: list + "?filter=" + "id%3D'" + ids[1] + "'", Headers: h(one), ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":0`}},
		{Name: "view narrowed: own", Method: "GET", URL: list + "/" + ids[0], Headers: h(one), ExpectedStatus: 200, ExpectedContent: []string{ids[0]}},
		{Name: "view narrowed: other", Method: "GET", URL: list + "/" + ids[1], Headers: h(one), ExpectedStatus: 404, ExpectedContent: []string{"wasn't found"}},
		{Name: "account token can't list instances", Method: "GET", URL: list, Headers: h(acct), ExpectedStatus: 403, ExpectedContent: []string{"scopes (account)"}},
	} {
		s.TestAppFactory = factory
		s.DisableTestAppCleanup = true
		s.Test(t)
	}
}

func TestScopeValues(t *testing.T) {
	account := func() *core.RequestEvent {
		e := &core.RequestEvent{}
		e.Auth = core.NewRecord(core.NewAuthCollection("users"))
		return e
	}
	if _, all := scopeValues(&core.RequestEvent{}, "instances"); all {
		t.Error("signed out: every instance")
	}
	if _, all := scopeValues(account(), "instances"); !all {
		t.Error("a dashboard session is limited")
	}
	for _, c := range []struct {
		limit []string
		vals  string
		all   bool
	}{
		{nil, "", false}, {[]string{"account"}, "", false}, {[]string{"instances:read"}, "", false},
		{[]string{"instances"}, "", true}, {[]string{"instances=a", "instances=b", "account"}, "a,b", false},
	} {
		e := account()
		extkit.LimitAuth(e.Auth, c.limit)
		if vals, all := scopeValues(e, "instances"); all != c.all || strings.Join(vals, ",") != c.vals {
			t.Errorf("limited to %v: %v, all %v", c.limit, vals, all)
		}
	}
}
