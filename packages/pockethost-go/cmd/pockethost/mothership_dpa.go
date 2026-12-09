package main

import (
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// dpaVersion is the Data Processing Agreement version customers accept in the dashboard. Keep it equal to
// DPA_VERSION in packages/server/src/common/dpa.ts and the version printed on /dpa; raise all three together when
// the DPA's text changes.
const dpaVersion = "1"

// registerDPAHooks records click-to-accept of the DPA (collection dpa_acceptances). The server fills in who, from
// where and with which account email; the client sends the version, the signer and the customer's details (SCC
// Annex I.A). Rows can't be updated or deleted through the API (rules in the migration).
func registerDPAHooks(app core.App) {
	app.OnRecordCreateRequest("dpa_acceptances").Bind(&hook.Handler[*core.RecordRequestEvent]{
		Func: func(e *core.RecordRequestEvent) error {
			if e.Auth == nil || e.Auth.Collection().Name != "users" {
				return apis.NewBadRequestError("Sign in to accept the Data Processing Agreement.", nil)
			}
			if err := prepareDPAAcceptance(e.Record, e.Auth, e.RealIP(), e.Request.UserAgent()); err != nil {
				return err
			}
			e.App.Logger().Info("dpa: accepted", "user", e.Auth.Id, "version", dpaVersion)
			return e.Next()
		},
	})
}

// prepareDPAAcceptance checks what the client sent and sets the fields only the server may set.
func prepareDPAAcceptance(r *core.Record, auth *core.Record, ip, userAgent string) error {
	if !dpaPaidAccount(auth) {
		return apis.NewBadRequestError("The Data Processing Agreement is for paid plans. Upgrade your plan to accept it.", nil)
	}
	if r.GetString("version") != dpaVersion {
		return apis.NewBadRequestError("This version of the Data Processing Agreement is out of date. Reload the page and try again.", nil)
	}
	for _, f := range []struct{ field, msg string }{
		{"name", "Enter your full name."},
		{"legal_name", "Enter the legal name of the customer (your company, or your own name)."},
		{"address", "Enter the customer's address."},
		{"country", "Enter the customer's country."},
	} {
		v := strings.TrimSpace(r.GetString(f.field))
		if v == "" {
			return apis.NewBadRequestError(f.msg, nil)
		}
		r.Set(f.field, v)
	}
	r.Set("title", strings.TrimSpace(r.GetString("title")))
	if role := r.GetString("role"); role != "controller" && role != "processor" {
		return apis.NewBadRequestError("Choose whether you are the controller or a processor.", nil)
	}
	r.Set("user", auth.Id)
	r.Set("email", auth.Email())
	r.Set("ip", ip)
	if len(userAgent) > 500 {
		userAgent = userAgent[:500]
	}
	r.Set("user_agent", userAgent)
	return nil
}

// dpaPaidAccount says whether the account may accept the DPA: only paid plans are offered it (Ben, 2026-12-08). The
// free Hacker plan ("free") and pre-plan "legacy" accounts are not.
func dpaPaidAccount(auth *core.Record) bool {
	switch auth.GetString("subscription") {
	case "premium", "founder", "flounder":
		return auth.GetInt("subscription_quantity") > 0
	}
	return false
}
