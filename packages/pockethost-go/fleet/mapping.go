package fleet

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	firewall "pocketone.dev/ext/firewall"

	"pocketone.dev/ext/pocker"
)

// Mothership records, as the mapping reads them (decoded from the records' fields by their JSON names).

type instanceRec struct {
	ID         string          `json:"id"`
	Subdomain  string          `json:"subdomain"`
	Power      bool            `json:"power"`
	Suspension string          `json:"suspension"`
	Cname      string          `json:"cname"`
	Dev        bool            `json:"dev"`
	Secrets    json.RawMessage `json:"secrets"`
	Firewall   json.RawMessage `json:"firewall"`
	// Extensions are the operator's per-instance extension settings (`{"mcp": {"enabled": false}}`), passed to Pocker
	// as the instance's `extensions.<name>`; firewall is computed here and wins.
	Extensions json.RawMessage `json:"extensions"`
	Edge       string          `json:"edge"`
	Version    string          `json:"version"`
	Webhooks   json.RawMessage `json:"webhooks"`
	AutoVacuum *bool           `json:"autoVacuum"`
	// DuplicateOf and DuplicateStatus: a copy of another instance, and whether its files are copied yet (duplicate.go).
	// DuplicateToken: set on a copy made on another edge than its original's (duplicate_remote.go in edge).
	DuplicateOf     string `json:"duplicateOf"`
	DuplicateStatus string `json:"duplicateStatus"`
	DuplicateToken  string `json:"duplicateToken"`
	// DuplicateCheck is "requested" while the owner waits for the copy to be checked again (pocketone check).
	DuplicateCheck string `json:"duplicateCheck"`
	Updated        string `json:"updated"`

	// What the instance gets from its owner, resolved by the mothership (cmd/pockethost/mothership_owners.go).
	Blocked    *pocker.Blocked    `json:"blocked"`     // the owner's account blocks it (suspended, no paid instances, not verified)
	Superusers []pocker.Superuser `json:"superusers"`  // the owner's login when admin sync is on
	TrustedIPs json.RawMessage    `json:"trusted_ips"` // the owner's trusted IPs
	Owners     []string           `json:"owners"`      // user ids that may deploy
}

type edgeRec struct {
	ID          string `json:"id"`
	EdgeID      string `json:"edge_id"`
	Region      string `json:"region"`
	InternalURL string `json:"internal_url"`
	Status      string `json:"status"`
	LastSeen    string `json:"last_seen"`
}

// legacyEdgeID owns instances that have no edge (they predate edges).
const legacyEdgeID = "sfo"

// Instance.Private keys the mapping sets for an edge's own instances.
const (
	PrivateSubdomain  = "subdomain"
	PrivateOwners     = "owners" // comma-separated user ids that may deploy
	PrivatePower      = "power"  // "true" or "false"
	PrivateSuspension = "suspension"
	PrivateOwnerBlock = "owner_block" // the message when the owner's account blocks it
	// standing duplicates (see Resolver.Standing)
	PrivateDuplicateOf      = "duplicate_of"
	PrivateDuplicateProblem = "duplicate_problem"
	// a copy whose original is on another edge: that edge ("<edges record id>" or "@sfo") and the token it asks the
	// mothership about before it hands the files over
	PrivateDuplicateFrom  = "duplicate_from"
	PrivateDuplicateToken = "duplicate_token"
	// the original's PocketBase version, which gates the move checks ("" when the original is gone)
	PrivateDuplicateSourceVersion = "duplicate_source_version"
	// "requested" on a finished copy whose owner asked for the move checks to run again
	PrivateDuplicateCheck = "duplicate_check"
)

// DuplicateCheckRequested is instances.duplicateCheck while a check is wanted.
const DuplicateCheckRequested = "requested"

// Duplicate statuses (instances.duplicateStatus).
const (
	DuplicateCopying = "copying"
	DuplicateReady   = "ready"
	DuplicateFailed  = "failed"
)

// remoteEdgePrefix marks pocker.Instance.Remote values: "edge:<edges record id>" or "edge:@<edge_id>" (legacy).
const remoteEdgePrefix = "edge:"

// ownerEdge names the edge that runs inst for Instance.Remote: its record id, or "@sfo" for instances without one.
func ownerEdge(inst instanceRec) string {
	if inst.Edge != "" {
		return inst.Edge
	}
	return "@" + legacyEdgeID
}

// isMine reports whether the instance runs on this edge (myEdge is this edge's record id, possibly not known yet).
func isMine(inst instanceRec, myEdge, myEdgeID string) bool {
	if inst.Edge != "" {
		return myEdge != "" && inst.Edge == myEdge
	}
	return myEdgeID == legacyEdgeID
}

// hosts are the names an instance answers to: <subdomain>.<apex>, <id>.<apex> and its custom domain.
func hosts(inst instanceRec, apex string) []string {
	var out []string
	if inst.Subdomain != "" {
		out = append(out, inst.Subdomain+"."+apex)
	}
	out = append(out, inst.ID+"."+apex)
	if c := strings.TrimSpace(inst.Cname); c != "" {
		out = append(out, strings.ToLower(c))
	}
	return out
}

func stringMap(raw json.RawMessage) map[string]string {
	out := map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		var s string // some fields arrive as a JSON string
		if json.Unmarshal(raw, &s) == nil {
			_ = json.Unmarshal([]byte(s), &m)
		}
	}
	for k, v := range m {
		if s, ok := v.(string); ok {
			out[k] = s
		} else if v != nil {
			out[k] = fmt.Sprint(v)
		}
	}
	return out
}

func stringList(raw json.RawMessage) []string {
	var out []string
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			_ = json.Unmarshal([]byte(s), &out)
		}
	}
	return out
}

// rateLimits maps the operator's firewall overrides (positive integers only, as the Node firewall accepts them).
func rateLimits(raw json.RawMessage) *firewall.RateLimits {
	m := map[string]any{}
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		var s string
		if json.Unmarshal(raw, &s) != nil || json.Unmarshal([]byte(s), &m) != nil {
			return nil
		}
	}
	pos := func(k string) int {
		if f, ok := m[k].(float64); ok && f > 0 && f == float64(int(f)) {
			return int(f)
		}
		return 0
	}
	r := &firewall.RateLimits{IPHourly: pos("ip_hourly"), InstanceHourly: pos("instance_hourly"),
		IPConcurrent: pos("ip_concurrent"), InstanceConcurrent: pos("instance_concurrent")}
	if *r == (firewall.RateLimits{}) {
		return nil
	}
	return r
}

// Reserved secret names that are platform settings, not app variables.
const (
	secretCORS       = "PH_CORS_ORIGINS"
	secretEncryption = "PB_ENCRYPTION_KEY"
)

func splitOrigins(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, o := range strings.Split(s, ",") {
		o = strings.TrimSpace(o)
		if o != "" && !seen[o] {
			seen[o] = true
			out = append(out, o)
		}
	}
	return out
}

// extensionSettings reads the operator's instances.extensions: one object per extension name, as an instance's
// `extensions.<name>` takes it. Anything else (not an object, firewall, an empty name) is left out; nil when nothing is left.
func extensionSettings(raw json.RawMessage) map[string]any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	m := map[string]any{}
	if err := json.Unmarshal(raw, &m); err != nil {
		var s string // some fields arrive as a JSON string
		if json.Unmarshal(raw, &s) != nil || json.Unmarshal([]byte(s), &m) != nil {
			return nil
		}
	}
	out := map[string]any{}
	for name, v := range m {
		if obj, ok := v.(map[string]any); ok && name != "" && name != "firewall" {
			out[name] = obj
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// mapInstance turns a mothership instance into a Pocker instance for the edge myEdgeID (record id myEdge), the way the
// Node edge daemon decided what to serve. The backup token isn't here: edges derive it from their own secret and the
// instance id.
func mapInstance(cfg Config, inst instanceRec, myEdge, myEdgeID string) pocker.Instance {
	p := pocker.Instance{ID: inst.ID, Hosts: hosts(inst, cfg.ApexDomain)}
	host := p.Hosts[0]

	secrets := stringMap(inst.Secrets)
	p.Access.CORSOrigins = splitOrigins(secrets[secretCORS])
	if fw := (firewall.InstanceConfig{RateLimits: rateLimits(inst.Firewall), TrustedIPs: stringList(inst.TrustedIPs)}); fw.RateLimits != nil || len(fw.TrustedIPs) > 0 {
		p.Extensions = map[string]any{"firewall": fw} // owner's trusted IPs and the operator's rate-limit overrides
	}
	if !isMine(inst, myEdge, myEdgeID) {
		// another edge runs it: Pocker applies this edge's firewall (rate limits, CORS) and forwards (Source.Forward)
		p.Remote = remoteEdgePrefix + ownerEdge(inst)
		if len(inst.Owners) > 0 { // the deploy API checks who's asking before it answers "another edge"
			p.Private = map[string]string{PrivateOwners: strings.Join(inst.Owners, ",")}
		}
		return p
	}
	// the operator's switches (`{"mcp": {"enabled": false}}`) for the app this edge runs; firewall stays ours
	for name, settings := range extensionSettings(inst.Extensions) {
		if p.Extensions == nil {
			p.Extensions = map[string]any{}
		}
		p.Extensions[name] = settings
	}
	switch {
	case inst.Blocked != nil && inst.Blocked.Status != 0:
		b := *inst.Blocked
		p.Blocked = &b
	case inst.Suspension != "":
		p.Blocked = &pocker.Blocked{Status: http.StatusForbidden, Message: inst.Suspension}
	case inst.DuplicateStatus == DuplicateCopying:
		p.Blocked = &pocker.Blocked{Status: http.StatusServiceUnavailable, Message: fmt.Sprintf("%s is still being copied.", host)}
	case inst.DuplicateStatus == DuplicateFailed:
		p.Blocked = &pocker.Blocked{Status: http.StatusServiceUnavailable, Message: fmt.Sprintf("%s could not be copied. Delete it and duplicate again.", host)}
	case !inst.Power:
		p.Blocked = &pocker.Blocked{Status: http.StatusServiceUnavailable,
			Message: fmt.Sprintf("%s is powered off. See %s/power", host, cfg.DocURL)}
	}

	p.EncryptionKey = secrets[secretEncryption]
	delete(secrets, secretEncryption)
	delete(secrets, secretCORS)
	// platform values the Node edge always set; customer code may read them (not sensitive)
	secrets["PH_APP_NAME"] = inst.Subdomain
	secrets["PH_INSTANCE_URL"] = cfg.HTTPProtocol + "//" + inst.Subdomain + "." + cfg.ApexDomain
	secrets["PH_APEX_DOMAIN"] = cfg.ApexDomain
	p.Secrets = secrets
	p.Dev = inst.Dev
	p.Version = inst.Version // the docker runtime runs this release (pocker serves every instance in-process and ignores it)
	// facts the edge's own Go code reads (platform defaults, the deploy API); never visible to the instance's JS
	p.Private = map[string]string{PrivateSubdomain: inst.Subdomain, PrivateOwners: strings.Join(inst.Owners, ","),
		PrivatePower: fmt.Sprint(inst.Power), PrivateSuspension: inst.Suspension}
	if inst.Blocked != nil && inst.Blocked.Status != 0 {
		p.Private[PrivateOwnerBlock] = inst.Blocked.Message
	}

	if p.Blocked == nil { // a blocked instance never starts: no login needed
		for _, su := range inst.Superusers {
			if su.Email != "" && su.PasswordHash != "" {
				p.Superusers = append(p.Superusers, su)
			}
		}
	}
	return p
}
