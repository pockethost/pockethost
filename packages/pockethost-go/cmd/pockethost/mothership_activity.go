package main

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	kvv1 "pocketone.dev/ext/contracts/kv/v1"
	settingsv1 "pocketone.dev/ext/contracts/settings/v1"
	"pocketone.dev/ext/extkit"
)

// The public view of the fleet's traffic, for a page anyone can open: how busy each edge is against its own usual,
// which are offline, spurts of requests, and roughly how much flows between edges.
//
//	GET /api/fleet/activity         edges only, cacheable for 10 s
//	GET /api/fleet/activity/stream  server-sent events: a message a second, every edge in the first and every 10 s
//
// Everything sent is built from activityMessage, which has steps and never counts, and names no host, visitor, status
// code, time of a request or Cloudflare data center. Only ids in the `edges` collection are named.
//
// Both answer 404 until a superuser turns them on in Settings → Extensions → Public activity feed (activitySettings);
// turning them off again takes effect within activityRead. While someone has the stream open the edges send their live
// samples (edge/live.go), as they do for the admin's Live page.
const (
	activityKey       = "fleet-activity/public" // the switch in the key-value store: true or false
	activityRead      = 5 * time.Second         // how often the switch and the edges' statuses are read, while asked for
	activityMax       = 500                     // open streams
	activityMaxPerIP  = 10
	activityWriteWait = 10 * time.Second
)

// activityEdge is one edge: whether it's up, and how busy against its own usual (0 none, 1 quiet, 2 usual, 3 busy,
// 4 very busy).
type activityEdge struct {
	On    bool `json:"on"`
	Level int  `json:"level"`
}

type activityMessage struct {
	Edges  map[string]activityEdge `json:"edges,omitempty"`
	Bursts map[string]int          `json:"bursts,omitempty"` // edges with a spurt of requests: 1 small, 2 medium, 3 big
	Routes []activityRoute         `json:"routes,omitempty"`
}

// activityRoute is requests that entered at From and were served by To in the last second: 1 a few, 2 some, 3 many.
type activityRoute struct {
	From, To string
	Amount   int
}

func (r activityRoute) MarshalJSON() ([]byte, error) {
	return json.Marshal([]any{r.From, r.To, r.Amount})
}

// activityFlow is what one edge's traffic usually is, learned as it arrives.
type activityFlow struct {
	usual float64 // requests per heartbeat; follows over about 8 minutes
	level int
	seen  bool // a heartbeat has arrived

	mean, vary float64 // requests per live batch
	prev, n    int
}

type activityHub struct {
	mu      sync.Mutex
	viewers map[chan []byte]string // to its address
	perIP   map[string]int
	flows   map[string]*activityFlow
	bursts  map[string]int
	routes  map[[2]string]int
	running bool // the loop that sends a message a second

	readMu  sync.Mutex // held while the switch and the statuses are read
	readAt  time.Time
	on      bool
	online  map[string]bool // every edge in the collection
	stopped bool            // the app is shutting down: nothing reads its database any more
}

func newActivityHub() *activityHub {
	return &activityHub{viewers: map[chan []byte]string{}, perIP: map[string]int{}, flows: map[string]*activityFlow{},
		bursts: map[string]int{}, routes: map[[2]string]int{}, online: map[string]bool{}}
}

var activity = newActivityHub()

// activitySettings is the feed's switch, as a page in the dashboard's Settings (settings/v1).
type activitySettings struct{ app core.App }

type activityForm struct {
	Public bool `json:"public"`
}

func registerActivitySettings(app core.App) { settingsv1.Add(app, activitySettings{app}) }

func (activitySettings) Info() settingsv1.Info {
	return settingsv1.Info{Extension: "fleet-activity", Title: "Public activity feed",
		Description: "How busy each edge is, for anyone to see: steps, never counts, and no hostnames or visitors.",
		ViewPath:    "/api/fleet/activity",
		Fields: []settingsv1.Field{{Key: "public", Label: "Public", Type: settingsv1.FieldBool,
			Help: "Off, the feed answers 404, and open streams close within a few seconds."}}}
}

func (s activitySettings) Get(context.Context) (json.RawMessage, error) {
	var f activityForm
	if _, err := kvv1.GetObject(s.app, activityKey, &f.Public); err != nil {
		return nil, err
	}
	return json.Marshal(f)
}

func (s activitySettings) Save(ctx context.Context, values json.RawMessage) (json.RawMessage, error) {
	var f activityForm
	if err := json.Unmarshal(values, &f); err != nil {
		return nil, &extkit.Error{Code: "bad_request", Message: `expected {"public": true}`, Status: 400}
	}
	if err := kvv1.SetObject(s.app, activityKey, f.Public); err != nil {
		return nil, err
	}
	return s.Get(ctx)
}

func registerActivityRoutes(e *core.ServeEvent) {
	e.App.OnTerminate().BindFunc(func(te *core.TerminateEvent) error {
		activity.stop()
		return te.Next()
	})
	e.Router.GET("/api/fleet/activity", activity.handleSnapshot).Bind(apis.SkipSuccessActivityLog())
	e.Router.GET("/api/fleet/activity/stream", activity.handleStream).Bind(apis.SkipSuccessActivityLog()).Unbind(apis.DefaultGzipMiddlewareId)
}

func (h *activityHub) flow(id string) *activityFlow {
	f := h.flows[id]
	if f == nil {
		f = &activityFlow{}
		h.flows[id] = f
	}
	return f
}

// heartbeat takes an edge's 10-second request count.
func (h *activityHub) heartbeat(id string, stats any) {
	m, _ := stats.(map[string]any)
	n, _ := m["requests"].(float64)
	if n < 0 || math.IsNaN(n) || math.IsInf(n, 0) {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	f := h.flow(id)
	if !f.seen {
		f.usual, f.seen = max(1, n), true
	}
	switch x := n / max(1, f.usual); {
	case n == 0:
		f.level = 0
	case x < 0.5:
		f.level = 1
	case x < 1.4:
		f.level = 2
	case x < 2.5:
		f.level = 3
	default:
		f.level = 4
	}
	f.usual += (n - f.usual) * 0.02
}

// batch takes an edge's live batch; nothing is kept while nobody has the stream open.
func (h *activityHub) batch(id string, total int, routes map[string]int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.viewers) == 0 || total < 0 {
		return
	}
	if b := h.flow(id).burst(total); b > h.bursts[id] {
		h.bursts[id] = b
	}
	for to, n := range routes {
		if n > 0 {
			h.routes[[2]string{id, to}] += n
		}
	}
}

// burst says how big a spurt the last two batches are: requests well above the edge's own usual.
func (f *activityFlow) burst(count int) int {
	c := float64(count)
	extra := c + float64(f.prev) - 2*f.mean
	odd := extra / math.Sqrt(2*max(0.5, f.mean, f.vary))
	size := 0
	switch {
	case f.n < 10: // still learning
	case extra >= 28 && odd >= 5:
		size = 3
	case extra >= 10 && odd >= 3.5:
		size = 2
	case extra >= 3 && odd >= 2.5:
		size = 1
	}
	f.prev = count
	f.n++
	a := max(1/float64(f.n), 0.015)
	x := min(c, f.mean+4*math.Sqrt(max(1, f.vary))) // a spurt barely moves the usual
	f.vary = min(3*f.mean+4, f.vary+((x-f.mean)*(x-f.mean)-f.vary)*a)
	f.mean += (x - f.mean) * a
	return size
}

// enabled reads the switch and the edges' statuses, at most once every activityRead.
func (h *activityHub) enabled(app core.App) bool {
	h.readMu.Lock()
	defer h.readMu.Unlock()
	if h.stopped {
		return false
	}
	if time.Since(h.readAt) < activityRead {
		return h.on
	}
	h.readAt = time.Now()
	on := false
	if _, err := kvv1.GetObject(app, activityKey, &on); err != nil {
		on = false
	}
	if on {
		edges, err := app.FindAllRecords("edges")
		if err != nil {
			app.Logger().Error("mothership: fleet activity", "error", err)
			return h.on // the last answer, until the next read
		}
		online := make(map[string]bool, len(edges))
		for _, r := range edges {
			online[r.GetString("edge_id")] = r.GetString("status") != "offline"
		}
		h.mu.Lock()
		h.online = online
		h.mu.Unlock()
	}
	h.on = on
	return on
}

// message builds what goes out; h.mu is held.
func (h *activityHub) message(edges, live bool) []byte {
	var m activityMessage
	if edges {
		m.Edges = make(map[string]activityEdge, len(h.online))
		for id, on := range h.online {
			e := activityEdge{On: on}
			if f := h.flows[id]; f != nil && on {
				e.Level = f.level
			}
			m.Edges[id] = e
		}
	}
	if live {
		for id, size := range h.bursts {
			if _, ok := h.online[id]; ok && size > 0 {
				if m.Bursts == nil {
					m.Bursts = map[string]int{}
				}
				m.Bursts[id] = size
			}
		}
		for r, n := range h.routes {
			_, from := h.online[r[0]]
			_, to := h.online[r[1]]
			if !from || !to {
				continue
			}
			amount := 1
			if n >= 10 {
				amount = 3
			} else if n >= 3 {
				amount = 2
			}
			m.Routes = append(m.Routes, activityRoute{r[0], r[1], amount})
		}
	}
	b, _ := json.Marshal(m)
	return b
}

// stop ends every stream before the app closes its database, waiting for a read under way.
func (h *activityHub) stop() {
	h.readMu.Lock()
	h.stopped = true
	h.readMu.Unlock()
	h.mu.Lock()
	defer h.mu.Unlock()
	for c := range h.viewers {
		h.drop(c)
	}
}

func (h *activityHub) watched() bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.viewers) > 0
}

// run sends a message a second until nobody is left. One message is built for everyone, and a viewer that hasn't
// taken its last few misses this one.
func (h *activityHub) run(app core.App) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for i := 1; ; i++ {
		<-t.C
		on := h.enabled(app)
		h.mu.Lock()
		if !on {
			for c := range h.viewers {
				h.drop(c)
			}
		}
		if len(h.viewers) == 0 {
			h.running = false
			clear(h.bursts)
			clear(h.routes)
			for _, f := range h.flows {
				f.prev = int(f.mean) // the next batch may be hours away
			}
			h.mu.Unlock()
			return
		}
		b := h.message(i%10 == 0, true)
		clear(h.bursts)
		clear(h.routes)
		for c := range h.viewers {
			select {
			case c <- b:
			default:
			}
		}
		h.mu.Unlock()
	}
}

// drop ends a viewer's stream; h.mu is held.
func (h *activityHub) drop(c chan []byte) {
	ip, ok := h.viewers[c]
	if !ok {
		return
	}
	delete(h.viewers, c)
	if h.perIP[ip]--; h.perIP[ip] <= 0 {
		delete(h.perIP, ip)
	}
	close(c)
}

var errActivityFull = errors.New("too many viewers")

func (h *activityHub) join(app core.App, ip string) (chan []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if len(h.viewers) >= activityMax || h.perIP[ip] >= activityMaxPerIP {
		return nil, errActivityFull
	}
	c := make(chan []byte, 4)
	c <- h.message(true, false)
	h.viewers[c] = ip
	h.perIP[ip]++
	if !h.running {
		h.running = true
		go h.run(app)
	}
	return c, nil
}

func (h *activityHub) handleSnapshot(re *core.RequestEvent) error {
	if !h.enabled(re.App) {
		return apis.NewNotFoundError("", nil)
	}
	h.mu.Lock()
	b := h.message(true, false)
	h.mu.Unlock()
	re.Response.Header().Set("Cache-Control", "public, max-age=10")
	return re.JSON(http.StatusOK, json.RawMessage(b))
}

// activityAddr is the visitor's address, for the limit per address: Cloudflare is in front of the mothership.
func activityAddr(r *http.Request) string {
	if ip := r.Header.Get("CF-Connecting-IP"); ip != "" {
		return ip
	}
	ip, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return ip
}

func (h *activityHub) handleStream(re *core.RequestEvent) error {
	if !h.enabled(re.App) {
		return apis.NewNotFoundError("", nil)
	}
	c, err := h.join(re.App, activityAddr(re.Request))
	if err != nil {
		re.Response.Header().Set("Retry-After", "60")
		return apis.NewApiError(http.StatusServiceUnavailable, "Too many viewers. Read /api/fleet/activity instead.", nil)
	}
	defer func() {
		h.mu.Lock()
		h.drop(c)
		h.mu.Unlock()
	}()

	re.Response.Header().Set("Content-Type", "text/event-stream")
	re.Response.Header().Set("Cache-Control", "no-store")
	re.Response.Header().Set("X-Accel-Buffering", "no")
	rc := http.NewResponseController(re.Response)
	for {
		select {
		case <-re.Request.Context().Done():
			return nil
		case b, ok := <-c:
			if !ok {
				return nil
			}
			// the server's own write limit covers a whole response, so each message gets its own
			if err := rc.SetWriteDeadline(time.Now().Add(activityWriteWait)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				return nil
			}
			if _, err := re.Response.Write(append(append([]byte("data: "), b...), '\n', '\n')); err != nil {
				return nil
			}
			if err := rc.Flush(); err != nil {
				return nil
			}
		}
	}
}
