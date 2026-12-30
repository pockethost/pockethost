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
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	granttypesv1 "pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
)

// What PocketHost's token scopes reach on the mothership itself. On the edges `instances` and `instances:read` mean
// deploy / read files and logs (checked there through api-tokens.verify/v1); here they also reach the dashboard's
// instance routes, so an MCP connection or a scoped token limited to them can manage instances:
//
//   - instances:read: read the caller's instances (records API, GET only) and the name check.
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
	return underPath(p, "/api/collections/instances/records/") || p == "/api/signup"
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

// declareScopes declares PocketHost's scopes (scopes/v1) with what they reach on the mothership. Every account in users
// holds them, and a token can be limited to some.
func declareScopes(app core.App, values *scopesv1.Values) error {
	users := []string{"users"}
	return scopesv1.DeclareApp(app, "pockethost",
		scopesv1.Scope{Name: edge.ScopeInstances, Label: "Manage your instances", Collections: users, For: users, Values: values, Match: matchInstances,
			Description: "Create, change and delete your instances; deploy to them, read their files and logs, and restart them"},
		scopesv1.Scope{Name: edge.ScopeInstancesRead, Label: "See your instances", Collections: users, For: users, Values: values, Match: matchInstancesRead,
			Description: "See your instances, and read their files and logs"},
		scopesv1.Scope{Name: scopeAccount, Label: "See your account", Collections: users, For: users, Match: matchAccount,
			Description: "See your account; list and remove your SSH keys and API tokens; change your trusted IPs"})
}

// scopeValues is which instances the request may use the scope on: all of them (all), or those its token is limited to
// ("instances=abc123"). A dashboard session and an unscoped token aren't limited. Whose the instances are is checked apart
// from this ([ownedInstance] and the collection's rules).
func scopeValues(re *core.RequestEvent, scope string) (values []string, all bool) {
	return authScopeValues(re.Auth, scope)
}

func authScopeValues(auth *core.Record, scope string) (values []string, all bool) {
	if auth == nil {
		return nil, false
	}
	limit, limited := extkit.AuthLimit(auth)
	switch {
	case !limited:
		return nil, true
	case len(limit) == 0: // limited to nothing; ValuesOf takes an empty list for every scope
		return nil, false
	}
	return granttypesv1.ValuesOf(limit, scope)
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
	return authInstanceScopeAllows(re.Auth, id, write)
}

func authInstanceScopeAllows(auth *core.Record, id string, write bool) bool {
	names := []string{edge.ScopeInstances}
	if !write {
		names = append(names, edge.ScopeInstancesRead)
	}
	for _, n := range names {
		vals, all := authScopeValues(auth, n)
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
		if probesSecrets(re) {
			return apis.NewBadRequestError("This token can't filter or sort by secrets. It needs write access to all your instances.", nil)
		}
		if re.Auth == nil || !isRead(re.Request.Method) || !underPath(p, prefix+"/") {
			return re.Next()
		}
		var allowed []string
		for _, n := range []string{edge.ScopeInstances, edge.ScopeInstancesRead} {
			vals, all := scopeValues(re, n)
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

// hideSecretsFromReadTokens blanks the values of an instance's secrets, and keeps the names, in every record a token sees
// without write access to that instance. A token with write access reads them: it can deploy code that does anyway, and a
// client that sends the whole secrets object back must not erase it. Dashboard sessions, superusers and the edges aren't
// limited by scopes.
func hideSecretsFromReadTokens(app core.App) {
	app.OnRecordEnrich("instances").BindFunc(func(e *core.RecordEnrichEvent) error {
		if err := e.Next(); err != nil {
			return err
		}
		if e.RequestInfo != nil && e.RequestInfo.Auth != nil && !authInstanceScopeAllows(e.RequestInfo.Auth, e.Record.Id, true) {
			blankSecrets(e.Record)
		}
		return nil
	})
}

// blankSecrets keeps the names of an instance's secrets and empties the values.
func blankSecrets(rec *core.Record) {
	names := secretNames(rec.Get("secrets"))
	if names == nil {
		return
	}
	blank := make(map[string]string, len(names))
	for _, n := range names {
		blank[n] = ""
	}
	rec.Set("secrets", blank)
}

// secretsFieldRe finds the secrets field in a filter, and not a quoted value such as 'secrets-app' or 'my-secrets'.
var secretsFieldRe = regexp.MustCompile(`(?i)(^|[^a-z0-9_'"-])secrets`)

// probesSecrets reports whether a limited token filters or sorts records by the secrets field, on any collection (a
// filter reaches instances through relations): which records match would give the values away.
func probesSecrets(re *core.RequestEvent) bool {
	if re.Auth == nil || !strings.HasPrefix(re.Request.URL.Path, "/api/collections/") {
		return false
	}
	if _, all := scopeValues(re, edge.ScopeInstances); all {
		return false
	}
	q := re.Request.URL.Query()
	for _, f := range q["filter"] {
		if secretsFieldRe.MatchString(f) {
			return true
		}
	}
	return strings.Contains(strings.ToLower(strings.Join(q["sort"], ",")), "secrets")
}
