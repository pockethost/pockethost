package edge

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pockethost/pockethost/packages/pockethost-go/fleet"
)

// Duplicate across edges: a copy made in another region than its original's (the way instances leave sfo-2's docker
// edge for a pocker region) sits on the target edge with duplicateStatus copying and a random duplicateToken. The
// mothership puts it in the target edge's standing set with Private[duplicate_from] (the original's edge) and
// Private[duplicate_token]. The target's Duplicator, holding the copy stopped, pulls a gzipped tar of the original's
// folder from that edge over the private network (GET DuplicateExportPath+<copy id> with the token; the source edge
// checks it with the mothership and holds the original stopped while it sends), unpacks it in place of the copy's
// folder and reports ready or failed, as a local copy does. The original is never changed.

const (
	// DuplicateExportPath is where an edge hands an original's files to the edge its copy is on (GET <path><copy id>).
	DuplicateExportPath = "/_api/duplicate/export/"
	// copyTokenHeader carries the copy's duplicateToken on an export request.
	copyTokenHeader = "X-Ph-Copy-Token"
	// copyBytesHeader is the size of the folder being sent, so the target can refuse what won't fit.
	copyBytesHeader = "X-Ph-Copy-Bytes"
	// copyMarker is written into a received folder with the token, so a retry after a lost report knows the copy
	// already arrived.
	copyMarker = ".pb_copied"
	// copyDiskMargin is kept free on the target beyond the original's size: room for the edge's other instances and
	// the copy's own growth. The mothership places copies with the same floor (copyDiskFloor).
	copyDiskMargin = 4 << 30
)

// instanceIDRe is a PocketBase record id, the only name an export serves.
var instanceIDRe = regexp.MustCompile(`^[a-z0-9]{15}$`)

// ---------------------------------------------------------------------------------------------------------------
// source side

// copyRec is the part of an instance record the source checks an export against.
type copyRec struct {
	ID              string `json:"id"`
	Edge            string `json:"edge"`
	DuplicateOf     string `json:"duplicateOf"`
	DuplicateStatus string `json:"duplicateStatus"`
	DuplicateToken  string `json:"duplicateToken"`
}

// DuplicateExport answers GET DuplicateExportPath+<copy id> from another edge: the copy's original's folder as a
// gzipped tar, held stopped while it's read. Only when the mothership says the copy is copying with the token the
// request carries, and its original is on this edge. Requests that came through Cloudflare are refused: this is for the
// private network. root is the runtime's instance folder root; current returns the running Instances (nil until
// started).
func (s *Source) DuplicateExport(root string, current func() Instances) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			copyID, ok := strings.CutPrefix(r.URL.Path, DuplicateExportPath)
			if !ok {
				next.ServeHTTP(w, r)
				return
			}
			if r.Method != http.MethodGet || r.Header.Get("CF-Connecting-IP") != "" || !privatePeer(r.RemoteAddr) {
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			if !instanceIDRe.MatchString(copyID) {
				http.Error(w, "not found", http.StatusNotFound)
				return
			}
			id, err := s.checkCopyToken(r.Context(), copyID, r.Header.Get(copyTokenHeader))
			if err != nil {
				s.log.Warn("pockethost: duplicate export refused", "copy", copyID, "error", err)
				http.Error(w, "forbidden", http.StatusForbidden)
				return
			}
			wrote := false
			send := func(dir string) error {
				size, err := treeSize(dir, notCopied)
				if err != nil {
					return err
				}
				// a big folder takes longer than the server's write timeout
				_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(6 * time.Hour))
				w.Header().Set("Content-Type", "application/gzip")
				w.Header().Set(copyBytesHeader, strconv.FormatInt(size, 10))
				w.WriteHeader(http.StatusOK)
				wrote = true
				return writeTarGz(w, dir, notCopied)
			}
			start := time.Now()
			m := current()
			if m == nil {
				http.Error(w, "this edge is starting", http.StatusServiceUnavailable)
				return
			}
			if _, known := m.InstanceDir(id); known {
				err = m.WithInstanceStopped(r.Context(), id, send)
			} else if m.Running(id) {
				err = errors.New("the original is running")
			} else {
				// not loaded on this edge (nobody asked for it since the edge started), so nothing can be running it
				dir := filepath.Join(root, id)
				if fi, serr := os.Stat(dir); serr != nil || !fi.IsDir() {
					http.Error(w, "this edge has no files for the original", http.StatusNotFound)
					return
				}
				err = send(dir)
			}
			if err != nil {
				s.log.Error("pockethost: duplicate export failed", "copy", copyID, "instance", id, "error", err)
				if !wrote {
					http.Error(w, err.Error(), http.StatusInternalServerError)
				}
				return
			}
			s.log.Info("pockethost: duplicate export sent", "copy", copyID, "instance", id, "ms", time.Since(start).Milliseconds())
		})
	}
}

// privatePeer reports whether addr (host:port) is on a private network (the edges' WireGuard mesh) or this machine.
func privatePeer(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		host = addr
	}
	ip := net.ParseIP(host)
	return ip != nil && (ip.IsPrivate() || ip.IsLoopback())
}

// checkCopyToken asks the mothership whether copy copyID is copying with token from an original on this edge, and
// returns the original's id.
func (s *Source) checkCopyToken(ctx context.Context, copyID, token string) (string, error) {
	if token == "" {
		return "", errors.New("no token")
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	var cp, orig copyRec
	q := url.Values{"fields": {"id,edge,duplicateOf,duplicateStatus,duplicateToken"}}
	if err := s.c.do(ctx, http.MethodGet, "/api/collections/instances/records/"+copyID+"?"+q.Encode(), nil, &cp); err != nil {
		return "", err
	}
	if cp.DuplicateStatus != fleet.DuplicateCopying || cp.DuplicateToken == "" || !instanceIDRe.MatchString(cp.DuplicateOf) ||
		subtle.ConstantTimeCompare([]byte(cp.DuplicateToken), []byte(token)) != 1 {
		return "", errors.New("not copying with this token")
	}
	if err := s.c.do(ctx, http.MethodGet, "/api/collections/instances/records/"+cp.DuplicateOf+"?"+url.Values{"fields": {"id,edge"}}.Encode(), nil, &orig); err != nil {
		return "", err
	}
	mine := orig.Edge != "" && orig.Edge == s.myEdge() || orig.Edge == "" && s.cfg.EdgeID == legacyEdgeID
	if !mine {
		return "", errors.New("the original isn't on this edge")
	}
	return orig.ID, nil
}

// treeSize is the bytes of regular files under dir, skipping the top-level folders in skip.
func treeSize(dir string, skip []string) (int64, error) {
	var total int64
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		if e.IsDir() && slices.Contains(skip, rel) {
			return filepath.SkipDir
		}
		if e.Type().IsRegular() {
			info, err := e.Info()
			if err != nil {
				return err
			}
			total += info.Size()
		}
		return nil
	})
	return total, err
}

// writeTarGz writes dir as a gzipped tar: directories, regular files (mode and mtime kept) and symlinks; sockets and
// devices are skipped, and so are the top-level folders in skip.
func writeTarGz(w io.Writer, dir string, skip []string) error {
	gz, _ := gzip.NewWriterLevel(w, gzip.BestSpeed)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil || rel == "." {
			return err
		}
		if e.IsDir() && slices.Contains(skip, rel) {
			return filepath.SkipDir
		}
		info, err := e.Info()
		if err != nil {
			return err
		}
		link := ""
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if link, err = os.Readlink(p); err != nil {
				return err
			}
		case !info.IsDir() && !info.Mode().IsRegular():
			return nil
		}
		hdr, err := tar.FileInfoHeader(info, link)
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if info.IsDir() {
			hdr.Name += "/"
		}
		hdr.Uid, hdr.Gid, hdr.Uname, hdr.Gname = 0, 0, "", ""
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.CopyN(tw, f, hdr.Size)
		return err
	})
	if err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// ---------------------------------------------------------------------------------------------------------------
// target side (the Duplicator calls pull for a copy whose original is on another edge)

// remoteClient has its own dialer: Go's default transport carries the host's egress guard, which refuses the private
// network.
func remoteClient() *http.Client {
	return &http.Client{Transport: &http.Transport{
		DialContext:           (&net.Dialer{Timeout: 10 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ResponseHeaderTimeout: 10 * time.Minute, // the source stops the original and sizes its folder first
	}}
}

// exportURL is the export URL for copy id on the edge `from` (an edges record id, or "@<edge_id>").
func (s *Source) exportURL(from, id string) (string, error) {
	e, ok := s.fleet.Resolve("edge:" + from)
	if !ok || e.InternalURL == "" {
		return "", fmt.Errorf("the server the original is on (%s) isn't known", from)
	}
	return strings.TrimRight(e.InternalURL, "/") + DuplicateExportPath + id, nil
}

// pull fills dst (the copy's folder, held stopped) with the original's files from the edge they're on. It replaces
// dst as a whole, as a local copy does, and refuses a dst that already holds a database unless the marker says this
// same copy already arrived (only the report was lost).
func (d *Duplicator) pull(ctx context.Context, p pendingCopy, dst string) (int64, error) {
	if b, err := os.ReadFile(filepath.Join(dst, copyMarker)); err == nil && strings.TrimSpace(string(b)) == p.token {
		return 0, nil
	}
	if _, err := os.Stat(filepath.Join(dst, "pb_data", "data.db")); err == nil {
		return 0, errors.New("the new instance already has data")
	}
	u, err := d.exportURL(p.from, p.id)
	if err != nil {
		return 0, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set(copyTokenHeader, p.token)
	req.Header.Set(ForwardedByHeader, d.s.cfg.EdgeID) // edge-to-edge: never forwarded again
	res, err := d.client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("reach the server the original is on: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return 0, fmt.Errorf("the server the original is on answered %d: %s", res.StatusCode, strings.TrimSpace(string(b)))
	}
	parent := filepath.Dir(dst)
	if size, err := strconv.ParseInt(res.Header.Get(copyBytesHeader), 10, 64); err == nil {
		if free, ok := d.freeFn(parent); ok && free < size+copyDiskMargin {
			return 0, fmt.Errorf("not enough disk space here (%d MB needed, %d MB free)", (size+copyDiskMargin)>>20, free>>20)
		}
	}
	tmp := dst + ".duplicating"
	if err := os.RemoveAll(tmp); err != nil {
		return 0, err
	}
	n, err := extractTarGz(res.Body, tmp)
	if err == nil {
		err = os.WriteFile(filepath.Join(tmp, copyMarker), []byte(p.token+"\n"), 0o600)
	}
	if err == nil {
		err = os.RemoveAll(dst)
	}
	if err == nil {
		err = os.Rename(tmp, dst)
	}
	if err != nil {
		_ = os.RemoveAll(tmp)
		return n, err
	}
	return n, nil
}

// extractTarGz unpacks a gzipped tar into dir (created), refusing entries that would land outside it. It returns the
// bytes of file content written.
func extractTarGz(r io.Reader, dir string) (int64, error) {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return 0, err
	}
	defer gz.Close()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return 0, err
	}
	tr := tar.NewReader(gz)
	var total int64
	type dirTime struct {
		path string
		t    time.Time
	}
	var dirs []dirTime
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return total, err
		}
		name := path.Clean(strings.TrimSuffix(hdr.Name, "/"))
		if name == "." || name == ".." || strings.HasPrefix(name, "../") || path.IsAbs(name) {
			return total, fmt.Errorf("bad path in archive: %q", hdr.Name)
		}
		to := filepath.Join(dir, filepath.FromSlash(name))
		mode := fs.FileMode(hdr.Mode).Perm()
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(to, mode|0o700); err != nil {
				return total, err
			}
			dirs = append(dirs, dirTime{to, hdr.ModTime})
		case tar.TypeReg:
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return total, err
			}
			f, err := os.OpenFile(to, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode|0o600)
			if err != nil {
				return total, err
			}
			n, err := io.Copy(f, tr)
			total += n
			if cerr := f.Close(); err == nil {
				err = cerr
			}
			if err != nil {
				return total, err
			}
			_ = os.Chtimes(to, hdr.ModTime, hdr.ModTime)
		case tar.TypeSymlink:
			if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
				return total, err
			}
			if err := os.Symlink(hdr.Linkname, to); err != nil {
				return total, err
			}
		}
	}
	for i := len(dirs) - 1; i >= 0; i-- {
		_ = os.Chtimes(dirs[i].path, dirs[i].t, dirs[i].t)
	}
	return total, nil
}
