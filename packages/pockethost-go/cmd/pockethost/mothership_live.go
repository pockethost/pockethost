package main

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/subscriptions"
)

// The `live` admin add-on's realtime topics, superusers only. The requests topic carries the edges' live request
// samples (edge/live.go), relayed as they arrive and never stored.
const (
	livePlatformTopic  = "mothership/live/platform"
	liveViewStatsTopic = "mothership/live/view-stats"
	liveRequestsTopic  = "mothership/live/requests"
)

var liveInstanceStatuses = []string{"running", "starting", "porting", "vacuuming", "idle", "failed"}

type livePlatformStats struct {
	StatusCounts    map[string]int `json:"statusCounts"`
	TotalUsers      int            `json:"totalUsers"`
	VerifiedUsers   int            `json:"verifiedUsers"`
	UnverifiedUsers int            `json:"unverifiedUsers"`
	UpdatedAt       string         `json:"updatedAt"`
}

// liveViewStatsFields maps the stats view's columns to the topic's JSON keys.
var liveViewStatsFields = [][2]string{
	{"total_users", "totalUsers"},
	{"total_legacy_subscribers", "totalLegacySubscribers"},
	{"total_free_subscribers", "totalFreeSubscribers"},
	{"total_pro_subscribers", "totalProSubscribers"},
	{"total_pro_month_subscribers", "totalProMonthSubscribers"},
	{"total_pro_year_subscribers", "totalProYearSubscribers"},
	{"total_founder_subscribers", "totalFounderSubscribers"},
	{"total_flounder_subscribers", "totalFlounderSubscribers"},
	{"new_users_last_hour", "newUsersLastHour"},
	{"new_users_last_24_hours", "newUsersLast24Hours"},
	{"new_users_last_7_days", "newUsersLast7Days"},
	{"new_users_last_30_days", "newUsersLast30Days"},
	{"total_instances", "totalInstances"},
	{"total_instances_last_hour", "totalInstancesLastHour"},
	{"total_instances_last_24_hours", "totalInstancesLast24Hours"},
	{"total_instances_last_7_days", "totalInstancesLast7Days"},
	{"total_instances_last_30_days", "totalInstancesLast30Days"},
	{"new_instances_last_hour", "newInstancesLastHour"},
	{"new_instances_last_24_hours", "newInstancesLast24Hours"},
	{"new_instances_last_7_days", "newInstancesLast7Days"},
	{"new_instances_last_30_days", "newInstancesLast30Days"},
}

// liveStats feeds the `live` add-on: instance status and user counts kept current by record hooks and recounted every
// minute (the safety net for bulk writes that skip hooks, such as an edge's status reset), and the stats view's
// numbers, read every minute. Both are pushed to subscribed superusers when they change.
type liveStats struct {
	mu       sync.Mutex
	platform *livePlatformStats // nil until the first count
	view     map[string]any     // nil until the first read
}

func liveNow() string { return time.Now().UTC().Format("2006-01-02T15:04:05.000Z") }

func registerLiveStats(app core.App) *liveStats {
	l := &liveStats{}

	app.OnRealtimeSubscribeRequest().BindFunc(func(e *core.RealtimeSubscribeRequestEvent) error {
		wantsPlatform := slices.Contains(e.Subscriptions, livePlatformTopic)
		wantsView := slices.Contains(e.Subscriptions, liveViewStatsTopic)
		wantsRequests := slices.Contains(e.Subscriptions, liveRequestsTopic)
		if !wantsPlatform && !wantsView && !wantsRequests {
			return e.Next()
		}
		if !e.HasSuperuserAuth() {
			return apis.NewForbiddenError("Superuser required for live platform stats", nil)
		}
		if err := e.Next(); err != nil {
			return err
		}
		if wantsPlatform {
			l.sendTo(e.Client, livePlatformTopic, l.platformJSON())
		}
		if wantsView {
			l.sendTo(e.Client, liveViewStatsTopic, l.viewJSON())
		}
		return nil
	})

	app.OnRecordAfterCreateSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		l.bumpStatus(e.App, "", e.Record.GetString("status"))
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		l.bumpStatus(e.App, e.Record.Original().GetString("status"), e.Record.GetString("status"))
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		l.bumpStatus(e.App, e.Record.GetString("status"), "")
		return e.Next()
	})

	app.OnRecordAfterCreateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		l.bumpUsers(e.App, 1, e.Record.GetBool("verified"))
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		l.bumpUsers(e.App, -1, e.Record.GetBool("verified"))
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if v := e.Record.GetBool("verified"); v != e.Record.Original().GetBool("verified") {
			l.bumpVerified(e.App, v)
		}
		return e.Next()
	})
	return l
}

// serve starts the counts, the per-minute refresh and POST /api/admin/live/platform/refresh.
func (l *liveStats) serve(e *core.ServeEvent) {
	l.refresh(e.App)
	e.App.Cron().MustAdd("live-view-stats", "* * * * *", func() { l.refresh(e.App) })
	e.Router.POST("/api/admin/live/platform/refresh", func(re *core.RequestEvent) error {
		l.refresh(re.App)
		l.mu.Lock()
		defer l.mu.Unlock()
		return re.JSON(http.StatusOK, l.platform)
	}).Bind(apis.RequireSuperuserAuth())
}

// refresh recounts the platform stats and rereads the stats view, then pushes both.
func (l *liveStats) refresh(app core.App) {
	if p, err := countLivePlatform(app); err != nil {
		app.Logger().Error("mothership: live platform stats", "error", err)
	} else {
		l.mu.Lock()
		l.platform = p
		l.mu.Unlock()
		l.broadcast(app, livePlatformTopic, l.platformJSON())
	}
	if v, err := readLiveViewStats(app); err != nil {
		app.Logger().Error("mothership: live view stats", "error", err)
	} else {
		l.mu.Lock()
		l.view = v
		l.mu.Unlock()
		l.broadcast(app, liveViewStatsTopic, l.viewJSON())
	}
}

func countLivePlatform(app core.App) (*livePlatformStats, error) {
	p := &livePlatformStats{StatusCounts: map[string]int{}, UpdatedAt: liveNow()}
	for _, s := range liveInstanceStatuses {
		n, err := app.CountRecords("instances", dbx.HashExp{"status": s})
		if err != nil {
			return nil, err
		}
		p.StatusCounts[s] = int(n)
	}
	for col, dst := range map[string]*int{"users": &p.TotalUsers, "verified_users": &p.VerifiedUsers, "unverified_users": &p.UnverifiedUsers} {
		n, err := app.CountRecords(col)
		if err != nil {
			return nil, err
		}
		*dst = int(n)
	}
	return p, nil
}

func readLiveViewStats(app core.App) (map[string]any, error) {
	rec, err := app.FindFirstRecordByFilter("stats", "id != ''")
	if err != nil {
		return nil, err
	}
	v := map[string]any{"updatedAt": liveNow()}
	for _, f := range liveViewStatsFields {
		v[f[1]] = rec.GetFloat(f[0])
	}
	return v, nil
}

// update changes the platform counts (when they've been counted once) and pushes them.
func (l *liveStats) update(app core.App, fn func(p *livePlatformStats)) {
	l.mu.Lock()
	if l.platform == nil {
		l.mu.Unlock()
		return // the first count, at serve, includes this change
	}
	fn(l.platform)
	l.platform.UpdatedAt = liveNow()
	l.mu.Unlock()
	l.broadcast(app, livePlatformTopic, l.platformJSON())
}

func (l *liveStats) bumpStatus(app core.App, from, to string) {
	if !slices.Contains(liveInstanceStatuses, from) {
		from = ""
	}
	if !slices.Contains(liveInstanceStatuses, to) {
		to = ""
	}
	if from == to {
		return
	}
	l.update(app, func(p *livePlatformStats) {
		if from != "" {
			p.StatusCounts[from] = max(0, p.StatusCounts[from]-1)
		}
		if to != "" {
			p.StatusCounts[to]++
		}
	})
}

func (l *liveStats) bumpUsers(app core.App, delta int, verified bool) {
	l.update(app, func(p *livePlatformStats) {
		p.TotalUsers = max(0, p.TotalUsers+delta)
		if verified {
			p.VerifiedUsers = max(0, p.VerifiedUsers+delta)
		} else {
			p.UnverifiedUsers = max(0, p.UnverifiedUsers+delta)
		}
	})
}

func (l *liveStats) bumpVerified(app core.App, verified bool) {
	d := 1
	if !verified {
		d = -1
	}
	l.update(app, func(p *livePlatformStats) {
		p.VerifiedUsers = max(0, p.VerifiedUsers+d)
		p.UnverifiedUsers = max(0, p.UnverifiedUsers-d)
	})
}

func (l *liveStats) platformJSON() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.platform == nil {
		return nil
	}
	b, _ := json.Marshal(l.platform)
	return b
}

func (l *liveStats) viewJSON() []byte {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.view == nil {
		return nil
	}
	b, _ := json.Marshal(l.view)
	return b
}

func (l *liveStats) sendTo(c subscriptions.Client, topic string, data []byte) {
	if data != nil {
		c.Send(subscriptions.Message{Name: topic, Data: data})
	}
}

func (l *liveStats) broadcast(app core.App, topic string, data []byte) {
	if data == nil {
		return
	}
	for _, c := range app.SubscriptionsBroker().Clients() {
		if c.HasSubscription(topic) {
			c.Send(subscriptions.Message{Name: topic, Data: data})
		}
	}
}
