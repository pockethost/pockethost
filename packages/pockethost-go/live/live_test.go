package live_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/pockethost/pockethost/packages/pockethost-go/live"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/superdash/superdashtest"
)

var tabs = map[string]string{"/_/live": "map", "/_/live/platform": "platform", "/_/live/stats": "stats"}

func TestPages(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, live.Extension{})
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)

	files := regexp.MustCompile(`(?:href|src)="(/_/(?:live|collections)/[^"]+\.(?:js|css))"`)
	for path, tab := range tabs {
		page := s.Page(path, super, 200, []string{`href="/_/live/platform"`, `href="/_/live/stats"`, `data-live="` + tab + `" aria-label=`}, []string{` style="`, "<script>"})
		for _, other := range tabs {
			section := regexp.MustCompile(`<section data-live="` + other + `"[^>]*>`).FindString(page)
			if section == "" || strings.Contains(section, " hidden") != (other != tab) {
				t.Errorf("%s: %s", path, section)
			}
		}
		found := files.FindAllStringSubmatch(page, -1)
		if len(found) != 5 {
			t.Errorf("%s: files %v", path, found)
		}
		for _, f := range found {
			if res := s.Do("GET", f[1], nil, super); res.StatusCode != 200 {
				t.Errorf("%s: %d", f[1], res.StatusCode)
			}
		}
		s.Page(path, user, 404, nil, []string{"data-live"})
		if res := s.Do("GET", path, nil, nil); strings.Contains(s.Body(res), "data-live") {
			t.Errorf("%s: shown signed out", path)
		}
	}
	s.Page("/_/", super, 200, []string{`href="/_/live/"`}, nil)
	s.Page("/_/", user, 200, nil, []string{`href="/_/live/`})
}

// Only this page may load the map's pictures from OpenStreetMap.
func TestMapTiles(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, live.Extension{})
	super := s.SignedIn(devusers.SuperuserEmail)
	allowed := func(path string) bool {
		policy := s.Do("GET", path, nil, super).Header.Get("Content-Security-Policy")
		if policy == "" {
			t.Errorf("%s: no policy", path)
		}
		return strings.Contains(policy, "https://tile.openstreetmap.org")
	}
	for path := range tabs {
		if !allowed(path) {
			t.Errorf("%s: no map tiles", path)
		}
	}
	for _, path := range []string{"/_/", "/_/logs/", "/_/collections/users"} {
		if allowed(path) {
			t.Errorf("%s: may load map tiles", path)
		}
	}
}

func TestToken(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, live.Extension{})
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)

	res := s.Do("POST", "/_/live/token", nil, super)
	var got struct{ Token string }
	if err := json.Unmarshal([]byte(s.Body(res)), &got); err != nil || res.StatusCode != 200 || got.Token == "" {
		t.Fatalf("status %d, %v", res.StatusCode, err)
	}
	if c := res.Header.Get("Cache-Control"); !strings.Contains(c, "no-store") {
		t.Errorf("Cache-Control: %s", c)
	}
	rec, err := s.App.FindAuthRecordByToken(got.Token)
	if err != nil || !rec.IsSuperuser() || rec.Email() != devusers.SuperuserEmail {
		t.Errorf("the token is for %v, %v", rec, err)
	}
	// the API takes the token and not the dashboard's cookie, which is why the page needs one
	settings := func(set func(*http.Request)) int {
		req, w := httptest.NewRequest("GET", "/api/settings", nil), httptest.NewRecorder()
		set(req)
		s.Handler.ServeHTTP(w, req)
		return w.Code
	}
	if code := settings(func(r *http.Request) { r.Header.Set("Authorization", got.Token) }); code != 200 {
		t.Errorf("with the token: %d", code)
	}
	if code := settings(super); code == 200 {
		t.Error("the cookie is enough")
	}

	foreign := func(r *http.Request) {
		super(r)
		r.Header.Set("Origin", "https://example.org")
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}
	for name, c := range map[string]struct {
		method string
		as     func(*http.Request)
	}{"a user": {"POST", user}, "signed out": {"POST", nil}, "a GET": {"GET", super}, "another site": {"POST", foreign}} {
		if res := s.Do(c.method, "/_/live/token", nil, c.as); res.StatusCode < 300 || strings.Contains(s.Body(res), `"token"`) {
			t.Errorf("%s: status %d", name, res.StatusCode)
		}
	}
}
