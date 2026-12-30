package edge

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"pocketone.dev/ext/pocker"
)

// The dashboard's log view works when the visitor enters at another edge than the instance's, even if the instance's
// PH_CORS_ORIGINS leaves the dashboard out. Everything else on the instance keeps its list, and the owner edge still
// checks the login.
func TestDashboardLogsForwardedCORS(t *testing.T) {
	const dashboard = "https://pockethost.io"
	b, _ := newTestDeployBackend(t)
	root := t.TempDir()
	dir := filepath.Join(root, "aaaaaaaaaaaaaaa", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "exec.log"), []byte(`{"message":"one","stream":"stdout","time":"t1"}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// the edge that runs the instance; the instance itself allows any origin here, so only the entry edge's list counts
	owner := httptest.NewServer(b.DashboardLogs(testFiles(root), nil)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		_, _ = w.Write([]byte("app"))
	})))
	defer owner.Close()
	// the edge the visitor enters at
	s := routeSource(t, edgeRec{ID: "E_SFO", EdgeID: "sfo", InternalURL: owner.URL, LastSeen: pbTime(time.Now())})
	inst := pocker.Instance{ID: "aaaaaaaaaaaaaaa", Remote: "edge:E_SFO", Access: pocker.Access{CORSOrigins: []string{"https://shop.example.com"}}}
	entry := httptest.NewServer(b.DashboardLogs(nil, func(string) bool { return true })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.Forward(w, r, inst)
	})))
	defer entry.Close()

	// do returns the response and its first data line (or whole first line)
	do := func(method, path, auth string, hdr map[string]string) (*http.Response, string) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, method, entry.URL+path, strings.NewReader(`{"instanceId":"aaaaaaaaaaaaaaa","n":1}`))
		req.Host = "shop.pockethost.io"
		req.Header.Set("Origin", dashboard)
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		res, err := entry.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		sc := bufio.NewScanner(res.Body)
		for sc.Scan() {
			if line := sc.Text(); line != "" && !strings.HasPrefix(line, "event: ") {
				return res, line
			}
		}
		return res, ""
	}
	allow := func(res *http.Response) string {
		return strings.Join(res.Header.Values("Access-Control-Allow-Origin"), "|")
	}
	preflight := map[string]string{"Access-Control-Request-Method": "POST", "Access-Control-Request-Headers": "authorization,content-type"}

	res, _ := do("OPTIONS", "/logs", "", preflight)
	if res.StatusCode != 204 || allow(res) != "*" || res.Header.Get("Access-Control-Allow-Headers") != "authorization,content-type" ||
		!strings.Contains(res.Header.Get("Access-Control-Allow-Methods"), "POST") {
		t.Errorf("preflight: %d %v", res.StatusCode, res.Header)
	}
	res, line := do("POST", "/logs", "jwt-user1", nil)
	if res.StatusCode != 200 || allow(res) != "*" || !strings.Contains(line, `"message":"one"`) {
		t.Errorf("stream: %d %v %q", res.StatusCode, res.Header, line)
	}

	// sign-in and ownership are checked as before
	if res, line := do("POST", "/logs", "jwt-nope", nil); res.StatusCode != 401 {
		t.Errorf("bad login: %d %q", res.StatusCode, line)
	}
	if res, line := do("POST", "/logs", "jwt-user2", nil); res.StatusCode != 404 {
		t.Errorf("other user: %d %q", res.StatusCode, line)
	}

	// the owner's list holds for every other request, an app's own GET /logs included
	for _, c := range [][2]string{{"POST", "/api/x"}, {"OPTIONS", "/api/x"}, {"GET", "/logs"}, {"POST", "/logs/"}, {"OPTIONS", "/logs/x"}} {
		if res, _ := do(c[0], c[1], "", preflight); allow(res) != "" {
			t.Errorf("%s %s ignores the instance's origin list: %v", c[0], c[1], res.Header)
		}
	}
}
