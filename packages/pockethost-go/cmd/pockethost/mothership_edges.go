package main

import (
	"encoding/json"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/types"
)

// An edge that hasn't sent a heartbeat for edgeStaleAfter is stale, and for edgeOfflineAfter offline.
const (
	edgeStaleAfter   = 30 * time.Second
	edgeOfflineAfter = 60 * time.Second
)

var regionSlugRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,14}$`)

// registerEdgeRoutes is what edges call all the time, plus the instance status resets: POST /api/edge/heartbeat,
// POST /api/mirror (an edge's report of the instances it runs) and POST /api/instances/runtime/reset, all superuser.
func registerEdgeRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/edge/heartbeat", handleEdgeHeartbeat).Bind(apis.RequireSuperuserAuth())
	// 30 a second while someone watches: only failures are logged
	e.Router.POST("/api/edge/live", handleEdgeLive).Bind(apis.RequireSuperuserAuth(), apis.SkipSuccessActivityLog())
	e.Router.POST("/api/mirror", handleMirrorReport).Bind(apis.Gzip(), apis.RequireSuperuserAuth())
	e.Router.POST("/api/instances/runtime/reset", func(re *core.RequestEvent) error {
		n, err := resetInstancesIdle(re.App)
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]any{"ok": true, "reset": n})
	}).Bind(apis.RequireSuperuserAuth())

	e.App.Cron().MustAdd("edges-stale", "* * * * *", func() {
		if err := markStaleEdges(e.App, time.Now()); err != nil {
			e.App.Logger().Error("mothership: mark stale edges", "error", err)
		}
	})
}

type heartbeatBody struct {
	EdgeID      string `json:"edge_id"`
	Label       any    `json:"label"`
	Status      any    `json:"status"`
	Region      any    `json:"region"`
	InternalURL any    `json:"internal_url"`
	Stats       any    `json:"stats"`
	Runtime     string `json:"runtime"`
	PocketOne   string `json:"pocketone"`
	PocketBase  string `json:"pocketbase"`
	// nil from an edge that doesn't report them
	OutgoingIPv4 *string `json:"outgoing_ipv4"`
	OutgoingIPv6 *string `json:"outgoing_ipv6"`
}

// edgeVersionRe is a version an edge may report for its runtime ("0.0.1-alpha.13", "0.0.2-dev+87f81fd2", "0.43.1").
var edgeVersionRe = regexp.MustCompile(`^[0-9A-Za-z.+-]{1,40}$`)

// setEdgeRuntime keeps what the edge's instances run (edge.Runtime): docker, or pocker with the PocketOne and
// PocketBase versions every instance on it runs. Customers read them in the edge_regions view. A heartbeat without
// a runtime (an edge from before this) leaves the last one.
func setEdgeRuntime(rec *core.Record, runtime, pocketone, pocketbase string) {
	if runtime != "docker" && runtime != "pocker" {
		return
	}
	rec.Set("runtime", runtime)
	ver := func(v string) string {
		if runtime == "pocker" && edgeVersionRe.MatchString(v) {
			return v
		}
		return ""
	}
	rec.Set("pocketone", ver(pocketone))
	rec.Set("pocketbase", ver(pocketbase))
}

// setEdgeOutgoing keeps the addresses the edge's instances call out from. Customers read them in the edge_regions
// view, to give to services that only accept known addresses. "" clears one (the edge has none of that kind); a
// heartbeat without them, or with something that isn't a public address, leaves the last ones.
func setEdgeOutgoing(rec *core.Record, v4, v6 *string) {
	set := func(field string, v *string, is func(netip.Addr) bool) {
		if v == nil {
			return
		}
		if *v != "" {
			a, err := netip.ParseAddr(*v)
			if err != nil || !is(a) || a.Zone() != "" || !a.IsGlobalUnicast() || a.IsPrivate() {
				return
			}
		}
		rec.Set(field, *v)
	}
	set("outgoing_ipv4", v4, netip.Addr.Is4)
	set("outgoing_ipv6", v6, netip.Addr.Is6)
}

// saveChanged saves only the fields of rec that changed since it was loaded, so a write to its other fields in the
// meantime (an owner's setting, a block) stays.
func saveChanged(app core.App, rec *core.Record) error {
	return app.Save(rec.IgnoreUnchangedFields(true))
}

func handleEdgeHeartbeat(re *core.RequestEvent) error {
	var body heartbeatBody
	if err := re.BindBody(&body); err != nil || body.EdgeID == "" {
		return apis.NewBadRequestError("edge_id is required", nil)
	}
	rec, err := re.App.FindFirstRecordByData("edges", "edge_id", body.EdgeID)
	if err != nil {
		col, err := re.App.FindCollectionByNameOrId("edges")
		if err != nil {
			return err
		}
		rec = core.NewRecord(col)
		rec.Set("edge_id", body.EdgeID)
		if label, ok := body.Label.(string); ok {
			rec.Set("label", label)
		} else {
			rec.Set("label", body.EdgeID)
		}
	}
	rec.Set("last_seen", types.NowDateTime())
	// a clean shutdown reports `offline`, so other edges stop routing to it at once
	if body.Status == "offline" {
		rec.Set("status", "offline")
	} else {
		rec.Set("status", "online")
	}
	if region, ok := body.Region.(string); ok && regionSlugRe.MatchString(region) {
		if err := ensureRegion(re.App, region); err != nil {
			return err
		}
		rec.Set("region", region)
	}
	if u, ok := body.InternalURL.(string); ok {
		rec.Set("internal_url", u)
	}
	if body.Stats == nil {
		body.Stats = map[string]any{}
	}
	rec.Set("stats", body.Stats)
	setEdgeRuntime(rec, body.Runtime, body.PocketOne, body.PocketBase)
	setEdgeOutgoing(rec, body.OutgoingIPv4, body.OutgoingIPv6)
	if err := saveChanged(re.App, rec); err != nil {
		return err
	}
	activity.heartbeat(body.EdgeID, body.Stats)
	// watch: someone has the Live page or the public activity stream open, so the edge sends live request samples (POST /api/edge/live)
	return re.JSON(http.StatusOK, map[string]any{"ok": true, "id": rec.Id, "watch": liveRequestsWatched(re.App)})
}

// ensureRegion makes the record for a region an edge reports for the first time, named after its slug; superusers
// set the name and country in the admin.
func ensureRegion(app core.App, slug string) error {
	if _, err := app.FindRecordById("regions", slug); err == nil {
		return nil
	}
	col, err := app.FindCollectionByNameOrId("regions")
	if err != nil {
		return err
	}
	r := core.NewRecord(col)
	r.Set("id", slug)
	r.Set("name", slug)
	return app.Save(r)
}

// markStaleEdges sets each edge's status from its last heartbeat.
func markStaleEdges(app core.App, now time.Time) error {
	edges, err := app.FindAllRecords("edges")
	if err != nil {
		return err
	}
	for _, rec := range edges {
		seen := rec.GetDateTime("last_seen")
		if seen.IsZero() {
			continue
		}
		status, age := "online", now.Sub(seen.Time())
		switch {
		case age > edgeOfflineAfter:
			status = "offline"
		case age > edgeStaleAfter:
			status = "stale"
		}
		if rec.GetString("status") != status {
			rec.Set("status", status)
			if err := saveChanged(app, rec); err != nil {
				return err
			}
		}
	}
	return nil
}

// handleMirrorReport is POST /api/mirror: an edge reports the instances it runs (and, when it just started, asks for
// every instance to be reset to idle first). GET /api/mirror, the edges' dump, is mothership_mirror.go.
func handleMirrorReport(re *core.RequestEvent) error {
	var body struct {
		ResetIdle bool            `json:"resetIdle"`
		Instances json.RawMessage `json:"instances"`
	}
	if err := re.BindBody(&body); err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	if body.ResetIdle {
		if _, err := resetInstancesIdle(re.App); err != nil {
			return err
		}
	}
	var live []map[string]any
	_ = json.Unmarshal(body.Instances, &live) // anything but a list reports nothing, as before
	updated, err := applyLiveInstances(re.App, live)
	if err != nil {
		return err
	}
	return re.JSON(http.StatusOK, map[string]any{"updated": updated})
}

// applyLiveInstances sets each reported instance's status (starting or running) when it's powered on and differs,
// saving per record so the dashboard's realtime clients see it. It returns how many changed.
func applyLiveInstances(app core.App, live []map[string]any) (int, error) {
	updated := 0
	for _, l := range live {
		id, _ := l["id"].(string)
		status, _ := l["status"].(string)
		id, status = strings.TrimSpace(id), strings.TrimSpace(status)
		if id == "" || (status != "starting" && status != "running") {
			continue
		}
		rec, err := app.FindRecordById("instances", id)
		if err != nil || !rec.GetBool("power") || rec.GetString("status") == status {
			continue
		}
		rec.Set("status", status)
		if err := saveChanged(app, rec); err != nil {
			return updated, err
		}
		updated++
	}
	return updated, nil
}

// resetInstancesIdle sets every instance that isn't idle to idle (at serve, and on POST /api/instances/runtime/reset).
func resetInstancesIdle(app core.App) (int, error) {
	recs, err := app.FindRecordsByFilter("instances", "status != 'idle'", "", 0, 0)
	if err != nil {
		return 0, err
	}
	for i, rec := range recs {
		rec.Set("status", "idle")
		if err := saveChanged(app, rec); err != nil {
			return i, err
		}
	}
	return len(recs), nil
}
