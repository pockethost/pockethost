package edge

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"pocketone.dev/ext/pocker"
)

// An app on Pocker sees the visitor's address with the setting the docker migration writes, whatever X-Forwarded-For
// arrived; an owner's own setting still reads the header as it came.
func TestVisitorIPOnPocker(t *testing.T) {
	const visitor, cloudflare = "203.0.113.9", "173.245.48.10"
	for name, tc := range map[string]struct {
		headers  []string
		leftmost bool
		xff      string
		want     string
	}{
		"no setting":                       {nil, false, "198.51.100.1", visitor},
		"migrated":                         {[]string{"X-Forwarded-For"}, false, "", visitor},
		"migrated, forwarded by an edge":   {[]string{"X-Forwarded-For"}, false, visitor + ", " + cloudflare, visitor},
		"migrated, visitor sent a header":  {[]string{"X-Forwarded-For"}, false, "198.51.100.1", visitor},
		"the owner's own proxy (leftmost)": {[]string{"X-Forwarded-For"}, true, "198.51.100.1, " + visitor, "198.51.100.1"},
	} {
		t.Run(name, func(t *testing.T) {
			app, err := tests.NewTestApp()
			if err != nil {
				t.Fatal(err)
			}
			defer app.Cleanup()
			app.Settings().TrustedProxy = core.TrustedProxyConfig{Headers: tc.headers, UseLeftmostIP: tc.leftmost}
			if err := Setup(testCfg)(pocker.Instance{ID: "i1"}, app); err != nil {
				t.Fatal(err)
			}
			router, err := apis.NewRouter(app)
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			ev := &core.ServeEvent{App: app, Router: router}
			if err := app.OnServe().Trigger(ev, func(e *core.ServeEvent) error {
				e.Router.GET("/ip", func(re *core.RequestEvent) error { got = re.RealIP(); return re.NoContent(204) })
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			mux, err := router.BuildMux()
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodGet, "/ip", nil)
			r.RemoteAddr = visitor + ":1234"
			if tc.xff != "" {
				r.Header.Set("X-Forwarded-For", tc.xff)
			}
			mux.ServeHTTP(httptest.NewRecorder(), r)
			if got != tc.want {
				t.Errorf("RealIP %q, want %q", got, tc.want)
			}
		})
	}
}
