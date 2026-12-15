// novadesk — one place to pick every agent's model. The commands live in
// internal/cli; this is only where the binary starts.
package main

import (
	_ "embed"

	"github.com/root462/NovaDesk/internal/cli"
	"github.com/root462/NovaDesk/internal/notices"
	// the built-in plugins, registered with the runtime (internal/pluginrt)
	_ "github.com/root462/NovaDesk/plugins/all"
)

// version is set at build time: -ldflags "-X main.version=…" (Makefile,
// Dockerfile, NovaDesk), so it stays in package main.
var version = "dev"

// the notices of what is compiled into every build (moejs's Intl data and
// code), carried by the binary itself, since most release assets are a
// bare binary
//
//go:embed THIRD_PARTY_NOTICES
var thirdParty string

func main() {
	notices.Text = thirdParty
	cli.Main(version)
}
