package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// registerCloudflareRoutes is the Cloudflare for SaaS custom hostname upkeep: POST /api/cloudflare/hostnames/sweep
// (superuser, dry run unless ?apply=1), POST /api/cloudflare/hostnames/register/{id} (superuser: re-adds an instance's
// cname, e.g. after an archive restore), and the daily sweep at 04:17 UTC (dry run unless
// MOTHERSHIP_CLOUDFLARE_SWEEP_APPLY is 1/true/yes).
func registerCloudflareRoutes(e *core.ServeEvent) {
	e.Router.POST("/api/cloudflare/hostnames/sweep", func(re *core.RequestEvent) error {
		res, err := sweepCustomHostnames(re.App, cloudflareFromEnv(), re.Request.URL.Query().Get("apply") == "1", time.Now())
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, res)
	}).Bind(apis.RequireSuperuserAuth())

	e.Router.POST("/api/cloudflare/hostnames/register/{id}", func(re *core.RequestEvent) error {
		inst, err := re.App.FindRecordById("instances", re.Request.PathValue("id"))
		if err != nil {
			return apis.NewNotFoundError("", err)
		}
		cname := strings.TrimSpace(inst.GetString("cname"))
		if cname == "" {
			return re.JSON(http.StatusOK, map[string]any{"status": "no-cname"})
		}
		status := "registered"
		if err := cloudflareFromEnv().ensure(cname); err != nil {
			re.App.Logger().Error("cloudflare: register hostname", "cname", cname, "error", err)
			status = "failed"
		}
		return re.JSON(http.StatusOK, map[string]any{"status": status, "cname": cname})
	}).Bind(apis.RequireSuperuserAuth())

	e.App.Cron().MustAdd("cloudflare-hostnames", "17 4 * * *", func() {
		apply := slices.Contains([]string{"1", "true", "yes"}, strings.ToLower(os.Getenv("MOTHERSHIP_CLOUDFLARE_SWEEP_APPLY")))
		if _, err := sweepCustomHostnames(e.App, cloudflareFromEnv(), apply, time.Now()); err != nil {
			e.App.Logger().Error("cloudflare: sweep failed", "error", err)
		}
	})
}

// customHostname is a Cloudflare for SaaS custom hostname (the fields we use).
type customHostname struct {
	ID        string `json:"id"`
	Hostname  string `json:"hostname"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"`
	SSL       struct {
		Status string `json:"status"`
	} `json:"ssl"`
}

func (h customHostname) dead() bool {
	return slices.Contains([]string{"moved", "blocked", "pending_blocked", "deleted"}, h.Status) ||
		slices.Contains([]string{"expired", "deleted"}, h.SSL.Status) || strings.HasSuffix(h.SSL.Status, "_timed_out")
}

// cloudflareAPI calls the zone's custom_hostnames API. base is the zone URL (…/zones/<id>); empty when not configured.
type cloudflareAPI struct {
	base, token string
	http        *http.Client
}

func cloudflareFromEnv() cloudflareAPI {
	token, zone := os.Getenv("MOTHERSHIP_CLOUDFLARE_API_TOKEN"), os.Getenv("MOTHERSHIP_CLOUDFLARE_ZONE_ID")
	if token == "" || zone == "" {
		return cloudflareAPI{}
	}
	return cloudflareAPI{base: "https://api.cloudflare.com/client/v4/zones/" + zone, token: token, http: &http.Client{Timeout: 30 * time.Second}}
}

var errCloudflareNotConfigured = errors.New("Cloudflare API credentials not configured")

type cfEnvelope struct {
	Success    bool            `json:"success"`
	Result     json.RawMessage `json:"result"`
	ResultInfo struct {
		TotalPages int `json:"total_pages"`
	} `json:"result_info"`
	Errors []map[string]any `json:"errors"`
}

func (c cloudflareAPI) call(method, path string, body any) (*cfEnvelope, error) {
	if c.base == "" {
		return nil, errCloudflareNotConfigured
	}
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.base+"/"+path, rd)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	var env cfEnvelope
	_ = json.NewDecoder(io.LimitReader(res.Body, 8<<20)).Decode(&env)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, fmt.Errorf("Cloudflare %s %s: HTTP %d %v", method, path, res.StatusCode, env.Errors)
	}
	return &env, nil
}

// list is every custom hostname on the zone, or an error if any page fails (so nothing acts on a partial list).
func (c cloudflareAPI) list() ([]customHostname, error) {
	var all []customHostname
	for page := 1; ; page++ {
		env, err := c.call("GET", fmt.Sprintf("custom_hostnames?per_page=50&page=%d", page), nil)
		if err != nil {
			return nil, err
		}
		if !env.Success {
			return nil, fmt.Errorf("Cloudflare list page %d: %v", page, env.Errors)
		}
		var result []customHostname
		if err := json.Unmarshal(env.Result, &result); err != nil {
			return nil, err
		}
		all = append(all, result...)
		if page >= max(env.ResultInfo.TotalPages, 1) || len(result) == 0 {
			return all, nil
		}
	}
}

func (c cloudflareAPI) find(hostname string) (*customHostname, error) {
	env, err := c.call("GET", "custom_hostnames?hostname="+url.QueryEscape(hostname), nil)
	if err != nil {
		return nil, err
	}
	var result []customHostname
	_ = json.Unmarshal(env.Result, &result)
	for _, h := range result {
		if strings.EqualFold(h.Hostname, hostname) {
			return &h, nil
		}
	}
	return nil, nil
}

func (c cloudflareAPI) delete(id string) error {
	_, err := c.call("DELETE", "custom_hostnames/"+id, nil)
	return err
}

// ensure leaves an active or still-validating entry alone and replaces a dead one with a fresh one.
func (c cloudflareAPI) ensure(hostname string) error {
	existing, err := c.find(hostname)
	if err != nil {
		return err
	}
	if existing != nil {
		if !existing.dead() {
			return nil
		}
		_ = c.delete(existing.ID)
	}
	_, err = c.call("POST", "custom_hostnames", map[string]any{"hostname": hostname, "ssl": map[string]any{"method": "http", "type": "dv"}})
	return err
}

// ---------------------------------------------------------------------------------------------------------------
// sweep

const (
	archivedSuspensionPrefix = "Archived:" // ARCHIVED_SUSPENSION_PREFIX in the edge's archive job
	hostnamePendingGrace     = 14 * 24 * time.Hour
	ownZoneSuffix            = ".pockethost.io"
	maxSweepDeleteRatio      = 0.5 // a run that would delete more than this share of all hostnames stops
)

type sweepDecision struct {
	Hostname string `json:"hostname"`
	ID       string `json:"id"`
	Status   string `json:"status"`
	SSL      string `json:"ssl"`
	Reason   string `json:"reason"`
}

type sweepResult struct {
	Apply    bool            `json:"apply"`
	Total    int             `json:"total"`
	Kept     int             `json:"kept"`
	ToDelete []sweepDecision `json:"toDelete"`
	Deleted  int             `json:"deleted"`
	Failed   []string        `json:"failed"`
	Missing  []string        `json:"missing"` // live instances' cnames Cloudflare doesn't have: logged, never created
	Aborted  string          `json:"aborted,omitempty"`
}

// hostnameDeleteReason is why a hostname should go, or "" to keep it. owner is nil when no instance has it as cname.
func hostnameDeleteReason(h customHostname, owner *string, now time.Time) string {
	switch {
	case owner == nil:
		return "orphan"
	case strings.HasPrefix(*owner, archivedSuspensionPrefix):
		return "archived"
	case h.dead():
		return fmt.Sprintf("dead (%s/%s)", h.Status, h.SSL.Status)
	}
	// an active hostname whose cert is mid-renewal (pending_*) stays; only never-activated ones age out
	if h.Status != "active" {
		created, err := time.Parse(time.RFC3339, h.CreatedAt)
		if err == nil && now.Sub(created) > hostnamePendingGrace {
			return fmt.Sprintf("not active after 14 days (%s/%s)", h.Status, h.SSL.Status)
		}
	}
	return ""
}

func sweepCustomHostnames(app core.App, cf cloudflareAPI, apply bool, now time.Time) (sweepResult, error) {
	listed, err := cf.list()
	if err != nil {
		return sweepResult{}, fmt.Errorf("could not list Cloudflare custom hostnames: %w", err)
	}
	// already deleted ones (still listed for a while, not billed) and our own zone's subdomains are out of scope
	var hostnames []customHostname
	for _, h := range listed {
		if h.Status != "deleted" && h.Status != "pending_deletion" && !strings.HasSuffix(strings.ToLower(strings.TrimSpace(h.Hostname)), ownZoneSuffix) {
			hostnames = append(hostnames, h)
		}
	}
	insts, err := app.FindRecordsByFilter("instances", "cname != ''", "", 0, 0)
	if err != nil {
		return sweepResult{}, err
	}
	owners := map[string]string{} // cname -> suspension
	for _, r := range insts {
		if c := strings.ToLower(strings.TrimSpace(r.GetString("cname"))); c != "" {
			owners[c] = r.GetString("suspension")
		}
	}

	res := sweepResult{Apply: apply, Total: len(hostnames), ToDelete: []sweepDecision{}, Failed: []string{}, Missing: []string{}}
	inCloudflare := map[string]bool{}
	byReason := map[string]int{}
	for _, h := range hostnames {
		name := strings.ToLower(strings.TrimSpace(h.Hostname))
		inCloudflare[name] = true
		var owner *string
		if s, ok := owners[name]; ok {
			owner = &s
		}
		if reason := hostnameDeleteReason(h, owner, now); reason != "" {
			res.ToDelete = append(res.ToDelete, sweepDecision{h.Hostname, h.ID, h.Status, h.SSL.Status, reason})
			byReason[strings.SplitN(reason, " (", 2)[0]]++
		}
	}
	for name, suspension := range owners {
		if !inCloudflare[name] && !strings.HasPrefix(suspension, archivedSuspensionPrefix) {
			res.Missing = append(res.Missing, name)
		}
	}
	slices.Sort(res.Missing)
	res.Kept = res.Total - len(res.ToDelete)

	switch {
	case apply && res.Total > 0 && float64(len(res.ToDelete))/float64(res.Total) > maxSweepDeleteRatio:
		res.Aborted = fmt.Sprintf("Would delete %d of %d (over %d%%). Not deleting; review with a dry run.", len(res.ToDelete), res.Total, int(maxSweepDeleteRatio*100))
	case apply:
		for _, d := range res.ToDelete {
			if err := cf.delete(d.ID); err != nil {
				app.Logger().Error("cloudflare: delete hostname", "hostname", d.Hostname, "error", err)
				res.Failed = append(res.Failed, d.Hostname)
			} else {
				res.Deleted++
			}
		}
	}
	mode := "DRY RUN"
	if apply {
		mode = "APPLY"
	}
	app.Logger().Info(fmt.Sprintf("cloudflare: %s: %d hostnames, keep %d, delete %d", mode, res.Total, res.Kept, len(res.ToDelete)),
		"byReason", byReason, "deleted", res.Deleted, "failed", res.Failed, "missing", len(res.Missing), "aborted", res.Aborted)
	return res, nil
}
