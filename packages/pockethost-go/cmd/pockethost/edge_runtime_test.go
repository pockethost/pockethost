package main

import (
	"runtime/debug"
	"testing"

	"ganigeorgiev.com/pocketbase/pocketbase/core"
)

func TestEdgeRuntime(t *testing.T) {
	bi := &debug.BuildInfo{Deps: []*debug.Module{{Path: upstreamModule, Version: "v0.43.3"}}}
	if r := edgeRuntime("docker", bi); r.Kind != "docker" || r.PocketOne != "" || r.PocketBase != "" {
		t.Errorf("docker: %+v", r)
	}
	if r := edgeRuntime("pocker", bi); r.Kind != "pocker" || r.PocketOne == "" || r.PocketBase != "0.43.3" {
		t.Errorf("pocker: %+v", r)
	}
}

func TestSetEdgeRuntime(t *testing.T) {
	col := core.NewBaseCollection("edges")
	col.Fields.Add(&core.TextField{Name: "runtime"}, &core.TextField{Name: "pocketone"}, &core.TextField{Name: "pocketbase"})
	rec := core.NewRecord(col)
	got := func() string {
		return rec.GetString("runtime") + "|" + rec.GetString("pocketone") + "|" + rec.GetString("pocketbase")
	}

	setEdgeRuntime(rec, "pocker", "0.0.1-alpha.13", "0.43.3")
	if got() != "pocker|0.0.1-alpha.13|0.43.3" {
		t.Errorf("pocker: %s", got())
	}
	setEdgeRuntime(rec, "", "", "") // an edge from before runtimes: keeps the last
	if got() != "pocker|0.0.1-alpha.13|0.43.3" {
		t.Errorf("no runtime: %s", got())
	}
	setEdgeRuntime(rec, "pocker", "0.0.2-dev+87f81fd2", "<b>0.43</b>")
	if got() != "pocker|0.0.2-dev+87f81fd2|" {
		t.Errorf("bad version kept: %s", got())
	}
	setEdgeRuntime(rec, "docker", "0.0.1", "0.43.3") // docker instances run their record's version
	if got() != "docker||" {
		t.Errorf("docker: %s", got())
	}
	setEdgeRuntime(rec, "k8s", "1", "2")
	if got() != "docker||" {
		t.Errorf("unknown runtime: %s", got())
	}
}
