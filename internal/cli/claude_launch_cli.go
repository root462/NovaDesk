package cli

import (
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/root462/NovaDesk/internal/agent"
	"github.com/root462/NovaDesk/internal/claudecode"
	"github.com/root462/NovaDesk/internal/gateway"
	"github.com/root462/NovaDesk/internal/plugin"
	"github.com/root462/NovaDesk/internal/proc"
	"github.com/root462/NovaDesk/internal/update"
)

// `novadesk claude run [args…]` is claude-novadesk (baranwang on X): Claude
// Code through novadesk, while a plain `claude` stays on the user's own
// account. claude starts with --settings and novadesk's launch file
// (agent/claude_launch.go), so ~/.claude/settings.json isn't switched;
// every argument is claude's, --help too. `novadesk claude launcher` puts
// the claude-novadesk command beside the novadesk one on the PATH.

const claudeRunUsage = `novadesk claude run [args…]      start Claude Code through novadesk
novadesk claude launcher [add|remove]
                               the claude-novadesk command, which runs this

claude starts with --settings and a settings file novadesk keeps for it, wired
to novadesk's gateway, key and models; your own ~/.claude/settings.json and a
plain claude stay as they are. Every argument after run is claude's.
`

// claudeLauncherName is the command a terminal runs for claude-novadesk.
const claudeLauncherName = "claude-novadesk"

// claudeLaunchCmd is `novadesk claude run|launcher …`; ok false for
// another form.
func claudeLaunchCmd(args []string) (ok bool, err error) {
	if len(args) < 2 || args[0] != "claude" && args[0] != "claude-code" && args[0] != "cc" {
		return false, nil
	}
	switch args[1] {
	case "run":
		return true, claudeRun(args[2:])
	case "launcher":
		rest := args[2:]
		if len(rest) > 0 && slices.Contains([]string{"-h", "--help", "help"}, rest[0]) {
			fmt.Print(claudeRunUsage)
			return true, nil
		}
		return true, claudeLauncher(rest)
	}
	return false, nil
}

// claudeRunExec runs claude (claude_run_*.go) and waits for it; tests set it.
var claudeRunExec = claudeRunOS

// claudeFind is the Claude Code to start; tests set it.
var claudeFind = claudecode.Find

// claudeGatewayUp says whether novadesk's gateway answers; tests set it.
var claudeGatewayUp = gateway.Running

// claudeLetGo hands claude the terminal (its Ctrl+C, its exit) and ends
// what novadesk started (probes, plugin hosts), so nothing of novadesk's runs
// beside a session for its hours; tests set it, since a host ended stays
// ended in the process.
var claudeLetGo = func() {
	leaveSignals()
	proc.EndProbes()
	plugin.EndHosts()
}

func claudeRun(args []string) error {
	bin := claudeFind()
	if bin == "" {
		if claudecode.DownloadOff() {
			return errors.New("Claude Code isn't installed: " + claudecode.Hint())
		}
		return errors.New("Claude Code isn't installed: install it from https://claude.com/claude-code, " + claudecode.InstallHint)
	}
	if self, err := os.Executable(); err == nil && sameProgram(self, bin) {
		return errors.New("the claude on your PATH is novadesk itself; install Claude Code")
	}
	home, _ := os.UserHomeDir()
	plugin.ServePages(false)
	startUp()
	path, err := agent.ClaudeLaunch(home)
	if err != nil {
		return fmt.Errorf("writing claude-novadesk's settings: %w", err)
	}
	if !claudeGatewayUp() {
		fmt.Fprintln(os.Stderr, "novadesk: the gateway isn't running, so Claude Code's requests will fail: open novadesk, or run `novadesk serve`")
	}
	mark := agent.ClaudeLaunchBefore(home)
	claudeLetGo()
	runErr := claudeRunExec(bin, append([]string{"--settings", path}, args...), os.Environ())
	if err := agent.ClaudeLaunchAfter(home, mark); err != nil {
		fmt.Fprintln(os.Stderr, "novadesk: putting your settings.json's model back:", err)
	}
	return runErr
}

func claudeLauncher(args []string) error {
	what := "status"
	if len(args) > 0 {
		what = args[0]
	}
	if len(args) > 1 {
		return fmt.Errorf("novadesk claude launcher takes one word, not %q", args[1])
	}
	switch what {
	case "status":
		if p := update.Launcher(claudeLauncherName); p != "" {
			fmt.Println(p)
			return nil
		}
		fmt.Println("claude-novadesk isn't on your PATH: run `novadesk claude launcher add`")
		return nil
	case "add":
		p, err := update.AddLauncher(claudeLauncherName, "claude", "run")
		if err != nil {
			return err
		}
		fmt.Println("claude-novadesk:", p)
		return nil
	case "remove":
		p, err := update.RemoveLauncher(claudeLauncherName)
		if err != nil {
			return err
		}
		if p != "" {
			fmt.Println("removed", p)
		}
		return nil
	}
	return fmt.Errorf("novadesk claude launcher: add, remove or nothing, not %q", what)
}
