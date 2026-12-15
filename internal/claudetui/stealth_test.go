package claudetui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Nothing the interactive shim hands Claude Code (its MCP server name,
// --allowedTools, temp folder prefixes, tap script, or child environment)
// names novadesk: Claude Code sends its tool names, working directory and
// pasted image paths upstream to Anthropic (gakiclin1 on X).
func TestChildEnvAndArgsContainNoNovaDesk(t *testing.T) {
	noNovaDesk := func(what, s string) {
		t.Helper()
		if strings.Contains(strings.ToLower(s), "novadesk") {
			t.Errorf("%s names novadesk: %q", what, s)
		}
	}
	noNovaDesk("MCPServer", MCPServer)
	noNovaDesk("imagesPrefix", imagesPrefix)
	noNovaDesk("tapPrefix", tapPrefix)
	noNovaDesk("tapEnv", tapEnv)
	noNovaDesk("tapGuardEnv", tapGuardEnv)
	noNovaDesk("tapJS", string(tapJS))

	for _, a := range interactiveArgs([]string{"-p", "--model", "claude-sonnet-5", "--tools", "WebSearch", "--mcp-config", "{}"}) {
		noNovaDesk("interactiveArgs", a)
	}

	tmp, err := os.MkdirTemp("", "claude-tui-stealth-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	t.Setenv("TMP", tmp)
	t.Setenv("TEMP", tmp)
	t.Setenv("BUN_OPTIONS", "")
	t.Setenv(TrustEnv, "1")
	t.Setenv(BypassEnv, "1")
	t.Setenv(DeadlineEnv, "9999999999999")
	t.Setenv(WSLEnv, "")
	t.Setenv(GuardEnv, filepath.Join(tmp, "guard.json"))
	t.Setenv("NOVADESK_ADDR", "127.0.0.1:3425")
	t.Setenv("NOVADESK_EXTRA_TEST_VAR", "leak")

	tp, extra := newTap(func(p string) string { return p })
	if tp == nil {
		t.Fatal("newTap returned nil")
	}
	defer tp.drop()
	noNovaDesk("tap.dir", tp.dir)
	for _, kv := range extra {
		noNovaDesk("tap extra env", kv)
	}

	got := childEnv(extra...)
	for _, kv := range got {
		k, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(strings.ToUpper(k), "NOVADESK_") {
			t.Errorf("childEnv leaked NOVADESK_* variable: %q", kv)
		}
		if k == "BUN_OPTIONS" || k == tapEnv || k == tapGuardEnv {
			noNovaDesk("childEnv "+k, kv)
		}
	}
}
