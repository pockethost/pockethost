package main

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func dpaTestRecords() (*core.Record, *core.Record) {
	c := core.NewBaseCollection("dpa_acceptances")
	for _, n := range []string{"user", "version", "name", "company", "email", "ip", "user_agent"} {
		c.Fields.Add(&core.TextField{Name: n})
	}
	users := core.NewAuthCollection("users")
	auth := core.NewRecord(users)
	auth.Id = "user00000000001"
	auth.SetEmail("owner@example.com")
	return core.NewRecord(c), auth
}

func TestPrepareDPAAcceptance(t *testing.T) {
	r, auth := dpaTestRecords()
	r.Set("version", dpaVersion)
	r.Set("name", "  Ada Lovelace ")
	r.Set("company", " Analytical Engines Ltd ")
	r.Set("user", "someone-else")   // ignored: the signer is the signed-in user
	r.Set("email", "x@example.com") // ignored
	r.Set("ip", "1.2.3.4")          // ignored
	if err := prepareDPAAcceptance(r, auth, "203.0.113.7", strings.Repeat("a", 600)); err != nil {
		t.Fatal(err)
	}
	for field, want := range map[string]string{
		"user": auth.Id, "email": "owner@example.com", "ip": "203.0.113.7",
		"name": "Ada Lovelace", "company": "Analytical Engines Ltd",
	} {
		if got := r.GetString(field); got != want {
			t.Errorf("%s = %q, want %q", field, got, want)
		}
	}
	if n := len(r.GetString("user_agent")); n != 500 {
		t.Errorf("user_agent length %d, want 500", n)
	}
}

func TestPrepareDPAAcceptanceRejects(t *testing.T) {
	for name, c := range map[string]struct{ version, name, want string }{
		"old version": {"0", "Ada", "out of date"},
		"no version":  {"", "Ada", "out of date"},
		"no name":     {dpaVersion, "   ", "full name"},
	} {
		r, auth := dpaTestRecords()
		r.Set("version", c.version)
		r.Set("name", c.name)
		if err := prepareDPAAcceptance(r, auth, "", ""); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}

// TestDPAAcceptAPI runs the records API against a dpa_acceptances collection with the same rules as the migration
// (1796300000_dpa_acceptances.js): users create their own rows, see only theirs, and can't change or delete them.
func TestDPAAcceptAPI(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(app.Cleanup)
	registerDPAHooks(app)
	users, err := app.FindCollectionByNameOrId("users")
	if err != nil {
		t.Fatal(err)
	}
	c := core.NewBaseCollection("dpa_acceptances")
	c.Fields.Add(&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, Required: true, CascadeDelete: true})
	for _, n := range []string{"version", "name", "company", "email", "ip", "user_agent"} {
		c.Fields.Add(&core.TextField{Name: n})
	}
	c.Fields.Add(&core.AutodateField{Name: "created", OnCreate: true})
	own, create := "user = @request.auth.id", `@request.auth.id != "" && @request.auth.collectionName = "users"`
	c.ListRule, c.ViewRule, c.CreateRule = &own, &own, &create
	if err := app.Save(c); err != nil {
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
	ja, _ := a.NewAuthToken()
	jb, _ := b.NewAuthToken()
	// one existing row of a's, for the update/delete/list cases
	row := core.NewRecord(c)
	row.Set("user", a.Id)
	row.Set("version", dpaVersion)
	row.Set("name", "Ada")
	if err := app.Save(row); err != nil {
		t.Fatal(err)
	}

	base := "/api/collections/dpa_acceptances/records"
	factory := func(testing.TB) *tests.TestApp { return app }
	body := func(s string) *strings.Reader { return strings.NewReader(s) }
	for _, s := range []tests.ApiScenario{
		{Name: "accept", Method: "POST", URL: base, Headers: map[string]string{"Authorization": ja, "User-Agent": "probe/1"},
			Body:           body(`{"version":"` + dpaVersion + `","name":" Ada Lovelace ","company":"AE","user":"` + b.Id + `","email":"x@y.z","ip":"9.9.9.9"}`),
			ExpectedStatus: 200, ExpectedContent: []string{`"user":"` + a.Id + `"`, `"email":"a@example.com"`, `"name":"Ada Lovelace"`, `"user_agent":"probe/1"`},
			NotExpectedContent: []string{"9.9.9.9", "x@y.z"}},
		{Name: "old version", Method: "POST", URL: base, Headers: map[string]string{"Authorization": ja},
			Body: body(`{"version":"0","name":"Ada"}`), ExpectedStatus: 400, ExpectedContent: []string{"out of date"}},
		{Name: "signed out", Method: "POST", URL: base, Body: body(`{"version":"` + dpaVersion + `","name":"Ada"}`),
			ExpectedStatus: 400, ExpectedContent: []string{"Failed to create record"}},
		{Name: "no update", Method: "PATCH", URL: base + "/" + row.Id, Headers: map[string]string{"Authorization": ja},
			Body: body(`{"name":"Eve"}`), ExpectedStatus: 403, ExpectedContent: []string{"Only superusers"}},
		{Name: "no delete", Method: "DELETE", URL: base + "/" + row.Id, Headers: map[string]string{"Authorization": ja},
			ExpectedStatus: 403, ExpectedContent: []string{"Only superusers"}},
		{Name: "others can't see it", Method: "GET", URL: base, Headers: map[string]string{"Authorization": jb},
			ExpectedStatus: 200, ExpectedContent: []string{`"totalItems":0`}},
	} {
		s.TestAppFactory = factory
		s.DisableTestAppCleanup = true
		s.Test(t)
	}
}
