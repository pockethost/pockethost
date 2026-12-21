package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type fakeAccountBilling struct {
	stripe          []string
	stripeErr       error
	cancelErr       error
	lsErr           error
	stripeCancelled []string
	lsCancelled     []string
}

func (f *fakeAccountBilling) billing() accountBilling {
	return accountBilling{
		stripeSubs: func(context.Context, *core.Record) ([]string, error) { return f.stripe, f.stripeErr },
		cancelStripe: func(_ context.Context, _ *core.Record, id string) error {
			if f.cancelErr != nil {
				return f.cancelErr
			}
			f.stripeCancelled = append(f.stripeCancelled, id)
			return nil
		},
		cancelLS: func(id string) error {
			if f.lsErr != nil {
				return f.lsErr
			}
			f.lsCancelled = append(f.lsCancelled, id)
			return nil
		},
	}
}

// deleteApp is billingApp plus instance_owners.
func deleteApp(t *testing.T) (core.App, *core.Record) {
	t.Helper()
	app, u := billingApp(t)
	owners := core.NewBaseCollection("instance_owners")
	owners.Fields.Add(&core.TextField{Name: "user"}, &core.TextField{Name: "instance"})
	if err := app.Save(owners); err != nil {
		t.Fatal(err)
	}
	return app, u
}

func addRecord(t *testing.T, app core.App, coll string, fields map[string]any) {
	t.Helper()
	c, err := app.FindCollectionByNameOrId(coll)
	if err != nil {
		t.Fatal(err)
	}
	r := core.NewRecord(c)
	for k, v := range fields {
		r.Set(k, v)
	}
	if err := app.Save(r); err != nil {
		t.Fatal(err)
	}
}

func userExists(app core.App, id string) bool {
	_, err := app.FindRecordById("users", id)
	return err == nil
}

func TestDeleteAccountChecks(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name, email, password, want string
	}{
		{"wrong email", "someone@example.com", "password123", "email doesn't match"},
		{"wrong password", "buyer@example.com", "nope", "password is wrong"},
		{"no password", "buyer@example.com", "", "password is wrong"},
	} {
		t.Run(c.name, func(t *testing.T) {
			app, u := deleteApp(t)
			f := &fakeAccountBilling{stripe: []string{"s1"}}
			err := deleteAccount(ctx, app, u, c.email, c.password, f.billing())
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("%v, want %q", err, c.want)
			}
			if !userExists(app, u.Id) || len(f.stripeCancelled) > 0 {
				t.Fatal("deleted or cancelled after a failed check")
			}
		})
	}
}

func TestDeleteAccountNeedsNoInstances(t *testing.T) {
	app, u := deleteApp(t)
	addRecord(t, app, "instance_owners", map[string]any{"user": u.Id, "instance": "i1"})
	addRecord(t, app, "instance_owners", map[string]any{"user": u.Id, "instance": "i2"})
	f := &fakeAccountBilling{stripe: []string{"s1"}}
	err := deleteAccount(context.Background(), app, u, "buyer@example.com", "password123", f.billing())
	if err == nil || !strings.Contains(err.Error(), "still has 2 instances") {
		t.Fatalf("%v", err)
	}
	if !userExists(app, u.Id) || len(f.stripeCancelled) > 0 {
		t.Fatal("deleted or cancelled with instances left")
	}
}

func TestDeleteAccountCancelsThenDeletes(t *testing.T) {
	app, u := deleteApp(t)
	ls := func(ext, status string) {
		addRecord(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
			"external_id": ext, "status": status})
	}
	ls("ls-active", "active")
	ls("ls-pastdue", "past_due")
	ls("ls-cancelled", "cancelled")
	ls("ls-expired", "expired")
	addRecord(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "order",
		"external_id": "ls-lifetime", "status": "paid"})
	addRecord(t, app, "billing_items", map[string]any{"user": "someone-else", "provider": "lemonsqueezy",
		"kind": "subscription", "external_id": "ls-other", "status": "active"})

	f := &fakeAccountBilling{stripe: []string{"s1", "s2"}}
	if err := deleteAccount(context.Background(), app, u, "  BUYER@example.com ", "password123", f.billing()); err != nil {
		t.Fatal(err)
	}
	if userExists(app, u.Id) {
		t.Fatal("user still exists")
	}
	if strings.Join(f.stripeCancelled, ",") != "s1,s2" {
		t.Errorf("stripe cancelled %v", f.stripeCancelled)
	}
	got := strings.Join(f.lsCancelled, ",")
	if !strings.Contains(got, "ls-active") || !strings.Contains(got, "ls-pastdue") || len(f.lsCancelled) != 2 {
		t.Errorf("ls cancelled %v", f.lsCancelled)
	}
}

func TestDeleteAccountKeptWhenCancelFails(t *testing.T) {
	for name, f := range map[string]*fakeAccountBilling{
		"stripe list":   {stripeErr: errors.New("down")},
		"stripe cancel": {stripe: []string{"s1"}, cancelErr: errors.New("down")},
		"ls cancel":     {lsErr: errors.New("down")},
	} {
		t.Run(name, func(t *testing.T) {
			app, u := deleteApp(t)
			addRecord(t, app, "billing_items", map[string]any{"user": u.Id, "provider": "lemonsqueezy", "kind": "subscription",
				"external_id": "ls1", "status": "active"})
			err := deleteAccount(context.Background(), app, u, "buyer@example.com", "password123", f.billing())
			if err == nil || !strings.Contains(err.Error(), "wasn't deleted") {
				t.Fatalf("%v", err)
			}
			if !userExists(app, u.Id) {
				t.Fatal("deleted after a failed cancel")
			}
		})
	}
}
