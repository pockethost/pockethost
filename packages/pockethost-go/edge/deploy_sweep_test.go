package edge

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	fsv1 "pocketone.dev/ext/contracts/instance/fs/v1"
	"pocketone.dev/ext/deploy"
	"pocketone.dev/ext/pocker"
)

// sweepRuntime holds the instances whose folder is in dirs, and fails the test if one is started or stopped.
type sweepRuntime struct {
	t     *testing.T
	ready bool
	dirs  map[string]string
}

func (r *sweepRuntime) Ready() bool                                  { return r.ready }
func (r *sweepRuntime) ServeHTTP(http.ResponseWriter, *http.Request) { r.t.Error("a request") }
func (r *sweepRuntime) LogInstance(string, string, string)           {}
func (r *sweepRuntime) Running(string) bool                          { return false }
func (r *sweepRuntime) InstanceDir(id string) (string, bool)         { d, ok := r.dirs[id]; return d, ok }
func (r *sweepRuntime) WithInstanceStopped(_ context.Context, id string, _ func(string) error) error {
	r.t.Error("stopped", id)
	return nil
}
func (r *sweepRuntime) StartInstance(_ context.Context, id string) error {
	r.t.Error("started", id)
	return nil
}

func TestDeploySweeper(t *testing.T) {
	root, cache := t.TempDir(), filepath.Join(t.TempDir(), "pb_cache")
	rt := &sweepRuntime{t: t, dirs: map[string]string{}}
	hash := strings.Repeat("ab", 32)
	file := func(id, kind string) string {
		return filepath.Join(cache, "instances", id, "deploy", kind, "ab", hash)
	}
	upload := func(id string, age time.Duration) {
		writeFile(t, file(id, "uploads"), "x")
		at := time.Now().Add(-age)
		if err := os.Chtimes(file(id, "uploads"), at, at); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"abandoned", "uploading", "older", "clean", "moved", "remote"} {
		rt.dirs[id] = filepath.Join(root, id)
	}
	upload("abandoned", time.Hour)
	upload("uploading", time.Minute)
	upload("moved", time.Hour)  // not in this edge's list any more
	upload("remote", time.Hour) // in the list, but the lookup says another edge has it now
	delete(rt.dirs, "remote")
	writeFile(t, filepath.Join(cache, "instances", "older", "deploy", "manifests", "1.json"), "{}")
	writeFile(t, file("clean", "blobs"), "x")

	elsewhere := local("remote", "remote", nil)
	elsewhere.Remote = "edge:other"
	s := fakeSource(Config{EdgeID: "sgp-1", ApexDomain: "pockethost.io"}, &fakeFleet{insts: []pocker.Instance{elsewhere}})
	files := &fsv1.Instances{
		Known: func(id string) bool { _, ok := rt.dirs[id]; return ok },
		New: func(id string) *fsv1.Local {
			return &fsv1.Local{Folder: func() string { return rt.dirs[id] },
				Cache: func(name string) string { return filepath.Join(cache, "instances", id, name) }}
		},
	}
	api := deploy.New(deploy.Options{Files: func() fsv1.Files { return files }})
	var swept []string
	d := s.NewDeploySweeper(func() Instances { return rt }, func() string { return cache }, func(ctx context.Context, id string) error {
		swept = append(swept, id)
		return api.Sweep(ctx, id)
	})
	d.retry = time.Millisecond
	lists := 0
	d.list = func(context.Context) ([]localRec, error) {
		if lists++; lists == 1 {
			return nil, errors.New("the mothership is away")
		}
		return []localRec{{ID: "abandoned"}, {ID: "clean"}, {ID: "older"}, {ID: "remote", Subdomain: "remote"}, {ID: "uploading"}}, nil
	}

	if d.once(t.Context()) || lists != 0 {
		t.Fatal("swept before the edge was ready")
	}
	rt.ready = true
	d.Run(t.Context())

	if got := strings.Join(swept, " "); got != "abandoned older uploading" {
		t.Errorf("swept %q", got)
	}
	for path, want := range map[string]bool{
		file("abandoned", "uploads"): false,
		file("uploading", "uploads"): true,
		file("moved", "uploads"):     true,
		file("remote", "uploads"):    true,
		file("clean", "blobs"):       true,
		filepath.Join(cache, "instances", "older", "deploy", "manifests"): false,
	} {
		if _, err := os.Stat(path); (err == nil) != want {
			t.Errorf("%s: there %v, want %v", path, err == nil, want)
		}
	}

	// nothing left to clear: the mothership isn't asked
	_ = os.RemoveAll(cache)
	lists = 0
	d.Run(t.Context())
	if lists != 0 {
		t.Error("listed the instances for nothing")
	}
}
