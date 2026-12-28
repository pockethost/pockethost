package edge

import (
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// bindVisitorIP keeps RealIP right on Pocker for an app that ran on a docker edge. There a migration
// (1798329600_pockethost_visitor_ip.js) makes the app trust X-Forwarded-For, which the docker runtime replaces on every
// request. Pocker already gives the app the visitor as the peer address, but passes on the X-Forwarded-For it
// received, which can end in Cloudflare's address when another edge forwarded the request. So for exactly the setting
// the migration writes, the header is replaced here too. Any other setting is the owner's and is left alone.
func bindVisitorIP(e *core.ServeEvent) {
	e.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id:       "phVisitorIP",
		Priority: -99998, // before anything that reads the address (logs, rate limits)
		Func: func(re *core.RequestEvent) error {
			tp := re.App.Settings().TrustedProxy
			if len(tp.Headers) == 1 && tp.Headers[0] == "X-Forwarded-For" && !tp.UseLeftmostIP {
				re.Request.Header.Set("X-Forwarded-For", re.RemoteIP())
			}
			return re.Next()
		},
	})
}
