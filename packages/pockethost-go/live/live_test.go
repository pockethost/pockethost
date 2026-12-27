package live_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tests"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"

	"github.com/pockethost/pockethost/packages/pockethost-go/live"
	"github.com/pockethost/pockethost/packages/pockethost-go/live/platform"
	"github.com/pockethost/pockethost/packages/pockethost-go/live/stats"
	"pocketone.dev/ext/devusers"
	"pocketone.dev/ext/superdash/superdashtest"
)

func TestPages(t *testing.T) {
	t.Parallel()
	s := superdashtest.New(t, nil, live.Extension{}, platform.New(), stats.New())
	super, user := s.SignedIn(devusers.SuperuserEmail), s.SignedIn(devusers.UserEmail)

	files := regexp.MustCompile(`(?:href|src)="(/_/(?:live|platform|platform-stats)/[^"]+\.(?:js|css))"`)
	for path, want := range map[string]struct {
		has   string
		files int
	}{"/_/platform/": {"data-recount", 3}, "/_/platform-stats/": {`data-n="totalProSubscribers"`, 2}} {
		page := s.Page(path, super, 200, []string{want.has, `href="/_/platform/"`, `href="/_/platform-stats/"`}, []string{` style="`, "<script>"})
		found := files.FindAllStringSubmatch(page, -1)
		if len(found) != want.files {
			t.Errorf("%s: files %v", path, found)
		}
		for _, f := range found {
			if res := s.Do("GET", f[1], nil, super); res.StatusCode != 200 {
				t.Errorf("%s: %d", f[1], res.StatusCode)
			}
		}
		s.Page(path, user, 404, nil, []string{want.has})
		if res := s.Do("GET", path, nil, nil); strings.Contains(s.Body(res), want.has) {
			t.Errorf("%s: shown signed out", path)
		}
	}
	s.Page("/_/", super, 200, []string{"Fleet"}, []string{`href="/_/live/"`})
	s.Page("/_/", user, 200, nil, []string{"Fleet"})
}

func TestTopic(t *testing.T) {
	app, err := tests.NewTestApp()
	if err != nil {
		t.Fatal(err)
	}
	defer app.Cleanup()
	topic := live.NewTopic(app, "counts")
	next := func(c *subscriptions.DefaultClient) string {
		select {
		case m := <-c.Channel():
			return m.Name + string(m.Data)
		case <-time.After(2 * time.Second):
			return "nothing"
		}
	}
	subscribe := func(topics ...string) *subscriptions.DefaultClient {
		c := subscriptions.NewDefaultClient()
		app.SubscriptionsBroker().Register(c)
		e := &core.RealtimeSubscribeRequestEvent{RequestEvent: &core.RequestEvent{App: app}, Client: c, Subscriptions: topics}
		e.Auth, _ = app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
		go func() {
			_ = app.OnRealtimeSubscribeRequest().Trigger(e, func(e *core.RealtimeSubscribeRequestEvent) error { c.Subscribe(topics...); return e.Next() })
		}()
		return c
	}
	send := func(n int) {
		if err := topic.Send(map[string]int{"n": n}); err != nil {
			t.Fatal(err)
		}
	}
	first := subscribe("counts")
	for !first.HasSubscription("counts") {
		time.Sleep(time.Millisecond)
	}
	send(1)
	if got := next(first); got != `counts{"n":1}` {
		t.Errorf("a new value: %s", got)
	}
	app.SubscriptionsBroker().Unregister(first.Id())
	late := subscribe("counts") // 1 has gone out, so it comes only once
	if got := next(late); got != `counts{"n":1}` {
		t.Errorf("on subscribing: %s", got)
	}
	send(2)
	time.Sleep(50 * time.Millisecond) // 2 is on its way, and nobody has taken it
	for n := 3; n <= 9; n++ {
		send(n) // none of these wait
	}
	if got := next(late) + next(late); got != `counts{"n":2}counts{"n":9}` {
		t.Errorf("while the browser was slow: %s", got)
	}

	anyone := &core.RealtimeSubscribeRequestEvent{RequestEvent: &core.RequestEvent{App: app}, Client: subscriptions.NewDefaultClient(), Subscriptions: []string{"counts"}}
	if err := app.OnRealtimeSubscribeRequest().Trigger(anyone, func(e *core.RealtimeSubscribeRequestEvent) error { return e.Next() }); err == nil {
		t.Error("anyone may subscribe")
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
