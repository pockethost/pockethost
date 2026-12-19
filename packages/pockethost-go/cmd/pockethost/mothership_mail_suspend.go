package main

import (
	"database/sql"
	"errors"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/bulkmail"
)

// Account email is a condition of being a PocketHost customer: a permanent bounce or a spam complaint on any mail we
// send suspends the account that owns the address. The suspension text is what the dashboard shows and what the
// account's instances answer with (resolveOwner); support lifts it by clearing users.suspension.

const (
	suspendedBounced    = "PocketHost suspended this account because email to its address bounced. Contact ben@pockethost.io to restore it."
	suspendedComplained = "PocketHost suspended this account because email to its address was reported as spam. Contact ben@pockethost.io to restore it."
)

// bindMailSuspension suspends accounts on bulk mail's feedback (permanent bounces and complaints; soft bounces never
// reach OnFeedback). It runs after the suppression is saved.
func bindMailSuspension(bm *bulkmail.BulkMail) {
	bm.OnFeedback.BindFunc(func(e *bulkmail.SuppressEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if err := suspendForMail(e.App, e.Email, e.Reason); err != nil {
			e.App.Logger().Error("mail feedback: account suspension failed", "email", e.Email, "reason", e.Reason, "error", err)
		}
		return nil
	})
}

// suspendForMail suspends the user whose email is email for a bounce or complaint. No user, or one already suspended
// (for this or anything else), is left as it is.
func suspendForMail(app core.App, email, reason string) error {
	var text string
	switch reason {
	case bulkmail.ReasonBounced:
		text = suspendedBounced
	case bulkmail.ReasonComplained:
		text = suspendedComplained
	default:
		return nil
	}
	// bulk mail reports addresses lowercased; some accounts were saved with capitals
	u := &core.Record{}
	err := app.RecordQuery("users").
		AndWhere(dbx.NewExp("LOWER(email) = {:email}", dbx.Params{"email": strings.ToLower(strings.TrimSpace(email))})).
		Limit(1).One(u)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	if strings.TrimSpace(u.GetString("suspension")) != "" {
		return nil
	}
	u.Set("suspension", text)
	if err := app.Save(u); err != nil {
		return err
	}
	app.Logger().Info("mail feedback: account suspended", "user", u.Id, "email", email, "reason", reason)
	return nil
}
