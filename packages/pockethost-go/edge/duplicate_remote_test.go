package edge

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"pocketone.dev/ext/pocker"
)

// fakeMothership answers the source's token check (the copy copyID of origID, on edge `edge`) and records the
// target's reports.
func fakeMothership(t *testing.T, edge, status, token string) (*httptest.Server, func() map[string]map[string]string) {
	var mu sync.Mutex
	patches := map[string]map[string]string{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		id := strings.TrimPrefix(r.URL.Path, "/api/collections/instances/records/")
		switch {
		case strings.HasSuffix(r.URL.Path, "/auth-with-password"):
			_, _ = io.WriteString(w, `{"token":"t"}`)
		case r.Method == http.MethodGet && id != r.URL.Path:
			rec := map[string]string{"id": id, "edge": "SJC1", "duplicateOf": origID, "duplicateStatus": status, "duplicateToken": token}
			if id == origID {
				rec = map[string]string{"id": id, "edge": edge}
			}
			_ = json.NewEncoder(w).Encode(rec)
		case r.Method == http.MethodPatch && id != r.URL.Path:
			var body map[string]string
			_ = json.NewDecoder(r.Body).Decode(&body)
			mu.Lock()
			patches[id] = body
			mu.Unlock()
			_, _ = io.WriteString(w, `{}`)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, func() map[string]map[string]string {
		mu.Lock()
		defer mu.Unlock()
		out := map[string]map[string]string{}
		for k, v := range patches {
			out[k] = v
		}
		return out
	}
}

const (
	origID = "abcdefghijklmno"
	copyID = "copyidcopyid123"
)

func TestRemoteCopyRoundTrip(t *testing.T) {
	ms, patches := fakeMothership(t, "SFO", "copying", "tok123")
	cfg := Config{MothershipURL: ms.URL, AdminUser: "a@b.c", AdminPassword: "x"}

	// source edge (sfo): the original's folder, served by the export middleware
	srcRoot := t.TempDir()
	writeFile(t, filepath.Join(srcRoot, origID, "pb_data", "data.db"), "the database")
	writeFile(t, filepath.Join(srcRoot, origID, "pb_hooks", "main.pb.js"), "hook")
	writeFile(t, filepath.Join(srcRoot, origID, "pb_cache", "junk"), "left behind")
	if err := os.Symlink("main.pb.js", filepath.Join(srcRoot, origID, "pb_hooks", "link.js")); err != nil {
		t.Fatal(err)
	}
	srcCfg := cfg
	srcCfg.EdgeID = "sfo"
	src := fakeSource(srcCfg, &fakeFleet{self: "SFO"})
	rt := &dirInstances{root: srcRoot}
	export := httptest.NewServer(src.DuplicateExport(srcRoot, func() Instances { return rt })(http.NotFoundHandler()))
	defer export.Close()

	// refused without the token, and from Cloudflare
	for _, h := range []map[string]string{{}, {copyTokenHeader: "wrong"}, {copyTokenHeader: "tok123", "CF-Connecting-IP": "1.2.3.4"}} {
		req, _ := http.NewRequest(http.MethodGet, export.URL+DuplicateExportPath+copyID, nil)
		for k, v := range h {
			req.Header.Set(k, v)
		}
		res, err := (&http.Client{Transport: &http.Transport{}}).Do(req) // not the default one: other tests guard its egress
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Fatalf("%v: %d", h, res.StatusCode)
		}
	}

	// target edge: the standing set names the copy and where its original is
	dstCfg := cfg
	dstCfg.EdgeID = "sjc-1"
	f := &fakeFleet{self: "SJC1", edges: []edgeRec{{ID: "SFO", EdgeID: "sfo", InternalURL: export.URL, Status: "online"}},
		standing: []pocker.Instance{{ID: copyID, Private: map[string]string{"duplicate_of": origID, "duplicate_from": "SFO", "duplicate_token": "tok123"}}}}
	dst := fakeSource(dstCfg, f)
	dstRoot := t.TempDir()
	writeFile(t, filepath.Join(dstRoot, copyID, "pb_hooks", "_ph_lib.js"), "") // an empty folder a runtime made
	drt := &dirInstances{root: dstRoot}
	d := dst.NewDuplicator(func() Instances { return drt })
	d.Sweep(context.Background())

	if p := patches()[copyID]; p["duplicateStatus"] != "ready" || p["duplicateError"] != "" {
		t.Fatalf("report: %+v", p)
	}
	if readFile(t, filepath.Join(dstRoot, copyID, "pb_data", "data.db")) != "the database" ||
		readFile(t, filepath.Join(dstRoot, copyID, "pb_hooks", "main.pb.js")) != "hook" {
		t.Fatal("files not copied")
	}
	if l, err := os.Readlink(filepath.Join(dstRoot, copyID, "pb_hooks", "link.js")); err != nil || l != "main.pb.js" {
		t.Fatalf("symlink: %q %v", l, err)
	}
	for _, gone := range []string{"pb_cache", filepath.Join("pb_hooks", "_ph_lib.js")} {
		if _, err := os.Stat(filepath.Join(dstRoot, copyID, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s should not be there: %v", gone, err)
		}
	}
	if strings.Join(rt.stopped, ",") != origID || strings.Join(drt.stopped, ",") != copyID {
		t.Fatalf("held stopped: source %v, target %v", rt.stopped, drt.stopped)
	}
	if readFile(t, filepath.Join(srcRoot, origID, "pb_data", "data.db")) != "the database" {
		t.Fatal("the original must stay")
	}

	// reported: no second pull while the standing set catches up
	rt.stopped = nil
	d.Sweep(context.Background())
	if len(rt.stopped) != 0 {
		t.Fatal("pulled twice")
	}
	// a lost report: the next pull finds the marker and pulls nothing
	if n, err := d.pull(context.Background(), pendingCopy{id: copyID, from: "SFO", token: "tok123"}, filepath.Join(dstRoot, copyID)); err != nil || n != 0 {
		t.Fatalf("retry: %d %v", n, err)
	}
}

func TestRemoteCopyRefusesExistingData(t *testing.T) {
	ms, patches := fakeMothership(t, "SFO", "copying", "tok")
	f := &fakeFleet{self: "SJC1", edges: []edgeRec{{ID: "SFO", EdgeID: "sfo", InternalURL: "http://127.0.0.1:1", Status: "online"}},
		standing: []pocker.Instance{{ID: copyID, Private: map[string]string{"duplicate_of": origID, "duplicate_from": "SFO", "duplicate_token": "tok"}}}}
	dst := fakeSource(Config{MothershipURL: ms.URL, AdminUser: "a@b.c", AdminPassword: "x", EdgeID: "sjc-1"}, f)
	root := t.TempDir()
	writeFile(t, filepath.Join(root, copyID, "pb_data", "data.db"), "someone's data")
	dst.NewDuplicator(func() Instances { return &dirInstances{root: root} }).Sweep(context.Background())
	if p := patches()[copyID]; p["duplicateStatus"] != "failed" || !strings.Contains(p["duplicateError"], "already has data") {
		t.Fatalf("report: %+v", p)
	}
	if readFile(t, filepath.Join(root, copyID, "pb_data", "data.db")) != "someone's data" {
		t.Fatal("existing data was touched")
	}
}

func TestRemoteCopyNotEnoughDisk(t *testing.T) {
	ms, patches := fakeMothership(t, "SFO", "copying", "tok")
	srcRoot := t.TempDir()
	writeFile(t, filepath.Join(srcRoot, origID, "pb_data", "data.db"), "db")
	src := fakeSource(Config{MothershipURL: ms.URL, AdminUser: "a@b.c", AdminPassword: "x", EdgeID: "sfo"}, &fakeFleet{self: "SFO"})
	rt := &dirInstances{root: srcRoot}
	export := httptest.NewServer(src.DuplicateExport(srcRoot, func() Instances { return rt })(http.NotFoundHandler()))
	defer export.Close()
	f := &fakeFleet{self: "SJC1", edges: []edgeRec{{ID: "SFO", EdgeID: "sfo", InternalURL: export.URL, Status: "online"}},
		standing: []pocker.Instance{{ID: copyID, Private: map[string]string{"duplicate_of": origID, "duplicate_from": "SFO", "duplicate_token": "tok"}}}}
	dst := fakeSource(Config{MothershipURL: ms.URL, AdminUser: "a@b.c", AdminPassword: "x", EdgeID: "sjc-1"}, f)
	root := t.TempDir()
	d := dst.NewDuplicator(func() Instances { return &dirInstances{root: root} })
	d.freeFn = func(string) (int64, bool) { return 1 << 20, true }
	d.Sweep(context.Background())
	if p := patches()[copyID]; p["duplicateStatus"] != "failed" || !strings.Contains(p["duplicateError"], "disk space") {
		t.Fatalf("report: %+v", p)
	}
	if _, err := os.Stat(filepath.Join(root, copyID+".duplicating")); !os.IsNotExist(err) {
		t.Fatal("nothing should be left behind")
	}
}
