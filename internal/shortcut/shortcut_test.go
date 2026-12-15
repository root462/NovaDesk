package shortcut

import (
	"strings"
	"testing"
)

func TestTarget(t *testing.T) {
	for in, want := range map[string]string{
		`C:\Tools\novadesk-windows-amd64.exe`:          `C:\Tools\novadesk-windows-amd64.exe`,
		`C:\Tools\novadesk.exe.old`:                    `C:\Tools\novadesk.exe`,
		`C:\Tools\novadesk.exe.old-3`:                  `C:\Tools\novadesk.exe`,
		`C:\Tools\novadesk.exe.new`:                    `C:\Tools\novadesk.exe`,
		`C:\Tools\NOVADESK.EXE.OLD`:                    `C:\Tools\NOVADESK.EXE`,
		`C:\old\novadesk.exe`:                          `C:\old\novadesk.exe`,
		`C:\Tools\novadesk.exe.older`:                  `C:\Tools\novadesk.exe.older`,
		`/usr/local/bin/novadesk`:                      `/usr/local/bin/novadesk`,
		`C:\Users\me\Downloads\novadesk (1).exe.old-2`: `C:\Users\me\Downloads\novadesk (1).exe`,
	} {
		if got := Target(in); got != want {
			t.Errorf("Target(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStale(t *testing.T) {
	exe := "/tools/novadesk.exe"
	for _, c := range []struct {
		target, dir string
		stale       bool
	}{
		{"", "", true},                            // no shortcut yet
		{"/tools/novadesk.exe", "/tools", false},    // already this one
		{"/TOOLS/NovaDesk.EXE", "/Tools/", false},   // the same, in another case
		{"/downloads/novadesk.exe", "/tools", true}, // the exe was moved
		{"/tools/novadesk.exe", "/downloads", true}, // starts in another folder
		{"/tools/novadesk.exe", "", true},           // in no folder
	} {
		if got := Stale(c.target, c.dir, exe); got != c.stale {
			t.Errorf("Stale(%q, %q) = %v, want %v", c.target, c.dir, got, c.stale)
		}
	}
}

// Installed apps runs the exe it names, quoted, with the arguments the
// CLI opens the window on (the path has spaces under a user's name).
func TestUninstallCommand(t *testing.T) {
	got := UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\novadesk\novadesk.exe`)
	want := `"C:\Users\Ann Lee\AppData\Local\Programs\novadesk\novadesk.exe" uninstall --window`
	if got != want {
		t.Fatalf("UninstallCommand = %s, want %s", got, want)
	}
}

// An entry is novadesk's when its UninstallString is the one novadesk writes,
// whatever the path; another app's under the same name is not: Tauri's
// NSIS installer (newdee.NovaDesk) runs its uninstall.exe.
func TestOwnUninstall(t *testing.T) {
	for cmd, want := range map[string]bool{
		UninstallCommand(`C:\Users\Ann Lee\AppData\Local\Programs\novadesk\novadesk.exe`): true,
		UninstallCommand(`D:\Tools\novadesk-windows-amd64.exe`):                         true,
		`"C:\Users\ann\AppData\Local\novadesk\uninstall.exe"`:                           false,
		`"C:\Users\ann\AppData\Local\novadesk\uninstall.exe" /S`:                        false,
		`C:\Tools\novadesk.exe uninstall --window`:                                      false,
		`"C:\a" "C:\b.exe" uninstall --window`:                                        false,
		`" uninstall --window`:                                                        false,
		"":                                                                            false,
	} {
		if got := OwnUninstall(cmd); got != want {
			t.Errorf("OwnUninstall(%s) = %v, want %v", cmd, got, want)
		}
	}
}

// winget takes an Installed apps entry for the package whose product code
// is the entry's key name, or whose name and publisher are the entry's.
// Under "novadesk" it was newdee.NovaDesk's (product code "novadesk"), and
// `winget upgrade` installed that app beside novadesk (liushiqi on X). The
// names below are winget's own for packages that aren't novadesk, read from
// its index (cdn.winget.microsoft.com/cache/source2.msix, 2026-12-03).
func TestInstalledAppsEntryIsNoOtherPackages(t *testing.T) {
	for _, code := range []string{"novadesk"} { // newdee.NovaDesk
		if strings.EqualFold(ProductCode, code) {
			t.Errorf("ProductCode %q is another package's in winget", ProductCode)
		}
	}
	// name "novadesk" with publisher "blinue" (Blinue.NovaDesk) and "dfine"
	// (newdee.NovaDesk): the publisher alone tells them apart
	for _, pub := range []string{"blinue", "dfine"} {
		if strings.EqualFold(Publisher, pub) {
			t.Errorf("Publisher %q is another novadesk's in winget", Publisher)
		}
	}
	if !strings.EqualFold(LegacyProductCode, "novadesk") {
		t.Errorf("LegacyProductCode = %q: the entry older novadesks wrote is novadesk", LegacyProductCode)
	}
}
