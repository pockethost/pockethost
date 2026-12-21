package edge

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	ceedge "pocketone.dev/ext/edge"
)

func TestLiveRecorderOnlyWhileWatched(t *testing.T) {
	l := newLiveRecorder()
	now := time.Now()
	if l.watching(now) {
		t.Fatal("watching before any watch answer")
	}
	l.record(LiveEvent{At: now.UnixMilli(), To: "a", Status: 200})
	if _, ok := l.take("a", now); ok {
		t.Fatal("a batch while nobody watches")
	}
	l.watch(now)
	if !l.watching(now.Add(liveWatchFor - time.Second)) {
		t.Fatal("not watching within the watch window")
	}
	if l.watching(now.Add(liveWatchFor + time.Second)) {
		t.Fatal("still watching after the watch window")
	}
}

func TestLiveRecorderSamplesAndCounts(t *testing.T) {
	l := newLiveRecorder()
	now := time.Now()
	l.watch(now)
	for i := 0; i < 500; i++ {
		to := "lax-1"
		if i%5 == 0 {
			to = "sgp-1"
		}
		l.record(LiveEvent{At: now.UnixMilli(), From: "lax-1", To: to, Status: 200})
	}
	for i := 0; i < 30; i++ {
		l.record(LiveEvent{At: now.UnixMilli(), From: "lax-1", To: "lax-1", Status: 502})
	}
	b, ok := l.take("lax-1", now.Add(time.Second))
	if !ok {
		t.Fatal("no batch while watched")
	}
	if b.Total != 530 || b.Routes["sgp-1"] != 100 || b.Routes["lax-1"] != 430 {
		t.Fatalf("counts: total %d routes %v", b.Total, b.Routes)
	}
	errs := 0
	for _, ev := range b.Events {
		if ev.Status >= 500 {
			errs++
		}
	}
	if errs != liveErrorMax || len(b.Events) != liveErrorMax+liveSampleMax {
		t.Fatalf("sample: %d events, %d errors", len(b.Events), errs)
	}
	b, _ = l.take("lax-1", now.Add(2*time.Second))
	if b.Total != 0 || len(b.Events) != 0 || b.Events == nil {
		t.Fatalf("the next window isn't empty: %+v", b)
	}
}

func TestLiveEvent(t *testing.T) {
	start := time.Now()
	end := start.Add(120 * time.Millisecond)

	r := httptest.NewRequest(http.MethodGet, "https://shop.pockethost.io/", nil)
	r.Header.Set("CF-Ray", "8f1c2d3e4a5b6c7d-sjc")
	ev, ok := liveEvent("lax-1", r, 200, start, end)
	if !ok || ev.To != "lax-1" || ev.Colo != "SJC" || ev.Ms != 120 || ev.FwdMs != 0 {
		t.Fatalf("local request: %+v %v", ev, ok)
	}

	ctx, mark := ceedge.WithMark(r.Context())
	mark.Start, mark.To = start.Add(20*time.Millisecond), "sgp-1"
	ev, ok = liveEvent("lax-1", r.WithContext(ctx), 503, start, end)
	if !ok || ev.To != "sgp-1" || ev.FwdMs != 100 || ev.Status != 503 {
		t.Fatalf("forwarded request: %+v %v", ev, ok)
	}

	r.Header.Set(ForwardedByHeader, "lax-1")
	if _, ok := liveEvent("sgp-1", r, 200, start, end); ok {
		t.Fatal("a request forwarded from another edge counted again at its owner")
	}
}
