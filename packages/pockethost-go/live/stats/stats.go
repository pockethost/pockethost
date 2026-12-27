// Package stats is the Stats tab of the mothership's Fleet page in Superdash, at /_/platform-stats: subscribers by plan,
// and new users and instances over time, from the `stats` view.
package stats

import (
	"embed"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/pockethost/pockethost/packages/pockethost-go/live"
	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name, and the page's address under /_/. PocketOne has a "stats" extension already.
const Name = "platform-stats"

// Topic has the view's numbers, read every minute. The `live` admin add-on follows it too.
const Topic = "mothership/live/view-stats"

//go:embed all:superdash
var superdashFiles embed.FS

// fields maps the stats view's columns to the topic's JSON keys.
var fields = [][2]string{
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

// Extension reads the stats view every minute and sends its numbers.
type Extension struct{ topic *live.Topic }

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
		if err := e.Next(); err != nil {
			return err
		}
		read := func() {
			if err := x.read(e.App); err != nil {
				e.App.Logger().Error("mothership: platform stats", "error", err)
			}
		}
		read()
		return e.App.Cron().Add("live-view-stats", "* * * * *", read)
	})
	return nil
}

func (x *Extension) read(app core.App) error {
	rec, err := app.FindFirstRecordByFilter("stats", "id != ''")
	if err != nil {
		return err
	}
	v := map[string]any{"updatedAt": live.Now()}
	for _, f := range fields {
		v[f[1]] = rec.GetFloat(f[0])
	}
	return x.topic.Send(v)
}
