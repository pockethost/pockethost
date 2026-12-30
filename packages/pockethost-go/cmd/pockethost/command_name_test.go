package main

import (
	"os"
	"path/filepath"
	"testing"

	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
)

func TestNameCommand(t *testing.T) {
	before := extkit.Command
	t.Cleanup(func() { extkit.Command = before })
	for _, c := range []struct {
		name  string
		saved []string
		set   string
		want  string
	}{
		{"new user", nil, "", "pockethost"},
		{"logins from an earlier release", []string{"pocketone"}, "", "pocketone"},
		{"both", []string{"pocketone", "pockethost"}, "", "pockethost"},
		{"P1_CONFIG_DIR", []string{"pocketone"}, "mine", "mine"},
	} {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("XDG_CONFIG_HOME", home)
			t.Setenv("P1_CONFIG_DIR", "")
			if c.set != "" {
				t.Setenv("P1_CONFIG_DIR", filepath.Join(home, c.set))
			}
			for _, d := range c.saved {
				must(t, os.MkdirAll(filepath.Join(home, d), 0o700))
				must(t, os.WriteFile(filepath.Join(home, d, "credentials.json"), []byte(`{"credentials":{}}`), 0o600))
			}
			extkit.Command = "pocketone"
			nameCommand()
			dir, err := remoteclient.ConfigDir()
			must(t, err)
			if dir != filepath.Join(home, c.want) || extkit.Command != "pockethost" {
				t.Errorf("logins are in %s, command %s", dir, extkit.Command)
			}
		})
	}
}
