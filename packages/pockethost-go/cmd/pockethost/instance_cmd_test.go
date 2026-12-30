package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/spf13/cobra"
	apitokens "pocketone.dev/ext/api-tokens"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

// cliHarness runs the instance commands in a project folder, against the mothership's own routes, tokens and rules.
type cliHarness struct {
	*mcpHarness
	target  *bytes.Buffer // what commands print about the remote
	changes int           // requests that aren't reads
}

const cliRemotes = `{"default":"alpha","remotes":{"alpha":{"url":"https://alpha.pockethost.io"},"beta":{"url":"https://beta.pockethost.io"},"gamma":{"url":"https://gamma.pockethost.io"}}}`

// cliProject makes a folder with remotes, and an empty store of logins, and moves the test there.
func cliProject(t *testing.T, mothership, remotes string) *bytes.Buffer {
	t.Helper()
	dir := t.TempDir()
	if remotes != "" {
		must(t, os.MkdirAll(filepath.Join(dir, ".pocketbase"), 0o755))
		must(t, os.WriteFile(filepath.Join(dir, ".pocketbase", "remotes.json"), []byte(remotes), 0o644))
	}
	t.Chdir(dir)
	t.Setenv("P1_CONFIG_DIR", t.TempDir())
	t.Setenv("P1_TOKEN", "")
	t.Setenv(tokenEnv, "")
	t.Setenv(mothershipURLEnv, mothership)
	target := &bytes.Buffer{}
	before := remoteclient.TargetOut
	remoteclient.TargetOut = target
	t.Cleanup(func() { remoteclient.TargetOut = before })
	return target
}

func newCLIHarness(t *testing.T) *cliHarness {
	t.Helper()
	h := &cliHarness{mcpHarness: newMCPHarness(t)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !isRead(r.Method) {
			h.changes++
		}
		h.handler.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	h.target = cliProject(t, srv.URL, cliRemotes)
	return h
}

func (h *cliHarness) token(owner *core.Record, scopes ...string) string {
	h.t.Helper()
	s, _, err := apitokens.For(h.app).Create(owner, apitokens.CreateOptions{Scopes: scopes})
	must(h.t, err)
	return s
}

func (h *cliHarness) record(i int) *core.Record {
	h.t.Helper()
	rec, err := h.app.FindRecordById("instances", h.ids[i])
	must(h.t, err)
	return rec
}

// runCLI runs a command the way the binary does, with stdin as a pipe.
func runCLI(stdin string, args ...string) (stdout, stderr string, err error) {
	root := &cobra.Command{Use: "pockethost", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(instanceCommands()...)
	var out, errOut bytes.Buffer
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	err = root.ExecuteContext(context.Background())
	return out.String(), errOut.String(), err
}

func wantErr(t *testing.T, err error, words ...string) {
	t.Helper()
	if err == nil {
		t.Errorf("no error; want one with %q", words)
		return
	}
	for _, w := range words {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("error %q doesn't say %q", err, w)
		}
	}
}

func TestSecretsCommands(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances="+h.ids[0])) // limited to alpha

	out, _, err := runCLI("", "secrets", "list")
	if err != nil || out != "API_KEY\n" {
		t.Errorf("list: %q %v", out, err)
	}
	if got := h.target.String(); !strings.Contains(got, "alpha  https://alpha.pockethost.io") {
		t.Errorf("target line: %q", got)
	}

	// from a pipe, with one line break dropped, and as NAME=value; the other secret stays
	out, _, err = runCLI("line1\nline2\n", "secrets", "set", "PEM", "WITH_EQUALS=a=b")
	if err != nil || !strings.Contains(out, "Set PEM, WITH_EQUALS on alpha. It restarts") || strings.Contains(out, "line1") {
		t.Errorf("set: %q %v", out, err)
	}
	got := instanceSecrets(h.record(0))
	if len(got) != 3 || got["API_KEY"] != "s3cret-value" || got["PEM"] != "line1\nline2" || got["WITH_EQUALS"] != "a=b" {
		t.Errorf("secrets after set: %v", got)
	}

	out, errOut, err := runCLI("", "secrets", "unset", "PEM", "NOPE")
	if err != nil || !strings.Contains(out, "Removed PEM from alpha") || !strings.Contains(errOut, "no secret named NOPE") {
		t.Errorf("unset: %q %q %v", out, errOut, err)
	}
	if got := instanceSecrets(h.record(0)); len(got) != 2 || got["API_KEY"] != "s3cret-value" {
		t.Errorf("secrets after unset: %v", got)
	}

	// refused before anything is sent
	before := h.changes
	_, _, err = runCLI("", "secrets", "set", "EMPTY")
	wantErr(t, err, "no value for EMPTY")
	_, _, err = runCLI("v", "secrets", "set", "ONE", "TWO")
	wantErr(t, err, "one at a time")
	_, _, err = runCLI("v", "secrets", "set", "sk_live_pasted")
	wantErr(t, err, "isn't a secret's name")
	if strings.Contains(err.Error(), "sk_live") {
		t.Errorf("the error repeats the argument: %v", err)
	}
	_, _, err = runCLI("", "secrets", "unset", "API_KEY", "--remote", "beta")
	wantErr(t, err, "write --remote=beta")
	if h.changes != before {
		t.Errorf("%d changes were sent", h.changes-before)
	}

	// powered off
	rec := h.record(0)
	rec.Set("power", false)
	must(t, h.app.Save(rec))
	if out, _, err := runCLI("", "secrets", "set", "A=1"); err != nil || !strings.Contains(out, "when you power it on") {
		t.Errorf("set while off: %q %v", out, err)
	}
}

// What each login may do: a token works on its own instances and only with write access, and the login of an instance's
// superuser never leaves for the mothership.
func TestInstanceCommandAccess(t *testing.T) {
	h := newCLIHarness(t)
	secretsOf := func(i int) int { return len(instanceSecrets(h.record(i))) }

	t.Setenv("P1_TOKEN", h.token(h.a, "instances="+h.ids[0]))
	for _, other := range []string{"beta", "gamma"} { // the same owner's, and someone else's
		_, _, err := runCLI("", "secrets", "set", "X=1", "--remote="+other)
		wantErr(t, err, "no instance at https://"+other+".pockethost.io that your token can reach")
		_, _, err = runCLI("", "secrets", "list", "--remote="+other)
		wantErr(t, err, "no instance")
	}
	for _, scope := range []string{"instances:read", "instances:read=" + h.ids[0]} {
		t.Setenv("P1_TOKEN", h.token(h.a, scope))
		if out, _, err := runCLI("", "secrets", "list"); err != nil || out != "API_KEY\n" {
			t.Errorf("%s lists: %q %v", scope, out, err)
		}
		_, _, err := runCLI("", "secrets", "set", "X=1")
		wantErr(t, err, "read-only")
		_, _, err = runCLI("", "secrets", "unset", "API_KEY")
		wantErr(t, err, "read-only")
	}
	t.Setenv("P1_TOKEN", "pbt_nonsense")
	_, _, err := runCLI("", "secrets", "list")
	wantErr(t, err)
	for i := range h.ids {
		if secretsOf(i) != 1 {
			t.Errorf("instance %d has %d secrets", i, secretsOf(i))
		}
	}

	t.Setenv("P1_TOKEN", "")
	_, _, err = runCLI("", "secrets", "list")
	wantErr(t, err, "not signed in to alpha", "pockethost login alpha --token-stdin", tokenEnv)

	alpha := &remoteclient.Client{Remote: &remoteclient.Remote{Name: "alpha", URL: "https://alpha.pockethost.io"}}
	save := func(cr remoteclient.Credential) {
		must(t, remoteclient.SaveLogin(alpha, &remoteclient.LoginResult{Credential: &cr}))
	}
	good := h.token(h.a, "instances")
	for _, cr := range []remoteclient.Credential{
		{Token: good, Via: "oauth", Email: "su@example.com"},
		{Token: good, Via: "jwt", Collection: core.CollectionNameSuperusers, Email: "su@example.com"},
		{Token: good, Via: "token", Collection: core.CollectionNameSuperusers, Email: "su@example.com"},
	} {
		save(cr)
		_, _, err = runCLI("", "secrets", "list")
		wantErr(t, err, "needs your PocketHost account", "superuser su@example.com")
	}
	save(remoteclient.Credential{Token: good, Via: "token", Collection: "users"})
	if out, _, err := runCLI("", "secrets", "list"); err != nil || out != "API_KEY\n" {
		t.Errorf("saved PocketHost token: %q %v", out, err)
	}
}

// A token for an app on another host isn't sent to PocketHost.
func TestInstanceCommandsCustomDomain(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances"))
	onPocketHost := false
	app := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("the check sent the token")
		}
		if onPocketHost {
			w.Header().Set("X-PocketHost-Edge-Name", "sjc-1")
		}
	}))
	defer app.Close()
	rec := h.record(1)
	rec.Set("cname", "127.0.0.1")
	must(t, h.app.Save(rec))

	_, _, err := runCLI("", "show", "--remote="+app.URL)
	wantErr(t, err, "isn't on PocketHost")
	onPocketHost = true
	if out, _, err := runCLI("", "show", "--remote="+app.URL); err != nil || !strings.Contains(out, "beta") {
		t.Errorf("custom domain: %q %v", out, err)
	}
}

func TestListCommand(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances:read"))
	rec := h.record(1)
	rec.Set("cname", "api.example.com")
	rec.Set("power", false)
	rec.Set("version", "0.44.*")
	must(t, h.app.Save(rec))
	out, _, err := runCLI("", "list")
	want := "NAME   POWER      VERSION  ADDRESS\nalpha  on (idle)           https://alpha.pockethost.io\nbeta   off        0.44.*   https://api.example.com\n"
	if err != nil || out != want {
		t.Errorf("list: %v\n%s", err, out)
	}
	out, _, err = runCLI("", "list", "--json")
	var v []struct{ Name string }
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || len(v) != 2 || v[1].Name != "beta" {
		t.Errorf("list --json: %v\n%s", err, out)
	}
	t.Setenv("P1_TOKEN", h.token(h.a, "instances:read="+h.ids[1]))
	if out, _, err := runCLI("", "list"); err != nil || strings.Contains(out, "alpha") || !strings.Contains(out, "beta") {
		t.Errorf("a token for beta lists: %v\n%s", err, out)
	}
	t.Setenv("P1_TOKEN", "")
	_, _, err = runCLI("", "list")
	wantErr(t, err, "set "+tokenEnv)

	t.Setenv("P1_TOKEN", h.token(h.a, "instances")) // more than one page
	for i := range 201 {
		id := saveInstance(t, h.app, h.a.Id, false)
		rec, err := h.app.FindRecordById("instances", id)
		must(t, err)
		rec.Set("subdomain", fmt.Sprintf("many-%03d", i))
		must(t, h.app.Save(rec))
	}
	if out, _, err := runCLI("", "list"); err != nil || strings.Count(out, "\n") != 204 {
		t.Errorf("%d lines, %v", strings.Count(out, "\n"), err)
	}
}

func TestShowAndPower(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances"))
	rec := h.record(0)
	rec.Set("status", "running")
	rec.Set("webhooks", []map[string]any{{"endpoint": "/api/cron", "value": "0 3 * * *"}})
	must(t, h.app.Save(rec))

	out, _, err := runCLI("", "show")
	for _, want := range []string{"alpha", h.ids[0], "on (running)", "https://alpha.pockethost.io/_/", "API_KEY", "0 3 * * *  /api/cron"} {
		if !strings.Contains(out, want) {
			t.Errorf("show has no %q:\n%s", want, out)
		}
	}
	if err != nil || strings.Contains(out, "s3cret-value") {
		t.Errorf("show: %v\n%s", err, out)
	}
	out, _, err = runCLI("", "show", "--json")
	var v struct {
		Name        string
		SecretNames []string
		Webhooks    []struct{ Endpoint, Schedule string }
	}
	if err != nil || json.Unmarshal([]byte(out), &v) != nil || v.Name != "alpha" || !slices.Equal(v.SecretNames, []string{"API_KEY"}) ||
		len(v.Webhooks) != 1 || v.Webhooks[0].Schedule != "0 3 * * *" || strings.Contains(out, "s3cret-value") {
		t.Errorf("show --json: %v\n%s", err, out)
	}
	// an instance is also at its id
	if out, _, err := runCLI("", "show", "--remote=https://"+h.ids[1]+".pockethost.io"); err != nil || !strings.Contains(out, "beta") {
		t.Errorf("show by id: %q %v", out, err)
	}

	defer func(d time.Duration) { powerPoll = d }(powerPoll)
	powerPoll = 10 * time.Millisecond
	time.AfterFunc(50*time.Millisecond, func() {
		for { // the edge reports it idle after it's powered off
			r, err := h.app.FindRecordById("instances", h.ids[0])
			if err != nil {
				return
			}
			if !r.GetBool("power") {
				r.Set("status", "idle")
				_ = h.app.Save(r)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	})
	if out, _, err := runCLI("", "power", "off", "--wait"); err != nil || out != "alpha is off.\n" {
		t.Errorf("power off: %q %v", out, err)
	}
	if out, _, err := runCLI("", "power", "off"); err != nil || !strings.Contains(out, "already off") {
		t.Errorf("power off again: %q %v", out, err)
	}
	_, _, err = runCLI("", "power", "maybe")
	wantErr(t, err, "power on or power off")
}

func TestRenameCommand(t *testing.T) {
	h := newCLIHarness(t)
	alpha := &remoteclient.Client{Remote: &remoteclient.Remote{Name: "alpha", URL: "https://alpha.pockethost.io"}}
	must(t, remoteclient.SaveLogin(alpha, &remoteclient.LoginResult{Credential: &remoteclient.Credential{Token: h.token(h.a, "instances"), Via: "token", Collection: "users"}}))

	_, _, err := runCLI("", "rename", "Not_OK")
	wantErr(t, err, "Instance name must begin")
	_, _, err = runCLI("", "rename", "beta")
	wantErr(t, err, "beta is not available")
	if out, _, err := runCLI("", "rename", "delta"); err != nil || !strings.Contains(out, "Renamed alpha to delta: https://delta.pockethost.io") {
		t.Fatalf("rename: %q %v", out, err)
	}
	// the remote and the login moved too
	if out, _, err := runCLI("", "secrets", "list"); err != nil || out != "API_KEY\n" {
		t.Errorf("after the rename: %q %v", out, err)
	}
	p, err := remoteclient.LoadProject(".")
	must(t, err)
	if p.Remotes["alpha"].URL != "https://delta.pockethost.io" || p.Remotes["beta"].URL != "https://beta.pockethost.io" {
		t.Errorf("remotes: %+v %+v", p.Remotes["alpha"], p.Remotes["beta"])
	}
}

func TestDeleteCommand(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances"))
	_, _, err := runCLI("", "delete")
	wantErr(t, err, "accepts 1 arg")
	_, _, err = runCLI("", "delete", "", "--yes")
	wantErr(t, err, "name the instance")
	_, _, err = runCLI("", "delete", "beta", "--yes")
	wantErr(t, err, "beta must be off first", "--remote=beta")
	rec := h.record(1)
	rec.Set("power", false)
	must(t, h.app.Save(rec))
	_, _, err = runCLI("beta\n", "delete", "beta")
	wantErr(t, err, "pass --yes")
	h.record(1) // still there
	if out, _, err := runCLI("", "delete", "beta", "--yes"); err != nil || !strings.Contains(out, "Deleted beta.") || !strings.Contains(out, "unlink beta") {
		t.Errorf("delete: %q %v", out, err)
	}
	if _, err := h.app.FindRecordById("instances", h.ids[1]); err == nil {
		t.Error("beta is still there")
	}
}

func TestWebhooksCommands(t *testing.T) {
	h := newCLIHarness(t)
	t.Setenv("P1_TOKEN", h.token(h.a, "instances"))
	hooks := func() (out []map[string]any) {
		must(t, json.Unmarshal([]byte(h.record(0).GetString("webhooks")), &out))
		return out
	}
	rec := h.record(0)
	rec.Set("webhooks", []map[string]any{{"endpoint": "/a", "value": "@daily", "lastFired": map[string]any{"timestamp": 5}}})
	must(t, h.app.Save(rec))

	if _, _, err := runCLI("", "webhooks", "add", "/b?x=1", "*/5 * * * *"); err != nil {
		t.Error(err)
	}
	if _, _, err := runCLI("", "webhooks", "add", "/a", "@hourly"); err != nil {
		t.Error(err)
	}
	got := hooks()
	if len(got) != 2 || got[0]["value"] != "@hourly" || got[0]["lastFired"] == nil || got[1]["endpoint"] != "/b?x=1" {
		t.Errorf("webhooks: %v", got)
	}
	if out, _, err := runCLI("", "webhooks", "list"); err != nil || out != "@hourly  /a\n*/5 * * * *  /b?x=1\n" {
		t.Errorf("list: %q %v", out, err)
	}
	_, _, err := runCLI("", "webhooks", "add", "https://x.test/a", "@daily")
	wantErr(t, err, "isn't a path")
	_, _, err = runCLI("", "webhooks", "add", "/a", "every day")
	wantErr(t, err, "isn't a cron schedule")
	for _, p := range []string{"/a", "/b?x=1"} {
		if _, _, err := runCLI("", "webhooks", "rm", p); err != nil {
			t.Error(err)
		}
	}
	if got := hooks(); len(got) != 0 {
		t.Errorf("webhooks after rm: %v", got)
	}
	_, _, err = runCLI("", "webhooks", "rm", "/a")
	wantErr(t, err, "no webhook for /a")
}

// create against the mothership's own route: the plan's limit, the region, and which tokens may create.
func TestCreateCommand(t *testing.T) {
	h := newCLIHarness(t)
	regions, edges := core.NewBaseCollection("regions"), core.NewBaseCollection("edges")
	id := regions.Fields.GetByName("id").(*core.TextField)
	id.Min, id.Max, id.Pattern = 0, 0, ""
	edges.Fields.Add(&core.TextField{Name: "region"}, &core.TextField{Name: "status"}, &core.DateField{Name: "last_seen"}, &core.TextField{Name: "runtime"})
	must(t, h.app.Save(regions))
	must(t, h.app.Save(edges))
	edgeIDs := map[string]string{}
	for _, region := range []string{"sjc", "fra"} {
		r := core.NewRecord(regions)
		r.Id = region
		must(t, h.app.Save(r))
		e := core.NewRecord(edges)
		e.Set("region", region)
		e.Set("status", "online")
		e.Set("last_seen", time.Now().UTC())
		must(t, h.app.Save(e))
		edgeIDs[region] = e.Id
	}
	inst, err := h.app.FindCollectionByNameOrId("instances")
	must(t, err)
	inst.Fields.Add(&core.TextField{Name: "edge"})
	must(t, h.app.Save(inst))
	users, err := h.app.FindCollectionByNameOrId("users")
	must(t, err)
	users.Fields.Add(&core.NumberField{Name: "subscription_quantity"})
	must(t, h.app.Save(users))
	plan := func(n int) {
		u, err := h.app.FindRecordById("users", h.a.Id)
		must(t, err)
		u.Set("subscription_quantity", n)
		must(t, h.app.Save(u))
	}
	plan(4) // alpha, beta and two more

	for _, scope := range []string{"instances:read", "instances=" + h.ids[0]} {
		t.Setenv("P1_TOKEN", h.token(h.a, scope))
		_, _, err := runCLI("", "create", "delta")
		wantErr(t, err)
	}
	t.Setenv("P1_TOKEN", h.token(h.a, "instances"))
	_, _, err = runCLI("", "create", "gamma")
	wantErr(t, err, "gamma is not available")
	_, _, err = runCLI("", "create", "delta", "--region=mars")
	wantErr(t, err, "Unknown region mars")
	if out, _, err := runCLI("", "create", "delta"); err != nil || !strings.Contains(out, "Created delta: https://delta.pockethost.io") {
		t.Fatalf("create: %q %v", out, err)
	}
	rec, err := h.app.FindFirstRecordByData("instances", "subdomain", "delta")
	must(t, err)
	if rec.GetString("edge") != edgeIDs["sjc"] {
		t.Error("without --region it isn't in sjc")
	}
	out, _, err := runCLI("", "create", "--region=fra") // a free name
	if err != nil || !strings.HasPrefix(out, "Created ") {
		t.Fatalf("create without a name: %q %v", out, err)
	}
	if n, _ := h.app.CountRecords("instances", dbx.HashExp{"edge": edgeIDs["fra"]}); n != 1 {
		t.Errorf("%d instances in fra", n)
	}
	_, _, err = runCLI("", "create", "epsilon")
	wantErr(t, err, "Your plan includes 4 instances")
	if out, _, err := runCLI("", "show", "--remote=https://delta.pockethost.io"); err != nil || !strings.Contains(out, "delta") {
		t.Errorf("show the new one: %q %v", out, err)
	}
}

// The mothership registers a domain with Cloudflare before it saves it, so these run against a stand-in.
func TestDomainAndCreateCommands(t *testing.T) {
	var sent []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if !isRead(r.Method) {
			sent = append(sent, r.Method+" "+r.URL.Path+" "+string(b)+" "+r.Header.Get("Authorization"))
		}
		switch {
		case r.URL.Path == "/api/signup":
			_, _ = w.Write([]byte(`{"instanceName":"free-name"}`))
		case r.Method == http.MethodPost && strings.Contains(string(b), "taken"):
			w.WriteHeader(http.StatusPaymentRequired)
			_, _ = w.Write([]byte(`{"message":"Your plan includes 1 instance and you have 1.","data":{}}`))
		case r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"instance":{"id":"abc","subdomain":"free-name"}}`))
		case isRead(r.Method):
			_, _ = w.Write([]byte(`{"items":[{"id":"abc","subdomain":"free-name","cname":"old.example.com","secrets":null,"webhooks":null}]}`))
		default:
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		}
	}))
	defer srv.Close()
	cliProject(t, srv.URL, "")

	_, _, err := runCLI("", "create", "x-app")
	wantErr(t, err, "set "+tokenEnv)
	t.Setenv("P1_TOKEN", "pbt_all")
	_, _, err = runCLI("", "create", "taken")
	wantErr(t, err, "Your plan includes 1 instance")
	out, _, err := runCLI("", "create", "--region=fra", "--link")
	if err != nil || !strings.Contains(out, "Created free-name: https://free-name.pockethost.io") {
		t.Fatalf("create: %q %v", out, err)
	}
	_, _, err = runCLI("", "create", "--link")
	wantErr(t, err, "already has a remote named default")
	if _, _, err := runCLI("", "domain", "set", "API.example.com"); err != nil { // on the linked instance
		t.Error(err)
	}
	if out, _, err := runCLI("", "domain", "clear"); err != nil || !strings.Contains(out, "no longer uses old.example.com") {
		t.Errorf("domain clear: %q %v", out, err)
	}
	_, _, err = runCLI("", "domain", "set", "https://api.example.com")
	wantErr(t, err, "isn't a domain name")
	want := []string{
		`POST /api/instance {"region":"","subdomain":"taken"} Bearer pbt_all`,
		`POST /api/instance {"region":"fra","subdomain":"free-name"} Bearer pbt_all`,
		`PUT /api/instance/abc {"fields":{"cname":"api.example.com"}} Bearer pbt_all`,
		`PUT /api/instance/abc {"fields":{"cname":""}} Bearer pbt_all`,
	}
	if !slices.Equal(sent, want) {
		t.Errorf("sent:\n%s", strings.Join(sent, "\n"))
	}
}
