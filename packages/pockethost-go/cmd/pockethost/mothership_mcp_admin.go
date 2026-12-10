package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"pocketone.dev/ext/mcp"
)

// The superusers' tools (pockethost_admin_*): what Ben does from the admin UI and ops scripts, over the records API
// and the mothership's superuser routes, shaped for agents. Each runs as the signed-in superuser and refuses anyone
// else (superuserOnly), so Roles hides only calls that would fail. Anything else the admin UI does (deleting users,
// billing rows, bulk mail campaigns) goes through the stock pb_* tools; POST /api/mail and the edges' own calls have
// no tool.

var superuserRole = []string{core.CollectionNameSuperusers}

// userSecretFields are user fields admin tools never show.
var userHiddenFields = []string{"password", "tokenKey", "s3", "claim_hash", "collectionId", "collectionName"}

// filterLiteral quotes s as a PocketBase filter string literal.
func filterLiteral(s string) string {
	j, _ := json.Marshal(s)
	return string(j)
}

// userFilter finds a user by id or email.
func userFilter(q string) string {
	l := filterLiteral(q)
	return fmt.Sprintf("id = %s || email = %s", l, l)
}

// findUser looks one user up by id or email, as the caller.
func findUser(c *mcp.Call, q string) (map[string]any, error) {
	if q == "" {
		return nil, errors.New("user: give an email or a user id")
	}
	res, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: "/api/collections/users/records",
		Query: url.Values{"filter": {userFilter(q)}, "perPage": {"2"}}}, 0)
	if err != nil {
		return nil, err
	}
	var page struct {
		Items []map[string]any `json:"items"`
	}
	if err := decode(res, &page); err != nil {
		return nil, err
	}
	if len(page.Items) == 0 {
		return nil, fmt.Errorf("no user %q", q)
	}
	return page.Items[0], nil
}

// count is totalItems of a records list with filter, as the caller.
func count(c *mcp.Call, collection, filter string) (int, error) {
	res, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: "/api/collections/" + collection + "/records",
		Query: url.Values{"filter": {filter}, "perPage": {"1"}, "fields": {"id"}}}, 0)
	if err != nil {
		return 0, err
	}
	var page struct {
		TotalItems int `json:"totalItems"`
	}
	if err := decode(res, &page); err != nil {
		return 0, err
	}
	return page.TotalItems, nil
}

// ownedBy is the instances filter for one user's instances.
func ownedBy(userID string) string {
	return "instance_owners_via_instance.user ?= " + filterLiteral(userID)
}

// patchInstance is a records API change to one instance (superuser), answered with the instance as it is now.
func patchInstance(name, title, desc string, p props, required []string, body func(args map[string]any) map[string]any) mcp.Endpoint {
	p["id"] = strArg("The instance's id.")
	return mcp.Endpoint{
		Name: name, Title: title, Description: desc, Roles: superuserRole,
		Method: http.MethodPatch, Path: "/api/collections/instances/records/{id}",
		InputSchema: object(p, append([]string{"id"}, required...)...),
		Annotations: mcp.Write,
		Request: func(c *mcp.Call) (*mcp.Request, error) {
			path, _, err := c.Path("/api/collections/instances/records/{id}")
			if err != nil {
				return nil, err
			}
			return &mcp.Request{Method: http.MethodPatch, Path: path, Body: body(c.Args)}, nil
		},
		Response: instanceResult,
	}
}

// superuserOnly makes t refuse every caller but a superuser before any request is made: some admin tools read
// through the records API, where another account's call would quietly get its own rows instead of an error.
func superuserOnly(t mcp.Endpoint) mcp.Endpoint {
	next, method, path, name := t.Request, t.Method, t.Path, t.Name
	t.Roles = superuserRole
	t.Request = func(c *mcp.Call) (*mcp.Request, error) {
		if a := c.Auth(); a == nil || !a.IsSuperuser() {
			return nil, fmt.Errorf("only superusers can use %s", name)
		}
		if next == nil { // a tool without arguments on a fixed path
			return &mcp.Request{Method: method, Path: path}, nil
		}
		return next(c)
	}
	return t
}

func adminTools() []mcp.Endpoint {
	list := adminToolList()
	for i := range list {
		list[i] = superuserOnly(list[i])
	}
	return list
}

func adminToolList() []mcp.Endpoint {
	return []mcp.Endpoint{
		{
			Name: "pockethost_admin_find_user", Title: "Find a user", Roles: superuserRole,
			Description: "Finds a PocketHost user by email or id: plan, subscription and billing provider, verified, suspension, bonus instances, disk use, instance count, and their billing items.",
			Method:      http.MethodGet, Path: "/api/collections/users/records",
			InputSchema: object(props{"user": strArg("Email or user id.")}, "user"),
			Annotations: mcp.Read,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/users/records",
					Query: url.Values{"filter": {userFilter(argString(c.Args, "user"))}, "perPage": {"2"}}}, nil
			},
			Response: func(c *mcp.Call, res *mcp.Response) (any, error) {
				var page struct {
					Items []map[string]any `json:"items"`
				}
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				if len(page.Items) == 0 {
					return nil, fmt.Errorf("no user %q", argString(c.Args, "user"))
				}
				u := page.Items[0]
				for _, f := range userHiddenFields {
					delete(u, f)
				}
				id, _ := u["id"].(string)
				n, err := count(c, "instances", ownedBy(id))
				if err != nil {
					return nil, err
				}
				u["instance_count"] = n
				bi, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: "/api/collections/_billing_items/records",
					Query: url.Values{"filter": {"owner = " + filterLiteral(id)}, "perPage": {"50"}, "sort": {"-created"},
						"fields": {"id,processor,kind,external_id,sku,price,quantity,status,renews_at,ends_at,note,created"}}}, 0)
				if err != nil {
					return nil, err
				}
				var items struct {
					Items []map[string]any `json:"items"`
				}
				if err := decode(bi, &items); err != nil {
					return nil, err
				}
				u["billing_items"] = items.Items
				return u, nil
			},
		},
		{
			Name: "pockethost_admin_list_instances", Title: "List any instances", Roles: superuserRole,
			Description: "Lists instances across PocketHost (50 a page), newest first: by owner (email or id), subdomain or custom domain, edge, status, or suspended only.",
			Method:      http.MethodGet, Path: "/api/collections/instances/records",
			InputSchema: object(props{
				"user":      strArg("Only this owner's instances (email or user id)."),
				"search":    strArg("Only instances whose subdomain or custom domain contains this."),
				"edge":      strArg("Only instances on this edge (edges record id, from pockethost_admin_fleet_status)."),
				"status":    strArg("Only instances with this runtime status (e.g. running, idle, failed)."),
				"suspended": boolArg("Only suspended instances."),
				"page":      intArg("Page number, from 1."),
			}),
			Annotations: mcp.Read,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				var f []string
				if q := argString(c.Args, "user"); q != "" {
					u, err := findUser(c, q)
					if err != nil {
						return nil, err
					}
					f = append(f, ownedBy(u["id"].(string)))
				}
				if s := argString(c.Args, "search"); s != "" {
					l := filterLiteral(s)
					f = append(f, fmt.Sprintf("(subdomain ~ %s || cname ~ %s)", l, l))
				}
				if s := argString(c.Args, "edge"); s != "" {
					f = append(f, "edge = "+filterLiteral(s))
				}
				if s := argString(c.Args, "status"); s != "" {
					f = append(f, "status = "+filterLiteral(s))
				}
				if b, _ := c.Args["suspended"].(bool); b {
					f = append(f, `suspension != ""`)
				}
				q := url.Values{"perPage": {"50"}, "sort": {"-created"}, "fields": {instanceListFields}}
				if len(f) > 0 {
					q.Set("filter", strings.Join(f, " && "))
				}
				if p, ok := c.Args["page"].(float64); ok && p >= 1 {
					q.Set("page", fmt.Sprint(int(p)))
				}
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/instances/records", Query: q}, nil
			},
			Response: func(_ *mcp.Call, res *mcp.Response) (any, error) {
				var page map[string]any
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				if items, ok := page["items"].([]any); ok {
					for _, it := range items {
						if m, ok := it.(map[string]any); ok {
							instanceView(m)
						}
					}
				}
				return page, nil
			},
		},
		{
			Name: "pockethost_admin_get_instance", Title: "Get any instance", Roles: superuserRole,
			Description: "One instance by id or subdomain, with its owners and its edge (label, status, last seen). Secret names only, never values.",
			Method:      http.MethodGet, Path: "/api/collections/instances/records",
			InputSchema: object(props{"instance": strArg("The instance's id or subdomain.")}, "instance"),
			Annotations: mcp.Read,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				l := filterLiteral(argString(c.Args, "instance"))
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/instances/records", Query: url.Values{
					"filter": {fmt.Sprintf("id = %s || subdomain = %s", l, l)}, "perPage": {"2"}, "expand": {"edge"}}}, nil
			},
			Response: func(c *mcp.Call, res *mcp.Response) (any, error) {
				var page struct {
					Items []map[string]any `json:"items"`
				}
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				if len(page.Items) == 0 {
					return nil, fmt.Errorf("no instance %q", argString(c.Args, "instance"))
				}
				inst := instanceView(page.Items[0])
				if ex, ok := inst["expand"].(map[string]any); ok {
					if e, ok := ex["edge"].(map[string]any); ok {
						inst["edge_info"] = map[string]any{"id": e["id"], "edge_id": e["edge_id"], "label": e["label"], "status": e["status"], "last_seen": e["last_seen"]}
					}
					delete(inst, "expand")
				}
				// owners: instance_owners rows for it (superuser reads them)
				or, err := c.Do(&mcp.Request{Method: http.MethodGet, Path: "/api/collections/instance_owners/records", Query: url.Values{
					"filter": {"instance = " + filterLiteral(inst["id"].(string))}, "expand": {"user"}, "perPage": {"20"}}}, 0)
				if err != nil {
					return nil, err
				}
				var owners struct {
					Items []map[string]any `json:"items"`
				}
				if err := decode(or, &owners); err != nil {
					return nil, err
				}
				var list []map[string]any
				for _, o := range owners.Items {
					row := map[string]any{"user": o["user"]}
					if ex, ok := o["expand"].(map[string]any); ok {
						if u, ok := ex["user"].(map[string]any); ok {
							row["email"] = u["email"]
						}
					}
					list = append(list, row)
				}
				inst["owners"] = list
				return inst, nil
			},
		},
		patchInstance("pockethost_admin_set_power", "Power any instance",
			"Turns any instance on or off (superuser: no owner check, works on suspended owners' instances too).",
			props{"power": boolArg("true: on; false: off.")}, []string{"power"},
			func(a map[string]any) map[string]any { return map[string]any{"power": a["power"]} }),
		patchInstance("pockethost_admin_suspend_instance", "Suspend an instance",
			"Suspends an instance with a reason the owner sees, and turns it off. Lift it with pockethost_admin_unsuspend_instance.",
			props{"reason": strArg("Why, in words the owner will read (e.g. \"Terms of service: phishing page\").")}, []string{"reason"},
			func(a map[string]any) map[string]any {
				return map[string]any{"suspension": argString(a, "reason"), "power": false}
			}),
		patchInstance("pockethost_admin_unsuspend_instance", "Lift a suspension",
			"Lifts an instance's suspension. It stays off until it's powered on.",
			props{}, nil,
			func(map[string]any) map[string]any { return map[string]any{"suspension": ""} }),
		{
			Name: "pockethost_admin_fleet_status", Title: "Fleet status", Roles: superuserRole,
			Description: "Every edge: label, region, status (online, stale, offline), last seen, and how many instances it holds.",
			Method:      http.MethodGet, Path: "/api/collections/edges/records",
			Annotations: mcp.Read,
			Request: func(*mcp.Call) (*mcp.Request, error) {
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/edges/records", Query: url.Values{
					"perPage": {"200"}, "sort": {"label"}, "expand": {"region"},
					"fields": {"id,edge_id,label,status,last_seen,expand.region.name,expand.region.slug"}}}, nil
			},
			Response: func(c *mcp.Call, res *mcp.Response) (any, error) {
				var page struct {
					Items []map[string]any `json:"items"`
				}
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				for _, e := range page.Items {
					if ex, ok := e["expand"].(map[string]any); ok {
						e["region"] = ex["region"]
						delete(e, "expand")
					}
					id, _ := e["id"].(string)
					n, err := count(c, "instances", "edge = "+filterLiteral(id))
					if err != nil {
						return nil, err
					}
					e["instances"] = n
				}
				return map[string]any{"edges": page.Items}, nil
			},
		},
		{
			Name: "pockethost_admin_grant_bonus", Title: "Grant bonus instances", Roles: superuserRole,
			Description: "Gives a user extra instances (support goodwill, loyalty) as a manual bonus grant; their instance limit goes up by amount.",
			Method:      http.MethodPost, Path: "/api/collections/bonus_grants/records",
			InputSchema: object(props{
				"user":   strArg("Email or user id."),
				"amount": intArg("How many instances to add (1 or more)."),
				"note":   strArg("Why, for the record."),
			}, "user", "amount"),
			Annotations: mcp.Write,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				amount, _ := c.Args["amount"].(float64)
				if amount < 1 || amount != float64(int(amount)) {
					return nil, errors.New("amount: a whole number, 1 or more")
				}
				u, err := findUser(c, argString(c.Args, "user"))
				if err != nil {
					return nil, err
				}
				return &mcp.Request{Method: http.MethodPost, Path: "/api/collections/bonus_grants/records", Body: map[string]any{
					"user": u["id"], "amount": int(amount), "source": "manual", "note": argString(c.Args, "note")}}, nil
			},
		},
		{
			Name: "pockethost_admin_reset_runtime", Title: "Reset runtime status", Roles: superuserRole,
			Description: "Sets every instance's runtime status back to idle (after an edge outage left statuses stuck). The edges report the real status again as instances start.",
			Method:      http.MethodPost, Path: "/api/instances/runtime/reset",
			Annotations: mcp.Write,
		},
		{
			Name: "pockethost_admin_sweep_hostnames", Title: "Sweep custom hostnames", Roles: superuserRole,
			Description: "Checks Cloudflare custom hostnames against instances' custom domains: what would be added and removed. A dry run unless apply is true.",
			Method:      http.MethodPost, Path: "/api/cloudflare/hostnames/sweep",
			InputSchema: object(props{"apply": boolArg("Make the changes (default: dry run).")}),
			Annotations: mcp.Write,
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				q := url.Values{}
				if b, _ := c.Args["apply"].(bool); b {
					q.Set("apply", "1")
				}
				return &mcp.Request{Method: http.MethodPost, Path: "/api/cloudflare/hostnames/sweep", Query: q}, nil
			},
		},
		{
			Name: "pockethost_admin_as_user", Title: "Act as a user", Roles: superuserRole,
			Description: "Runs one of the users' pockethost_* tools as a given user, to see or fix what they see (support). Logged with both accounts. Ask Ben before changing or deleting anything of a user's.",
			Method:      http.MethodGet, Path: "/api/collections/users/records",
			InputSchema: object(props{
				"user":      strArg("Email or user id."),
				"tool":      strArg("The users' tool to run, e.g. pockethost_list_instances."),
				"arguments": map[string]any{"type": "object", "description": "That tool's arguments."},
			}, "user", "tool"),
			Annotations: &mcp.Annotations{Title: "Act as a user", ReadOnlyHint: ptrBool(false), DestructiveHint: ptrBool(true)},
			Request: func(c *mcp.Call) (*mcp.Request, error) {
				return &mcp.Request{Method: http.MethodGet, Path: "/api/collections/users/records",
					Query: url.Values{"filter": {userFilter(argString(c.Args, "user"))}, "perPage": {"2"}, "fields": {"id"}}}, nil
			},
			Response: func(c *mcp.Call, res *mcp.Response) (any, error) {
				var page struct {
					Items []struct {
						ID string `json:"id"`
					} `json:"items"`
				}
				if err := decode(res, &page); err != nil {
					return nil, err
				}
				if len(page.Items) == 0 {
					return nil, fmt.Errorf("no user %q", argString(c.Args, "user"))
				}
				tool := argString(c.Args, "tool")
				if strings.HasPrefix(tool, "pockethost_admin_") {
					return nil, errors.New("tool: one of the users' pockethost_* tools, not an admin tool")
				}
				rec, err := c.App.FindRecordById("users", page.Items[0].ID)
				if err != nil {
					return nil, err
				}
				as, err := c.As(rec)
				if err != nil {
					return nil, err
				}
				args, _ := c.Args["arguments"].(map[string]any)
				return as.Run(tool, args)
			},
		},
	}
}
