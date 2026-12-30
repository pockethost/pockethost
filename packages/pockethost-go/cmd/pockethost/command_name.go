package main

import (
	"os"
	"path/filepath"

	"pocketone.dev/ext/contracts/remote/v1/remoteclient"
	"pocketone.dev/ext/extkit"
)

// nameCommand has PocketOne's messages say `pockethost`, which also names the folder logins are saved in
// (~/.config/pockethost). Someone whose logins are in PocketOne's folder, where earlier releases saved them, keeps using
// that one. They aren't copied: a browser login renews itself with a one-time token, so two copies would sign each other
// out.
func nameCommand() {
	old, err := remoteclient.ConfigDir()
	extkit.Command = "pockethost"
	if err != nil {
		return
	}
	dir, err := remoteclient.ConfigDir()
	if err != nil || dir == old {
		return // P1_CONFIG_DIR names the folder
	}
	saved := func(dir string) bool {
		_, err := os.Stat(filepath.Join(dir, "credentials.json"))
		return err == nil
	}
	if !saved(dir) && saved(old) {
		_ = os.Setenv(remoteclient.EnvVar("CONFIG_DIR"), old)
	}
}
