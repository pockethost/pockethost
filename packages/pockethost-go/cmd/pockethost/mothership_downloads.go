package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// registerDownloadRoutes is the signed download links sfo-2's `edge archive` commands print or put in cold-storage
// stubs: GET /_ph/archive/{id} (an instance archived by hand) and GET /_ph/backup/{id}/{zip} (a cold-stored backup). A valid
// link redirects to a one-hour signed URL on object storage, so the file never streams through PocketHost.
func registerDownloadRoutes(e *core.ServeEvent) {
	e.Router.GET("/_ph/archive/{id}", func(re *core.RequestEvent) error {
		id := re.Request.PathValue("id")
		q := re.Request.URL.Query()
		if status, reason := verifyArchiveLink(id, q.Get("exp"), q.Get("sig"), downloadLinkSecret(), time.Now()); status != 0 {
			re.App.Logger().Info("downloads: rejected archive link", "instance", id, "reason", reason)
			return downloadFailure(re, status)
		}
		bucket, prefix := parseRemote(envOr("PH_ARCHIVE_REMOTE", "sfo-2-data:sfo-2-data/archive"))
		return redirectToObject(re, id, bucket, joinPrefix(prefix, id+".tar.zst"))
	})
	e.Router.GET("/_ph/backup/{id}/{zip}", func(re *core.RequestEvent) error {
		id, zip := re.Request.PathValue("id"), re.Request.PathValue("zip")
		q := re.Request.URL.Query()
		if status, reason := verifyBackupLink(id, zip, q.Get("exp"), q.Get("sig"), downloadLinkSecret(), time.Now()); status != 0 {
			re.App.Logger().Info("downloads: rejected backup link", "instance", id, "zip", zip, "reason", reason)
			return downloadFailure(re, status)
		}
		bucket, prefix := parseRemote(envOr("PH_BACKUP_ICEBOX_REMOTE", "sfo-2-data:sfo-2-data/backup-icebox"))
		return redirectToObject(re, id+"/"+zip, bucket, joinPrefix(prefix, id+"/"+zip))
	})
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func downloadLinkSecret() string { return envOr("PH_ARCHIVE_LINK_SECRET", os.Getenv("PH_SECRET")) }

func joinPrefix(prefix, key string) string {
	if prefix == "" {
		return key
	}
	return prefix + "/" + key
}

var downloadMessages = map[int]string{
	400: "This download link is malformed.",
	403: "This download link is not valid.",
	404: "This archive is no longer available.",
	410: "This download link has expired, and the archive has been deleted.",
	500: "Something went wrong preparing your download. Please try again or contact support.",
}

func downloadFailure(re *core.RequestEvent, status int) error {
	return re.String(status, downloadMessages[status])
}

var (
	downloadInstanceIDRe = regexp.MustCompile(`^[a-z0-9]{15}$`)
	downloadZipRe        = regexp.MustCompile(`^[A-Za-z0-9_.@-]{1,200}\.zip$`)
	downloadExpRe        = regexp.MustCompile(`^\d+$`)
)

// verifyArchiveLink returns 0 for a good link, or the HTTP status and why not.
func verifyArchiveLink(id, exp, sig, secret string, now time.Time) (int, string) {
	if secret == "" {
		return 403, "link signing is not configured"
	}
	if !downloadInstanceIDRe.MatchString(id) {
		return 400, "bad instance id"
	}
	return checkDownloadLink("archive:"+id, exp, sig, secret, now)
}

func verifyBackupLink(id, zip, exp, sig, secret string, now time.Time) (int, string) {
	if secret == "" {
		return 403, "link signing is not configured"
	}
	if !downloadInstanceIDRe.MatchString(id) {
		return 400, "bad instance id"
	}
	if !downloadZipRe.MatchString(zip) || strings.Contains(zip, "..") {
		return 400, "bad backup name"
	}
	return checkDownloadLink("backup:"+id+"/"+zip, exp, sig, secret, now)
}

// checkDownloadLink: sig is the unpadded base64url HMAC-SHA256 of "<payload>:<exp>", exp a Unix time in seconds.
func checkDownloadLink(payload, exp, sig, secret string, now time.Time) (int, string) {
	if !downloadExpRe.MatchString(exp) {
		return 400, "malformed link"
	}
	if subtle.ConstantTimeCompare([]byte(signDownloadLink(payload, exp, secret)), []byte(sig)) != 1 {
		return 403, "invalid signature"
	}
	expAt, err := strconv.ParseInt(exp, 10, 64)
	if err != nil || now.Unix() > expAt {
		return 410, "link expired"
	}
	return 0, ""
}

func signDownloadLink(payload, exp, secret string) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(payload + ":" + exp))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}

// parseRemote turns an rclone-style `remote:bucket/prefix` (as in PH_ARCHIVE_REMOTE) into a bucket and key prefix.
func parseRemote(remote string) (bucket, prefix string) {
	if i := strings.Index(remote, ":"); i >= 0 {
		remote = remote[i+1:]
	}
	bucket, prefix, _ = strings.Cut(strings.Trim(remote, "/"), "/")
	return bucket, prefix
}

var downloadsHTTP = &http.Client{Timeout: 15 * time.Second}

// redirectToObject checks the object exists (a signed HEAD), then redirects to a one-hour signed GET. Storage comes
// from PH_DOWNLOADS_S3_ENDPOINT, PH_DOWNLOADS_S3_ACCESS_KEY, PH_DOWNLOADS_S3_SECRET, PH_DOWNLOADS_S3_REGION.
func redirectToObject(re *core.RequestEvent, label, bucket, key string) error {
	endpoint := os.Getenv("PH_DOWNLOADS_S3_ENDPOINT")
	p := s3Presign{
		Region:    envOr("PH_DOWNLOADS_S3_REGION", "us-east-1"),
		AccessKey: os.Getenv("PH_DOWNLOADS_S3_ACCESS_KEY"),
		Secret:    os.Getenv("PH_DOWNLOADS_S3_SECRET"),
		Bucket:    bucket,
		Key:       key,
		Now:       time.Now(),
	}
	if endpoint == "" || p.AccessKey == "" || p.Secret == "" || bucket == "" {
		re.App.Logger().Error("downloads: storage is not configured")
		return downloadFailure(re, 500)
	}
	if !strings.HasPrefix(endpoint, "http://") && !strings.HasPrefix(endpoint, "https://") {
		endpoint = "https://" + endpoint
	}
	p.Endpoint = endpoint
	req, err := http.NewRequestWithContext(re.Request.Context(), http.MethodHead, p.url(http.MethodHead, 60), nil)
	if err != nil {
		return downloadFailure(re, 500)
	}
	res, err := downloadsHTTP.Do(req)
	if err != nil {
		re.App.Logger().Error("downloads: storage check failed", "object", label, "error", err)
		return downloadFailure(re, 500)
	}
	res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return downloadFailure(re, 404)
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		re.App.Logger().Error("downloads: storage check failed", "object", label, "status", res.StatusCode)
		return downloadFailure(re, 500)
	}
	re.App.Logger().Info("downloads: download", "object", label)
	return re.Redirect(http.StatusFound, p.url(http.MethodGet, 3600))
}

// s3Presign builds AWS Signature V4 query-string URLs (path-style when Bucket is set, otherwise the bucket is in the
// endpoint host).
type s3Presign struct {
	Endpoint, Region, AccessKey, Secret, Bucket, Key string
	Now                                              time.Time
}

func (p s3Presign) url(method string, expires int) string {
	endpoint := strings.TrimRight(p.Endpoint, "/")
	host := strings.TrimPrefix(strings.TrimPrefix(endpoint, "https://"), "http://")
	path := "/" + strings.TrimLeft(p.Key, "/")
	if p.Bucket != "" {
		path = "/" + p.Bucket + path
	}
	uri := sigV4Encode(path, true)
	datetime := p.Now.UTC().Format("20060102T150405Z")
	date := datetime[:8]
	scope := date + "/" + p.Region + "/s3/aws4_request"
	params := map[string]string{
		"X-Amz-Algorithm":     "AWS4-HMAC-SHA256",
		"X-Amz-Credential":    p.AccessKey + "/" + scope,
		"X-Amz-Date":          datetime,
		"X-Amz-Expires":       strconv.Itoa(expires),
		"X-Amz-SignedHeaders": "host",
	}
	keys := make([]string, 0, len(params))
	for k := range params {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	pairs := make([]string, len(keys))
	for i, k := range keys {
		pairs[i] = sigV4Encode(k, false) + "=" + sigV4Encode(params[k], false)
	}
	query := strings.Join(pairs, "&")
	canonical := strings.Join([]string{method, uri, query, "host:" + host, "", "host", "UNSIGNED-PAYLOAD"}, "\n")
	sum := sha256.Sum256([]byte(canonical))
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", datetime, scope, hex.EncodeToString(sum[:])}, "\n")
	key := hmacSHA256([]byte("AWS4"+p.Secret), date)
	for _, part := range []string{p.Region, "s3", "aws4_request"} {
		key = hmacSHA256(key, part)
	}
	return fmt.Sprintf("%s%s?%s&X-Amz-Signature=%s", endpoint, uri, query, hex.EncodeToString(hmacSHA256(key, toSign)))
}

func hmacSHA256(key []byte, msg string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return m.Sum(nil)
}

// sigV4Encode is RFC 3986 percent-encoding as SigV4 wants it (unreserved: A-Z a-z 0-9 - _ . ~).
func sigV4Encode(s string, keepSlash bool) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		switch {
		case c >= 'A' && c <= 'Z', c >= 'a' && c <= 'z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~':
			b.WriteByte(c)
		case c == '/' && keepSlash:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
