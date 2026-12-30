package edge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/pockethost/pockethost/packages/pockethost-go/fleet"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"pocketone.dev/ext/check"
	"pocketone.dev/ext/jsvm"
)

// Duplicate: the mothership makes a new instance with duplicateOf = the source's id and duplicateStatus = "copying".
// On the source's edge, that edge copies the source's folder into the new instance's folder (both held stopped
// meanwhile); in another region, the copy's edge pulls the folder from the source's edge (duplicate_remote.go). Then it
// reports "ready" or "failed". Until then the copy is blocked (see mapInstance), so it never starts on an empty folder.
//
// Before it reports "ready", it runs the move checks (pocketone check, ext/check) on the copy's folder and database,
// still held stopped, and sends the findings with the report (instances.duplicateFindings). The owner sees them in the
// move wizard; after fixing the copy they ask for a check again (duplicateCheck requested), which this job runs the
// same way on the finished copy.

const (
	duplicateReady  = fleet.DuplicateReady
	duplicateFailed = fleet.DuplicateFailed
)

// Duplicator copies new duplicates' files on this edge.
type Duplicator struct {
	s       *Source
	manager func() Instances
	every   time.Duration
	// finished holds the copies and checks this edge has reported (with when), until the mirror shows the new status
	// (no second copy).
	finished map[string]time.Time
	// recheckAfter is how long a reported check may stay requested in the standing set before the edge asks the
	// mothership whether the owner asked again (see stillRequested).
	recheckAfter time.Duration
	now          func() time.Time
	// for copies whose original is on another edge
	client    *http.Client
	freeFn    func(dir string) (int64, bool)
	exportURL func(from, id string) (string, error)
}

// NewDuplicator creates the duplicate job; manager returns the running Instances (nil until started).
func (s *Source) NewDuplicator(manager func() Instances) *Duplicator {
	return &Duplicator{s: s, manager: manager, every: 5 * time.Second, finished: map[string]time.Time{},
		recheckAfter: 30 * time.Second, now: time.Now,
		client: remoteClient(), freeFn: freeDisk, exportURL: s.exportURL}
}

// Run looks for pending copies every few seconds until ctx is done.
func (d *Duplicator) Run(ctx context.Context) {
	t := time.NewTicker(d.every)
	defer t.Stop()
	for {
		d.Sweep(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// pendingCopy is a copy to make: from a local original (source), or, when from is set, from an original on the edge
// `from`, pulled with token. A copy checked again (checkOnly) has from too when its original is on another edge.
// sourceVersion is the original's PocketBase version, which gates the checks; checkOnly is a finished copy whose
// owner asked for the checks to run again.
type pendingCopy struct {
	id, source, problem, from, token, sourceVersion string
	checkOnly                                       bool
	quickjs                                         jsvm.Settings // the copy's extensions.quickjs
}

// pending lists this edge's instances still waiting for their copy, oldest first: the copies in the standing set the
// mothership sends (local originals come with them, so the runtime has both).
//
// A reported check is skipped while the standing set still asks for it (the mirror lags the report by a moment). The
// edge forgets the report when the copy leaves the set, but the owner can ask again before the edge sees it leave
// (the set the edge holds then never changes, or changes only for something else, like a power-off). So once a
// reported check has stayed requested for recheckAfter, the edge reads the copy's duplicateCheck from the mothership
// and runs the check again if it's still requested.
func (d *Duplicator) pending(ctx context.Context) []pendingCopy {
	var out []pendingCopy
	copying := map[string]bool{}
	for _, inst := range d.s.standing() {
		src, isCopy := inst.Private[fleet.PrivateDuplicateOf]
		if !isCopy {
			continue // an original
		}
		p := pendingCopy{id: inst.ID, source: src, problem: inst.Private[fleet.PrivateDuplicateProblem],
			from: inst.Private[fleet.PrivateDuplicateFrom], token: inst.Private[fleet.PrivateDuplicateToken],
			sourceVersion: inst.Private[fleet.PrivateDuplicateSourceVersion],
			checkOnly:     inst.Private[fleet.PrivateDuplicateCheck] == fleet.DuplicateCheckRequested,
			quickjs:       quickjsSettings(inst.Extensions["quickjs"])}
		copying[p.key()] = true
		at, done := d.finished[p.key()]
		if done && p.checkOnly && d.now().Sub(at) >= d.recheckAfter {
			if d.stillRequested(ctx, p.id) {
				delete(d.finished, p.key())
				done = false
			} else {
				d.finished[p.key()] = d.now() // the mirror is behind: ask again later
			}
		}
		if !done {
			out = append(out, p)
		}
	}
	for id := range d.finished {
		if !copying[id] {
			delete(d.finished, id) // the mothership caught up (or the copy was deleted and re-made)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].id < out[j].id })
	return out
}

// Sweep makes every pending copy once, one at a time.
func (d *Duplicator) Sweep(ctx context.Context) {
	m := d.manager()
	if m == nil {
		return
	}
	for _, p := range d.pending(ctx) {
		if ctx.Err() != nil {
			return
		}
		if p.checkOnly {
			d.recheck(ctx, m, p)
			continue
		}
		if why := p.problem; why != "" {
			d.finish(ctx, p, duplicateFailed, why, nil)
			continue
		}
		if _, ok := m.InstanceDir(p.id); !ok {
			continue // the runtime doesn't have the new instance yet: next sweep
		}
		remote := p.from != ""
		if _, ok := m.InstanceDir(p.source); !ok && !remote {
			continue
		}
		start := time.Now()
		var copied int64
		var findings json.RawMessage
		err := m.WithInstanceStopped(ctx, p.id, func(dst string) error {
			var err error
			if remote {
				copied, err = d.pull(ctx, p, dst)
			} else {
				err = m.WithInstanceStopped(ctx, p.source, func(src string) error {
					n, err := copyInstanceDir(src, dst)
					copied = n
					return err
				})
			}
			if err == nil {
				findings = d.runChecks(ctx, p, dst)
			}
			return err
		})
		if err != nil && strings.Contains(err.Error(), "already being updated") {
			continue // a deploy or vacuum has one of them: next sweep
		}
		if err != nil {
			d.s.log.Error("pockethost: duplicate failed", "instance", p.id, "source", p.source, "error", err)
			d.finish(ctx, p, duplicateFailed, err.Error(), nil)
			continue
		}
		d.s.log.Info("pockethost: duplicated", "instance", p.id, "source", p.source, "from", p.from, "bytes", copied, "ms", time.Since(start).Milliseconds())
		d.finish(ctx, p, duplicateReady, "", findings)
	}
}

// key names a pending job in finished: a copy, or a check of a finished copy (asked for after the copy's report).
func (p pendingCopy) key() string {
	if p.checkOnly {
		return p.id + ":check"
	}
	return p.id
}

// checkBudget bounds one run of the move checks; a check that runs out reports an error, never fails the copy.
const checkBudget = 60 * time.Second

// maxFindings and maxFindingsBytes cap what's stored on the copy; the rest are counted per check id in `more`.
const (
	maxFindings      = 100
	maxFindingsBytes = 64 << 10
)

// runChecks runs the move checks on dir (the copy's folder, held stopped) and returns the report as stored in
// instances.duplicateFindings. A check that fails or times out is reported in the report's `error`.
func (d *Duplicator) runChecks(ctx context.Context, p pendingCopy, dir string) json.RawMessage {
	ctx, cancel := context.WithTimeout(ctx, checkBudget)
	defer cancel()
	// a copy on another edge than its original calls out from another IP address: list what it connects to
	opts := check.Options{From: p.sourceVersion, DB: true, Checker: "pockethost", Syntax: p.quickjs.CheckSyntax,
		Outgoing: p.from != "", OwnHosts: []string{strings.TrimPrefix(d.s.cfg.ApexDomain, ".")}}
	r, err := check.Run(ctx, dir, opts)
	if err != nil && ctx.Err() == nil {
		// the database couldn't be read: keep the code findings and say the database wasn't checked
		opts.DB = false
		if r2, err2 := check.Run(ctx, dir, opts); err2 == nil {
			r2.Error = "The database wasn't checked: " + err.Error()
			r, err = r2, nil
		}
	}
	if err != nil {
		r = check.Report{Checker: "pockethost", From: p.sourceVersion, At: time.Now().UTC(), Error: err.Error(),
			Findings: []check.Finding{}}
	}
	return encodeFindings(r)
}

// quickjsSettings reads an instance's extensions.quickjs. Without one, or with one that can't be read, it's the defaults.
func quickjsSettings(v any) jsvm.Settings {
	var s jsvm.Settings
	if b, err := json.Marshal(v); err != nil || json.Unmarshal(b, &s) != nil {
		return jsvm.Settings{}
	}
	return s
}

// encodeFindings caps r to maxFindings and maxFindingsBytes and encodes it.
func encodeFindings(r check.Report) json.RawMessage {
	if r.Findings == nil {
		r.Findings = []check.Finding{}
	}
	for n := maxFindings; ; n /= 2 {
		r.Cap(n)
		b, err := json.Marshal(r)
		if err != nil {
			return nil
		}
		if len(b) <= maxFindingsBytes || n == 0 {
			return b
		}
	}
}

// recheck runs the move checks again on a finished copy whose owner asked for it: held stopped (a running copy stops
// for a moment and starts on its next request), then reports the findings and clears the request.
func (d *Duplicator) recheck(ctx context.Context, m Instances, p pendingCopy) {
	if _, ok := m.InstanceDir(p.id); !ok {
		return // the runtime doesn't have it yet: next sweep
	}
	var findings json.RawMessage
	err := m.WithInstanceStopped(ctx, p.id, func(dir string) error {
		findings = d.runChecks(ctx, p, dir)
		return nil
	})
	if err != nil && strings.Contains(err.Error(), "already being updated") {
		return // a deploy or vacuum has it: next sweep
	}
	if err != nil {
		findings = encodeFindings(check.Report{Checker: "pockethost", From: p.sourceVersion, At: time.Now().UTC(),
			Error: err.Error()})
	}
	body := map[string]any{"duplicateFindings": findings, "duplicateCheck": ""}
	if err := d.s.c.do(ctx, http.MethodPatch, "/api/collections/instances/records/"+p.id, body, nil); err != nil {
		d.s.log.Error("pockethost: duplicate check report failed", "instance", p.id, "error", err)
		return
	}
	d.s.log.Info("pockethost: duplicate checked again", "instance", p.id)
	d.finished[p.key()] = d.now()
}

// stillRequested reports whether the mothership's record of the copy still asks for a check (false when it can't be
// read: the next try is recheckAfter later).
func (d *Duplicator) stillRequested(ctx context.Context, id string) bool {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var rec struct {
		DuplicateCheck string `json:"duplicateCheck"`
	}
	if err := d.s.c.do(ctx, http.MethodGet, "/api/collections/instances/records/"+id+"?fields=duplicateCheck", nil, &rec); err != nil {
		d.s.log.Warn("pockethost: duplicate check status unreadable", "instance", id, "error", err)
		return false
	}
	if rec.DuplicateCheck == fleet.DuplicateCheckRequested {
		d.s.log.Info("pockethost: duplicate check asked again", "instance", id)
		return true
	}
	return false
}

// finish reports a copy's outcome to the mothership. A failed report is retried on the next sweep (copying again is
// safe: the folder is replaced as a whole).
func (d *Duplicator) finish(ctx context.Context, p pendingCopy, status, msg string, findings json.RawMessage) {
	if len(msg) > 500 {
		msg = msg[:500]
	}
	body := map[string]any{"duplicateStatus": status, "duplicateError": msg}
	if findings != nil {
		body["duplicateFindings"] = findings
	}
	if err := d.s.c.do(ctx, http.MethodPatch, "/api/collections/instances/records/"+p.id, body, nil); err != nil {
		d.s.log.Error("pockethost: duplicate report failed", "instance", p.id, "status", status, "error", err)
		return
	}
	d.finished[p.key()] = d.now()
}

// copyInstanceDir replaces dst with a copy of src: it copies into a sibling folder, then swaps it in, so dst is never
// half-written. It refuses a dst that already holds a database (a copy never overwrites an instance's data). It
// returns the bytes copied.
func copyInstanceDir(src, dst string) (int64, error) {
	if fi, err := os.Stat(src); err != nil || !fi.IsDir() {
		return 0, errors.New("the original instance has no files on this server")
	}
	if _, err := os.Stat(filepath.Join(dst, "pb_data", "data.db")); err == nil {
		return 0, errors.New("the new instance already has data")
	}
	tmp := dst + ".duplicating"
	if err := os.RemoveAll(tmp); err != nil {
		return 0, err
	}
	n, err := copyTree(src, tmp)
	if err != nil {
		_ = os.RemoveAll(tmp)
		return n, err
	}
	if err := os.RemoveAll(dst); err != nil {
		_ = os.RemoveAll(tmp)
		return n, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.RemoveAll(tmp)
		return n, err
	}
	return n, nil
}

// notCopied are top-level folders of an instance that a copy leaves out: its extensions' disposable files (pb_cache,
// PocketOne's convention, which holds deploy's upload store) and the upload store's interim home (.pb_deploy). Each
// copy rebuilds its own.
var notCopied = []string{"pb_cache", ".pb_deploy"}

// copyTree copies a folder: directories, regular files (with their modes) and symlinks (as links). Anything else
// (sockets, devices) is skipped, and so are the top-level folders in notCopied.
func copyTree(src, dst string) (int64, error) {
	var total int64
	err := filepath.WalkDir(src, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		if e.IsDir() && slices.Contains(notCopied, rel) {
			return filepath.SkipDir
		}
		to := filepath.Join(dst, rel)
		info, err := e.Info()
		if err != nil {
			return err
		}
		switch {
		case e.IsDir():
			return os.MkdirAll(to, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, to)
		case info.Mode().IsRegular():
			n, err := copyFile(p, to, info.Mode().Perm())
			total += n
			return err
		}
		return nil
	})
	if err != nil {
		return total, fmt.Errorf("copying files: %w", err)
	}
	return total, nil
}

func copyFile(src, dst string, mode fs.FileMode) (int64, error) {
	in, err := os.Open(src)
	if err != nil {
		return 0, err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	return n, err
}
