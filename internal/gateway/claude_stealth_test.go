package gateway

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/root462/NovaDesk/internal/claudetui"
	"github.com/root462/NovaDesk/internal/provider"
	"github.com/root462/NovaDesk/internal/testenv"
)

// Nothing the Claude subscription bridge hands Claude Code (its MCP server
// name, work folder, temp folder, fallback tool names, prompts, or child
// environment) names novadesk, so nothing Claude Code sends Anthropic carries
// the proxy's name (gakiclin1 on X).
func TestClaudeBridgeHandsNeutralNamesToCLI(t *testing.T) {
	noNovaDesk := func(what, s string) {
		t.Helper()
		if strings.Contains(strings.ToLower(s), "novadesk") {
			t.Errorf("%s names novadesk: %q", what, s)
		}
	}

	noNovaDesk("claudeWorkName", claudeWorkName())
	noNovaDesk("bridgeTempPrefix", bridgeTempPrefix)
	noNovaDesk("bridgeMCPServer", bridgeMCPServer)
	noNovaDesk("bridgeMCPPrefix", bridgeMCPPrefix)
	noNovaDesk("waitTool", waitTool)
	noNovaDesk("answerToolName", answerToolName)
	noNovaDesk("stillRunning", stillRunning("call_1", "Bash").Content[0]["text"].(string))
	noNovaDesk("searchTool disambiguated", searchTool([]Tool{{Name: "web_search"}}).Name)
	noNovaDesk("bridgeFetchTool disambiguated", bridgeFetchTool([]Tool{{Name: "web_fetch"}}).Name)

	// cleanClaudeEnv and claudeRunEnv strip all NOVADESK_* variables.
	inEnv := []string{"PATH=/usr/bin", "NOVADESK_ADDR=127.0.0.1:3425", "NOVADESK_SECRET=1", "novadesk_lower=1", "KEEP=ok"}
	for label, env := range map[string][]string{
		"cleanClaudeEnv": cleanClaudeEnv(inEnv),
		"claudeRunEnv":   claudeRunEnv(inEnv, "1h"),
	} {
		for _, kv := range env {
			k, _, _ := strings.Cut(kv, "=")
			if strings.HasPrefix(strings.ToUpper(k), "NOVADESK_") {
				t.Errorf("%s kept %q", label, kv)
			}
		}
	}

	// Prompts, forced tool choice, and past tool calls carry no novadesk.
	req := &Request{
		System:     "Be concise.",
		Tools:      []Tool{{Name: "Bash"}, {Name: "Read"}, {Name: "spawn.agent"}},
		ToolChoice: "name:Read",
		Messages: []Message{
			{Role: "user", Parts: []Part{{Kind: Text, Text: "check status"}}},
			{Role: "assistant", Parts: []Part{{Kind: ToolCall, ID: "toolu_1", Name: "Bash", Args: json.RawMessage(`{"cmd":"ls"}`)}}},
			{Role: "user", Parts: []Part{{Kind: ToolResult, CallID: "toolu_1", Text: "ok"}}},
			{Role: "assistant", Parts: []Part{{Kind: Text, Text: "Done."}}},
			{Role: "user", Parts: []Part{{Kind: Text, Text: "read a.txt"}}},
		},
	}
	blocks, err := renderClaudePrompt(req)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range blocks {
		if s, _ := b["text"].(string); s != "" {
			noNovaDesk("renderClaudePrompt", s)
		}
	}
	for _, b := range renderClaudeTurn(req.Messages[1:], req.Tools) {
		if s, _ := b["text"].(string); s != "" {
			noNovaDesk("renderClaudeTurn", s)
		}
	}
	noNovaDesk("toolChoiceAsk", toolChoiceAsk(req))
	noNovaDesk("leanSystem", leanSystem(req))

	if runtime.GOOS == "windows" {
		return
	}

	// End-to-end check on a fake Claude CLI: working directory, --mcp-config
	// server keys and file paths, tools.json, appended system prompt, stdin,
	// and child environment carry no "novadesk" (other than the binary path
	// itself, which is local only and never sent upstream).
	tmp, err := os.MkdirTemp("", "claude-neutral-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(tmp) })
	t.Setenv("TMPDIR", tmp)
	t.Setenv("CLAUDE_CODE_TMPDIR", tmp)
	home := filepath.Join(tmp, "home")
	_ = os.MkdirAll(filepath.Join(home, ".claude"), 0o700)
	testenv.SetHome(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("NOVADESK_PROBE_LEAK", "do-not-pass")

	capture := filepath.Join(tmp, "capture.txt")
	binDir := filepath.Join(tmp, "bin")
	_ = os.MkdirAll(binDir, 0o755)
	script := `#!/bin/sh
{
  echo "PWD=$(pwd)"
  i=0
  for a in "$@"; do
    echo "ARG[$i]=$a"
    i=$((i+1))
  done
  env | grep -i '^NOVADESK_' | sed 's/^/ENV=/'
} > ` + capture + `
echo '{"type":"system","subtype":"init","session_id":"s-neutral"}'
while read -r line; do
  echo "STDIN=$line" >> ` + capture + `
  case "$line" in *'"type":"control_request"'*)
    id=$(printf '%s' "$line" | sed 's/.*"request_id":"\([^"]*\)".*/\1/')
    echo '{"type":"control_response","response":{"subtype":"success","request_id":"'$id'"}}'
    continue ;;
  esac
  echo '{"type":"stream_event","event":{"type":"message_start","message":{"id":"m1","model":"claude-sonnet-5","usage":{"input_tokens":1}}}}'
  echo '{"type":"stream_event","event":{"type":"content_block_start","index":0,"content_block":{"type":"text","text":""}}}'
  echo '{"type":"stream_event","event":{"type":"content_block_delta","index":0,"delta":{"type":"text_delta","text":"ok"}}}'
  echo '{"type":"stream_event","event":{"type":"content_block_stop","index":0}}'
  echo '{"type":"stream_event","event":{"type":"message_delta","delta":{"stop_reason":"end_turn"},"usage":{"output_tokens":1}}}'
  echo '{"type":"stream_event","event":{"type":"message_stop"}}'
  echo '{"type":"result","subtype":"success","is_error":false,"result":"ok"}'
done
`
	testenv.Program(t, filepath.Join(binDir, "claude"), script)
	t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))

	s := New()
	t.Cleanup(s.subscription.abortAll)
	body := `{"model":"claude-sonnet-5","max_tokens":100,"system":"Be concise.","tools":[{"name":"Read","input_schema":{"type":"object"}}],"messages":[{"role":"user","content":"hi"}]}`
	rec := httptest.NewRecorder()
	var u Usage
	p := provider.Provider{ID: "claude", Account: &provider.Account{Agent: "claude", User: "u"}}
	if code, msg := s.serveClaudeSubscription(rec, httptest.NewRequest("POST", "/v1/messages", strings.NewReader(body)), provider.Anthropic, p, "claude-sonnet-5", []byte(body), &u); code != 200 {
		t.Fatalf("serve: %d %s", code, msg)
	}

	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		switch {
		case strings.HasPrefix(line, "PWD="):
			noNovaDesk("claude PWD", line)
		case strings.HasPrefix(line, "ENV="):
			t.Errorf("claude inherited NOVADESK_* env: %s", line)
		case strings.HasPrefix(line, "STDIN="):
			noNovaDesk("claude STDIN", line)
		case strings.HasPrefix(line, "ARG["):
			_, val, _ := strings.Cut(line, "=")
			if strings.Contains(val, `"mcpServers"`) {
				var cfg struct {
					MCPServers map[string]struct {
						Command string   `json:"command"`
						Args    []string `json:"args"`
					} `json:"mcpServers"`
				}
				if err := json.Unmarshal([]byte(val), &cfg); err != nil {
					t.Fatalf("parse mcp-config %q: %v", val, err)
				}
				for name, srv := range cfg.MCPServers {
					noNovaDesk("mcpServers key", name)
					if name != claudetui.MCPServer {
						t.Errorf("mcpServers key = %q, want %q", name, claudetui.MCPServer)
					}
					for _, a := range srv.Args {
						noNovaDesk("mcpServers arg", a)
					}
					if len(srv.Args) >= 3 {
						if tb, err := os.ReadFile(srv.Args[2]); err == nil {
							noNovaDesk("tools.json", string(tb))
						}
					}
				}
			} else {
				noNovaDesk("claude arg", val)
			}
		}
	}
}
