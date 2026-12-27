package main

import (
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// stubHTTP answers every request of http.DefaultTransport with f for the rest of the test.
func stubHTTP(t *testing.T, f roundTrip) {
	t.Helper()
	old := http.DefaultTransport
	http.DefaultTransport = f
	t.Cleanup(func() { http.DefaultTransport = old })
}

// An edge's status report and another secret land while the settings route registers the custom domain with Cloudflare.
func TestInstanceUpdateKeepsConcurrentChanges(t *testing.T) {
	h := newCopyHarness(t)
	inst, _ := h.app.FindCollectionByNameOrId("instances")
	inst.Fields.Add(&core.TextField{Name: "cname"}, &core.JSONField{Name: "secrets"})
	must(t, h.app.Save(inst))
	h.set(func(r *core.Record) { r.Set("secrets", map[string]string{"A": "1"}) })

	t.Setenv("MOTHERSHIP_CLOUDFLARE_API_TOKEN", "test")
	t.Setenv("MOTHERSHIP_CLOUDFLARE_ZONE_ID", "test")
	changed := false
	stubHTTP(t, func(*http.Request) (*http.Response, error) {
		if !changed {
			changed = true
			if _, err := h.app.DB().Update("instances", dbx.Params{"status": "running", "secrets": `{"A":"1","B":"2"}`},
				dbx.HashExp{"id": h.inst}).Execute(); err != nil {
				return nil, err
			}
		}
		return &http.Response{StatusCode: http.StatusOK, Header: http.Header{},
			Body: io.NopCloser(strings.NewReader(`{"success":true,"result":[]}`))}, nil
	})
	code, out := h.call(http.MethodPut, "/api/instance/"+h.inst, `{"fields":{"cname":"www.example.com","secretsPatch":{"C":"3"}}}`)
	if code != http.StatusOK || !changed {
		t.Fatalf("%d %v, changed %v", code, out, changed)
	}
	r := h.rec()
	if r.GetString("cname") != "www.example.com" {
		t.Errorf("cname %q", r.GetString("cname"))
	}
	if r.GetString("status") != "running" {
		t.Errorf("the edge's report was overwritten: status %s", r.GetString("status"))
	}
	if got := r.GetString("secrets"); got != `{"A":"1","B":"2","C":"3"}` {
		t.Errorf("secrets %s", got)
	}
}

func TestDuplicateCheckKeepsConcurrentChanges(t *testing.T) {
	h := newCopyHarness(t)
	inst, _ := h.app.FindCollectionByNameOrId("instances")
	for _, f := range []string{"duplicateOf", "duplicateStatus", "duplicateCheck"} {
		if inst.Fields.GetByName(f) == nil {
			inst.Fields.Add(&core.TextField{Name: f})
		}
	}
	must(t, h.app.Save(inst))
	h.set(func(r *core.Record) { r.Set("duplicateOf", "source"); r.Set("duplicateStatus", "ready") })
	changeDuringSave(h.app, "instances", "status", "running")
	if code, out := h.call(http.MethodPost, "/api/instance/"+h.inst+"/duplicate/check", ""); code != http.StatusOK {
		t.Fatalf("%d %v", code, out)
	}
	r := h.rec()
	if r.GetString("duplicateCheck") != "requested" || r.GetString("status") != "running" {
		t.Errorf("duplicateCheck %q, status %q", r.GetString("duplicateCheck"), r.GetString("status"))
	}
}

var errNoNetwork = errors.New("no network in tests")
