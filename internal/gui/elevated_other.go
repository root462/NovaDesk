//go:build !windows && !nogui

package gui

// stopBesideElevated: only Windows keeps a launch from reaching a novadesk
// running as administrator (elevated_windows.go).
func stopBesideElevated() bool { return false }
