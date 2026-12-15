package agent

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/root462/NovaDesk/internal/proc"
)

func TestCursorEditorProgramNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		want bool
	}{
		{"Cursor", true},
		{"Cursor (User)", true},
		{"Cursor (Machine)", true},
		{"Cursor 0.48.3", true},
		{"Cursor (User) 0.48.3", true},
		{"cursor (user)", true},
		{"Cursor BYOK", false},
		{"Cursor Private Inference", false},
		{"Cursor Private Inference (User)", false},
		{"Cursor Helper", false},
		{"CursorX", false},
		{"Not Cursor", false},
	} {
		if got := cursorEditorProgram(tc.name); got != tc.want {
			t.Errorf("cursorEditorProgram(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The preview and tests give the process an empty home and APPDATA while
// the Cursor editor is installed on the machine. Detection must still find
// it, or the Agents page leaves Cursor out of the quick-start chips.
func TestCursorEditorInstalledOutsideProfile(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	oldPrograms, oldFolders := windowsPrograms, appFolders
	t.Cleanup(func() { windowsPrograms, appFolders = oldPrograms, oldFolders })
	windowsPrograms = func() []winProgram { return nil }
	empty := t.TempDir()
	appFolders = func() []string { return []string{empty} }
	home := t.TempDir()
	if cursor(home).Detected() {
		t.Fatal("detected with no Cursor data folder or app")
	}

	switch runtime.GOOS {
	case "windows":
		dir := t.TempDir()
		writeAt(t, filepath.Join(dir, "Cursor.exe"), "MZ")
		windowsPrograms = func() []winProgram {
			return []winProgram{{Name: "Cursor (User)", Location: dir}}
		}
		if !cursorEditorInstalled() || !cursor(home).Detected() {
			t.Fatal("registry install not detected")
		}
		windowsPrograms = func() []winProgram {
			return []winProgram{
				{Name: "Cursor BYOK", Location: dir},
				{Name: "Cursor Private Inference", Location: dir},
			}
		}
		if cursorEditorInstalled() {
			t.Fatal("a Cursor companion took for the editor")
		}
		// Windows' default per-user install folder, with no registry entry
		windowsPrograms = func() []winProgram { return nil }
		apps := t.TempDir()
		writeAt(t, filepath.Join(apps, "cursor", "Cursor.exe"), "MZ")
		appFolders = func() []string { return []string{apps} }
		if !cursorEditorInstalled() || !cursor(home).Detected() {
			t.Fatal("install folder not detected")
		}
	case "darwin":
		apps := t.TempDir()
		if err := os.MkdirAll(filepath.Join(apps, "Cursor.app"), 0o755); err != nil {
			t.Fatal(err)
		}
		appFolders = func() []string { return []string{apps} }
		if !cursorEditorInstalled() || !cursor(home).Detected() {
			t.Fatal("Applications/Cursor.app not detected")
		}
	case "linux":
		dir := proc.SystemDirs("/usr/share/cursor")[0]
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.RemoveAll(dir) })
		writeAt(t, filepath.Join(dir, "cursor"), "#!/bin/sh\n")
		if !cursorEditorInstalled() || !cursor(home).Detected() {
			t.Fatal("/usr/share/cursor not detected")
		}
	}
}
