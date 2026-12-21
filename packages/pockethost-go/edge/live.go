package edge

import (
	"context"
	"math/rand/v2"
	"net/http"
	"strings"
	"sync"
	"time"

	ceedge "pocketone.dev/ext/edge"
)

// Live request samples for the mothership admin's Live map. While a superuser has the page open (the mothership says
// so in its heartbeat answer), this edge sends POST /api/edge/live every LiveInterval: how many requests entered here
// since the last batch, per edge that served them, and up to liveSampleMax of them (picked at random) plus up to
// liveErrorMax 5xx ones, each with where it went, its status and how long it took. Nothing about the visitor (IP,
// host, path) is sent. A request is counted only at the edge it entered (from Cloudflare), never again at the edge it
// was forwarded to. While nobody watches, recording costs one atomic load per request and nothing is sent.
const (
	LiveInterval  = time.Second
	liveWatchFor  = 30 * time.Second // how long one "watch" answer keeps samples flowing (heartbeats come every 10 s)
	liveSampleMax = 20
	liveErrorMax  = 20
)

// LiveEvent is one sampled request: it entered at From (this edge) and was served by To.
type LiveEvent struct {
	At     int64  `json:"at"` // unix ms when it finished
	From   string `json:"from"`
	To     string `json:"to"`
	Status int    `json:"status"`
	Ms     int64  `json:"ms"`            // total time at the entry edge
	FwdMs  int64  `json:"fwd,omitempty"` // of which waiting on the owner edge
	Colo   string `json:"colo,omitempty"`
}

type liveBatch struct {
	EdgeID string         `json:"edge_id"`
	Since  int64          `json:"since"` // unix ms: the window these counts cover
	Until  int64          `json:"until"`
	Total  int            `json:"total"`  // requests that entered here in the window
	Routes map[string]int `json:"routes"` // per edge that served them (this edge for local ones)
	Events []LiveEvent    `json:"events"` // the sample
}

type liveRecorder struct {
	mu         sync.Mutex
	watchUntil time.Time
	since      time.Time
	total      int
	routes     map[string]int
	sample     []LiveEvent // reservoir of non-5xx requests
	sampleSeen int
	errs       []LiveEvent
}

func newLiveRecorder() *liveRecorder {
	return &liveRecorder{routes: map[string]int{}, since: time.Now()}
}

// watch keeps samples flowing for liveWatchFor from now (the mothership's heartbeat answer said someone watches).
func (l *liveRecorder) watch(now time.Time) {
	l.mu.Lock()
	if !now.Before(l.watchUntil) { // a new watch: the first window starts now
		l.since, l.total, l.routes, l.sample, l.sampleSeen, l.errs = now, 0, map[string]int{}, nil, 0, nil
	}
	l.watchUntil = now.Add(liveWatchFor)
	l.mu.Unlock()
}

func (l *liveRecorder) watching(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return now.Before(l.watchUntil)
}

func (l *liveRecorder) record(ev LiveEvent) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if time.UnixMilli(ev.At).After(l.watchUntil) {
		return
	}
	l.total++
	l.routes[ev.To]++
	if ev.Status >= 500 {
		if len(l.errs) < liveErrorMax {
			l.errs = append(l.errs, ev)
		}
		return
	}
	l.sampleSeen++ // reservoir sampling: every request in the window is equally likely to be in the sample
	if len(l.sample) < liveSampleMax {
		l.sample = append(l.sample, ev)
	} else if i := rand.IntN(l.sampleSeen); i < liveSampleMax {
		l.sample[i] = ev
	}
}

// take returns the window's batch and starts the next window; ok is false when nobody watches.
func (l *liveRecorder) take(edgeID string, now time.Time) (liveBatch, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !now.Before(l.watchUntil) {
		return liveBatch{}, false
	}
	b := liveBatch{EdgeID: edgeID, Since: l.since.UnixMilli(), Until: now.UnixMilli(), Total: l.total,
		Routes: l.routes, Events: append(l.errs, l.sample...)}
	if b.Events == nil {
		b.Events = []LiveEvent{}
	}
	l.since, l.total, l.routes, l.sample, l.sampleSeen, l.errs = now, 0, map[string]int{}, nil, 0, nil
	return b, true
}

// liveEvent describes a request that entered at this edge, after it was served; ok is false for a request another
// edge forwarded here (counted where it entered).
func liveEvent(self string, r *http.Request, status int, start, end time.Time) (LiveEvent, bool) {
	if r.Header.Get(ForwardedByHeader) != "" {
		return LiveEvent{}, false
	}
	ev := LiveEvent{At: end.UnixMilli(), From: self, To: self, Status: status, Ms: end.Sub(start).Milliseconds()}
	if m := ceedge.MarkFrom(r.Context()); m != nil && m.To != "" {
		ev.To = m.To
		ev.FwdMs = end.Sub(m.Start).Milliseconds()
	}
	if ray := r.Header.Get("CF-Ray"); ray != "" { // "8f1c2d3e4a5b6c7d-SJC": the Cloudflare data center
		if i := strings.LastIndexByte(ray, '-'); i >= 0 && len(ray)-i-1 <= 4 {
			ev.Colo = strings.ToUpper(ray[i+1:])
		}
	}
	return ev, true
}

// sendLive posts a batch every LiveInterval while someone watches. A failed post is dropped: the next one carries
// the next window, and the page shows what arrives.
func (s *Source) sendLive(ctx context.Context, l *liveRecorder) {
	t := time.NewTicker(LiveInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			b, ok := l.take(s.cfg.EdgeID, now)
			if !ok {
				continue
			}
			c, cancel := context.WithTimeout(ctx, 2*time.Second)
			if err := s.c.do(c, http.MethodPost, "/api/edge/live", b, nil); err != nil {
				s.log.Debug("pockethost: live sample not sent", "error", err)
			}
			cancel()
		}
	}
}
