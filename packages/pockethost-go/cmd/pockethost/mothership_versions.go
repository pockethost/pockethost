package main

import (
	"context"
	"fmt"
	"strings"
	"time"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
	"github.com/pockethost/pockethost/packages/pockethost-go/edge"
	"github.com/spf13/cobra"
	"pocketone.dev/ext/docker"
)

// versionsCmd is `pockethost mothership versions list|update`: the PocketBase versions PocketHost supports, kept in
// the pocketbase_versions setting. Only the mothership writes it; users pick from it and edges serve it.
func versionsCmd(app core.App) *cobra.Command {
	cmd := &cobra.Command{Use: "versions", Short: "The PocketBase and PocketOne versions PocketHost supports", SilenceUsage: true}
	cmd.AddCommand(&cobra.Command{
		Use:          "list",
		SilenceUsage: true,
		Short:        "Prints the versions list",
		RunE: func(c *cobra.Command, _ []string) error {
			vs, synced, err := edge.LoadVersions(app)
			if err != nil {
				return err
			}
			for _, v := range vs {
				fmt.Fprintf(c.OutOrStdout(), "%-12s %-10s %s\n", v.Range, v.Patch, assetPlatforms(v))
			}
			fmt.Fprintf(c.OutOrStdout(), "%d versions (updated %s)\n", len(vs), orNone(synced))
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:          "update [minor ...]",
		SilenceUsage: true,
		Short:        "Records the latest patch of every minor (or of the minors given, e.g. pb:0.36 p1:0.0) from PocketBase and PocketOne",
		RunE: func(c *cobra.Command, args []string) error {
			t0 := time.Now()
			prev, next, err := refreshVersions(c.Context(), app, args)
			if err != nil {
				return err
			}
			was := map[string]string{}
			for _, v := range prev {
				was[v.Range] = v.Patch
				if v.Pinned() {
					was[v.Range] += "+"
				}
			}
			for _, v := range next {
				mark := ""
				switch p, ok := was[v.Range]; {
				case !ok:
					mark = "  (new)"
				case strings.TrimSuffix(p, "+") != v.Patch:
					mark = "  (was " + strings.TrimSuffix(p, "+") + ")"
				case !strings.HasSuffix(p, "+") && v.Pinned():
					mark = "  (pinned)"
				}
				fmt.Fprintf(c.OutOrStdout(), "%-12s %-10s %s%s\n", v.Range, v.Patch, assetPlatforms(v), mark)
			}
			fmt.Fprintf(c.OutOrStdout(), "recorded %d versions in %s; edges follow within 30 s\n", len(next), time.Since(t0).Round(time.Millisecond))
			return nil
		},
	})
	return cmd
}

// refreshVersions records the latest patch of every minor (or of the minors given) from PocketBase and PocketOne in
// the versions list. A discovery failure leaves the list as it was.
func refreshVersions(ctx context.Context, app core.App, minors []string) (prev, next []edge.Version, err error) {
	prev, _, err = edge.LoadVersions(app)
	if err != nil {
		return nil, nil, err
	}
	latest, err := docker.DefaultDiscovery().Latest(ctx, minors)
	if err != nil {
		return nil, nil, err
	}
	next = edge.MergeVersions(prev, latest)
	return prev, next, edge.SaveVersions(app, next)
}

// changedVersions lists the ranges whose patch or pinning changed.
func changedVersions(prev, next []edge.Version) []string {
	was := map[string]edge.Version{}
	for _, v := range prev {
		was[v.Range] = v
	}
	var out []string
	for _, v := range next {
		p, ok := was[v.Range]
		if !ok || p.Patch != v.Patch || p.Pinned() != v.Pinned() {
			out = append(out, v.Range+"="+v.Patch)
		}
	}
	return out
}

func assetPlatforms(v edge.Version) string {
	if !v.Pinned() {
		return "(not pinned)"
	}
	out := ""
	for _, p := range []string{"linux_amd64", "linux_arm64"} {
		if _, ok := v.Assets[p]; ok {
			if out != "" {
				out += ","
			}
			out += p
		}
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "never"
	}
	return s
}
