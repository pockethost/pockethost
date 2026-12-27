package platform

import (
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestCounts(t *testing.T) {
	app, err := tests.NewTestApp()
	must(t, err)
	defer app.Cleanup()
	col := core.NewBaseCollection("instances")
	col.Fields.Add(&core.TextField{Name: "status"})
	must(t, app.Save(col))
	for name, verified := range map[string]string{"verified_users": "1", "unverified_users": "0"} {
		v := core.NewViewCollection(name)
		v.ViewQuery = "SELECT id FROM users WHERE verified = " + verified
		must(t, app.Save(v))
	}
	x := New()
	must(t, x.Register(app, nil))
	a := core.NewRecord(col)
	a.Set("status", "idle")
	must(t, app.Save(a))

	before, err := x.Recount(app)
	must(t, err)
	if before.StatusCounts["idle"] != 1 {
		t.Fatalf("counted %+v", before)
	}
	a, _ = app.FindRecordById("instances", a.Id)
	a.Set("status", "running")
	must(t, app.Save(a))
	users, _ := app.FindCollectionByNameOrId("users")
	u := core.NewRecord(users)
	u.SetEmail("new@example.com")
	u.SetPassword("password123")
	must(t, app.Save(u))
	if x.counts.StatusCounts["idle"] != 0 || x.counts.StatusCounts["running"] != 1 || x.counts.TotalUsers != before.TotalUsers+1 || x.counts.UnverifiedUsers != before.UnverifiedUsers+1 {
		t.Errorf("after changes: %+v, before: %+v", x.counts, before)
	}
	after, err := x.Recount(app)
	must(t, err)
	if after.StatusCounts["running"] != 1 || after.TotalUsers != before.TotalUsers+1 {
		t.Errorf("counted again: %+v", after)
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
