package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// registerInstanceRoutes is the dashboard's instance endpoints, for the signed-in user who owns the instance:
// POST /api/instance (create, placed on the least busy healthy edge in the chosen region), PUT /api/instance/{id}
// (update; `secretsPatch` changes one secret without sending the rest), POST /api/instance/{id}/duplicate and
// DELETE /api/instance/{id}. POST /api/instance/{id}/duplicate/check asks the copy's edge to run the move checks on a
// copy again (duplicate.go in edge). The instances record rules (versions, custom domains, ...) still run on every save.
func registerInstanceRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/instance", handleInstanceCreate)
	e.Router.PUT("/api/instance/{id}", handleInstanceUpdate)
	e.Router.GET("/api/instance/{id}/duplicate", handleDuplicateOptions)
	e.Router.POST("/api/instance/{id}/duplicate", handleInstanceDuplicate)
	e.Router.POST("/api/instance/{id}/duplicate/check", handleDuplicateCheck)
	e.Router.DELETE("/api/instance/{id}", handleInstanceDelete)
}

// instanceCaller is the signed-in PocketHost user's id, for acting on instance id ("" to create one). Superusers own no
// instances (403). A token or MCP connection holding `instances` for some instances only may act on just those
// (others look missing) and can't create one.
func instanceCaller(re *core.RequestEvent, id string) (string, error) {
	if re.Auth == nil {
		return "", apis.NewUnauthorizedError("Sign in to the dashboard.", nil)
	}
	if re.Auth.Collection().Name != "users" {
		return "", apis.NewForbiddenError("Only PocketHost users have instances.", nil)
	}
	if !instanceScopeAllows(re, id, true) {
		if id == "" {
			return "", apis.NewForbiddenError("This token is limited to some instances, so it can't create one.", nil)
		}
		return "", apis.NewNotFoundError("Instance not found, or you cannot access it.", nil)
	}
	return re.Auth.Id, nil
}

// ownedInstance loads an instance the caller owns. Missing and not owned look the same.
func ownedInstance(app core.App, uid, id string) (*core.Record, error) {
	rec, err := app.FindRecordById("instances", id)
	if err == nil {
		if owner, _ := instanceOwner(app, rec.Id); owner == uid {
			return rec, nil
		}
	}
	return nil, apis.NewNotFoundError("Instance not found, or you cannot access it.", nil)
}

var secretKeyRe = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)

func instanceNameError(name string) string {
	if instanceNameRe.MatchString(name) {
		return ""
	}
	return "Instance name must begin with a letter, be between 3-40 characters, and can only contain a-z, 0-9, and hyphen (-)."
}

// checkNewInstanceName is the name rules for a new or renamed instance.
func checkNewInstanceName(app core.App, name string) error {
	if msg := instanceNameError(name); msg != "" {
		return apis.NewBadRequestError(msg, nil)
	}
	if !instanceNameFree(app, name) {
		return apis.NewBadRequestError("Instance name "+name+" is not available.", nil)
	}
	return nil
}

// ---------------------------------------------------------------------------------------------------------------
// create

// defaultRegion is where a create that names no region goes (the Bay Area's pocker region; sfo-2 takes nothing new).
const defaultRegion = "sjc"

// duplicateCopied are the instances fields a copy takes from its source as they are.
var duplicateCopied = []string{
	"dev",
	"autoVacuum",
	"secrets",    // carries PB_ENCRYPTION_KEY, which the copy needs for encrypted settings
	"webhooks",   // the copy's crons run once it's powered on, like the source's
	"firewall",   // the operator's rate-limit overrides (ip_hourly, instance_hourly, ip_concurrent, instance_concurrent)
	"notes",      // the operator's notes about the app
	"extensions", // the operator's per-instance extension switches (mcp, api-tokens, oauth-server, ...)
}

// duplicateNotCopied are the other instances fields, and why a copy doesn't take them from its source. Every field of
// the instances collection is in exactly one of the two lists (TestDuplicateCoversEveryField).
var duplicateNotCopied = map[string]string{
	"id":                "the copy's own",
	"subdomain":         "the name the owner chose for the copy",
	"status":            "the copy starts idle",
	"power":             "the copy starts off",
	"version":           "the copy runs the newest selectable version",
	"edge":              "placed by duplicatePlacement",
	"suspension":        "a suspended instance can't be duplicated",
	"cname":             "unique: the region move moves it to the copy at the swap",
	"cname_active":      "nothing reads it",
	"idleTtl":           "nothing reads it (the Node edge's per-instance idle time)",
	"duplicateOf":       "set to the source",
	"duplicateStatus":   "the copy's own copy state",
	"duplicateError":    "the copy's own copy state",
	"duplicateToken":    "the copy's own copy state",
	"duplicateFindings": "the copy's own move checks",
	"duplicateCheck":    "the copy's own move checks",
	"blocked":           "owner-derived: written in the copy's own save (mothership_owners.go)",
	"superusers":        "owner-derived: written in the copy's own save",
	"trusted_ips":       "owner-derived: the owner's trusted IPs, written in the copy's own save",
	"owners":            "owner-derived: written in the copy's own save",
	"created":           "autodate",
	"updated":           "autodate",
}

// copyDuplicateFields sets the duplicateCopied fields of dst from src.
func copyDuplicateFields(dst, src *core.Record) {
	for _, f := range duplicateCopied {
		dst.Set(f, src.Get(f))
	}
}

var regionNameRe = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

func handleInstanceCreate(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, "")
	if err != nil {
		return err
	}
	var body struct {
		Subdomain string `json:"subdomain"`
		Region    string `json:"region"`
	}
	if err := re.BindBody(&body); err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	version := "" // owners don't choose a version: the region's edges run their own PocketBase
	if vs := selectableVersions(re.App); len(vs) > 0 {
		version = vs[0]
	}
	region := strings.TrimSpace(body.Region)
	if region == "" {
		region = defaultRegion
	}
	if body.Subdomain == "" {
		return apis.NewBadRequestError("Subdomain is required when creating an instance.", nil)
	}
	if err := checkNewInstanceName(re.App, body.Subdomain); err != nil {
		return err
	}
	if err := checkCanCreateInstance(re.App, uid); err != nil {
		return err
	}

	// the customer picks the region; the mothership picks the edge inside it
	unknown := apis.NewBadRequestError("Unknown region "+region+".", nil)
	if region == dockerRegion {
		return apis.NewBadRequestError("The "+region+" region takes no new instances. Choose another region.", nil)
	}
	if !regionNameRe.MatchString(region) {
		return unknown
	}
	if _, err := re.App.FindRecordById("regions", region); err != nil {
		return unknown
	}
	edgeRecs, err := re.App.FindRecordsByFilter("edges", "region = {:region}", "", 0, 0, dbx.Params{"region": region})
	if err != nil {
		return err
	}
	if len(edgeRecs) == 0 {
		return unknown
	}
	edges := make([]placementEdge, 0, len(edgeRecs))
	counts := map[string]int64{}
	for _, r := range edgeRecs {
		edges = append(edges, placementEdge{ID: r.Id, Region: r.GetString("region"), Status: r.GetString("status"), LastSeen: r.GetDateTime("last_seen").Time()})
		if counts[r.Id], err = re.App.CountRecords("instances", dbx.HashExp{"edge": r.Id}); err != nil {
			return err
		}
	}
	edge := pickEdgeForRegion(edges, counts, region, time.Now())
	if edge == nil {
		return apis.NewBadRequestError("The "+region+" region is temporarily unavailable. Please try again in a minute.", nil)
	}

	col, err := re.App.FindCollectionByNameOrId("instances")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("subdomain", body.Subdomain)
	rec.Set("power", true)
	rec.Set("status", "idle")
	rec.Set("version", version)
	rec.Set("edge", edge.ID)
	rec.Set("dev", true)
	rec.Set("autoVacuum", true)
	if err := re.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(rec); err != nil {
			return err
		}
		return addInstanceOwner(tx, rec.Id, uid, true)
	}); err != nil {
		return err
	}
	return re.JSON(http.StatusOK, map[string]any{"instance": rec})
}

// edgeHealthyWindow is how long an edge may go without a heartbeat before it takes no new instances.
const edgeHealthyWindow = 30 * time.Second

type placementEdge struct {
	ID, Region, Status string
	LastSeen           time.Time
}

func (e placementEdge) healthyAt(now time.Time) bool {
	return e.Status != "offline" && !e.LastSeen.IsZero() && now.Sub(e.LastSeen) <= edgeHealthyWindow
}

// pickEdgeForRegion is the healthy edge in region with the fewest instances (ties by id), or nil when none is healthy.
func pickEdgeForRegion(edges []placementEdge, counts map[string]int64, region string, now time.Time) *placementEdge {
	var ok []placementEdge
	for _, e := range edges {
		if e.Region == region && e.healthyAt(now) {
			ok = append(ok, e)
		}
	}
	if len(ok) == 0 {
		return nil
	}
	sort.Slice(ok, func(i, j int) bool {
		if counts[ok[i].ID] != counts[ok[j].ID] {
			return counts[ok[i].ID] < counts[ok[j].ID]
		}
		return ok[i].ID < ok[j].ID
	})
	return &ok[0]
}

// ---------------------------------------------------------------------------------------------------------------
// update

type instanceUpdateFields struct {
	Subdomain    *string            `json:"subdomain"`
	Power        *bool              `json:"power"`
	Version      *string            `json:"version"` // refused: owners can't change the version
	Secrets      map[string]string  `json:"secrets"`
	SecretsPatch map[string]*string `json:"secretsPatch"`
	Webhooks     json.RawMessage    `json:"webhooks"`
	SyncAdmin    *bool              `json:"syncAdmin"`
	AutoVacuum   *bool              `json:"autoVacuum"`
	Dev          *bool              `json:"dev"`
	Cname        *string            `json:"cname"`
}

func handleInstanceUpdate(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	var body struct {
		Fields instanceUpdateFields `json:"fields"`
	}
	if err := re.BindBody(&body); err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	f := body.Fields
	if f.Version != nil {
		return apis.NewBadRequestError("PocketBase versions can't be changed.", nil)
	}
	rec, err := ownedInstance(re.App, uid, re.Request.PathValue("id"))
	if err != nil {
		return err
	}

	secrets := f.Secrets
	if f.SecretsPatch != nil {
		if f.Secrets != nil {
			return apis.NewBadRequestError("Send either secrets or secretsPatch, not both.", nil)
		}
		secrets = applySecretsPatch(instanceSecrets(rec), f.SecretsPatch)
	}
	if secrets != nil {
		if bad := invalidSecretKey(secrets); bad != "" {
			return apis.NewBadRequestError("Invalid secret name "+bad+": use A-Z, 0-9 and _, starting with a letter.", nil)
		}
	}

	renaming := f.Subdomain != nil && *f.Subdomain != rec.GetString("subdomain")
	if renaming {
		if err := checkNewInstanceName(re.App, *f.Subdomain); err != nil {
			return err
		}
	}

	// Hostnames are case-insensitive: stored lowercase. Saving a domain registers it with Cloudflare even when it's
	// unchanged, so saving again re-adds one the daily sweep removed; a working entry is left alone.
	var newCname *string
	if f.Cname != nil {
		c := strings.ToLower(strings.TrimSpace(*f.Cname))
		newCname = &c
	}
	if newCname != nil && *newCname != "" {
		if err := cloudflareFromEnv().ensure(*newCname); err != nil {
			re.App.Logger().Error("instance: register custom hostname", "instance", rec.Id, "cname", *newCname, "error", err)
		}
	}

	// Every setting changes on a running instance too; the edge's runtime applies it. A custom domain or autoVacuum
	// change applies live. A rename, dev, secrets or the synced login restarts it: pocker at once, docker on its next
	// request.
	_, syncLogin := instanceOwner(re.App, rec.Id)
	syncLoginChanging := f.SyncAdmin != nil && *f.SyncAdmin != syncLogin

	// powering on counts against the plan; re-saving an instance that is already on never fails
	if f.Power != nil && *f.Power && !rec.GetBool("power") {
		if msg := duplicatePowerOnError(rec.GetString("duplicateStatus"), rec.GetString("duplicateError")); msg != "" {
			return apis.NewBadRequestError(msg, nil)
		}
		if err := checkCanPowerOn(re.App, uid, rec.Id); err != nil {
			return err
		}
	}

	if err := re.App.RunInTransaction(func(tx core.App) error {
		// load it again: an edge's report or another edit may have been saved since (Cloudflare can take seconds)
		rec, err := tx.FindRecordById("instances", rec.Id)
		if err != nil {
			return err
		}
		if f.Subdomain != nil {
			rec.Set("subdomain", *f.Subdomain)
		}
		if f.Power != nil {
			rec.Set("power", *f.Power)
		}
		if f.SecretsPatch != nil {
			secrets = applySecretsPatch(instanceSecrets(rec), f.SecretsPatch)
		}
		if secrets != nil {
			rec.Set("secrets", secrets)
		}
		if len(f.Webhooks) > 0 && string(f.Webhooks) != "null" {
			rec.Set("webhooks", f.Webhooks)
		}
		if f.AutoVacuum != nil {
			rec.Set("autoVacuum", *f.AutoVacuum)
		}
		if f.Dev != nil {
			rec.Set("dev", *f.Dev)
		}
		if newCname != nil {
			rec.Set("cname", *newCname)
		}
		if err := tx.Save(rec); err != nil {
			return err
		}
		if syncLoginChanging {
			return setSyncLogin(tx, rec.Id, *f.SyncAdmin)
		}
		return nil
	}); err != nil {
		return err
	}
	return re.JSON(http.StatusOK, map[string]any{"status": "ok"})
}

func instanceSecrets(rec *core.Record) map[string]string {
	secrets := map[string]string{}
	_ = json.Unmarshal([]byte(rec.GetString("secrets")), &secrets)
	return secrets
}

// applySecretsPatch applies { KEY: value | null } to a secrets map (null removes the key).
func applySecretsPatch(current map[string]string, patch map[string]*string) map[string]string {
	next := make(map[string]string, len(current))
	for k, v := range current {
		next[k] = v
	}
	for k, v := range patch {
		if v == nil {
			delete(next, k)
		} else {
			next[k] = *v
		}
	}
	return next
}

// invalidSecretKey is the first key (in sorted order) that isn't A-Z, 0-9 and _ starting with a letter, or "".
func invalidSecretKey(secrets map[string]string) string {
	keys := make([]string, 0, len(secrets))
	for k := range secrets {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !secretKeyRe.MatchString(k) {
			return k
		}
	}
	return ""
}

// setSyncLogin turns the owner's login sync into the instance on or off.
func setSyncLogin(app core.App, instanceID string, on bool) error {
	row, err := app.FindFirstRecordByFilter("instance_owners", "instance = {:id}", dbx.Params{"id": instanceID})
	if err != nil {
		return apis.NewBadRequestError("This instance has no owner.", nil)
	}
	row.Set("sync_login", on)
	return app.Save(row)
}

// ---------------------------------------------------------------------------------------------------------------
// duplicate

// handleInstanceDuplicate makes a powered-off copy, on the newest selectable version, with the source's settings: on
// the source's edge, or, when the body names another region, on that region's edge with room for it (see
// mothership_duplicate_region.go). The copy's edge then copies the files (duplicateStatus copying -> ready or failed).
// The source must be off, so the copy is consistent and its hooks never run in two places.
func handleInstanceDuplicate(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, "") // makes a new instance: needs every instance, like create
	if err != nil {
		return err
	}
	src, err := ownedInstance(re.App, uid, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	var body struct {
		Subdomain string `json:"subdomain"`
		Region    string `json:"region"`
	}
	if err := re.BindBody(&body); err != nil {
		return apis.NewBadRequestError("Invalid body.", err)
	}
	name := strings.ToLower(strings.TrimSpace(body.Subdomain))
	srcEdge := sourceEdgeOf(re.App, src)

	if msg := duplicateSourceError(src.GetBool("power"), src.GetString("status"), src.GetString("suspension"),
		src.GetString("duplicateStatus"), srcEdge); msg != "" {
		return apis.NewBadRequestError(msg, nil)
	}
	if name == "" {
		return apis.NewBadRequestError("Choose a name for the copy.", nil)
	}
	edge, token, err := duplicatePlacement(re.App, src, srcEdge, body.Region, time.Now())
	if err != nil {
		return err
	}
	if err := checkNewInstanceName(re.App, name); err != nil {
		return err
	}
	if err := checkCanCreateCopy(re.App, uid, src.Id); err != nil {
		return err
	}
	vs := selectableVersions(re.App)
	if len(vs) == 0 {
		return apis.NewBadRequestError("No PocketBase version is available right now.", nil)
	}

	col, err := re.App.FindCollectionByNameOrId("instances")
	if err != nil {
		return err
	}
	rec := core.NewRecord(col)
	rec.Set("subdomain", name)
	rec.Set("power", false)
	rec.Set("status", "idle")
	rec.Set("version", vs[0])
	rec.Set("edge", edge) // the source's edge reads the files from its own disk; another region's pulls them
	copyDuplicateFields(rec, src)
	rec.Set("duplicateOf", src.Id)
	rec.Set("duplicateStatus", "copying")
	rec.Set("duplicateError", "")
	rec.Set("duplicateToken", token)
	_, syncLogin := instanceOwner(re.App, src.Id)
	if err := re.App.RunInTransaction(func(tx core.App) error {
		if err := tx.Save(rec); err != nil {
			return err
		}
		return addInstanceOwner(tx, rec.Id, uid, syncLogin)
	}); err != nil {
		return err
	}
	re.App.Logger().Info("instance: duplicated", "source", src.Id, "copy", rec.Id, "subdomain", name, "version", vs[0], "region", body.Region, "edge", edge)
	return re.JSON(http.StatusOK, map[string]any{"instance": rec})
}

// handleDuplicateCheck is POST /api/instance/{id}/duplicate/check: the owner fixed a finished copy and wants the move
// checks run again. It marks the copy duplicateCheck requested; the copy's edge runs the checks (stopping the copy for
// a moment) and stores the new findings.
func handleDuplicateCheck(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	rec, err := ownedInstance(re.App, uid, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	if msg := duplicateCheckError(rec.GetString("duplicateOf"), rec.GetString("duplicateStatus"), rec.GetString("suspension")); msg != "" {
		return apis.NewBadRequestError(msg, nil)
	}
	rec.Set("duplicateCheck", "requested")
	if err := saveChanged(re.App, rec); err != nil {
		return err
	}
	re.App.Logger().Info("instance: duplicate check requested", "instance", rec.Id)
	return re.JSON(http.StatusOK, map[string]any{"instance": rec})
}

// duplicateCheckError is why the move checks can't run again on this instance now, or "".
func duplicateCheckError(duplicateOf, duplicateStatus, suspension string) string {
	switch {
	case duplicateOf == "":
		return "Only a copy made with Duplicate can be checked."
	case duplicateStatus == "copying":
		return "This copy is still being made. It's checked when it's ready."
	case duplicateStatus == "failed":
		return "This copy failed, so there's nothing to check. Delete it and duplicate again."
	case suspension != "":
		return "This instance is suspended."
	}
	return ""
}

// handleDuplicateOptions is GET /api/instance/{id}/duplicate: the source's region (`region`) and, per other region,
// whether it has room for a copy (`regions`: slug -> true/false). sfo takes no copies.
func handleDuplicateOptions(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	src, err := ownedInstance(re.App, uid, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	targets, err := copyTargets(re.App, copyNeed(re.App, src.Id), time.Now())
	if err != nil {
		return err
	}
	srcRegion := regionOfInstance(re.App, src)
	regions := map[string]bool{}
	for region, e := range targets {
		regions[region] = e != nil
	}
	if srcRegion != dockerRegion && srcRegion != "" {
		regions[srcRegion] = true // a copy beside its original: same edge, same disk
	}
	return re.JSON(http.StatusOK, map[string]any{"region": srcRegion, "regions": regions})
}

// duplicateSourceError is why the source can't be duplicated now, or "".
func duplicateSourceError(power bool, status, suspension, duplicateStatus, edge string) string {
	switch {
	case suspension != "":
		return "This instance is suspended, so it can't be duplicated."
	case !instanceFullyOff(power, status):
		return "Power this instance off first, so the copy is consistent."
	case duplicateStatus == "copying":
		return "This instance is still being copied. Try again when it's ready."
	case duplicateStatus == "failed":
		return "This instance's own copy failed, so it can't be duplicated."
	case edge == "":
		return "This instance isn't placed on a server yet. Try again in a minute."
	}
	return ""
}

// duplicatePowerOnError is why an instance with this duplicateStatus can't be powered on, or "".
func duplicatePowerOnError(duplicateStatus, duplicateError string) string {
	switch duplicateStatus {
	case "copying":
		return "This copy is still being made. It can be powered on once it's ready."
	case "failed":
		if duplicateError != "" {
			return "This copy failed: " + duplicateError + ". Delete it and duplicate again."
		}
		return "This copy failed. Delete it and duplicate again."
	}
	return ""
}

// ---------------------------------------------------------------------------------------------------------------
// delete

// activeInstanceStatuses are the statuses where an instance's process is still up. Idle, failed and unknown mean
// nothing is running. Same set as the dashboard's ACTIVE_STATUSES (packages/dashboard/src/util/instancePower.ts).
var activeInstanceStatuses = map[string]bool{"starting": true, "running": true, "porting": true, "vacuuming": true}

// instanceFullyOff reports whether an instance is powered off and has stopped, so Delete and Duplicate may go ahead.
func instanceFullyOff(power bool, status string) bool {
	return !power && !activeInstanceStatuses[strings.ToLower(status)]
}

func handleInstanceDelete(re *core.RequestEvent) error {
	uid, err := instanceCaller(re, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	rec, err := ownedInstance(re.App, uid, re.Request.PathValue("id"))
	if err != nil {
		return err
	}
	if !instanceFullyOff(rec.GetBool("power"), rec.GetString("status")) {
		return apis.NewBadRequestError("Power this instance off first.", nil)
	}
	if err := re.App.Delete(rec); err != nil {
		return err
	}
	return re.JSON(http.StatusOK, map[string]any{"status": "ok"})
}

// ---------------------------------------------------------------------------------------------------------------
// plan limits (same rules and words as packages/server/src/common/instanceLimits.ts, which the dashboard shows).
// One addition here: a region move. An instance on sfo-2's docker edge with a copy in a pocker region counts once, as
// the copy, so an owner at their limit can move (Ben, 2026-12-19). It ends by itself on Feb 6, when what is left on
// sfo-2 is archived. The Node and Go over-limit sweeps are dry runs; the Go one has the same rule.

type limitInstance struct {
	ID          string
	Power       bool
	Archived    bool
	Docker      bool   // on sfo-2's docker edge (or not placed, which sourceEdgeOf reads as sfo-2)
	DuplicateOf string // instances.duplicateOf: the original this is a copy of
	Moving      bool   // set by markMoves: a docker original whose copy is in a pocker region; doesn't count
}

// markMoves sets Moving on each docker original that has a non-archived copy, owned by the same account, off the
// docker edge.
func markMoves(owned []limitInstance) {
	copied := map[string]bool{}
	for _, i := range owned {
		if i.DuplicateOf != "" && !i.Docker && !i.Archived {
			copied[i.DuplicateOf] = true
		}
	}
	for k := range owned {
		owned[k].Moving = owned[k].Docker && copied[owned[k].ID]
	}
}

// counts is whether an instance counts toward the plan.
func (i limitInstance) counts() bool { return !i.Archived && !i.Moving }

// isFirstMoveCopy is whether duplicating src (one of owned) into a region is the move of a docker original that has
// no copy in a region yet: that copy takes the original's place, so the create limit doesn't apply.
func isFirstMoveCopy(srcID string, owned []limitInstance) bool {
	for _, i := range owned {
		if i.ID == srcID {
			return i.Docker && !i.Moving && !i.Archived
		}
	}
	return false
}

type allowance struct{ Paid, Bonus int }

func (a allowance) total() int { return a.Paid + a.Bonus }

func plural(n int) string {
	if n == 1 {
		return "1 instance"
	}
	return fmt.Sprintf("%d instances", n)
}

// label is "3 instances" or "3 instances (2 paid + 1 bonus)".
func (a allowance) label() string {
	if a.Bonus > 0 {
		return fmt.Sprintf("%s (%d paid + %d bonus)", plural(a.total()), a.Paid, a.Bonus)
	}
	return plural(a.total())
}

// allowanceOf is the user's paid instances plus bonus ones, which count only while at least one is paid.
func allowanceOf(user *core.Record) allowance {
	a := allowance{Paid: max(0, user.GetInt("subscription_quantity"))}
	if a.Paid > 0 {
		a.Bonus = max(0, user.GetInt("bonus_instances"))
	}
	return a
}

// createLimitError is why the account can't create another instance, or "". Archived instances don't count.
func createLimitError(owned []limitInstance, a allowance) string {
	n := 0
	for _, i := range owned {
		if i.counts() {
			n++
		}
	}
	switch {
	case n < a.total():
		return ""
	case a.total() == 0:
		return "Your account doesn't include any instances yet. Add an instance to your plan to create one."
	}
	return fmt.Sprintf("Your plan includes %s and you have %d. Delete or archive one, or add instances to your plan.", a.label(), n)
}

// powerOnLimitError is why instanceID can't be powered on, or "". Only the other powered-on instances count.
func powerOnLimitError(instanceID string, owned []limitInstance, a allowance) string {
	on := 0
	for _, i := range owned {
		if i.Power && i.counts() && i.ID != instanceID {
			on++
		}
	}
	switch {
	case on < a.total():
		return ""
	case a.total() == 0:
		return "Your account doesn't include any instances yet. Add an instance to your plan to run one."
	}
	verb := "are"
	if on == 1 {
		verb = "is"
	}
	return fmt.Sprintf("Your plan includes %s and %d %s already running. Power one off, or add instances to your plan.", a.label(), on, verb)
}

// limitsOf is the user's allowance and owned instances.
func limitsOf(app core.App, uid string) ([]limitInstance, allowance, error) {
	user, err := app.FindRecordById("users", uid)
	if err != nil {
		return nil, allowance{}, err
	}
	recs, err := app.FindRecordsByFilter("instances", "instance_owners_via_instance.user ?= {:uid}", "", 0, 0, dbx.Params{"uid": uid})
	if err != nil {
		return nil, allowance{}, err
	}
	docker := dockerEdgeIDs(app)
	owned := make([]limitInstance, len(recs))
	for i, r := range recs {
		edge := r.GetString("edge")
		owned[i] = limitInstance{ID: r.Id, Power: r.GetBool("power"), Archived: strings.HasPrefix(r.GetString("suspension"), archivedSuspensionPrefix),
			Docker: edge == "" || docker[edge], DuplicateOf: r.GetString("duplicateOf")}
	}
	markMoves(owned)
	return owned, allowanceOf(user), nil
}

// dockerEdgeIDs is the ids of the edges that run docker (sfo-2).
func dockerEdgeIDs(app core.App) map[string]bool {
	out := map[string]bool{}
	recs, err := app.FindAllRecords("edges", dbx.HashExp{"runtime": "docker"})
	if err != nil {
		return out
	}
	for _, r := range recs {
		out[r.Id] = true
	}
	return out
}

// checkCanCreateInstance is a 402 when the user already owns every instance their plan includes.
func checkCanCreateInstance(app core.App, uid string) error {
	return checkCanCreateCopy(app, uid, "")
}

// checkCanCreateCopy is checkCanCreateInstance for a copy of srcID ("" for a new instance). The first copy of a
// docker original into a region needs only a plan, not a free instance: the original stops counting once it exists.
func checkCanCreateCopy(app core.App, uid, srcID string) error {
	owned, a, err := limitsOf(app, uid)
	if err != nil {
		return err
	}
	if srcID != "" && isFirstMoveCopy(srcID, owned) {
		owned = nil
	}
	if msg := createLimitError(owned, a); msg != "" {
		return apis.NewApiError(http.StatusPaymentRequired, msg, nil)
	}
	return nil
}

// checkCanPowerOn is a 402 when powering on instanceID would run more instances than the plan includes.
func checkCanPowerOn(app core.App, uid, instanceID string) error {
	owned, a, err := limitsOf(app, uid)
	if err != nil {
		return err
	}
	if msg := powerOnLimitError(instanceID, owned, a); msg != "" {
		return apis.NewApiError(http.StatusPaymentRequired, msg, nil)
	}
	return nil
}
