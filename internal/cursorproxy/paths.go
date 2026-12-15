package cursorproxy

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"

	"github.com/root462/NovaDesk/internal/settings"
)

// StateDir holds NovaDesk's own Cursor takeover state: the stash of what
// Cursor's settings and account looked like before takeover, and the port.
func StateDir() string { return filepath.Join(settings.Dir(), "cursor-takeover") }

func cursorUserDir() (string, error) {
	switch runtime.GOOS {
	case "windows":
		base := os.Getenv("APPDATA")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, "AppData", "Roaming")
		}
		return filepath.Join(base, "Cursor", "User"), nil
	case "darwin":
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "Cursor", "User"), nil
	case "linux":
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			home, err := os.UserHomeDir()
			if err != nil {
				return "", err
			}
			base = filepath.Join(home, ".config")
		}
		return filepath.Join(base, "Cursor", "User"), nil
	default:
		return "", fmt.Errorf("Cursor takeover is unsupported on %s", runtime.GOOS)
	}
}

// SettingsPath is Cursor's User/settings.json.
func SettingsPath() (string, error) {
	dir, err := cursorUserDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "settings.json"), nil
}

// StateDBPath is Cursor's User/globalStorage/state.vscdb.
func StateDBPath() (string, error) {
	dir, err := cursorUserDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "globalStorage", "state.vscdb"), nil
}

// Installed reports whether the Cursor app appears to be installed on this
// computer: its user data folder or its settings file exists.
func Installed() bool {
	dir, err := cursorUserDir()
	if err != nil {
		return false
	}
	info, err := os.Stat(dir)
	if err == nil && info.IsDir() {
		return true
	}
	if _, err := os.Stat(filepath.Join(dir, "..")); err == nil {
		return true
	}
	return false
}

var errNoUserDir = errors.New("Cursor's user data folder cannot be found")
