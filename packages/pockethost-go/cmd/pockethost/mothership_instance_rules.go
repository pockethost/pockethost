package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
)

// registerInstanceRules checks every write to instances, whichever path makes it (the instance API, the records API,
// the admin): new instances vacuum automatically, versions must be selectable, custom domains are lowercase and
// unique, and only superusers move an instance to another edge.
func registerInstanceRules(app core.App) {
	app.OnRecordCreate("instances").BindFunc(func(e *core.RecordEvent) error {
		e.Record.Set("autoVacuum", true) // PocketBase's bool zero value is false
		if msg := selectableVersionError(e.Record.GetString("version"), listVersions(e.App)); msg != "" {
			return apis.NewBadRequestError(msg, nil)
		}
		return e.Next()
	})

	app.OnRecordUpdate("instances").BindFunc(func(e *core.RecordEvent) error {
		version := e.Record.GetString("version")
		if version != e.Record.Original().GetString("version") {
			if msg := selectableVersionError(version, listVersions(e.App)); msg != "" {
				return apis.NewBadRequestError(msg, nil)
			}
		}
		if err := checkCname(e.App, e.Record); err != nil {
			return err
		}
		return e.Next()
	})

	// Moving an instance does not move its data: it stays on the old edge's disk.
	app.OnRecordUpdateRequest("instances").BindFunc(func(e *core.RecordRequestEvent) error {
		if !e.HasSuperuserAuth() && e.Record.GetString("edge") != e.Record.Original().GetString("edge") {
			return apis.NewForbiddenError("Only a superuser can move an instance to another edge.", nil)
		}
		return e.Next()
	})
}

// checkCname checks a changed custom domain. Other saves (owner fields, a status) don't fail on instances that already
// shared a domain from before this check existed.
func checkCname(app core.App, rec *core.Record) error {
	cname := strings.TrimSpace(rec.GetString("cname"))
	if cname == strings.TrimSpace(rec.Original().GetString("cname")) || cname == "" {
		return nil
	}
	// Hostnames are stored lowercase (the instance API lowercases them); every other write path must too.
	if cname != strings.ToLower(cname) {
		return apis.NewBadRequestError("Custom domain must be lowercase.", nil)
	}
	var other struct {
		Id string `db:"id"`
	}
	err := app.DB().NewQuery("SELECT id FROM instances WHERE lower(trim(cname)) = {:cname} AND id <> {:id} LIMIT 1").
		Bind(dbx.Params{"cname": cname, "id": rec.Id}).One(&other)
	if err == nil {
		return apis.NewBadRequestError(fmt.Sprintf("[ERROR] [%s] Custom domain %s already in use.", rec.Id, cname), nil)
	}
	return nil
}

// listVersions is every range in the mothership's versions list, legacy ones included.
func listVersions(app core.App) []string {
	vs, _, err := edge.LoadVersions(app)
	if err != nil {
		app.Logger().Error("mothership: read the versions list", "error", err)
		return nil
	}
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.Range)
	}
	return out
}

// minSelectableMinor is the oldest PocketBase 0.x minor that new instances and version changes may use.
const minSelectableMinor = 23

var (
	selectableRe = regexp.MustCompile(`^(\d+)\.(\d+)(?:\.|$)`)
	pocketOneRe  = regexp.MustCompile(`^p1:\d+\.\d+\.\*$`)
)

// isSelectableVersion reports whether a range like 0.23.* (or a full version) is at or above the floor.
func isSelectableVersion(r string) bool {
	m := selectableRe.FindStringSubmatch(strings.TrimSpace(r))
	if m == nil {
		return false
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	return major > 0 || minor >= minSelectableMinor
}

// selectableVersionError is why version can't go on an instance, or "" when it can. all is the whole versions list.
func selectableVersionError(version string, all []string) string {
	var selectable []string
	for _, r := range all {
		if isSelectableVersion(r) {
			selectable = append(selectable, r)
		}
	}
	oneOf := "Version must be one of: " + strings.Join(selectable, ", ")
	switch {
	case version == "":
		return "A PocketBase version is required. " + oneOf
	case pocketOneRe.MatchString(strings.TrimSpace(version)):
		if slices.Contains(all, version) {
			return ""
		}
		return fmt.Sprintf("PocketOne %s is not offered. %s", version, oneOf)
	case !isSelectableVersion(version):
		return fmt.Sprintf("PocketBase %s is no longer supported for new instances or version changes. Use 0.23 or later.", version)
	case len(selectable) > 0 && !slices.Contains(selectable, version):
		return fmt.Sprintf("Invalid version %s. %s", version, oneOf)
	}
	return ""
}
