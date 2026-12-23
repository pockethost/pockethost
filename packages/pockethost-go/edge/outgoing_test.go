package edge

import (
	"net/netip"
	"path/filepath"
	"strings"
	"testing"
)

func TestPublicAddr(t *testing.T) {
	for in, want := range map[string]string{
		"203.0.113.7": "203.0.113.7", "::ffff:203.0.113.7": "203.0.113.7", "2001:db8::7": "2001:db8::7",
		"10.0.0.4": "", "192.168.1.9": "", "127.0.0.1": "", "169.254.1.1": "", "fe80::1%en0": "", "fd00::1": "", "::1": "",
	} {
		if got := publicAddr(netip.MustParseAddr(in)); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}

func TestHeartbeatHasOutgoingAddrs(t *testing.T) {
	b := NewSource(Config{MothershipURL: "http://127.0.0.1:1", EdgeID: "jnb-1", Region: "jnb"}, nil).heartbeatBody(NewStats())
	for _, k := range []string{"outgoing_ipv4", "outgoing_ipv6"} {
		if _, ok := b[k].(string); !ok { // "" when this machine has none
			t.Errorf("%s: %v", k, b[k])
		}
	}
}

// Only a copy whose original is on another edge lists what it connects to, PocketHost's own names left out; checked
// again it still does.
func TestRunChecksOutgoing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "pb_hooks", "a.pb.js"), "$http.send({ url: 'https://api.example.com/x' })\n$http.send({ url: 'https://app.pockethost.io/x' })\n")
	d := fakeSource(Config{EdgeID: "fra-1", ApexDomain: "pockethost.io"}, &fakeFleet{self: "FRA1"}).NewDuplicator(nil)
	for name, c := range map[string]struct {
		p    pendingCopy
		want bool
	}{
		"same edge":   {pendingCopy{id: "c"}, false},
		"moved":       {pendingCopy{id: "c", from: "SFO", token: "t"}, true},
		"check again": {pendingCopy{id: "c", from: "SFO", checkOnly: true}, true},
	} {
		r := string(d.runChecks(t.Context(), c.p, dir))
		if strings.Contains(r, "outgoing-calls") != c.want {
			t.Errorf("%s: %s", name, r)
		}
		if strings.Contains(r, "pockethost.io") {
			t.Errorf("%s names PocketHost: %s", name, r)
		}
	}
}
