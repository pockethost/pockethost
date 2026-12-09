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
// where and with which account email; the client only says it accepts the current version and for which name and
// company. Rows can't be updated or deleted through the API (rules in the migration).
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
	if r.GetString("version") != dpaVersion {
		return apis.NewBadRequestError("This version of the Data Processing Agreement is out of date. Reload the page and try again.", nil)
	}
	name := strings.TrimSpace(r.GetString("name"))
	if name == "" {
		return apis.NewBadRequestError("Enter your full name.", nil)
	}
	r.Set("name", name)
	r.Set("company", strings.TrimSpace(r.GetString("company")))
	r.Set("user", auth.Id)
	r.Set("email", auth.Email())
	r.Set("ip", ip)
	if len(userAgent) > 500 {
		userAgent = userAgent[:500]
	}
	r.Set("user_agent", userAgent)
	return nil
}
