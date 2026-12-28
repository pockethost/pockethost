package main

import (
	"net"
	"net/netip"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/hook"
)

// registerVisitorIP makes the visitor the peer address of requests that arrive through the Cloudflare Tunnel, so
// RealIP (logs, rate limits, sign-in limits, DPA acceptances) names the visitor. cloudflared runs on this machine and
// connects from loopback; only then is CF-Connecting-IP believed. The edges connect over the private network, and
// nothing they or anyone else sends in that header counts.
func registerVisitorIP(e *core.ServeEvent) {
	e.Router.Bind(&hook.Handler[*core.RequestEvent]{
		Id:       "phVisitorIP",
		Priority: -99998, // before anything that reads the address (logs, rate limits)
		Func: func(re *core.RequestEvent) error {
			peer, err := netip.ParseAddr(re.RemoteIP())
			if err != nil || !peer.Unmap().IsLoopback() {
				return re.Next()
			}
			ip, err := netip.ParseAddr(strings.TrimSpace(re.Request.Header.Get("CF-Connecting-IP")))
			if err != nil { // a call from this machine, not through the tunnel
				return re.Next()
			}
			_, port, _ := net.SplitHostPort(re.Request.RemoteAddr)
			re.Request.RemoteAddr = net.JoinHostPort(ip.Unmap().String(), port)
			return re.Next()
		},
	})
}
