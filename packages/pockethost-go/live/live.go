// Package live is the mothership's Live page in Superdash, at /_/live: the fleet on a map with live requests, the
// platform's counts, and the stats view. It's an extension's dashboard pages (superdash.pages/v1), for superusers, and
// only the mothership has it.
//
// The page's numbers come from the realtime topics and the refresh route in cmd/pockethost/mothership_live*.go. Its
// script reads them from PocketBase's API with a token that token.ts gives a signed-in superuser for a minute at a time:
// Superdash keeps the sign-in in a cookie that scripts can't read and the API ignores.
package live

import (
	"embed"

	"ganigeorgiev.com/pocketbase/pocketbase/core"

	superdashv1 "pocketone.dev/ext/contracts/superdash/pages/v1"
	"pocketone.dev/ext/extkit"
)

// Name is the extension's name, and the page's address under /_/.
const Name = "live"

//go:embed all:superdash
var superdashFiles embed.FS

// Extension adds the Live page to Superdash.
type Extension struct{}

// Name implements [extkit.Extension].
func (Extension) Name() string { return Name }

// Contracts implements [extkit.Declarer].
func (Extension) Contracts() extkit.Contracts {
	return extkit.Contracts{Implements: extkit.IDs("superdash.pages/v1")}
}

// Register implements [extkit.Extension].
func (Extension) Register(app core.App, _ extkit.Config) error {
	superdashv1.Contract.Provide(app, superdashv1.Folder(Name, superdashFiles, "superdash"))
	return nil
}
