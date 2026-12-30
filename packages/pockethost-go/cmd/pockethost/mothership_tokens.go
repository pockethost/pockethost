package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"regexp"
	"slices"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
	apitokens "pocketone.dev/ext/api-tokens"
	verifyv1 "pocketone.dev/ext/contracts/api-tokens/verify/v1"
	scopesv1 "pocketone.dev/ext/contracts/scopes/v1"
	granttypesv1 "pocketone.dev/ext/contracts/types/grant/v1"
	"pocketone.dev/ext/extkit"
)

// mothershipTokens configures the standard set's ext/api-tokens on the mothership: tokens belong to users (PocketHost's
// customers) and superusers, and the OAuth server is on, so MCP clients sign in to /mcp by
// themselves. Users pick PocketHost's scopes on the consent page (or Full access); superusers have no scopes to pick,
// so their connections always have full access.
var mothershipTokens = apitokens.Config{
	Collections: []string{"users", core.CollectionNameSuperusers},
}

// legacyPrefix starts the personal access tokens the mothership issued before ext/api-tokens
// (`ph_pat_<record id>_<secret>`, rows of the api_tokens collection).
const legacyPrefix = "ph_pat_"

// registerTokens sets up PocketHost's API tokens on the standard set's ext/api-tokens (pbt_...): the scopes users pick
// (instances, instances:read, account; see mothership_scopes.go). Instance scopes' values are instance ids
// ("instances=abc123"); the bare name covers every instance the owner has. Edges check a token with
// api-tokens.verify/v1 (as superuser) and apply the scopes to the instance a request is for; on the mothership they
// reach the dashboard's instance and account routes.
//
// Old ph_pat_ tokens move over on their next use (their prefix is registered): the edge's verify call imports a valid one (checked against the
// api_tokens row, whose hash is of the secret part only) with the same rights, and deletes the row. Customers' CI
// secrets keep working unchanged.
func registerTokens(app core.App) *apitokens.Tokens {
	tk := apitokens.For(app) // the standard set's member (mothershipTokens)
	if tk == nil {
		panic("mothership: ext/api-tokens isn't registered (the standard set's api-tokens is off?)")
	}
	if err := tk.RegisterPrefix(legacyPrefix); err != nil {
		panic(err)
	}
	owns := func(owner *core.Record, id string) error {
		if uid, _ := instanceOwner(app, id); uid == "" || uid != owner.Id {
			return errors.New("not one of your instances")
		}
		return nil
	}
	if err := declareScopes(app, &scopesv1.Values{Description: "an instance id", Check: owns}); err != nil {
		panic(err)
	}

	hideSecretsFromReadTokens(app)

	// A token without scopes would have its owner's full rights on the mothership (billing, keys, other tokens):
	// PocketHost tokens always carry a scope. The one exception is an MCP connection made through the OAuth consent
	// page with Full access (bound to /mcp): it acts as its owner, like a dashboard session, through the MCP tools.
	app.OnRecordCreate(apitokens.CollectionId).BindFunc(func(e *core.RecordEvent) error {
		if len(e.Record.GetStringSlice("scopes")) == 0 && !mcpAudience(e.Record.GetString("audience")) {
			return errors.New("choose what the token may do: instances, instances:read or account")
		}
		return e.Next()
	})

	verifyv1.OnVerify(app, func(e *extkit.CallEvent, in *verifyv1.Input) error {
		if err := importLegacyToken(app, tk, in.Token); err != nil {
			app.Logger().Warn("tokens: import a ph_pat_ token", "error", err)
		}
		return e.Next()
	})
	return tk
}

var legacyRE = regexp.MustCompile(`^ph_pat_([a-z0-9]{15})_([0-9A-Za-z]{43})$`)

// importLegacyToken moves a valid, not yet imported ph_pat_ token onto ext/api-tokens and deletes its api_tokens row.
// Anything else (a pbt_ token, an imported one, an unknown or expired one) is left alone: verify then answers for it
// as usual. An error is only a failure to import a token that checked out.
func importLegacyToken(app core.App, tk *apitokens.Tokens, secret string) error {
	m := legacyRE.FindStringSubmatch(secret)
	if m == nil {
		return nil
	}
	if _, err := tk.Verify(secret); !errors.Is(err, apitokens.ErrInvalid) {
		return nil // already imported (or expired there)
	}
	row, err := app.FindRecordById("api_tokens", m[1])
	if err != nil {
		return nil
	}
	sum := sha256.Sum256([]byte(m[2]))
	if subtle.ConstantTimeCompare([]byte(row.GetString("secret_hash")), []byte(hex.EncodeToString(sum[:]))) != 1 {
		return nil
	}
	opts := apitokens.CreateOptions{Name: row.GetString("label")}
	if exp := row.GetDateTime("expires"); !exp.IsZero() {
		if !exp.Time().After(time.Now()) {
			return nil
		}
		opts.Expires = exp.Time()
	}
	owner, err := app.FindRecordById("users", row.GetString("user"))
	if err != nil {
		return nil
	}
	scopes, ok := legacyScopes(app, owner, row)
	if !ok {
		return nil // limited to instances the owner no longer has: nothing to carry over
	}
	opts.Scopes = scopes
	if _, err := tk.Import(owner, secret, opts); err != nil {
		return err
	}
	return app.Delete(row)
}

// legacyScopes maps a ph_pat_ token's rights onto the instance scopes: "write" became "instances", "read" alone
// "instances:read"; a token for some instances gets one value per instance the owner still has. ok is false when
// none is left (an empty scope list would mean the owner's full rights).
func legacyScopes(app core.App, owner *core.Record, row *core.Record) (scopes []string, ok bool) {
	name := edge.ScopeInstancesRead
	if slices.Contains(row.GetStringSlice("scopes"), "write") {
		name = edge.ScopeInstances
	}
	if row.GetBool("all_instances") {
		return []string{name}, true
	}
	for _, id := range row.GetStringSlice("instances") {
		if uid, _ := instanceOwner(app, id); uid != "" && uid == owner.Id {
			scopes = append(scopes, granttypesv1.JoinScope(name, id))
		}
	}
	return scopes, len(scopes) > 0
}
