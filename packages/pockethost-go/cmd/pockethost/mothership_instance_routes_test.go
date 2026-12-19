package main

import (
	"strings"
	"testing"
	"time"
)

func TestPickEdgeForRegion(t *testing.T) {
	now := time.Now()
	e := func(id, region string, agoS int, status string) placementEdge {
		return placementEdge{ID: id, Region: region, Status: status, LastSeen: now.Add(-time.Duration(agoS) * time.Second)}
	}
	edges := []placementEdge{e("ams2", "ams", 5, "online"), e("ams1", "ams", 5, "online"), e("sfo", "sfo", 5, "online"),
		e("ams3", "ams", 31, "online"), e("ams4", "ams", 1, "offline")}
	for name, c := range map[string]struct {
		counts map[string]int64
		region string
		want   string
	}{
		"fewest":           {map[string]int64{"ams1": 10, "ams2": 2}, "ams", "ams2"},
		"fewest other way": {map[string]int64{"ams1": 1, "ams2": 2}, "ams", "ams1"},
		"tie by id":        {nil, "ams", "ams1"},
		"other region":     {nil, "sfo", "sfo"},
		"no region":        {nil, "fra", ""},
	} {
		got := pickEdgeForRegion(edges, c.counts, c.region, now)
		if (got == nil && c.want != "") || (got != nil && got.ID != c.want) {
			t.Errorf("%s: %v, want %q", name, got, c.want)
		}
	}
	if pickEdgeForRegion([]placementEdge{e("ams3", "ams", 31, "online")}, nil, "ams", now) != nil {
		t.Error("a stale edge was picked")
	}
	if pickEdgeForRegion([]placementEdge{{ID: "x", Region: "ams", Status: "online"}}, nil, "ams", now) != nil {
		t.Error("an edge never seen was picked")
	}
	if !regionNameRe.MatchString("us-east") || regionNameRe.MatchString("AMS") || regionNameRe.MatchString("a") || regionNameRe.MatchString("ams' OR 1=1") {
		t.Error("region names")
	}
}

func TestDuplicateRules(t *testing.T) {
	if msg := duplicateSourceError(false, "idle", "", "ready", "e1"); msg != "" {
		t.Errorf("ok source: %s", msg)
	}
	for want, got := range map[string]string{
		"Power this instance off": duplicateSourceError(true, "idle", "", "", "e1"),
		"off first":               duplicateSourceError(false, "running", "", "", "e1"),
		"suspended":               duplicateSourceError(false, "idle", "x", "", "e1"),
		"still being copied":      duplicateSourceError(false, "idle", "", "copying", "e1"),
		"own copy failed":         duplicateSourceError(false, "idle", "", "failed", "e1"),
		"placed":                  duplicateSourceError(false, "idle", "", "", ""),
		"still being made":        duplicatePowerOnError("copying", ""),
		"failed: disk full.":      duplicatePowerOnError("failed", "disk full"),
	} {
		if !strings.Contains(got, want) {
			t.Errorf("%q not in %q", want, got)
		}
	}
	if duplicatePowerOnError("", "") != "" || duplicatePowerOnError("ready", "") != "" {
		t.Error("a ready copy is blocked")
	}
}

func TestInstanceFullyOff(t *testing.T) {
	for _, status := range []string{"idle", "failed", "", "Failed"} {
		if !instanceFullyOff(false, status) {
			t.Errorf("off and %q: not fully off", status)
		}
		if duplicateSourceError(false, status, "", "", "e1") != "" {
			t.Errorf("off and %q: duplicate refused", status)
		}
	}
	for _, status := range []string{"starting", "running", "porting", "vacuuming"} {
		if instanceFullyOff(false, status) {
			t.Errorf("off and %q: fully off", status)
		}
	}
	if instanceFullyOff(true, "idle") || instanceFullyOff(true, "failed") {
		t.Error("powered on counts as fully off")
	}
}

func TestSecretsPatch(t *testing.T) {
	v := "2"
	got := applySecretsPatch(map[string]string{"A": "1", "B": "x"}, map[string]*string{"B": nil, "C": &v})
	if len(got) != 2 || got["A"] != "1" || got["C"] != "2" {
		t.Fatalf("%v", got)
	}
	if invalidSecretKey(map[string]string{"OK_1": "", "bad": ""}) != "bad" || invalidSecretKey(map[string]string{"OK": ""}) != "" ||
		invalidSecretKey(map[string]string{"1A": ""}) != "1A" {
		t.Error("secret names")
	}
}

func TestRegionMoveCountsOnce(t *testing.T) {
	one := allowance{Paid: 1}
	orig := limitInstance{ID: "o", Docker: true}
	owned := []limitInstance{orig}
	markMoves(owned)
	if !isFirstMoveCopy("o", owned) {
		t.Fatal("first copy of a docker original should skip the create limit")
	}
	if createLimitError(owned, one) == "" {
		t.Fatal("a new instance at 1 of 1 must still be refused")
	}
	// the copy exists: the pair counts once, both may run, and a second copy or new instance is refused
	owned = []limitInstance{{ID: "o", Docker: true, Power: true}, {ID: "c", DuplicateOf: "o"}}
	markMoves(owned)
	if !owned[0].Moving {
		t.Fatal("original not marked moving")
	}
	if isFirstMoveCopy("o", owned) {
		t.Error("second copy skipped the create limit")
	}
	if got := createLimitError(owned, one); got == "" {
		t.Error("pair counted as zero on create")
	}
	if got := powerOnLimitError("c", owned, one); got != "" {
		t.Errorf("copy can't power on beside its original: %s", got)
	}
	// a copy on the docker edge itself, or an archived one, doesn't make a move
	for _, c := range []limitInstance{{ID: "c", DuplicateOf: "o", Docker: true}, {ID: "c", DuplicateOf: "o", Archived: true}} {
		owned = []limitInstance{{ID: "o", Docker: true}, c}
		markMoves(owned)
		if owned[0].Moving {
			t.Errorf("moving with copy %+v", c)
		}
	}
	// a pocker original is never a move
	owned = []limitInstance{{ID: "p"}}
	markMoves(owned)
	if isFirstMoveCopy("p", owned) {
		t.Error("pocker original skipped the create limit")
	}
}

func TestInstanceLimits(t *testing.T) {
	on := func(id string) limitInstance { return limitInstance{ID: id, Power: true} }
	off := func(id string) limitInstance { return limitInstance{ID: id} }
	arch := limitInstance{ID: "z", Power: true, Archived: true}
	two := allowance{Paid: 2}
	if createLimitError([]limitInstance{on("a"), arch}, two) != "" {
		t.Error("archived counted on create")
	}
	if got := createLimitError([]limitInstance{on("a"), off("b")}, two); got != "Your plan includes 2 instances and you have 2. Delete or archive one, or add instances to your plan." {
		t.Errorf("create: %s", got)
	}
	if got := createLimitError(nil, allowance{}); !strings.Contains(got, "doesn't include any instances yet") {
		t.Errorf("create none: %s", got)
	}
	if got := createLimitError([]limitInstance{on("a"), on("b"), on("c")}, allowance{Paid: 2, Bonus: 1}); !strings.Contains(got, "3 instances (2 paid + 1 bonus) and you have 3") {
		t.Errorf("bonus label: %s", got)
	}
	if powerOnLimitError("a", []limitInstance{on("a"), on("b")}, two) != "" {
		t.Error("re-saving a running instance failed")
	}
	if got := powerOnLimitError("c", []limitInstance{on("a"), off("c")}, allowance{Paid: 1}); got != "Your plan includes 1 instance and 1 is already running. Power one off, or add instances to your plan." {
		t.Errorf("power on: %s", got)
	}
	if got := powerOnLimitError("c", nil, allowance{}); !strings.Contains(got, "to run one") {
		t.Errorf("power on none: %s", got)
	}
}
