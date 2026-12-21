package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/router"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
)

func liveRequest(app core.App, body string) (*core.RequestEvent, *httptest.ResponseRecorder) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/edge/live", strings.NewReader(body))
	return &core.RequestEvent{App: app, Event: router.Event{Request: req, Response: rec}}, rec
}

func TestEdgeLiveRelaysToWatchers(t *testing.T) {
	app := hotApp(t)
	liveWatch.at = time.Time{} // no cached answer from another test
	if liveRequestsWatched(app) {
		t.Fatal("watched with no subscribers")
	}

	watcher := subscriptions.NewDefaultClient()
	watcher.Subscribe(liveRequestsTopic)
	other := subscriptions.NewDefaultClient()
	other.Subscribe("instances")
	app.SubscriptionsBroker().Register(watcher)
	app.SubscriptionsBroker().Register(other)
	liveWatch.at = time.Time{} // the cached "no" would hold for 2 s
	if !liveRequestsWatched(app) {
		t.Fatal("not watched with a subscriber")
	}

	batch := `{"edge_id":"lax-1","total":3,"routes":{"lax-1":2,"sgp-1":1},"events":[]}`
	e, rec := liveRequest(app, batch)
	if err := handleEdgeLive(e); err != nil || rec.Code != http.StatusNoContent {
		t.Fatalf("relay: %v %d", err, rec.Code)
	}
	select {
	case msg := <-watcher.Channel():
		if msg.Name != liveRequestsTopic || string(msg.Data) != batch {
			t.Fatalf("relayed %q %s", msg.Name, msg.Data)
		}
	case <-time.After(time.Second):
		t.Fatal("the watcher got nothing")
	}
	select {
	case msg := <-other.Channel():
		t.Fatalf("a client not on the topic got %q", msg.Name)
	case <-time.After(100 * time.Millisecond):
	}

	for _, bad := range []string{`not json`, `{"total":1}`, `{"edge_id":"x","pad":"` + strings.Repeat("x", liveBatchMax) + `"}`} {
		e, _ := liveRequest(app, bad)
		if err := handleEdgeLive(e); err == nil {
			t.Errorf("accepted %.30q", bad)
		}
	}
}
