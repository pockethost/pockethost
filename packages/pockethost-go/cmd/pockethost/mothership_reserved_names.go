package main

import "strings"

// reservedInstanceNames are subdomains of pockethost.io that the platform uses or may use, so no new or renamed
// instance gets them. Most have their own DNS record or a redirect, which an instance of that name would sit behind
// unreachable (www.pockethost.io redirects to the apex since 2026-12-20). Instances that already hold one keep it.
var reservedInstanceNames = map[string]bool{
	// in DNS or redirect rules today
	"www": true, "app": true, "mothership": true, "pockethost-central": true, "mcp": true, "status": true,
	"staging": true, "next": true, "fallback": true, "ftp": true, "bounce": true, "pm-bounces": true, "pocker": true,
	"store": true, "kingdom": true, "ses-bounce": true,
	// platform names kept free
	"api": true, "admin": true, "auth": true, "login": true, "account": true, "billing": true, "dashboard": true,
	"docs": true, "blog": true, "help": true, "support": true, "mail": true, "smtp": true, "imap": true, "cdn": true,
	"static": true, "assets": true, "proxy": true, "edge": true, "edges": true, "ping": true,
	"pockethost": true, "pocketone": true, "pocketcon": true,
}

// reservedInstancePrefixes are name prefixes the platform uses (ping-<region>: the status page's edge probes).
var reservedInstancePrefixes = []string{"ping-"}

// instanceNameReserved reports whether name is kept for the platform.
func instanceNameReserved(name string) bool {
	if reservedInstanceNames[name] {
		return true
	}
	for _, p := range reservedInstancePrefixes {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}
