package main

import (
	"testing"

	"pocketone.dev/ext/bulkmail"
)

func TestMailFeedbackSuspendsAccount(t *testing.T) {
	app, u := ownersApp(t)
	id := saveInstance(t, app, u.Id, false)

	// a soft reason or an unknown address changes nothing
	if err := suspendForMail(app, "owner@example.com", bulkmail.ReasonUnsubscribed); err != nil {
		t.Fatal(err)
	}
	if err := suspendForMail(app, "nobody@example.com", bulkmail.ReasonBounced); err != nil {
		t.Fatal(err)
	}
	if v := viewOwner(t, app, id); v.Blocked != nil {
		t.Fatalf("blocked before any feedback: %+v", v.Blocked)
	}

	if err := suspendForMail(app, "Owner@Example.com", bulkmail.ReasonComplained); err != nil {
		t.Fatal(err)
	}
	got, err := app.FindRecordById("users", u.Id)
	if err != nil {
		t.Fatal(err)
	}
	if got.GetString("suspension") != suspendedComplained {
		t.Fatalf("suspension = %q", got.GetString("suspension"))
	}
	// the user's instances answer with the suspension
	if v := viewOwner(t, app, id); v.Blocked == nil || v.Blocked.Message != suspendedComplained {
		t.Fatalf("instance not blocked with the suspension: %+v", v.Blocked)
	}

	// an existing suspension is kept
	if err := suspendForMail(app, "owner@example.com", bulkmail.ReasonBounced); err != nil {
		t.Fatal(err)
	}
	got, _ = app.FindRecordById("users", u.Id)
	if got.GetString("suspension") != suspendedComplained {
		t.Fatalf("suspension overwritten: %q", got.GetString("suspension"))
	}
}
