package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/apis"
	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"ganigeorgiev.com/pocketbase/pocketbase/tools/mailer"
)

// registerPublicRoutes is the dashboard's and the public site's small routes: GET /api/versions, GET /stats.json (and
// its hourly refresh), GET /api/unsubscribe, and GET/PATCH /api/user/trusted-ips.
func registerPublicRoutes(e *core.ServeEvent) {
	e.Router.GET("/api/versions", func(re *core.RequestEvent) error {
		return re.JSON(http.StatusOK, map[string]any{"versions": selectableVersions(re.App)})
	})

	e.Router.GET("/stats.json", func(re *core.RequestEvent) error {
		if b, err := os.ReadFile(publicStatsPath(re.App)); err == nil && json.Valid(b) {
			return re.JSON(http.StatusOK, json.RawMessage(b))
		}
		stats, err := refreshPublicStats(re.App)
		if err != nil {
			return err
		}
		return re.JSON(http.StatusOK, stats)
	})
	e.App.Cron().MustAdd("public-stats", "0 * * * *", func() {
		if _, err := refreshPublicStats(e.App); err != nil {
			e.App.Logger().Error("mothership: public stats", "error", err)
		}
	})

	e.Router.GET("/api/unsubscribe", handleOutpostUnsubscribe)

	e.Router.GET("/api/user/trusted-ips", func(re *core.RequestEvent) error {
		user, err := re.App.FindRecordById("users", re.Auth.Id)
		if err != nil {
			return apis.NewNotFoundError("", err)
		}
		var raw any
		_ = json.Unmarshal([]byte(user.GetString("trusted_ips")), &raw)
		list, err := normalizeTrustedIPs(raw)
		if err != nil {
			return apis.NewBadRequestError(err.Error(), nil)
		}
		return re.JSON(http.StatusOK, map[string]any{"trusted_ips": list})
	}).Bind(apis.RequireAuth())

	e.Router.PATCH("/api/user/trusted-ips", func(re *core.RequestEvent) error {
		var body map[string]any
		if err := re.BindBody(&body); err != nil {
			return apis.NewBadRequestError("Could not read trusted_ips from the request: "+err.Error(), nil)
		}
		raw, ok := body["trusted_ips"]
		if !ok {
			raw = []any{} // a body without it clears the list, as the JS route did
		}
		list, err := validateTrustedIPs(raw, re.Auth.GetString("subscription"))
		if err != nil {
			return apis.NewBadRequestError(err.Error(), nil)
		}
		user, err := re.App.FindRecordById("users", re.Auth.Id)
		if err != nil {
			return apis.NewNotFoundError("", err)
		}
		if len(list) > 0 {
			user.Set("trusted_ips", list)
		} else {
			user.Set("trusted_ips", nil)
		}
		if err := re.App.Save(user); err != nil {
			return err
		}
		return re.JSON(http.StatusOK, map[string]any{"trusted_ips": list})
	}).Bind(apis.RequireAuth())
}

// selectableVersions is the versions a user may pick (0.23+); legacy versions still run but aren't offered.
func selectableVersions(app core.App) []string {
	out := []string{}
	for _, r := range listVersions(app) {
		if isSelectableVersion(r) {
			out = append(out, r)
		}
	}
	return out
}

// ---------------------------------------------------------------------------------------------------------------
// public stats

type publicStats struct {
	UpdatedAt  string `json:"updatedAt"`
	Developers int64  `json:"developers"`
	Instances  int64  `json:"instances"`
}

func publicStatsPath(app core.App) string { return filepath.Join(app.DataDir(), "stats.json") }

// refreshPublicStats counts users and instances and writes them to <dataDir>/stats.json.
func refreshPublicStats(app core.App) (publicStats, error) {
	s := publicStats{UpdatedAt: time.Now().UTC().Format("2006-01-02T15:04:05.000Z")}
	var err error
	if s.Developers, err = app.CountRecords("users"); err != nil {
		return s, err
	}
	if s.Instances, err = app.CountRecords("instances"); err != nil {
		return s, err
	}
	b, _ := json.Marshal(s)
	if err := os.WriteFile(publicStatsPath(app), b, 0o644); err != nil {
		return s, err
	}
	app.Logger().Info("mothership: wrote stats.json", "developers", s.Developers, "instances", s.Instances)
	return s, nil
}

// ---------------------------------------------------------------------------------------------------------------
// boot

// syncAppURL keeps the settings' app URL (links in auth emails) equal to APP_URL.
func syncAppURL(app core.App) error {
	u := os.Getenv("APP_URL")
	settings := app.Settings()
	if u == "" || settings.Meta.AppURL == u {
		return nil
	}
	settings.Meta.AppURL = u
	return app.Save(settings)
}

// ---------------------------------------------------------------------------------------------------------------
// unsubscribe

// handleOutpostUnsubscribe is the unsubscribe link in platform email: GET /api/unsubscribe?e=<user id>.
func handleOutpostUnsubscribe(re *core.RequestEvent) error {
	id := re.Request.URL.Query().Get("e")
	user, err := re.App.FindRecordById("users", id)
	if err == nil {
		user.Set("unsubscribe", true)
		err = re.App.Save(user)
	}
	if err != nil {
		audit(re.App, "UNSUBSCRIBE_ERR", fmt.Sprintf("User %s not found", id), nil)
		return re.HTML(http.StatusOK, "<p>Looks like you're already unsubscribed.")
	}
	email := user.Email()
	audit(re.App, "UNSUBSCRIBE", "", map[string]any{"email": email, "user": id})
	meta := re.App.Settings().Meta
	if err := re.App.NewMailClient().Send(&mailer.Message{
		From:    mail.Address{Address: meta.SenderAddress, Name: meta.SenderName},
		To:      []mail.Address{{Address: "ben@benallfree.com"}},
		Subject: "UNSUBSCRIBE " + email,
	}); err != nil {
		re.App.Logger().Error("mothership: unsubscribe notice", "user", id, "error", err)
	}
	return re.HTML(http.StatusOK, "<p>"+html.EscapeString(email)+" has been unsubscribed.")
}

// ---------------------------------------------------------------------------------------------------------------
// trusted IPs (same rules as packages/server/src/common/trustedIps.ts, which the dashboard uses)

const trustedIPsMax = 5

var (
	digitsRe = regexp.MustCompile(`^\d+$`)
	ipv6Re   = regexp.MustCompile(`(?i)^[0-9a-f:]+$`)
)

func validateTrustedIPs(raw any, subscription string) ([]string, error) {
	list, err := normalizeTrustedIPs(raw)
	if err != nil {
		return nil, err
	}
	max := 0
	if subscription != "" {
		max = trustedIPsMax
	}
	if len(list) > max {
		if max == 0 {
			return nil, errors.New("Account required to manage trusted IPs.")
		}
		return nil, fmt.Errorf("You can add at most %d trusted IPs per account.", max)
	}
	return list, nil
}

func normalizeTrustedIPs(raw any) ([]string, error) {
	if raw == nil {
		return []string{}, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, errors.New("trusted_ips must be an array of IP addresses or CIDR ranges.")
	}
	out, seen := []string{}, map[string]bool{}
	for _, it := range items {
		var text string
		switch v := it.(type) {
		case nil:
		case string:
			text = v
		case float64, bool:
			text = fmt.Sprint(v)
		default:
			return nil, errors.New("Each trusted IP must be a string.")
		}
		text = strings.TrimSpace(text)
		if text == "" {
			return nil, errors.New("Each trusted IP must be a string.")
		}
		v, err := normalizeTrustedIP(text)
		if err != nil {
			return nil, err
		}
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out, nil
}

func normalizeTrustedIP(entry string) (string, error) {
	s := strings.TrimSpace(entry)
	if s == "" {
		return "", errors.New("IP address cannot be empty.")
	}
	if l := strings.ToLower(s); l == "0.0.0.0/0" || l == "::/0" {
		return "", errors.New("Unrestricted CIDR ranges are not allowed.")
	}
	host, prefix, hasPrefix := strings.Cut(s, "/")
	if hasPrefix {
		maxPrefix := 32
		if strings.Contains(host, ":") {
			maxPrefix = 128
		}
		n, err := strconv.Atoi(prefix)
		if !digitsRe.MatchString(prefix) || err != nil || n > maxPrefix {
			return "", fmt.Errorf("Invalid CIDR prefix in %q.", entry)
		}
	}
	switch {
	case isIPv4(host):
		if !hasPrefix {
			return host + "/32", nil
		}
	case strings.Contains(host, ":") && !strings.Contains(host, "..") && ipv6Re.MatchString(host):
		if !hasPrefix {
			return host + "/128", nil
		}
	default:
		return "", fmt.Errorf("Invalid IP or CIDR: %q.", entry)
	}
	return host + "/" + prefix, nil
}

func isIPv4(s string) bool {
	parts := strings.Split(s, ".")
	if len(parts) != 4 {
		return false
	}
	for _, p := range parts {
		if !digitsRe.MatchString(p) {
			return false
		}
		if n, err := strconv.Atoi(p); err != nil || n > 255 {
			return false
		}
	}
	return true
}
