package edge

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"pocketone.dev/ext/deploy"
	"pocketone.dev/ext/extkit"
)

// DeploySweeper clears what deploys left in this edge's instances' caches before it last stopped: uploads no deploy
// used, and what older versions kept. While the edge runs the deploy API does it by itself, 30 minutes after an
// instance's last upload, but a restart forgets that.
//
// It looks at the caches on disk first and asks the mothership only about instances with something to clear, since the
// edge holds only the instances it has served lately. Instances that aren't this edge's are left alone. A sweep takes
// the instance's file lock, as a deploy does, and never starts or stops its app.
type DeploySweeper struct {
	s         *Source
	manager   func() Instances
	cacheRoot func() string // the host's pb_cache
	sweep     func(ctx context.Context, id string) error
	list      func(ctx context.Context) ([]localRec, error) // this edge's instances
	retry     time.Duration
}

// NewDeploySweeper creates the job; manager returns the running Instances (nil until started), and sweep is the deploy
// API's Sweep.
func (s *Source) NewDeploySweeper(manager func() Instances, cacheRoot func() string, sweep func(ctx context.Context, id string) error) *DeploySweeper {
	return &DeploySweeper{s: s, manager: manager, cacheRoot: cacheRoot, sweep: sweep, retry: 15 * time.Second,
		list: func(ctx context.Context) ([]localRec, error) { return s.localInstances(ctx, "", "id,subdomain") }}
}

// Run sweeps once, as soon as the edge serves and the mothership answers.
func (d *DeploySweeper) Run(ctx context.Context) {
	for !d.once(ctx) {
		select {
		case <-ctx.Done():
			return
		case <-time.After(d.retry):
		}
	}
}

// once reports whether the sweep is done; false is to try again.
func (d *DeploySweeper) once(ctx context.Context) bool {
	m := d.manager()
	if m == nil || !m.Ready() {
		return false
	}
	left := d.leftovers()
	if len(left) == 0 {
		return true
	}
	mine, err := d.list(ctx)
	if err != nil {
		d.s.log.Warn("pockethost: deploy cache sweep: can't list this edge's instances; trying again", "error", err)
		return false
	}
	swept := 0
	for _, r := range mine {
		if ctx.Err() != nil {
			return true
		}
		if !left[r.ID] {
			continue
		}
		if _, ok := d.s.instanceDir(ctx, m, r.ID, d.s.webhookHost(r.ID, r.Subdomain)); !ok {
			continue
		}
		if err := d.sweep(ctx, r.ID); err != nil {
			d.s.log.Warn("pockethost: deploy cache sweep failed", "instance", r.ID, "error", err)
			continue
		}
		swept++
	}
	d.s.log.Info("pockethost: deploy cache sweep done", "instances", swept)
	return true
}

// leftovers are the instances whose deploy cache has uploads, or the manifests that older versions kept.
func (d *DeploySweeper) leftovers() map[string]bool {
	root := d.cacheRoot()
	if root == "" {
		return nil
	}
	root = filepath.Join(root, extkit.InstancesCacheFolder)
	ids, _ := os.ReadDir(root)
	out := map[string]bool{}
	for _, id := range ids {
		cache := filepath.Join(root, id.Name(), deploy.Name)
		uploads, _ := filepath.Glob(filepath.Join(cache, "uploads", "*", "*"))
		_, err := os.Stat(filepath.Join(cache, "manifests"))
		if len(uploads) > 0 || err == nil {
			out[id.Name()] = true
		}
	}
	return out
}
