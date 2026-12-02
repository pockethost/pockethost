package main

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func sshWire(algo string, key []byte) string {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(algo)))
	b = append(b, algo...)
	b = binary.BigEndian.AppendUint32(b, uint32(len(key)))
	b = append(b, key...)
	return base64.StdEncoding.EncodeToString(b)
}

func TestParseSSHEd25519PublicKey(t *testing.T) {
	key := sshWire("ssh-ed25519", make([]byte, 32))
	got, err := parseSSHEd25519PublicKey("  ssh-ed25519   " + key + "   ben@mac  laptop \n")
	if err != nil || got != "ssh-ed25519 "+key+" ben@mac laptop" {
		t.Fatalf("%q %v", got, err)
	}
	if got, _ := parseSSHEd25519PublicKey("ssh-ed25519 " + key); got != "ssh-ed25519 "+key {
		t.Errorf("no comment: %q", got)
	}
	for in, want := range map[string]string{
		"": "required",
		"ssh-ed25519 " + key + "\nssh-ed25519 " + key: "single public key line",
		"ssh-ed25519":            "must look like",
		"ssh-rsa " + key:         "Only ssh-ed25519",
		"ssh-ed25519 not*base64": "base64 is invalid",
		"ssh-ed25519 " + sshWire("ssh-ed25519", make([]byte, 31)): "length",
		"ssh-ed25519 " + sshWire("ssh-ed25518", make([]byte, 32)): "algorithm must be",
	} {
		if _, err := parseSSHEd25519PublicKey(in); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q", in, err, want)
		}
	}
}

func TestStopPlatformEmail(t *testing.T) {
	app := hotApp(t)
	u := newUser(t, app, "bounce@example.com")
	u.SetVerified(true)
	must(t, app.Save(u))
	stopPlatformEmail(app, "Bounce@Example.com", "bounced") // SES may change case; the user lookup is exact
	stopPlatformEmail(app, "bounce@example.com", "bounced")
	u, _ = app.FindRecordById("users", u.Id)
	if u.Verified() || !u.GetBool("unsubscribe") {
		t.Fatalf("verified %v unsubscribe %v", u.Verified(), u.GetBool("unsubscribe"))
	}
	s, err := app.FindFirstRecordByData(bulkmailSuppressions, "email", "bounce@example.com")
	if err != nil || s.GetString("reason") != "bounced" || s.GetString("source") != "ses" {
		t.Fatalf("suppression %v %v", s, err)
	}
	stopPlatformEmail(app, "nobody@example.com", "complained")
	if _, err := app.FindFirstRecordByData(bulkmailSuppressions, "email", "nobody@example.com"); err != nil {
		t.Error("an unknown address is still suppressed")
	}
}

func TestConfirmSNSSubscriptionOnlyAmazon(t *testing.T) {
	for _, u := range []string{"http://sns.us-east-1.amazonaws.com/x", "https://evil.example/x", "https://amazonaws.com.evil.example/", ""} {
		if err := confirmSNSSubscription(u); err == nil || !strings.Contains(err.Error(), "not an Amazon") {
			t.Errorf("%q: %v", u, err)
		}
	}
}

func TestDownloadLinks(t *testing.T) {
	const id, secret = "abcdefghijklmno", "s3cret"
	now := time.Unix(1_800_000_000, 0)
	exp := "1800000100"
	sig := signDownloadLink("archive:"+id, exp, secret)
	if s, r := verifyArchiveLink(id, exp, sig, secret, now); s != 0 {
		t.Fatalf("good link: %d %s", s, r)
	}
	for name, c := range map[string]struct {
		status int
		got    func() (int, string)
	}{
		"tampered":       {403, func() (int, string) { return verifyArchiveLink(id, exp, sig[:len(sig)-1]+"A", secret, now) }},
		"other instance": {403, func() (int, string) { return verifyArchiveLink("bbbbbbbbbbbbbbb", exp, sig, secret, now) }},
		"other secret":   {403, func() (int, string) { return verifyArchiveLink(id, exp, sig, "x", now) }},
		"other exp":      {403, func() (int, string) { return verifyArchiveLink(id, "1800000101", sig, secret, now) }},
		"empty sig":      {403, func() (int, string) { return verifyArchiveLink(id, exp, "", secret, now) }},
		"expired":        {410, func() (int, string) { return verifyArchiveLink(id, exp, sig, secret, time.Unix(1800000101, 0)) }},
		"bad id":         {400, func() (int, string) { return verifyArchiveLink("BAD", exp, sig, secret, now) }},
		"bad exp":        {400, func() (int, string) { return verifyArchiveLink(id, "abc", sig, secret, now) }},
		"no secret":      {403, func() (int, string) { return verifyArchiveLink(id, exp, sig, "", now) }},
	} {
		if s, _ := c.got(); s != c.status {
			t.Errorf("%s: %d, want %d", name, s, c.status)
		}
	}

	zip := "@auto_pb_backup_x_20261101.zip"
	bsig := signDownloadLink("backup:"+id+"/"+zip, exp, secret)
	if s, r := verifyBackupLink(id, zip, exp, bsig, secret, now); s != 0 {
		t.Fatalf("good backup link: %d %s", s, r)
	}
	if s, _ := verifyBackupLink(id, "other.zip", exp, bsig, secret, now); s != 403 {
		t.Errorf("other zip: %d", s)
	}
	for _, bad := range []string{"../x.zip", "notes.txt", "a..b.zip"} {
		if s, _ := verifyBackupLink(id, bad, exp, bsig, secret, now); s != 400 {
			t.Errorf("%s: %d", bad, s)
		}
	}
}

func TestS3PresignAWSExample(t *testing.T) {
	// https://docs.aws.amazon.com/AmazonS3/latest/API/sigv4-query-string-auth.html
	p := s3Presign{Endpoint: "https://examplebucket.s3.amazonaws.com", Region: "us-east-1",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", Secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY", Key: "test.txt",
		Now: time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)}
	want := "https://examplebucket.s3.amazonaws.com/test.txt?X-Amz-Algorithm=AWS4-HMAC-SHA256" +
		"&X-Amz-Credential=AKIAIOSFODNN7EXAMPLE%2F20130524%2Fus-east-1%2Fs3%2Faws4_request" +
		"&X-Amz-Date=20130524T000000Z&X-Amz-Expires=86400&X-Amz-SignedHeaders=host" +
		"&X-Amz-Signature=aeeed9bbccd4d02ee5c0109b86d86835f995330da4c265957d157751f604d404"
	if got := p.url("GET", 86400); got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	p = s3Presign{Endpoint: "https://n2d2.example.com/", Region: "us-east-1", AccessKey: "AK", Secret: "SK",
		Bucket: "sfo-2-data", Key: "backup-icebox/abc/@auto_pb_backup.zip", Now: time.Now()}
	if got := p.url("GET", 3600); !strings.HasPrefix(got, "https://n2d2.example.com/sfo-2-data/backup-icebox/abc/%40auto_pb_backup.zip?X-Amz-Algorithm=") {
		t.Errorf("path style: %s", got)
	}
	if p.url("HEAD", 60) == p.url("GET", 60) {
		t.Error("HEAD and GET signed the same")
	}
	if got := sigV4Encode("a b!'()*@~_.-", false); got != "a%20b%21%27%28%29%2A%40~_.-" {
		t.Errorf("encode: %s", got)
	}
	if b, pre := parseRemote("sfo-2-data:sfo-2-data/backup-icebox/x"); b != "sfo-2-data" || pre != "backup-icebox/x" {
		t.Errorf("parseRemote: %s %s", b, pre)
	}
	if b, pre := parseRemote("bucket"); b != "bucket" || pre != "" {
		t.Errorf("parseRemote bare: %s %s", b, pre)
	}
}

func TestHostnameDeleteReason(t *testing.T) {
	now := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)
	h := func(status, ssl string, ageDays int) customHostname {
		c := customHostname{ID: "x", Hostname: "api.example.com", Status: status,
			CreatedAt: now.Add(-time.Duration(ageDays) * 24 * time.Hour).Format(time.RFC3339Nano)}
		c.SSL.Status = ssl
		return c
	}
	live, archived, suspended := "", "Archived: 2026-10-01", "Over limit"
	for name, c := range map[string]struct {
		h     customHostname
		owner *string
		want  string
	}{
		"working":             {h("active", "active", 100), &live, ""},
		"renewing":            {h("active", "pending_validation", 100), &live, ""},
		"orphan":              {h("active", "active", 100), nil, "orphan"},
		"archived":            {h("active", "active", 100), &archived, "archived"},
		"suspended otherwise": {h("active", "active", 100), &suspended, ""},
		"moved":               {h("moved", "active", 1), &live, "dead (moved/active)"},
		"expired cert":        {h("active", "expired", 1), &live, "dead (active/expired)"},
		"timed out":           {h("pending", "validation_timed_out", 1), &live, "dead (pending/validation_timed_out)"},
		"new pending":         {h("pending", "pending_validation", 13), &live, ""},
		"old pending":         {h("pending", "pending_validation", 15), &live, "not active after 14 days (pending/pending_validation)"},
	} {
		if got := hostnameDeleteReason(c.h, c.owner, now); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}

func TestSweepCustomHostnames(t *testing.T) {
	app := hotApp(t)
	col, _ := app.FindCollectionByNameOrId("instances")
	col.Fields.Add(&core.TextField{Name: "suspension"})
	must(t, app.Save(col))
	for cname, suspension := range map[string]string{"keep.example.com": "", "gone.example.com": "Archived: x", "new.example.com": ""} {
		r := core.NewRecord(col)
		r.Set("cname", cname)
		r.Set("suspension", suspension)
		r.Set("version", "0.40.*")
		must(t, app.Save(r))
	}
	ok := `{"status":"active","created_at":"2026-01-01T00:00:00Z","ssl":{"status":"active"}}`
	host := func(id, name string) string { return `{"id":"` + id + `","hostname":"` + name + `",` + ok[1:] }
	pages := []string{
		`{"success":true,"result":[` + host("1", "keep.example.com") + `,` + host("2", "gone.example.com") + `],"result_info":{"total_pages":2}}`,
		`{"success":true,"result":[` + host("3", "orphan.example.com") + `,` + host("4", "x.pockethost.io") +
			`,{"id":"5","hostname":"old.example.com","status":"deleted"}],"result_info":{"total_pages":2}}`,
	}
	var deleted []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" {
			w.WriteHeader(403)
			return
		}
		switch {
		case r.Method == "GET" && r.URL.Path == "/zones/z/custom_hostnames":
			n := 0
			if r.URL.Query().Get("page") == "2" {
				n = 1
			}
			w.Write([]byte(pages[n]))
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/zones/z/custom_hostnames/"):
			deleted = append(deleted, strings.TrimPrefix(r.URL.Path, "/zones/z/custom_hostnames/"))
			w.Write([]byte(`{"success":true}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	cf := cloudflareAPI{base: srv.URL + "/zones/z", token: "tok", http: srv.Client()}
	now := time.Date(2026, 11, 7, 0, 0, 0, 0, time.UTC)

	res, err := sweepCustomHostnames(app, cf, false, now)
	must(t, err)
	b, _ := json.Marshal(res)
	if res.Total != 3 || res.Kept != 1 || len(res.ToDelete) != 2 || len(deleted) != 0 ||
		strings.Join(res.Missing, ",") != "new.example.com" {
		t.Fatalf("dry run: %s", b)
	}
	// 2 of 3 is over half: apply stops
	if res, _ = sweepCustomHostnames(app, cf, true, now); res.Aborted == "" || len(deleted) != 0 {
		t.Fatalf("apply over the ratio deleted %v", deleted)
	}
	pages[1] = `{"success":true,"result":[` + host("3", "orphan.example.com") + `,` + host("6", "new.example.com") + `,` +
		host("7", "keep2.example.com") + `],"result_info":{"total_pages":2}}`
	r := core.NewRecord(col)
	r.Set("cname", "keep2.example.com")
	r.Set("version", "0.40.*")
	must(t, app.Save(r))
	res, err = sweepCustomHostnames(app, cf, true, now)
	must(t, err)
	if res.Deleted != 2 || strings.Join(deleted, ",") != "2,3" || len(res.Missing) != 0 {
		b, _ = json.Marshal(res)
		t.Fatalf("apply: %s deleted %v", b, deleted)
	}
	if _, err := sweepCustomHostnames(app, cloudflareAPI{}, false, now); err == nil {
		t.Error("no credentials is an error")
	}
}
