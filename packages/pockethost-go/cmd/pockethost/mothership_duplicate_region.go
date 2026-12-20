package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// Duplicate into another region (Ben, 2026-12-18): Duplicate takes a region. A copy in its original's region stays on
// the original's edge (the edge copies the folder on its own disk); in another region it goes to that region's edge
// with room for it and a random duplicateToken, and that edge pulls the folder from the original's edge
// (edge/duplicate_remote.go). This is how instances leave sfo-2's docker edge: duplicate into a pocker region (the
// copy gets the newest PocketBase, as every copy does), test the copy, then rename. The original is never changed.
// GET /api/instance/{id}/duplicate says which regions have room for a copy.

const (
	// dockerRegion is sfo-2's region: the docker edge. Nothing new goes there, copies included.
	dockerRegion = "sfo"
	// copyUnmeasured is the size assumed for an instance whose disk use hasn't been measured yet.
	copyUnmeasured = int64(1 << 30)
	// copyDiskFloor is left free on an edge after a copy lands, for the edge's other instances and the copy's own
	// growth (backups, upgrade migrations, WAL). The edge keeps the same floor (copyDiskMargin in edge).
	copyDiskFloor = int64(4 << 30)
)

// regionOfInstance is the region of the edge an instance runs on (instances without an edge predate edges: sfo).
func regionOfInstance(app core.App, rec *core.Record) string {
	id := rec.GetString("edge")
	if id == "" {
		return dockerRegion
	}
	e, err := app.FindRecordById("edges", id)
	if err != nil {
		return ""
	}
	return e.GetString("region")
}

// sourceEdgeOf is the edge record an instance's files are on ("" for one without an edge when sfo has no record).
func sourceEdgeOf(app core.App, rec *core.Record) string {
	if id := rec.GetString("edge"); id != "" {
		return id
	}
	if e, err := app.FindFirstRecordByData("edges", "edge_id", dockerRegion); err == nil {
		return e.Id
	}
	return ""
}

// copyNeed is the free disk an edge must report to take a copy of the instance: its measured size plus a fifth, plus
// copyDiskFloor.
func copyNeed(app core.App, instanceID string) int64 {
	size := copyUnmeasured
	var row struct {
		Bytes    int64  `db:"disk_bytes"`
		Measured string `db:"disk_measured"`
	}
	err := app.DB().NewQuery("SELECT disk_bytes, disk_measured FROM instance_stats WHERE instance = {:id} LIMIT 1").
		Bind(dbx.Params{"id": instanceID}).One(&row)
	if err == nil && row.Measured != "" {
		size = row.Bytes
	}
	return size + size/5 + copyDiskFloor
}

// edgeDiskFree is the free disk an edge reported in its last heartbeat (stats.disk_free); false when it hasn't.
func edgeDiskFree(e *core.Record) (int64, bool) {
	var stats struct {
		DiskFree *int64 `json:"disk_free"`
	}
	raw, _ := json.Marshal(e.Get("stats"))
	if err := json.Unmarshal(raw, &stats); err != nil || stats.DiskFree == nil {
		return 0, false
	}
	return *stats.DiskFree, true
}

// copyTargets is, per region other than sfo, the edge a copy needing `need` bytes would go to: the healthy edge with
// room and the fewest instances, or nil when none has room (or none is healthy).
func copyTargets(app core.App, need int64, now time.Time) (map[string]*core.Record, error) {
	recs, err := app.FindAllRecords("edges")
	if err != nil {
		return nil, err
	}
	out := map[string]*core.Record{}
	counts := map[string]int64{}
	for _, e := range recs {
		region := e.GetString("region")
		if region == "" || region == dockerRegion {
			continue
		}
		if _, seen := out[region]; !seen {
			out[region] = nil
		}
		pe := placementEdge{ID: e.Id, Region: region, Status: e.GetString("status"), LastSeen: e.GetDateTime("last_seen").Time()}
		free, ok := edgeDiskFree(e)
		if !pe.healthyAt(now) || !ok || free < need {
			continue
		}
		if counts[e.Id], err = app.CountRecords("instances", dbx.HashExp{"edge": e.Id}); err != nil {
			return nil, err
		}
		if cur := out[region]; cur == nil || counts[e.Id] < counts[cur.Id] || counts[e.Id] == counts[cur.Id] && e.Id < cur.Id {
			out[region] = e
		}
	}
	return out, nil
}

// duplicatePlacement is where a copy of src goes for the region the caller asked for ("" = src's own): the edge, and
// a random token when that edge pulls the files from another one ("" when it copies them from its own disk).
func duplicatePlacement(app core.App, src *core.Record, srcEdge, region string, now time.Time) (string, string, error) {
	srcRegion := regionOfInstance(app, src)
	region = strings.TrimSpace(region)
	if region == "" {
		region = srcRegion
	}
	if region == dockerRegion {
		return "", "", apis.NewBadRequestError("The "+region+" region takes no new instances. Choose another region for the copy.", nil)
	}
	if region == srcRegion {
		return srcEdge, "", nil
	}
	if !regionNameRe.MatchString(region) {
		return "", "", apis.NewBadRequestError("Unknown region "+region+".", nil)
	}
	targets, err := copyTargets(app, copyNeed(app, src.Id), now)
	if err != nil {
		return "", "", err
	}
	target, known := targets[region]
	switch {
	case !known:
		return "", "", apis.NewBadRequestError("Unknown region "+region+".", nil)
	case target == nil:
		return "", "", apis.NewBadRequestError("There isn't room in "+region+" for a copy of this instance right now. Contact support.", nil)
	}
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	return target.Id, hex.EncodeToString(b), nil
}
