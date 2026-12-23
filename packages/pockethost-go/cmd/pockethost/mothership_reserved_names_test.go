package main

import "testing"

func TestInstanceNameReserved(t *testing.T) {
	for _, name := range []string{"www", "mothership", "pockethost-central", "status", "api", "ses-bounce", "ping-sfo", "ping-new-region"} {
		if !instanceNameReserved(name) {
			t.Errorf("%q should be reserved", name)
		}
		// returns before looking up instances, so no app is needed
		if instanceNameFree(nil, name) {
			t.Errorf("%q should not be free", name)
		}
	}
	for _, name := range []string{"my-app", "wwwx", "pinger", "status-page", "apis"} {
		if instanceNameReserved(name) {
			t.Errorf("%q should not be reserved", name)
		}
	}
}
