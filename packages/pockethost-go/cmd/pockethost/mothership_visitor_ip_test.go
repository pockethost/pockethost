package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
)

func TestMothershipVisitorIP(t *testing.T) {
	app, err := tests.NewTestApp()
	must(t, err)
	t.Cleanup(app.Cleanup)
	router, err := apis.NewRouter(app)
	must(t, err)
	registerVisitorIP(&core.ServeEvent{App: app, Router: router})
	got := ""
	router.GET("/ip", func(e *core.RequestEvent) error { got = e.RealIP(); return e.NoContent(204) })
	mux, err := router.BuildMux()
	must(t, err)

	for name, tc := range map[string]struct{ peer, header, want string }{
		"tunnel":                          {"127.0.0.1:5000", "203.0.113.9", "203.0.113.9"},
		"tunnel over IPv6":                {"[::1]:5000", "2001:db8::7", "2001:0db8:0000:0000:0000:0000:0000:0007"},
		"local call":                      {"127.0.0.1:5000", "", "127.0.0.1"},
		"not an address":                  {"127.0.0.1:5000", "nonsense", "127.0.0.1"},
		"private network, header ignored": {"10.88.0.3:5000", "203.0.113.9", "10.88.0.3"},
		"public address, header ignored":  {"198.51.100.1:5000", "203.0.113.9", "198.51.100.1"},
	} {
		t.Run(name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/ip", nil)
			r.RemoteAddr = tc.peer
			if tc.header != "" {
				r.Header.Set("CF-Connecting-IP", tc.header)
			}
			mux.ServeHTTP(httptest.NewRecorder(), r)
			if got != tc.want {
				t.Errorf("RealIP %q, want %q", got, tc.want)
			}
		})
	}
}
