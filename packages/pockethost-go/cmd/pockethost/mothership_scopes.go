package main

import (
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
	apitokens "pocketone.dev/ext/api-tokens"
)

// What PocketHost's token scopes reach on the mothership itself. On the edges `instances` and `instances:read` mean
// deploy / read files and logs (checked there through api-tokens.verify/v1); here they also reach the dashboard's
// instance routes, so an MCP connection or a scoped token limited to them can manage instances:
//
//   - instances:read: read the caller's instances (records API, GET only), the supported versions and the name check.
//   - instances: the above, plus POST /api/instance, PUT/DELETE /api/instance/{id} and POST /api/instance/{id}/duplicate.
//   - account: the caller's own account (users record, bonus grants), SSH keys and API tokens (list, delete), trusted IPs.
//
// A scope held for some instances only ("instances=abc123") reaches only those: [guardInstanceValues] narrows the
// records API and the instance routes check [instanceScopeAllows].
const scopeAccount = "account"

// mcpPath is where ext/mcp serves; an OAuth token bound to it may have no scopes (full access).
const mcpPath = "/mcp"

func underPath(path, prefix string) bool {
	return path == strings.TrimSuffix(prefix, "/") || strings.HasPrefix(path, prefix)
}

func isRead(method string) bool { return method == http.MethodGet || method == http.MethodHead }

func matchInstancesRead(e *core.RequestEvent) bool {
	p := e.Request.URL.Path
	if !isRead(e.Request.Method) {
		return false
	}
	return underPath(p, "/api/collections/instances/records/") || p == "/api/versions" || p == "/api/signup"
}

func matchInstances(e *core.RequestEvent) bool {
	return matchInstancesRead(e) || underPath(e.Request.URL.Path, "/api/instance/")
}

func matchAccount(e *core.RequestEvent) bool {
	p, m := e.Request.URL.Path, e.Request.Method
	readOrDelete := isRead(m) || m == http.MethodDelete
	switch {
	case underPath(p, "/api/collections/users/records/"), underPath(p, "/api/collections/bonus_grants/records/"):
		return isRead(m)
	case underPath(p, "/api/collections/ssh_keys/records/"), underPath(p, "/api/collections/api_tokens/records/"):
		return readOrDelete
	case underPath(p, "/api/_c/api-tokens/v1/"):
		// list and revoke; making tokens stays in the dashboard
		return readOrDelete && p != "/api/_c/api-tokens/v1/revoke-all"
	case p == "/api/user/trusted-ips":
		return isRead(m) || m == http.MethodPatch
	}
	return false
}

// registerScopes registers PocketHost's scopes (users only) with what they reach on the mothership.
func registerScopes(tk *apitokens.Tokens, values *apitokens.ScopeValues) {
	users := []string{"users"}
	tk.MustRegisterScope(apitokens.Scope{Name: edge.ScopeInstances, Collections: users, Values: values, Match: matchInstances,
		Description: "Create, change and delete your instances; deploy to them, read their files and logs, and restart them"})
	tk.MustRegisterScope(apitokens.Scope{Name: edge.ScopeInstancesRead, Collections: users, Values: values, Match: matchInstancesRead,
		Description: "See your instances, and read their files and logs"})
	tk.MustRegisterScope(apitokens.Scope{Name: scopeAccount, Collections: users, Match: matchAccount,
		Description: "See your account; list and remove your SSH keys and API tokens; change your trusted IPs"})
}

// mcpAudience reports whether a token's audience (RFC 8707 resource) is this app's MCP endpoint.
func mcpAudience(audience string) bool {
	u, err := url.Parse(strings.TrimSpace(audience))
	return err == nil && u.Host != "" && strings.TrimRight(u.Path, "/") == mcpPath
}

// instanceScopeAllows reports whether the request may act on instance id: a dashboard session or an unscoped token
// may act on all of the caller's instances; a token (or MCP connection) holding an instance scope only for some
// instances may act only on those. write asks for `instances`; reads take either scope.
func instanceScopeAllows(re *core.RequestEvent, id string, write bool) bool {
	names := []string{edge.ScopeInstances}
	if !write {
		names = append(names, edge.ScopeInstancesRead)
	}
	for _, n := range names {
		vals, all := apitokens.ValuesFor(re, n)
		if all || (id != "" && slices.Contains(vals, id)) {
			return true
		}
	}
	return false
}

var recordIDRe = regexp.MustCompile(`^[a-z0-9]{15}$`)

// guardInstanceValues narrows the instances records API to the instances a value-limited scope names: a list gets
// `id = ...` added to its filter, a view of another instance is a 404. Requests with full rights pass untouched.
func guardInstanceValues(e *core.ServeEvent) {
	const prefix = "/api/collections/instances/records"
	e.Router.BindFunc(func(re *core.RequestEvent) error {
		p := re.Request.URL.Path
		if re.Auth == nil || !isRead(re.Request.Method) || !underPath(p, prefix+"/") {
			return re.Next()
		}
		var allowed []string
		for _, n := range []string{edge.ScopeInstances, edge.ScopeInstancesRead} {
			vals, all := apitokens.ValuesFor(re, n)
			if all {
				return re.Next()
			}
			allowed = append(allowed, vals...)
		}
		if id := strings.Trim(strings.TrimPrefix(p, prefix), "/"); id != "" {
			if !slices.Contains(allowed, id) {
				return apis.NewNotFoundError("", nil)
			}
			return re.Next()
		}
		var ids []string
		for _, v := range allowed {
			if c := "id='" + v + "'"; recordIDRe.MatchString(v) && !slices.Contains(ids, c) {
				ids = append(ids, c)
			}
		}
		only := "id=''" // no instance: an empty list
		if len(ids) > 0 {
			only = strings.Join(ids, " || ")
		}
		q := re.Request.URL.Query()
		if f := strings.TrimSpace(q.Get("filter")); f != "" {
			q.Set("filter", "("+f+") && ("+only+")")
		} else {
			q.Set("filter", only)
		}
		re.Request.URL.RawQuery = q.Encode()
		return re.Next()
	})
}
