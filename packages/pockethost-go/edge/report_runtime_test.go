package edge

import "testing"

// Every heartbeat names the edge's runtime and, on pocker, the PocketOne and PocketBase its instances run.
func TestHeartbeatBodyRuntime(t *testing.T) {
	s := NewSource(Config{MothershipURL: "http://127.0.0.1:1", EdgeID: "jnb-1", Region: "jnb"}, nil)
	stats := NewStats()
	if b := s.heartbeatBody(stats); b["runtime"] != nil {
		t.Errorf("no runtime set: %v", b["runtime"])
	}
	stats.SetRuntime(Runtime{Kind: "pocker", PocketOne: "0.0.1-alpha.13", PocketBase: "0.43.3"})
	b := s.heartbeatBody(stats)
	if b["edge_id"] != "jnb-1" || b["runtime"] != "pocker" || b["pocketone"] != "0.0.1-alpha.13" || b["pocketbase"] != "0.43.3" {
		t.Errorf("body %v", b)
	}
	if _, ok := b["stats"].(map[string]any); !ok {
		t.Error("stats missing")
	}
}
