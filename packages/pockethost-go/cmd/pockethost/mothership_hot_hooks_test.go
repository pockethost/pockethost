package main

import (
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestSelectableVersionError(t *testing.T) {
	all := []string{"0.22.*", "0.23.*", "0.40.*", "p1:0.0.*"}
	for _, c := range []struct{ v, want string }{
		{"0.40.*", ""},
		{"p1:0.0.*", ""},
		{"", "required"},
		{"0.22.*", "no longer supported"},
		{"0.24.*", "Invalid version"},
		{"p1:0.1.*", "is not offered"},
	} {
		got := selectableVersionError(c.v, all)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.v, got, c.want)
		}
	}
	if got := selectableVersionError("0.24.*", nil); got != "" {
		t.Errorf("an empty list allows any selectable version, got %q", got)
	}
	if got := selectableVersionError("0.22.*", nil); !strings.Contains(got, "no longer supported") {
		t.Errorf("got %q", got)
	}
}

func TestInterpolate(t *testing.T) {
	got := interpolate("Hi {$Name}, {$missing} {$zero}{$empty}!", map[string]any{"name": "Ann", "zero": 0.0, "empty": ""})
	if want := "Hi Ann, {$missing} !"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// hotApp is a bare app with the fields and collections the ported hooks read and write.
func hotApp(t *testing.T) core.App {
	t.Helper()
	app := core.NewBaseApp(core.BaseAppConfig{DataDir: t.TempDir()})
	if err := app.Bootstrap(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { app.ResetBootstrapState() })

	users, _ := app.FindCollectionByNameOrId("users")
	users.Fields.Add(&core.NumberField{Name: "bonus_instances"}, &core.BoolField{Name: "unsubscribe"})
	must(t, app.Save(users))

	inst := core.NewBaseCollection("instances")
	inst.Fields.Add(&core.TextField{Name: "cname"}, &core.TextField{Name: "version"}, &core.TextField{Name: "status"},
		&core.TextField{Name: "edge"}, &core.BoolField{Name: "autoVacuum"})
	must(t, app.Save(inst))

	grants := core.NewBaseCollection("bonus_grants")
	grants.Fields.Add(&core.RelationField{Name: "user", CollectionId: users.Id, MaxSelect: 1, CascadeDelete: true},
		&core.NumberField{Name: "amount"})
	must(t, app.Save(grants))

	sup := core.NewBaseCollection(bulkmailSuppressions)
	sup.Fields.Add(&core.TextField{Name: "email"}, &core.TextField{Name: "reason"}, &core.TextField{Name: "source"},
		&core.TextField{Name: "campaign"})
	must(t, app.Save(sup))

	settings := core.NewBaseCollection("settings")
	settings.Fields.Add(&core.TextField{Name: "name"}, &core.TextField{Name: "value"})
	must(t, app.Save(settings))
	s := core.NewRecord(settings)
	s.Set("name", "pocketbase_versions")
	s.Set("value", `{"versions":[{"range":"0.22.*","patch":"0.22.9"},{"range":"0.40.*","patch":"0.40.1"}]}`)
	must(t, app.Save(s))

	registerInstanceRules(app)
	registerUserHooks(app)
	return app
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func newUser(t *testing.T, app core.App, email string) *core.Record {
	t.Helper()
	col, _ := app.FindCollectionByNameOrId("users")
	u := core.NewRecord(col)
	u.SetEmail(email)
	u.SetPassword("password123")
	must(t, app.Save(u))
	return u
}

func TestInstanceRules(t *testing.T) {
	app := hotApp(t)
	col, _ := app.FindCollectionByNameOrId("instances")

	bad := core.NewRecord(col)
	bad.Set("version", "0.22.*")
	if err := app.Save(bad); err == nil || !strings.Contains(err.Error(), "no longer supported") {
		t.Fatalf("a 0.22 instance: %v", err)
	}

	a := core.NewRecord(col)
	a.Set("version", "0.40.*")
	must(t, app.Save(a))
	if !a.GetBool("autoVacuum") {
		t.Error("new instances vacuum automatically")
	}
	a.Set("cname", "app.example.com")
	must(t, app.Save(a))

	b := core.NewRecord(col)
	b.Set("version", "0.40.*")
	must(t, app.Save(b))
	b.Set("cname", "App.example.com")
	if err := app.Save(b); err == nil || !strings.Contains(err.Error(), "lowercase") {
		t.Errorf("mixed case: %v", err)
	}
	b.Set("cname", "app.example.com")
	if err := app.Save(b); err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Errorf("taken: %v", err)
	}
	b.Set("cname", "")
	b.Set("version", "0.22.*")
	if err := app.Save(b); err == nil {
		t.Error("a version change to 0.22")
	}
	// legacy instances keep saving when their version doesn't change
	_, err := app.DB().NewQuery("UPDATE instances SET version = '0.22.*' WHERE id = {:id}").Bind(map[string]any{"id": b.Id}).Execute()
	must(t, err)
	b, _ = app.FindRecordById("instances", b.Id)
	b.Set("status", "idle")
	must(t, app.Save(b))
}

func TestBonusGrants(t *testing.T) {
	app := hotApp(t)
	u := newUser(t, app, "a@example.com")
	v := newUser(t, app, "b@example.com")
	col, _ := app.FindCollectionByNameOrId("bonus_grants")
	g := core.NewRecord(col)
	g.Set("user", u.Id)
	g.Set("amount", 3)
	must(t, app.Save(g))
	bonus := func(id string) int {
		r, _ := app.FindRecordById("users", id)
		return r.GetInt("bonus_instances")
	}
	if n := bonus(u.Id); n != 3 {
		t.Fatalf("after a grant: %d", n)
	}
	g, _ = app.FindRecordById("bonus_grants", g.Id) // as loaded, so Original() is the stored row
	g.Set("user", v.Id)
	must(t, app.Save(g))
	if bonus(u.Id) != 0 || bonus(v.Id) != 3 {
		t.Fatalf("a moved grant: %d, %d", bonus(u.Id), bonus(v.Id))
	}
	must(t, app.Delete(g))
	if n := bonus(v.Id); n != 0 {
		t.Fatalf("after delete: %d", n)
	}
}

func TestUnsubscribeSync(t *testing.T) {
	app := hotApp(t)
	u := newUser(t, app, "Mixed@Example.com")
	u.Set("unsubscribe", true)
	must(t, app.Save(u))
	s, err := app.FindFirstRecordByData(bulkmailSuppressions, "email", "mixed@example.com")
	if err != nil {
		t.Fatal("unsubscribing adds a suppression")
	}
	must(t, app.Delete(s))
	u, _ = app.FindRecordById("users", u.Id)
	if u.GetBool("unsubscribe") {
		t.Fatal("removing the suppression resubscribes the user")
	}
	if _, err := app.FindFirstRecordByData(bulkmailSuppressions, "email", "mixed@example.com"); err == nil {
		t.Fatal("the two hooks settle without re-adding the suppression")
	}
}

func TestLiveStatsCounts(t *testing.T) {
	app := hotApp(t)
	l := registerLiveStats(app)
	col, _ := app.FindCollectionByNameOrId("instances")
	a := core.NewRecord(col)
	a.Set("version", "0.40.*")
	a.Set("status", "idle")
	must(t, app.Save(a))

	// views the recount reads
	for _, name := range []string{"verified_users", "unverified_users"} {
		v := core.NewViewCollection(name)
		v.ViewQuery = "SELECT id FROM users WHERE verified = " + map[string]string{"verified_users": "1", "unverified_users": "0"}[name]
		must(t, app.Save(v))
	}
	p, err := countLivePlatform(app)
	must(t, err)
	l.platform = p
	if p.StatusCounts["idle"] != 1 {
		t.Fatalf("counted %v", p.StatusCounts)
	}
	a, _ = app.FindRecordById("instances", a.Id)
	a.Set("status", "running")
	must(t, app.Save(a))
	newUser(t, app, "c@example.com")
	if l.platform.StatusCounts["idle"] != 0 || l.platform.StatusCounts["running"] != 1 || l.platform.TotalUsers != 1 || l.platform.UnverifiedUsers != 1 {
		t.Fatalf("after changes: %+v", l.platform)
	}
}
