package agent

import (
	"path/filepath"
	"testing"

	"github.com/root462/NovaDesk/internal/gateway"
	"github.com/root462/NovaDesk/internal/provider"
)

// provider.ClaudeThroughNovaDesk, which keeps Claude Code's sign-in where the
// user put it while its requests go through the gateway (oreoft on
// Discord), is told by Claude Code's own settings.json: its
// ANTHROPIC_BASE_URL at the gateway, whether Claude Code sends novadesk's key
// or its claude.ai sign-in there; not at Anthropic's or with none.
func TestClaudeThroughNovaDeskReadsItsSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	path := filepath.Join(home, ".claude", "settings.json")

	if provider.ClaudeThroughNovaDesk() {
		t.Fatal("no settings.json, and Claude Code counted routed through novadesk")
	}
	for _, c := range []struct {
		settings string
		want     bool
	}{
		{`{"env": {"ANTHROPIC_BASE_URL": "` + gateway.URL() + `", "ANTHROPIC_AUTH_TOKEN": "` + gateway.Token + `"}}`, true},
		// its claude.ai sign-in kept: the connectors work, and the
		// requests still go through novadesk
		{`{"env": {"ANTHROPIC_BASE_URL": "` + gateway.URL() + `", "ANTHROPIC_AUTH_TOKEN": ""}}`, true},
		{`{"env": {"ANTHROPIC_BASE_URL": "https://api.anthropic.com"}}`, false},
		{`{"model": "opus"}`, false},
	} {
		writeFile(t, path, c.settings)
		if got := provider.ClaudeThroughNovaDesk(); got != c.want {
			t.Errorf("%s: routed through novadesk %v, want %v", c.settings, got, c.want)
		}
	}
}

// provider.ClaudeFolderThroughNovaDesk asks the same of another Claude Code
// config folder's settings.json (a session's own: a carry to claude-novadesk
// is offered only when plain claude there doesn't go through novadesk), not
// of the one novadesk's claude row has.
func TestClaudeFolderThroughNovaDeskReadsThatFolder(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	own, desk := filepath.Join(home, ".claude"), filepath.Join(home, ".claude-novadesk-desktop")
	writeFile(t, filepath.Join(own, "settings.json"), `{"env": {"ANTHROPIC_BASE_URL": "https://api.anthropic.com"}}`)
	writeFile(t, filepath.Join(desk, "settings.json"), `{"env": {"ANTHROPIC_BASE_URL": "`+gateway.URL()+`", "ANTHROPIC_AUTH_TOKEN": "`+gateway.Token+`"}}`)
	if !provider.ClaudeFolderThroughNovaDesk(desk) || provider.ClaudeFolderThroughNovaDesk(own) {
		t.Fatalf("wired folder %v, own folder %v; want true, false",
			provider.ClaudeFolderThroughNovaDesk(desk), provider.ClaudeFolderThroughNovaDesk(own))
	}
	if provider.ClaudeFolderThroughNovaDesk(filepath.Join(home, ".claude-none")) {
		t.Fatal("a folder with no settings.json counted routed through novadesk")
	}
}
