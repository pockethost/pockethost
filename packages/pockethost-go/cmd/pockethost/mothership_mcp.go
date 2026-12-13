package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/mcp"
)

// The mothership's MCP tools (/mcp, ext/mcp). Each tool is a thin wrapper over a REST route the dashboard already
// uses, run as the signed-in caller, so the route's own checks and the caller's token scopes decide what it may do.
//
// Listing rule: tools/list shows every tool unless the call is certain to be refused. A tool carries Roles only when
// its route (or the tool itself) refuses every other kind of account: the instance write routes, the account and
// trusted-IP routes need a users record (instanceCaller, FindRecordById("users", ...)), and the pockethost_admin_*
// tools refuse anyone but a superuser (superuserOnly). Tools over the records API with rules (list and get instances,
// SSH keys, API tokens) carry none: a superuser's call succeeds too, so they're listed to everyone.
//
// The stock pb_* tools are on (Ben, 2026-12-08: a superuser can do from MCP whatever the admin UI does, bulk mail
// campaigns included). Collection rules decide each call as they do on REST; ext/mcp lists the superuser-only groups
// (collections, settings, logs, crons, sql, backups) to superusers only, whose routes refuse everyone else. The owner's
// synced login never leaves through any MCP call (hideOwnerLoginFromMCP).

// mothershipMCP configures ext/mcp on the mothership.
var mothershipMCP = mcp.Config{
	Name:        "pockethost",
	Description: "Manage your PocketHost instances: list, create, change, power, duplicate and delete them.",
	Instructions: `PocketHost hosts PocketBase apps. Each instance is one app at https://<subdomain>.pockethost.io (and its custom domain, if set).
- Instances: list and get them, create, rename, power on/off, change the PocketBase version, set a custom domain, secrets (environment variables), webhooks and options, duplicate, delete.
- Deploying code, reading logs and files: use the pockethost command line tool (pockethost deploy, pockethost logs) in the app's folder; there are no tools for those here.
- Deleting an instance deletes its data. Always ask the user before deleting, and pass the instance's subdomain as confirm.
- The pb_* tools are PocketBase's own API on the PocketHost platform: collection rules decide what each account may read or change, as they do over REST. Superusers reach every collection, as in the admin UI (bulk mail campaigns, topics and templates are records in _bulkmail_* collections; send them with the bulkmail_* tools). Use the billing_* tools for billing changes, not raw record edits.
- A refused call (403, or "only ... can") means this account can't do that. Don't retry it.`,
}

// instanceDomain is the public suffix of every instance's own address.
const instanceDomain = ".pockethost.io"

const instanceListFields = "id,subdomain,cname,version,power,status,suspension,dev,autoVacuum,edge,duplicateStatus,duplicateError,created,updated"

var userRole = []string{"users"}

// ---------------------------------------------------------------------------------------------------------------
// schema helpers

type props = map[string]any

func object(p props, required ...string) map[string]any {
	m := map[string]any{"type": "object", "properties": p}
	if len(required) > 0 {
		m["required"] = required
	}
	return m
}

func strArg(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func boolArg(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func intArg(desc string) map[string]any {
	return map[string]any{"type": "integer", "description": desc}
}

var instanceIDArg = strArg("The instance's id (from pockethost_list_instances).")

func argString(args map[string]any, name string) string {
	s, _ := args[name].(string)
	return strings.TrimSpace(s)
}

// ---------------------------------------------------------------------------------------------------------------
// shaping results

// instanceView is what tools show of an instance: its fields, its address, and its secrets' names only (never values).
// The owner's synced login (the superusers field: tokenKey and password hash) never leaves: a tokenKey signs that
// user's mothership tokens.
func instanceView(rec map[string]any) map[string]any {
	if sub, _ := rec["subdomain"].(string); sub != "" {
		rec["url"] = "https://" + sub + instanceDomain
	}
	if cname, _ := rec["cname"].(string); cname != "" {
		rec["custom_domain_url"] = "https://" + cname
	}
	if s, ok := rec["secrets"]; ok {
		var names []string
		if m, ok := s.(map[string]any); ok {
			for k := range m {
				names = append(names, k)
			}
			sort.Strings(names)
		}
		delete(rec, "secrets")
		rec["secret_names"] = names
	}
	delete(rec, fieldSuperusers)
	delete(rec, "collectionId")
	delete(rec, "collectionName")
	return rec
}

func decode(res *mcp.Response, v any) error {
	if res.Status/100 != 2 {
		return restError(res)
	}
	return json.Unmarshal(res.Body, v)
}

// restError turns a non-2xx response into the route's own message.
func restError(res *mcp.Response) error {
	var e struct {
		Message string         `json:"message"`
		Data    map[string]any `json:"data"`
	}
	if json.Unmarshal(res.Body, &e) == nil && e.Message != "" {
		if len(e.Data) > 0 {
			d, _ := json.Marshal(e.Data)
			return fmt.Errorf("%d: %s %s", res.Status, e.Message, d)
		}
		return fmt.Errorf("%d: %s", res.Status, e.Message)
	}
	return fmt.Errorf("%d: %s", res.Status, strings.TrimSpace(string(res.Body)))
}

func instanceResult(_ *mcp.Call, res *mcp.Response) (any, error) {
	var rec map[string]any
	if err := decode(res, &rec); err != nil {
		return nil, err
	}
	return instanceView(rec), nil
}

// newInstanceResult reads create's and duplicate's answer, {"instance": {...}}.
func newInstanceResult(_ *mcp.Call, res *mcp.Response) (any, error) {
	var out struct {
		Instance map[string]any `json:"instance"`
	}
	if err := decode(res, &out); err != nil {
		return nil, err
	}
	return instanceView(out.Instance), nil
}

// changedInstanceResult answers a change (the route says only "ok") with the instance as it is now.
func changedInstanceResult(c *mcp.Call, res *mcp.Response) (any, error) {
	if res.Status/100 != 2 {
		return nil, restError(res)
	}
	path, _, err := c.Path("/api/collections/instances/records/{id}")
	if err != nil {
		return nil, err
	}
	r, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: path}, 0)
	if err != nil {
		return nil, err
	}
	return instanceResult(c, r)
}

// ---------------------------------------------------------------------------------------------------------------
// tools

// updateTool is one PUT /api/instance/{id} change: fields builds the `fields` body from the tool's arguments.
func updateTool(name, title, desc string, p props, required []string, fields func(args map[string]any) (map[string]any, error)) mcp.Endpoint {
	p["id"] = instanceIDArg
	return mcp.Endpoint{
		Name: name, Title: title, Description: desc, Roles: userRole,
		Method: http.MethodPut, Path: "/api/instance/{id}",
		InputSchema: object(p, append([]string{"id"}, required...)...),
		Annotations: &mcp.Annotations{Title: title, ReadOnlyHint: ptrBool(false), DestructiveHint: ptrBool(false), IdempotentHint: ptrBool(true)},
		Request: func(c *mcp.Call) (*mcp.Request, error) {
			path, _, err := c.Path("/api/instance/{id}")
			if err != nil {
				return nil, err
			}
			f, err := fields(c.Args)
			if err != nil {
				return nil, err
			}
			return &mcp.Request{Method: http.MethodPut, Path: path, Body: map[string]any{"fields": f}}, nil
		},
		Response: changedInstanceResult,
	}
}

func ptrBool(b bool) *bool { return &b }

func userTools() []mcp.Endpoint {
	return []mcp.Endpoint{
		{
			Name: "pockethost_list_instances", Title: "List instances",
			Description: "Lists your PocketHost instances (50 a page): id, subdomain and address, custom domain, PocketBase version, power, status, suspension.",
			Method:      http.MethodGet, Path: "/api/collections/instances/records",
			InputSchema: object(props{"page": intArg("Page number, from 1."), "search": strArg("Only instances whose subdomain or custom domain contains this.")}),
			Annotations: mcp.Read,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				q := url.Values{"perPage": {"50"}, "sort": {"subdomain"}, "fields": {instanceListFields}}
				if p, ok := c.Args["page"].(float64); ok && p >= 1 {
					q.Set("page", fmt.Sprint(int(p)))
				}
				if s := argString(c.Args, "search"); s != "" {
					j, _ := json.Marshal(s) // a JSON string is a valid filter string literal
					q.Set("filter", fmt.Sprintf("subdomain ~ %s || cname ~ %s", j, j))
				}
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/instances/records", Query: q}, nil
			},
			Response: func(_ *mcp.Call, res *mcp.Response) (any, error) {
				var page struct {
					Page       int              `json:"page"`
					TotalPages int              `json:"totalPages"`
					TotalItems int              `json:"totalItems"`
					Items      []map[string]any `json:"items"`
				}
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				for _, it := range page.Items {
					instanceView(it)
				}
				return page, nil
			},
		},
		{
			Name: "pockethost_get_instance", Title: "Get an instance",
			Description: "One instance in full: address, custom domain, version, power, status, options, webhooks and the names of its secrets (values are never shown).",
			Method:      http.MethodGet, Path: "/api/collections/instances/records/{id}",
			InputSchema: object(props{"id": instanceIDArg}, "id"),
			Annotations: mcp.Read,
			Response:    instanceResult,
		},
		{
			Name: "pockethost_list_versions", Title: "List PocketBase versions",
			Description: "The PocketBase versions an instance can run, newest first.",
			Method:      http.MethodGet, Path: "/api/versions", Annotations: mcp.Read,
		},
		{
			Name: "pockethost_check_name", Title: "Check an instance name",
			Description: "Whether a subdomain is free for a new instance (3-40 characters: a-z, 0-9, hyphen; starts with a letter). Without a name, suggests a free one.",
			Method:      http.MethodGet, Path: "/api/signup",
			InputSchema: object(props{"name": strArg("The subdomain to check.")}),
			Annotations: mcp.Read,
		},
		{
			Name: "pockethost_create_instance", Title: "Create an instance", Roles: userRole,
			Description: "Creates an instance at https://<subdomain>.pockethost.io. It counts against your plan's instances.",
			Method:      http.MethodPost, Path: "/api/instance",
			InputSchema: object(props{
				"subdomain": strArg("The new instance's subdomain (see pockethost_check_name)."),
				"version":   strArg("PocketBase version (see pockethost_list_versions); default: the latest."),
				"region":    strArg("Region to run in, e.g. sjc (default)."),
			}, "subdomain"),
			Annotations: mcp.Write,
			Response:    newInstanceResult,
		},
		updateTool("pockethost_set_power", "Power an instance on or off",
			"Turns an instance on (it starts on its next request) or off (it stops serving).",
			props{"power": boolArg("true: on; false: off.")}, []string{"power"},
			func(a map[string]any) (map[string]any, error) { return map[string]any{"power": a["power"]}, nil }),
		updateTool("pockethost_rename_instance", "Rename an instance",
			"Changes an instance's subdomain, and so its address. The old address stops working.",
			props{"subdomain": strArg("The new subdomain.")}, []string{"subdomain"},
			func(a map[string]any) (map[string]any, error) {
				return map[string]any{"subdomain": argString(a, "subdomain")}, nil
			}),
		updateTool("pockethost_set_version", "Change the PocketBase version",
			"Moves an instance to another PocketBase version (see pockethost_list_versions). Upgrading can migrate its data; suggest a backup first.",
			props{"version": strArg("The version, e.g. 0.30.*")}, []string{"version"},
			func(a map[string]any) (map[string]any, error) {
				return map[string]any{"version": argString(a, "version")}, nil
			}),
		updateTool("pockethost_set_domain", "Set a custom domain",
			"Serves an instance at a custom domain too. Point the domain's DNS (CNAME) at <subdomain>.pockethost.io first. An empty domain removes it.",
			props{"domain": strArg("The hostname, e.g. app.example.com; empty to remove.")}, []string{"domain"},
			func(a map[string]any) (map[string]any, error) {
				return map[string]any{"cname": strings.ToLower(argString(a, "domain"))}, nil
			}),
		updateTool("pockethost_set_secret", "Set or remove a secret",
			"Sets one secret (an environment variable the instance's code reads) or removes it. Other secrets stay as they are.",
			props{"name": strArg("UPPER_CASE name, e.g. STRIPE_KEY."), "value": strArg("The value; leave out to remove the secret.")}, []string{"name"},
			func(a map[string]any) (map[string]any, error) {
				name := argString(a, "name")
				var v *string
				if s, ok := a["value"].(string); ok {
					v = &s
				}
				return map[string]any{"secretsPatch": map[string]*string{name: v}}, nil
			}),
		updateTool("pockethost_set_webhooks", "Set webhooks",
			"Replaces an instance's webhooks: scheduled calls PocketHost makes into the instance. Each is an endpoint path on the instance and a cron schedule.",
			props{"webhooks": map[string]any{"type": "array", "description": "The full list (empty to remove all).",
				"items": object(props{"endpoint": strArg("Path on the instance, e.g. /api/cron/nightly."), "value": strArg("Cron schedule, e.g. 0 3 * * *.")}, "endpoint", "value")}},
			[]string{"webhooks"},
			func(a map[string]any) (map[string]any, error) { return map[string]any{"webhooks": a["webhooks"]}, nil }),
		updateTool("pockethost_set_options", "Set instance options",
			"Changes an instance's options; leave out the ones to keep. dev: development mode (verbose logs, no caching). syncAdmin: your PocketHost login also signs in to the instance's admin. autoVacuum: compact its database regularly.",
			props{"dev": boolArg("Development mode."), "syncAdmin": boolArg("Sign in to the instance's admin with your PocketHost login."), "autoVacuum": boolArg("Compact the database regularly.")}, nil,
			func(a map[string]any) (map[string]any, error) {
				f := map[string]any{}
				for _, k := range []string{"dev", "syncAdmin", "autoVacuum"} {
					if v, ok := a[k].(bool); ok {
						f[k] = v
					}
				}
				if len(f) == 0 {
					return nil, errors.New("pass at least one of dev, syncAdmin, autoVacuum")
				}
				return f, nil
			}),
		{
			Name: "pockethost_duplicate_instance", Title: "Duplicate an instance", Roles: userRole,
			Description: "Copies an instance (data, files, settings) to a new one with another subdomain, on the newest PocketBase version, in the same region or another one. The source must be powered off. The copy starts copying at once; power it on when its duplicateStatus is ready.",
			Method:      http.MethodPost, Path: "/api/instance/{id}/duplicate",
			InputSchema: object(props{"id": instanceIDArg, "subdomain": strArg("The copy's subdomain."),
				"region": strArg("The copy's region (a region slug, e.g. sjc). Default: the source's region. Instances in sfo must name another region.")}, "id", "subdomain"),
			Annotations: mcp.Write,
			Response:    newInstanceResult,
		},
		{
			Name: "pockethost_delete_instance", Title: "Delete an instance", Roles: userRole,
			Description: "Deletes an instance and all of its data. Cannot be undone. Ask the user first; confirm must be the instance's subdomain.",
			Method:      http.MethodDelete, Path: "/api/instance/{id}",
			InputSchema: object(props{"id": instanceIDArg, "confirm": strArg("The instance's subdomain, typed out to confirm.")}, "id", "confirm"),
			Annotations: mcp.Destroy,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				view, _, err := c.Path("/api/collections/instances/records/{id}")
				if err != nil {
					return nil, err
				}
				res, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: view, Query: url.Values{"fields": {"subdomain"}}}, 0)
				if err != nil {
					return nil, err
				}
				var rec struct {
					Subdomain string `json:"subdomain"`
				}
				if err := decode(res, &rec); err != nil {
					return nil, err
				}
				if got := argString(c.Args, "confirm"); got != rec.Subdomain {
					return nil, fmt.Errorf("confirm is %q; to delete this instance it must be its subdomain, %q", got, rec.Subdomain)
				}
				path, _, err := c.Path("/api/instance/{id}")
				if err != nil {
					return nil, err
				}
				return &mcp.Request{Method: http.MethodDelete, Path: path}, nil
			},
		},
	}
}

const accountFields = "id,email,verified,subscription,subscription_interval,subscription_quantity,bonus_instances,subscription_status,volume_storage_used,object_storage_used,over_limit_since,suspension,created"

func accountTools() []mcp.Endpoint {
	return []mcp.Endpoint{
		{
			Name: "pockethost_get_account", Title: "Get your account", Roles: userRole,
			Description: "Your PocketHost account: plan (subscription, how many instances it includes: subscription_quantity + bonus_instances), how many instances you have, disk used (bytes), and any suspension.",
			Method:      http.MethodGet, Path: "/api/collections/users/records/{id}", Annotations: mcp.Read,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				if c.Auth() == nil {
					return nil, errors.New("not signed in")
				}
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/users/records/" + url.PathEscape(c.Auth().Id),
					Query: url.Values{"fields": {accountFields}}}, nil
			},
			Response: func(c *mcp.Call, res *mcp.Response) (any, error) {
				var acct map[string]any
				if err := decode(res, &acct); err != nil {
					return nil, err
				}
				// how many instances: readable with this connection's scopes or not (account alone can't see them)
				r, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: "/api/collections/instances/records",
					Query: url.Values{"perPage": {"1"}, "fields": {"id"}}}, 0)
				if err == nil && r.Status == http.StatusOK {
					var page struct {
						TotalItems int `json:"totalItems"`
					}
					if json.Unmarshal(r.Body, &page) == nil {
						acct["instance_count"] = page.TotalItems
					}
				}
				return acct, nil
			},
		},
		{
			Name: "pockethost_list_ssh_keys", Title: "List SSH keys",
			Description: "Your SSH keys (used for SFTP access to your instances' files).",
			Method:      http.MethodGet, Path: "/api/collections/ssh_keys/records", Annotations: mcp.Read,
		},
		{
			Name: "pockethost_delete_ssh_key", Title: "Remove an SSH key",
			Description: "Removes one of your SSH keys.",
			Method:      http.MethodDelete, Path: "/api/collections/ssh_keys/records/{id}",
			InputSchema: object(props{"id": strArg("The key's id (from pockethost_list_ssh_keys).")}, "id"),
			Annotations: mcp.Destroy,
		},
		{
			Name: "pockethost_list_tokens", Title: "List API tokens",
			Description: "Your API tokens (CI deploys, agent connections like this one): name, scopes, last use. Secrets are never shown.",
			Method:      http.MethodGet, Path: "/api/_c/api-tokens/v1", Annotations: mcp.Read,
		},
		{
			Name: "pockethost_revoke_token", Title: "Revoke an API token",
			Description: "Revokes one of your API tokens; anything using it stops working. Revoking this connection's own token ends it.",
			Method:      http.MethodDelete, Path: "/api/_c/api-tokens/v1/{id}",
			InputSchema: object(props{"id": strArg("The token's id (from pockethost_list_tokens).")}, "id"),
			Annotations: mcp.Destroy,
		},
		{
			Name: "pockethost_get_trusted_ips", Title: "Get trusted IPs", Roles: userRole,
			Description: "The IP addresses your account trusts for higher firewall rate limits on your instances.",
			Method:      http.MethodGet, Path: "/api/user/trusted-ips", Annotations: mcp.Read,
		},
		{
			Name: "pockethost_set_trusted_ips", Title: "Set trusted IPs", Roles: userRole,
			Description: "Replaces your trusted IPs (an empty list clears them). How many you may have depends on your plan.",
			Method:      http.MethodPatch, Path: "/api/user/trusted-ips",
			InputSchema: object(props{"trusted_ips": map[string]any{"type": "array", "items": map[string]any{"type": "string"},
				"description": "IPv4 or IPv6 addresses."}}, "trusted_ips"),
			Annotations: mcp.Write,
		},
	}
}

// registerMCPTools adds PocketHost's tools to the app's MCP server.
func registerMCPTools(app core.App) {
	s := mcp.For(app)
	if s == nil {
		panic("mothership: ext/mcp isn't registered (the standard set's mcp is off?)")
	}
	for _, list := range [][]mcp.Endpoint{userTools(), accountTools(), adminTools()} {
		for _, t := range list {
			if err := s.AddEndpoint(t); err != nil {
				panic(err)
			}
		}
	}
	hideOwnerLoginFromMCP(app)
}

// hideOwnerLoginFromMCP keeps secrets out of every response to an MCP tool call, the pb_* tools and expands included,
// for owners and superusers alike: an instance's superusers field (the owner's synced login: tokenKey and password
// hash, which sign that user's tokens) is dropped, its secrets keep their names with the values blanked (the
// pockethost_* tools show the names), and a user's s3 settings and claim hash are dropped, as the admin tools do
// (userHiddenFields). ext/mcp marks its requests with X-MCP-Tool; REST callers (the dashboard, the edges) are untouched.
func hideOwnerLoginFromMCP(app core.App) {
	fromMCP := func(info *core.RequestInfo) bool { return info != nil && info.Headers["x_mcp_tool"] != "" }
	app.OnRecordEnrich("instances").BindFunc(func(e *core.RecordEnrichEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if fromMCP(e.RequestInfo) {
			e.Record.Hide(fieldSuperusers)
			if names := secretNames(e.Record.Get("secrets")); names != nil {
				blank := make(map[string]string, len(names))
				for _, n := range names {
					blank[n] = ""
				}
				e.Record.Set("secrets", blank)
			}
		}
		return nil
	})
	app.OnRecordEnrich("users").BindFunc(func(e *core.RecordEnrichEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if fromMCP(e.RequestInfo) {
			e.Record.Hide("s3", "claim_hash")
		}
		return nil
	})
}

// secretNames are the names in an instance's secrets field (a JSON object), or nil.
func secretNames(v any) []string {
	var m map[string]any
	switch x := v.(type) {
	case map[string]any:
		m = x
	case map[string]string:
		m = map[string]any{}
		for k, s := range x {
			m[k] = s
		}
	default:
		b, err := json.Marshal(v)
		if err != nil || json.Unmarshal(b, &m) != nil {
			return nil
		}
	}
	if len(m) == 0 {
		return nil
	}
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}
