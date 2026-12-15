package plugin

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/root462/NovaDesk/internal/appdir"
	"github.com/root462/NovaDesk/internal/settings"
)

func TestDefaultDirInSandboxIsDataFolder(t *testing.T) {
	storeSandbox(t)
	appdir.UseExecutable("")
	t.Cleanup(func() { appdir.UseExecutable("") })
	want := filepath.Join(settings.Dir(), "plugins")
	if got := DefaultDir(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("DefaultDir = %q, want %q", got, want)
	}
}

func TestDefaultDirBesideInstalledExeOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("plugins live beside the installation on Windows only")
	}
	storeSandbox(t)
	appdir.UseExecutable("")
	t.Cleanup(func() { appdir.UseExecutable("") })
	base := t.TempDir()
	exe := filepath.Join(base, "novadesk.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	appdir.UseExecutable(exe)
	want := filepath.Join(base, "plugins")
	if got := DefaultDir(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("DefaultDir = %q, want %q", got, want)
	}
	if got := Dir(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("Dir = %q, want %q", got, want)
	}
}

func TestCarryPluginsToInstallationFolder(t *testing.T) {
	for _, emptyDst := range []bool{false, true} {
		name := "missing"
		if emptyDst {
			name = "empty"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			old := filepath.Join(root, "config", "plugins")
			def := filepath.Join(root, "install", "plugins")
			if err := os.MkdirAll(filepath.Join(old, "node_modules", "pkg"), 0o755); err != nil {
				t.Fatal(err)
			}
			body := []byte(`{"name":"novadesk-plugins"}`)
			if err := os.WriteFile(filepath.Join(old, "package.json"), body, 0o644); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(old, "node_modules", "pkg", "index.js"), []byte("export default {}"), 0o644); err != nil {
				t.Fatal(err)
			}
			if emptyDst {
				if err := os.MkdirAll(def, 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if got := carryPlugins(def, old); got != def {
				t.Fatalf("carryPlugins = %q, want %q", got, def)
			}
			if b, err := os.ReadFile(filepath.Join(def, "package.json")); err != nil || string(b) != string(body) {
				t.Fatalf("migrated package.json = %q, %v", b, err)
			}
			if _, err := os.Stat(filepath.Join(def, "node_modules", "pkg", "index.js")); err != nil {
				t.Fatalf("migrated plugin missing: %v", err)
			}
			if _, err := os.Stat(old); !os.IsNotExist(err) {
				t.Fatalf("old folder still there: %v", err)
			}
		})
	}
}

func TestCarryPluginsLeavesBothWhenDestinationUsed(t *testing.T) {
	root := t.TempDir()
	old := filepath.Join(root, "old")
	def := filepath.Join(root, "def")
	for _, dir := range []string{old, def} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "package.json"), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if got := carryPlugins(def, old); got != def {
		t.Fatalf("carryPlugins = %q, want %q", got, def)
	}
	if _, err := os.Stat(filepath.Join(old, "package.json")); err != nil {
		t.Fatalf("old plugin left untouched: %v", err)
	}
	if _, err := os.Stat(filepath.Join(def, "package.json")); err != nil {
		t.Fatalf("destination plugin left untouched: %v", err)
	}
}
