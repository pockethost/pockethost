package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"golang.org/x/crypto/bcrypt"

	"github.com/pockethost/pockethost/packages/pockethost-go/fleet"
	"github.com/pockethost/pockethost/packages/pockethost-go/fleet/fleettest"
	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
)

const edgeConfigEnv = "PH_TEST_EDGE_CONFIG"

// TestEdgeProcess is the edge TestPockerEdgeTakesInstanceSuperusers starts: `pockethost edge serve` in this test
// binary, its own process because the config sections are process-wide.
func TestEdgeProcess(t *testing.T) {
	cfg := os.Getenv(edgeConfigEnv)
	if cfg == "" {
		t.Skip("run by TestPockerEdgeTakesInstanceSuperusers")
	}
	if err := edgeServeConfig(cfg, ""); err != nil {
		t.Fatal(err)
	}
}

// A pocker edge takes an instance's own superusers on deploy/v1 and remote/v1, with the instance's API tokens and
// browser sign-in off: the CLI's password login, and an impersonate token passed as --token.
func TestPockerEdgeTakesInstanceSuperusers(t *testing.T) {
	const apex = "pockethost.test"
	m := fleettest.New(t, fleet.Config{ApexDomain: apex, HTTPProtocol: "http:", AppURL: "http://" + apex, DocURL: "http://" + apex}, func(se *core.ServeEvent) {
		ok := func(e *core.RequestEvent) error { return e.JSON(200, map[string]any{}) }
		se.Router.POST("/api/edge/heartbeat", ok)
		se.Router.POST("/api/mirror", ok)
	})
	hash, err := bcrypt.GenerateFromPassword([]byte("password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	// one owner, synced into both instances with the same record id and token key
	owner := []map[string]any{{"id": "su0000000000001", "email": "admin@example.com", "passwordHash": string(hash), "tokenKey": strings.Repeat("k", 50)}}
	self := m.Save(t, "edges", "", map[string]any{"edge_id": "test-1", "region": "test"})
	save := func(id, name string, more map[string]any) {
		f := map[string]any{"subdomain": name, "power": true, "edge": self.Id, "owners": []string{"u1"}, "superusers": owner}
		for k, v := range more {
			f[k] = v
		}
		m.Save(t, "instances", id, f)
	}
	save("shop00000000001", "shop", nil)
	save("blog00000000001", "blog", nil)
	save("off000000000001", "off", map[string]any{"power": false, "blocked": map[string]any{"status": 503, "message": "powered off"}})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	dir := t.TempDir()
	config := fmt.Sprintf(`
server: {http: "", https: "", plain: [%q]}
multisite: {}
pocker:
  root: instances
  isolate_config:
    api-tokens: {enabled: false}
    oauth-server: {enabled: false}
    mcp: {enabled: false}
firewall:
  allow_cidrs: [127.0.0.0/8]
  trusted_proxies: [127.0.0.0/8]
pockethost:
  edge: {id: test-1, region: test}
  apex: %s
  protocol: "http:"
  disable_webhooks: true
  mothership: {url: %q, email: %q, password: %q}
`, addr, apex, m.URL, fleettest.Email, fleettest.Password)
	file := filepath.Join(dir, "pocketone.yaml")
	if err := os.WriteFile(file, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	logFile, err := os.Create(filepath.Join(dir, "edge.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer logFile.Close()
	edge := exec.Command(os.Args[0], "-test.run=^TestEdgeProcess$")
	edge.Dir, edge.Env = dir, append(os.Environ(), edgeConfigEnv+"="+file)
	edge.Stdout, edge.Stderr = logFile, logFile
	if err := edge.Start(); err != nil {
		t.Fatal(err)
	}
	exited := make(chan error, 1)
	go func() { exited <- edge.Wait() }()
	edgeLog := func() string { b, _ := os.ReadFile(logFile.Name()); return string(b) }
	t.Cleanup(func() {
		_ = edge.Process.Signal(os.Interrupt)
		select {
		case <-exited:
		case <-time.After(15 * time.Second):
			_ = edge.Process.Kill()
			t.Error("the edge didn't stop within 15 s")
		}
		if t.Failed() {
			t.Log(edgeLog())
		}
	})

	// every name goes to the edge's port, as Cloudflare would send it
	hc := &http.Client{Timeout: 20 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, network, addr)
		}}}
	call := func(method, name, path, token, clientIP, body string) (int, string) {
		t.Helper()
		r, err := http.NewRequest(method, "http://"+name+"."+apex+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		if clientIP != "" {
			r.Header.Set("Cf-Connecting-Ip", clientIP)
		}
		r.Header.Set("Content-Type", "application/json")
		res, err := hc.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	ready := false
	for deadline := time.Now().Add(30 * time.Second); !ready && time.Now().Before(deadline); {
		select {
		case err := <-exited:
			exited <- err
			t.Fatalf("the edge exited: %v", err)
		case <-time.After(50 * time.Millisecond):
		}
		if c, err := net.DialTimeout("tcp", addr, time.Second); err == nil {
			c.Close()
			code, _ := call("GET", "off", "/api/health", "", "", "")
			ready = code == 503 && !strings.Contains(edgeLog(), "panic")
		}
	}
	if !ready {
		t.Fatal("gave up after 30 s waiting for the edge")
	}
	client := func(name string) *remoteclient.Client {
		return &remoteclient.Client{Remote: &remoteclient.Remote{Name: name, URL: "http://" + name + "." + apex}, HTTP: hc}
	}
	const tree = "/api/_c/deploy/v1/tree"

	// the password login: swapped for an impersonate token, then checked with the host's whoami
	res, err := remoteclient.PasswordLogin(t.Context(), client("shop"), "admin@example.com", "password")
	if err != nil {
		t.Fatalf("password login: %v", err)
	}
	impersonate := res.Credential.Token
	if _, err := remoteclient.LoginWithToken(t.Context(), client("shop"), impersonate); err != nil {
		t.Fatalf("--token: %v", err)
	}
	_, body := call("POST", "shop", "/api/collections/_superusers/auth-with-password", "", "", `{"identity":"admin@example.com","password":"password"}`)
	var login struct{ Token string }
	if err := json.Unmarshal([]byte(body), &login); err != nil || login.Token == "" {
		t.Fatalf("login: %s", body)
	}
	for what, tok := range map[string]string{"impersonate token": impersonate, "login token": login.Token} {
		if code, b := call("GET", "shop", tree, tok, "", ""); code != 200 {
			t.Errorf("deploy/v1 with the %s: %d %s", what, code, b)
		}
		if code, b := call("GET", "shop", "/api/_c/remote/v1/status", tok, "", ""); code != 200 {
			t.Errorf("remote/v1 with the %s: %d %s", what, code, b)
		}
	}

	// not on the owner's other instance, and not when it's tampered with
	for what, c := range map[string][2]string{"another instance's": {"blog", impersonate}, "a tampered": {"shop", impersonate[:len(impersonate)-6] + "AAAAAA"}, "no": {"shop", ""}} {
		if code, b := call("GET", c[0], tree, c[1], "", ""); code != 401 {
			t.Errorf("deploy/v1 with %s token: %d %s", what, code, b)
		}
		if _, err := remoteclient.LoginWithToken(t.Context(), client(c[0]), c[1]); err == nil {
			t.Errorf("signed in with %s token", what)
		}
	}
	// a powered-off instance answers its block, whatever the token
	if code, b := call("GET", "off", tree, impersonate, "", ""); code != 503 || !strings.Contains(b, "powered off") {
		t.Errorf("powered off: %d %s", code, b)
	}
	if _, err := os.Stat(filepath.Join(dir, "instances", "off000000000001")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the powered-off instance was started: %v", err)
	}

	// the instance's superuser IPs apply, and an answer cached for an allowed address isn't another's
	if code, b := call("PATCH", "shop", "/api/settings", login.Token, "203.0.113.7", `{"superuserIPs":["203.0.113.7"]}`); code != 200 {
		t.Fatalf("settings: %d %s", code, b)
	}
	for ip, want := range map[string]int{"203.0.113.7": 200, "203.0.113.8": 401} {
		if code, b := call("GET", "shop", tree, impersonate, ip, ""); code != want {
			t.Errorf("from %s: %d %s, want %d", ip, code, b, want)
		}
	}

	for _, tok := range []string{impersonate, login.Token} {
		if strings.Contains(edgeLog(), tok) {
			t.Error("a token is in the edge's log")
		}
	}
}
