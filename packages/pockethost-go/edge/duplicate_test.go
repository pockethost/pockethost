package edge

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"pocketone.dev/ext/pocker"
	"strings"
	"sync"
	"testing"
	"time"
)

func writeFile(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o640); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestCopyInstanceDir(t *testing.T) {
	root := t.TempDir()
	src, dst := filepath.Join(root, "src"), filepath.Join(root, "dst")
	writeFile(t, filepath.Join(src, "pb_data", "data.db"), "db")
	writeFile(t, filepath.Join(src, "pb_hooks", "main.pb.js"), "hook")
	writeFile(t, filepath.Join(src, "pb_cache", "deploy", "blobs", "ab", "abc"), "cached upload")
	writeFile(t, filepath.Join(src, ".pb_deploy", "blobs", "ab", "abc"), "cached upload")
	writeFile(t, filepath.Join(src, "pb_public", "pb_cache", "kept.txt"), "x") // only the top-level folder is left out
	if err := os.Symlink("main.pb.js", filepath.Join(src, "pb_hooks", "link.js")); err != nil {
		t.Fatal(err)
	}
	// what a runtime may have left in the new instance's folder (never started, no database)
	writeFile(t, filepath.Join(dst, "pb_hooks", "_ph_lib.js"), "")

	n, err := copyInstanceDir(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if n != int64(len("db")+len("hook")+len("x")) {
		t.Fatalf("bytes: %d", n)
	}
	if readFile(t, filepath.Join(dst, "pb_data", "data.db")) != "db" || readFile(t, filepath.Join(dst, "pb_hooks", "main.pb.js")) != "hook" {
		t.Fatal("files not copied")
	}
	for _, d := range notCopied {
		if _, err := os.Stat(filepath.Join(dst, d)); !os.IsNotExist(err) {
			t.Fatalf("%s should not be copied: %v", d, err)
		}
	}
	if readFile(t, filepath.Join(dst, "pb_public", "pb_cache", "kept.txt")) != "x" {
		t.Fatal("a nested pb_cache folder is the customer's and must be copied")
	}
	if target, err := os.Readlink(filepath.Join(dst, "pb_hooks", "link.js")); err != nil || target != "main.pb.js" {
		t.Fatalf("symlink: %q %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(dst, "pb_hooks", "_ph_lib.js")); !os.IsNotExist(err) {
		t.Fatal("old folder contents should be replaced")
	}
	if fi, err := os.Stat(filepath.Join(dst, "pb_data", "data.db")); err != nil || fi.Mode().Perm() != 0o640 {
		t.Fatalf("mode: %v %v", fi, err)
	}
	if _, err := os.Stat(dst + ".duplicating"); !os.IsNotExist(err) {
		t.Fatal("temporary folder left behind")
	}

	// never over an instance that already has a database
	writeFile(t, filepath.Join(src, "pb_data", "data.db"), "changed")
	if _, err := copyInstanceDir(src, dst); err == nil || !strings.Contains(err.Error(), "already has data") {
		t.Fatalf("expected refusal, got %v", err)
	}
	if readFile(t, filepath.Join(dst, "pb_data", "data.db")) != "db" {
		t.Fatal("existing data was touched")
	}

	if _, err := copyInstanceDir(filepath.Join(root, "missing"), filepath.Join(root, "x")); err == nil {
		t.Fatal("missing source should fail")
	}
}

// dirInstances is an Instances with plain folders: only what the duplicator uses.
type dirInstances struct {
	Instances
	root    string
	mu      sync.Mutex
	stopped []string
}

func (d *dirInstances) InstanceDir(id string) (string, bool) { return filepath.Join(d.root, id), true }

func (d *dirInstances) WithInstanceStopped(_ context.Context, id string, fn func(string) error) error {
	d.mu.Lock()
	d.stopped = append(d.stopped, id)
	d.mu.Unlock()
	return fn(filepath.Join(d.root, id))
}

func TestDuplicatorSweep(t *testing.T) {
	var mu sync.Mutex
	patches := map[string]map[string]any{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasSuffix(r.URL.Path, "/auth-with-password"):
			_, _ = io.WriteString(w, `{"token":"t"}`)
		case r.Method == http.MethodPatch && strings.HasPrefix(r.URL.Path, "/api/collections/instances/records/"):
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Errorf("patch body: %v", err)
			}
			mu.Lock()
			patches[strings.TrimPrefix(r.URL.Path, "/api/collections/instances/records/")] = body
			mu.Unlock()
			_, _ = io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	// the standing set the mothership sends this edge: its copies (with what it found about their originals) and the
	// originals it can copy from
	f := &fakeFleet{self: "E1", standing: []pocker.Instance{
		{ID: "orig"},
		{ID: "copy", Private: map[string]string{"duplicate_of": "orig", "duplicate_source_version": "0.22.10"}},
		{ID: "orphan", Private: map[string]string{"duplicate_of": "gone", "duplicate_problem": "the original instance no longer exists"}},
		{ID: "away", Private: map[string]string{"duplicate_of": "other", "duplicate_problem": "the original instance moved to another server"}},
	}}
	s := fakeSource(Config{MothershipURL: srv.URL, AdminUser: "a@b.c", AdminPassword: "x", EdgeID: "e1"}, f)

	root := t.TempDir()
	writeFile(t, filepath.Join(root, "orig", "pb_data", "data.db"), "db")
	writeFile(t, filepath.Join(root, "orig", "pb_hooks", "main.pb.js"), "onAfterBootstrap((e) => {})\n")
	rt := &dirInstances{root: root}
	d := s.NewDuplicator(func() Instances { return rt })
	ctx := context.Background()

	d.Sweep(ctx)
	if readFile(t, filepath.Join(root, "copy", "pb_data", "data.db")) != "db" {
		t.Fatal("copy not made")
	}
	if p := patches["copy"]; p["duplicateStatus"] != duplicateReady || p["duplicateError"] != "" {
		t.Fatalf("copy: %+v", p)
	}
	// the move checks ran on the copy, gated on the original's version, and came with the report
	if ids := findingIDs(t, patches["copy"]["duplicateFindings"]); !strings.Contains(ids, "hooks-0.22-api") {
		t.Fatalf("copy findings: %v (%+v)", ids, patches["copy"]["duplicateFindings"])
	}
	if _, ok := patches["orphan"]["duplicateFindings"]; ok {
		t.Fatal("a failed copy has no findings")
	}
	if p := patches["orphan"]; p["duplicateStatus"] != duplicateFailed || !strings.Contains(fmt.Sprint(p["duplicateError"]), "no longer exists") {
		t.Fatalf("orphan: %+v", p)
	}
	if p := patches["away"]; p["duplicateStatus"] != duplicateFailed || !strings.Contains(fmt.Sprint(p["duplicateError"]), "another server") {
		t.Fatalf("away: %+v", p)
	}
	if _, ok := patches["theirs"]; ok {
		t.Fatal("another edge's copy was touched")
	}
	if strings.Join(rt.stopped, ",") != "copy,orig" {
		t.Fatalf("both instances held stopped, copy first: %v", rt.stopped)
	}

	// reported but the mirror hasn't caught up: no second copy
	delete(patches, "copy")
	d.Sweep(ctx)
	if _, again := patches["copy"]; again {
		t.Fatal("copied twice")
	}

	// the owner fixed the copy and asked for a check again: the copy is held stopped, checked, and the request cleared;
	// the original isn't touched and nothing is copied
	writeFile(t, filepath.Join(root, "copy", "pb_hooks", "main.pb.js"), "onBootstrap((e) => { e.next() })\n")
	f.standing = []pocker.Instance{{ID: "copy", Private: map[string]string{"duplicate_of": "orig",
		"duplicate_source_version": "0.22.10", "duplicate_check": "requested"}}}
	rt.stopped = nil
	d.Sweep(ctx)
	p := patches["copy"]
	if p == nil || p["duplicateCheck"] != "" || p["duplicateStatus"] != nil {
		t.Fatalf("check again: %+v", p)
	}
	if ids := findingIDs(t, p["duplicateFindings"]); strings.Contains(ids, "hooks-0.22-api") {
		t.Fatalf("fixed copy still flagged: %v", ids)
	}
	if strings.Join(rt.stopped, ",") != "copy" {
		t.Fatalf("only the copy held stopped: %v", rt.stopped)
	}
	delete(patches, "copy")
	d.Sweep(ctx)
	if _, again := patches["copy"]; again {
		t.Fatal("checked twice")
	}
}

// findingIDs is the ids of a duplicateFindings report, comma-separated.
func findingIDs(t *testing.T, v any) string {
	t.Helper()
	b, _ := json.Marshal(v)
	var r struct {
		Error    string `json:"error"`
		Findings []struct {
			ID string `json:"id"`
		} `json:"findings"`
	}
	if err := json.Unmarshal(b, &r); err != nil || r.Findings == nil {
		t.Fatalf("not a report: %s", b)
	}
	var ids []string
	for _, f := range r.Findings {
		ids = append(ids, f.ID)
	}
	return strings.Join(ids, ",") + " error=" + r.Error
}

// TestDuplicatorRecheckAskedAgain: the owner asks for a check again before this edge sees the copy leave its standing
// set (so the set it holds never drops the copy; here the copy is also powered off meanwhile). Once the reported check
// has stayed requested for recheckAfter, the edge reads the copy's record and checks it again; while the record says
// the request was cleared (the mirror is behind), it waits.
func TestDuplicatorRecheckAskedAgain(t *testing.T) {
	var mu sync.Mutex
	patches, gets := 0, 0
	recordCheck := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		mu.Lock()
		defer mu.Unlock()
		switch {
		case strings.HasSuffix(r.URL.Path, "/auth-with-password"):
			_, _ = io.WriteString(w, `{"token":"t"}`)
		case r.Method == http.MethodPatch && r.URL.Path == "/api/collections/instances/records/copy":
			patches++
			recordCheck = ""
			_, _ = io.WriteString(w, `{}`)
		case r.Method == http.MethodGet && r.URL.Path == "/api/collections/instances/records/copy":
			gets++
			_ = json.NewEncoder(w).Encode(map[string]string{"duplicateCheck": recordCheck})
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	checkReq := map[string]string{"duplicate_of": "orig", "duplicate_source_version": "0.22.10", "duplicate_check": "requested", "power": "true"}
	f := &fakeFleet{self: "E1", standing: []pocker.Instance{{ID: "copy", Private: checkReq}}}
	s := fakeSource(Config{MothershipURL: srv.URL, AdminUser: "a@b.c", AdminPassword: "x", EdgeID: "e1"}, f)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "copy", "pb_hooks", "main.pb.js"), "onBootstrap((e) => { e.next() })\n")
	rt := &dirInstances{root: root}
	d := s.NewDuplicator(func() Instances { return rt })
	now := time.Date(2026, 12, 20, 5, 8, 19, 0, time.UTC)
	d.now = func() time.Time { return now }
	ctx := context.Background()
	counts := func() (int, int) { mu.Lock(); defer mu.Unlock(); return patches, gets }

	recordCheck = "requested"
	d.Sweep(ctx)
	if p, g := counts(); p != 1 || g != 0 {
		t.Fatalf("first check: patches=%d gets=%d", p, g)
	}

	// the owner asks again before the edge sees the copy leave the set, then powers it off: the set changes, the copy
	// never leaves it
	mu.Lock()
	recordCheck = "requested"
	mu.Unlock()
	off := map[string]string{}
	for k, v := range checkReq {
		off[k] = v
	}
	off["power"] = "false"
	f.standing = []pocker.Instance{{ID: "copy", Private: off,
		Blocked: &pocker.Blocked{Status: http.StatusServiceUnavailable, Message: "powered off"}}}
	now = now.Add(5 * time.Second)
	d.Sweep(ctx)
	if p, g := counts(); p != 1 || g != 0 {
		t.Fatalf("within recheckAfter nothing runs: patches=%d gets=%d", p, g)
	}
	now = now.Add(d.recheckAfter)
	d.Sweep(ctx)
	if p, g := counts(); p != 2 || g != 1 {
		t.Fatalf("asked again: the powered-off copy is checked again: patches=%d gets=%d", p, g)
	}
	if strings.Join(rt.stopped, ",") != "copy,copy" {
		t.Fatalf("checked with the copy held stopped, never started: %v", rt.stopped)
	}

	// the mirror is behind: the record says the request was cleared, so the edge waits and asks again later
	now = now.Add(d.recheckAfter)
	d.Sweep(ctx)
	if p, g := counts(); p != 2 || g != 2 {
		t.Fatalf("cleared on the mothership: no second run: patches=%d gets=%d", p, g)
	}
	now = now.Add(time.Second)
	d.Sweep(ctx)
	if p, g := counts(); p != 2 || g != 2 {
		t.Fatalf("asks at most once per recheckAfter: patches=%d gets=%d", p, g)
	}
}
