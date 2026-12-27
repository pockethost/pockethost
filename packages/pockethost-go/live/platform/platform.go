// Package platform is the Platform tab of the mothership's Fleet page in Superdash, at /_/platform: how many instances
// are in each status, how many users there are, and who's new.
package platform

import (
	"embed"
	"maps"
	"net/http"
	"slices"
	"sync"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/pockethost/pockethost/packages/pockethost-go/live"
	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name, and the page's address under /_/.
const Name = "platform"

// Topic has the counts: [Counts], each time one changes. The `live` admin add-on follows it too.
const Topic = "mothership/live/platform"

var statuses = []string{"running", "starting", "porting", "vacuuming", "idle", "failed"}

//go:embed all:superdash
var superdashFiles embed.FS

// Counts is what the page shows.
type Counts struct {
	StatusCounts    map[string]int `json:"statusCounts"`
	TotalUsers      int            `json:"totalUsers"`
	VerifiedUsers   int            `json:"verifiedUsers"`
	UnverifiedUsers int            `json:"unverifiedUsers"`
	UpdatedAt       string         `json:"updatedAt"`
}

// Extension keeps the counts current with record hooks, and counts again every minute for bulk writes that skip hooks,
// such as an edge's status reset.
type Extension struct {
	topic  *live.Topic
	mu     sync.Mutex
	counts *Counts // nil until the first count
}

// New returns the extension.
func New() *Extension { return &Extension{} }

// Name implements [extkit.Extension].
func (*Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (*Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("superdash.pages/v1")}
}

// Register implements [extkit.Extension].
func (x *Extension) Register(app core.App, _ extkit.Config) error {
	superdashv1.Contract.Provide(app, superdashv1.Folder(Name, superdashFiles, "superdash"))
	x.topic = live.NewTopic(app, Topic)

	app.OnServe().BindFunc(func(e *core.ServeEvent) error {
		e.Router.POST("/api/admin/live/platform/refresh", func(re *core.RequestEvent) error {
			c, err := x.Recount(re.App)
			if err != nil {
				return err
			}
			return re.JSON(http.StatusOK, c)
		}).Bind(apis.RequireSuperuserAuth())
		if err := e.Next(); err != nil {
			return err
		}
		recount := func() {
			if _, err := x.Recount(e.App); err != nil {
				e.App.Logger().Error("mothership: platform counts", "error", err)
			}
		}
		recount()
		return e.App.Cron().Add("live-platform", "* * * * *", recount)
	})

	app.OnRecordAfterCreateSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		x.bumpStatus("", e.Record.GetString("status"))
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		x.bumpStatus(e.Record.Original().GetString("status"), e.Record.GetString("status"))
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("instances").BindFunc(func(e *core.RecordEvent) error {
		x.bumpStatus(e.Record.GetString("status"), "")
		return e.Next()
	})

	app.OnRecordAfterCreateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		x.bumpUsers(1, e.Record.GetBool("verified"))
		return e.Next()
	})
	app.OnRecordAfterDeleteSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		x.bumpUsers(-1, e.Record.GetBool("verified"))
		return e.Next()
	})
	app.OnRecordAfterUpdateSuccess("users").BindFunc(func(e *core.RecordEvent) error {
		if v := e.Record.GetBool("verified"); v != e.Record.Original().GetBool("verified") {
			x.bumpVerified(v)
		}
		return e.Next()
	})
	return nil
}

// Recount counts everything in the database and sends it.
func (x *Extension) Recount(app core.App) (*Counts, error) {
	c := &Counts{StatusCounts: map[string]int{}, UpdatedAt: live.Now()}
	for _, s := range statuses {
		n, err := app.CountRecords("instances", dbx.HashExp{"status": s})
		if err != nil {
			return nil, err
		}
		c.StatusCounts[s] = int(n)
	}
	for col, dst := range map[string]*int{"users": &c.TotalUsers, "verified_users": &c.VerifiedUsers, "unverified_users": &c.UnverifiedUsers} {
		n, err := app.CountRecords(col)
		if err != nil {
			return nil, err
		}
		*dst = int(n)
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	x.counts = c
	sent := *c
	sent.StatusCounts = maps.Clone(c.StatusCounts)
	return &sent, x.topic.Send(c)
}

// update changes the counts, once there are any, and sends them.
func (x *Extension) update(change func(c *Counts)) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.counts == nil {
		return // the first count, at serve, includes this change
	}
	change(x.counts)
	x.counts.UpdatedAt = live.Now()
	_ = x.topic.Send(x.counts) // it's always JSON
}

func (x *Extension) bumpStatus(from, to string) {
	if !slices.Contains(statuses, from) {
		from = ""
	}
	if !slices.Contains(statuses, to) {
		to = ""
	}
	if from == to {
		return
	}
	x.update(func(c *Counts) {
		if from != "" {
			c.StatusCounts[from] = max(0, c.StatusCounts[from]-1)
		}
		if to != "" {
			c.StatusCounts[to]++
		}
	})
}

func (x *Extension) bumpUsers(delta int, verified bool) {
	x.update(func(c *Counts) {
		c.TotalUsers = max(0, c.TotalUsers+delta)
		if verified {
			c.VerifiedUsers = max(0, c.VerifiedUsers+delta)
		} else {
			c.UnverifiedUsers = max(0, c.UnverifiedUsers+delta)
		}
	})
}

func (x *Extension) bumpVerified(verified bool) {
	d := 1
	if !verified {
		d = -1
	}
	x.update(func(c *Counts) {
		c.VerifiedUsers = max(0, c.VerifiedUsers+d)
		c.UnverifiedUsers = max(0, c.UnverifiedUsers-d)
	})
}
