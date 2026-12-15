package agent

import (
	"context"
	"log"

	_ "github.com/root462/NovaDesk/internal/cursor"
	"github.com/root462/NovaDesk/internal/cursorproxy"
)

// TakeoverConnection connects an app by running a local HTTPS proxy and
// pointing the app's own settings at it (Cursor).
type TakeoverConnection struct {
	// Installed reports whether the app is on this computer.
	Installed func() bool
	// Wired reports whether the proxy runs and the app's settings point at it.
	Wired func() bool
	// Connect starts the proxy and applies the app's settings/account.
	Connect func() error
	// Disconnect restores the app's settings/account and stops the proxy.
	Disconnect func() error
}

// noticeCursorTakeover is shown after connecting Cursor.
var noticeCursorTakeover = newNotice("{agent}'s local proxy is on — quit and reopen {agent} to use novadesk's models.")

func cursorTakeover() *TakeoverConnection {
	m := cursorproxy.Default()
	return &TakeoverConnection{
		Installed:  func() bool { return cursorproxy.Installed() || cursorEditorInstalled() },
		Wired:      m.Wired,
		Connect:    m.Enable,
		Disconnect: m.Disable,
	}
}

func cursorTakeoverNotice() string {
	return noticeCursorTakeover.say("agent", "Cursor")
}

// KeepCursorTakeover starts the proxy again when takeover was on before
// this process started, while the gateway is served; when serving stops it
// puts Cursor back for the time novadesk isn't running.
func KeepCursorTakeover(ctx context.Context) {
	if err := cursorproxy.Default().Resume(); err != nil {
		log.Printf("cursor takeover: %v", err)
	}
	<-ctx.Done()
	if cursorproxy.Default().Wired() {
		SuspendCursorTakeover()
	}
}

// SuspendCursorTakeover restores Cursor while novadesk quits, keeping the
// takeover enabled so the next start connects it again.
func SuspendCursorTakeover() {
	if err := cursorproxy.Default().Suspend(); err != nil {
		log.Printf("cursor takeover suspend: %v", err)
	}
}
