package appdir

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestPluginsDirOn(t *testing.T) {
	cases := []struct {
		goos, exe, want string
	}{
		{"windows", `C:\Apps\novadesk\novadesk.exe`, `C:\Apps\novadesk\plugins`},
		{"windows", `E:\novadesk\novadesk.exe`, `E:\novadesk\plugins`},
		{"windows", "", ""},
		{"darwin", "/Applications/NovaDesk.app/Contents/MacOS/novadesk", ""},
		{"linux", "/usr/local/bin/novadesk", ""},
	}
	for _, c := range cases {
		if got := pluginsDirOn(c.goos, c.exe); got != c.want {
			t.Errorf("pluginsDirOn(%q, %q) = %q, want %q", c.goos, c.exe, got, c.want)
		}
	}
}

func TestPluginsDirPortableKeepsDataFolder(t *testing.T) {
	UseExecutable("")
	t.Cleanup(func() { UseExecutable("") })
	base := t.TempDir()
	exe := filepath.Join(base, "novadesk.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, MarkerName), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	UseExecutable(exe)
	want := filepath.Join(base, DataName, "plugins")
	if got := PluginsDir(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("PluginsDir portable = %q, want %q", got, want)
	}
}

func TestPluginsDirBesideExeOnWindows(t *testing.T) {
	UseExecutable("")
	t.Cleanup(func() { UseExecutable("") })
	base := t.TempDir()
	exe := filepath.Join(base, "novadesk.exe")
	if err := os.WriteFile(exe, []byte("MZ"), 0o755); err != nil {
		t.Fatal(err)
	}
	UseExecutable(exe)
	got := PluginsDir()
	want := filepath.Join(Config(), "plugins")
	if runtime.GOOS == "windows" {
		want = filepath.Join(Beside(exe), "plugins")
	}
	if filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("PluginsDir installed = %q, want %q", got, want)
	}
}

func TestPluginsDirSandboxUsesConfigFolder(t *testing.T) {
	UseExecutable("")
	t.Cleanup(func() { UseExecutable("") })
	if os.Getenv(sandboxVar) == "" {
		t.Skip("not in a testenv sandbox")
	}
	want := filepath.Join(Config(), "plugins")
	if got := PluginsDir(); filepath.Clean(got) != filepath.Clean(want) {
		t.Fatalf("PluginsDir sandbox = %q, want %q", got, want)
	}
}
