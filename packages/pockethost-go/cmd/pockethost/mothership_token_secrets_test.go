package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

// A token without write access to an instance gets the names of its secrets and not the values, and can't find the values
// out by filtering or sorting.
func TestReadTokensDontSeeSecretValues(t *testing.T) {
	h := newCLIHarness(t)
	get := func(token, path string) (int, string) {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer "+token)
		w := httptest.NewRecorder()
		h.handler.ServeHTTP(w, req)
		return w.Code, w.Body.String()
	}
	const records = "/api/collections/instances/records"
	alpha, beta := records+"/"+h.ids[0], records+"/"+h.ids[1]
	su, err := h.app.FindAuthRecordByEmail(core.CollectionNameSuperusers, "test@example.com")
	must(t, err)
	mixed := h.token(h.a, "instances="+h.ids[0], "instances:read="+h.ids[1])
	for _, c := range []struct {
		name, token, path string
		values            bool
	}{
		{"read-only list", h.token(h.a, "instances:read"), records, false},
		{"read-only view", h.token(h.a, "instances:read"), alpha, false},
		{"read-only for one", h.token(h.a, "instances:read="+h.ids[0]), alpha, false},
		{"write", h.token(h.a, "instances"), alpha, true},
		{"write for one", h.token(h.a, "instances="+h.ids[0]), alpha, true},
		{"write here, read there: here", mixed, alpha, true},
		{"write here, read there: there", mixed, beta, false},
		{"the dashboard", h.jwt(h.a), alpha, true},
		{"an edge", h.jwt(su), alpha, true},
	} {
		code, body := get(c.token, c.path)
		if code != http.StatusOK || !strings.Contains(body, "API_KEY") || strings.Contains(body, "s3cret-value") != c.values {
			t.Errorf("%s: %d %s", c.name, code, body)
		}
	}

	filter := func(f string) string { return records + "?filter=" + url.QueryEscape(f) }
	users := "/api/collections/users/records?filter="
	for name, path := range map[string]string{
		"filter":          filter("secrets.API_KEY ~ 's3cret%'"),
		"whole field":     filter("(secrets~'s3cret')"),
		"after a value":   filter("subdomain='alpha'&&secrets.API_KEY>'a'"),
		"after a comment": filter("// '\n secrets.API_KEY ~ 'a'"),
		"sort":            records + "?sort=-secrets.API_KEY",
	} {
		for _, tok := range []string{h.token(h.a, "instances:read"), mixed} {
			if code, body := get(tok, path); code != http.StatusBadRequest || !strings.Contains(body, "by secrets") {
				t.Errorf("%s: %d %s", name, code, body)
			}
		}
	}
	through := users + url.QueryEscape("instance_owners_via_user.instance.secrets.API_KEY ~ 's3cret%'")
	if code, body := get(h.token(h.a, "account"), through); code != http.StatusBadRequest || !strings.Contains(body, "by secrets") {
		t.Errorf("through a relation: %d %s", code, body)
	}
	for _, tok := range []string{h.token(h.a, "instances"), h.jwt(h.a)} {
		if code, body := get(tok, filter("secrets.API_KEY ~ 's3cret%'")); code != http.StatusOK {
			t.Errorf("filter with write access: %d %s", code, body)
		}
	}
	// names with the word in them still work
	for _, f := range []string{"subdomain = 'secrets-app'", `subdomain = "my-secrets"`} {
		if code, body := get(h.token(h.a, "instances:read"), filter(f)); code != http.StatusOK {
			t.Errorf("%s: %d %s", f, code, body)
		}
	}
}
