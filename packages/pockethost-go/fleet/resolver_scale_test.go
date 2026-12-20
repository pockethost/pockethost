package fleet_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"ganigeorgiev.com/pocketbase/dbx"
	"ganigeorgiev.com/pocketbase/pocketbase/core"

	"github.com/pockethost/pockethost/packages/pockethost-go/fleet"
	"github.com/pockethost/pockethost/packages/pockethost-go/fleet/fleettest"
	"pocketone.dev/ext/cache"
	cachev1 "pocketone.dev/ext/contracts/cache/v1"
	resolvev1 "pocketone.dev/ext/contracts/instance/resolve/v1"
	"pocketone.dev/ext/mothership/client"
)

// fill inserts n instances straight into the table (a save per row would take minutes), shaped like the mothership's:
// every one has a subdomain, one in 70 a custom domain, and the JSON fields carry some bulk.
func fill(t testing.TB, m *fleettest.Mothership, n int, edge string) {
	t.Helper()
	secrets := `{"` + strings.Repeat("K", 20) + `":"` + strings.Repeat("v", 400) + `"}`
	err := m.App.RunInTransaction(func(tx core.App) error {
		for i := 0; i < n; i++ {
			cname := ""
			if i%70 == 0 {
				cname = fmt.Sprintf("app%d.example%d.com", i, i)
			}
			_, err := tx.DB().Insert("instances", dbx.Params{
				"id": fmt.Sprintf("i%014d", i), "subdomain": fmt.Sprintf("site-%d", i), "cname": cname, "power": true,
				"edge": edge, "version": "0.43.3", "secrets": secrets, "firewall": "{}", "webhooks": "[]", "blocked": "[]",
				"superusers":  `[{"email":"owner@example.com","password":"` + strings.Repeat("x", 60) + `"}]`,
				"trusted_ips": "[]", "owners": `["u000000000000001"]`, "updated": "2026-12-19 00:00:00.000Z",
			}).Execute()
			if err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A resolve reads only the rows that claim the host: with the mothership's 25k instances it stays well under a
// millisecond or two, where a table scan per resolve (four per answer) queued an edge's first lookups after a restart
// behind each other for over 10 s.
func TestResolveAtFleetScale(t *testing.T) {
	m := fleettest.New(t, cfg, nil)
	lax := m.Save(t, "edges", "", map[string]any{"edge_id": "lax-1"})
	fill(t, m, 25000, lax.Id)
	r := &fleet.Resolver{App: m.App, Cfg: cfg}
	hosts := []string{"site-12345.pockethost.io", "app700.example700.com", "i00000000024999.pockethost.io", "nope.pockethost.io", "nope.example.org"}
	for _, h := range hosts { // warm the page cache
		if _, err := r.Resolve(context.Background(), resolvev1.Query{Edge: "lax-1", Host: h}); err != nil {
			t.Fatal(err)
		}
	}
	const rounds = 40
	start := time.Now()
	for i := 0; i < rounds; i++ {
		for _, h := range hosts {
			if _, err := r.Resolve(context.Background(), resolvev1.Query{Edge: "lax-1", Host: h}); err != nil {
				t.Fatal(err)
			}
		}
	}
	per := time.Since(start) / (rounds * time.Duration(len(hosts)))
	t.Logf("one resolve over 25000 instances: %s", per)
	if per > 2*time.Millisecond {
		t.Errorf("a resolve took %s: it reads more than the rows that claim the host", per)
	}
	if e := resolve(t, r, "lax-1", "app700.example700.com"); e == nil || e.ID != "i00000000000700" {
		t.Errorf("custom domain: %+v", e)
	}
	if e := resolve(t, r, "lax-1", "site-12345.pockethost.io"); e == nil || e.ID != "i00000000012345" {
		t.Errorf("subdomain: %+v", e)
	}
	if e := resolve(t, r, "lax-1", "i00000000024999.pockethost.io"); e == nil || e.ID != "i00000000024999" {
		t.Errorf("id host: %+v", e)
	}
}

// Right after an edge restarts it asks for many hostnames at once on its new stream (real traffic, peer checks, the
// Pages check). Every first answer comes back quickly, not one after another behind table scans.
func TestFirstLookupsAfterRestart(t *testing.T) {
	m := fleettest.New(t, cfg, nil)
	lax := m.Save(t, "edges", "", map[string]any{"edge_id": "lax-1"})
	fill(t, m, 25000, lax.Id)
	c := client.New(client.Config{URL: m.URL, Email: fleettest.Email, Password: fleettest.Password, Self: "lax-1",
		Heartbeat: -1, HelloWait: 5 * time.Second, AskTimeout: 10 * time.Second, Logger: quiet,
		// 400 connections at once overflow the test server's listen backlog (resets); the queue under test is the
		// mothership's, not the socket's
		HTTPClient: &http.Client{Transport: &http.Transport{MaxConnsPerHost: 32}}})
	b, err := cache.New(cache.Config{}).Host(nil).Bucket(client.BucketName, cachev1.Options{})
	if err != nil {
		t.Fatal(err)
	}
	c.UseBucket(b)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if _, err := c.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	const n = 400
	var wg sync.WaitGroup
	var mu sync.Mutex
	var worst time.Duration
	start := time.Now()
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			host := fmt.Sprintf("site-%d.pockethost.io", i*61)
			if i%5 == 0 {
				k := (i % 357) * 70 // every 70th has a custom domain
				host = fmt.Sprintf("app%d.example%d.com", k, k)
			}
			t0 := time.Now()
			res, err := c.Lookup(ctx, host)
			d := time.Since(t0)
			if err != nil || !res.Found {
				t.Errorf("%s: %+v %v", host, res, err)
			}
			mu.Lock()
			worst = max(worst, d)
			mu.Unlock()
		}(i)
	}
	wg.Wait()
	t.Logf("%d first lookups at once: all in %s, slowest %s", n, time.Since(start), worst)
	if worst > time.Second {
		t.Errorf("the slowest first lookup took %s", worst)
	}
}
