//go:build nogui

package autostart

// guiBuild: this novadesk (novadesk-cli, Docker) has no GUI, so started with
// Arg it exits; the record names the app instead (program).
var guiBuild = false
