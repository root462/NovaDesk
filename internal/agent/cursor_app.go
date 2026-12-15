package agent

import (
	"path/filepath"
	"runtime"
	"strings"

	"github.com/root462/NovaDesk/internal/proc"
)

// cursorEditorInstalled reports whether the Cursor editor is installed on
// this computer even when its user data folder isn't where this process
// looks: an isolated profile (the preview, a test) moves APPDATA and home
// aside, while the editor itself stays in Windows' installed programs list
// or its install folder, macOS's Applications, or Linux's package folder.
func cursorEditorInstalled() bool {
	switch runtime.GOOS {
	case "windows":
		for _, p := range windowsPrograms() {
			if !cursorEditorProgram(p.Name) {
				continue
			}
			dir := p.dir()
			if dir == "" {
				continue
			}
			if isFile(filepath.Join(dir, "Cursor.exe")) || isFile(filepath.Join(dir, "cursor.exe")) {
				return true
			}
		}
		for _, base := range appFolders() {
			for _, name := range []string{"Cursor", "cursor"} {
				if isFile(filepath.Join(base, name, "Cursor.exe")) || isFile(filepath.Join(base, name, "cursor.exe")) {
					return true
				}
			}
		}
	case "darwin":
		for _, dir := range appFolders() {
			if isDir(filepath.Join(dir, "Cursor.app")) {
				return true
			}
		}
	case "linux":
		for _, dir := range proc.SystemDirs("/usr/share/cursor", "/opt/Cursor", "/opt/cursor") {
			if isFile(filepath.Join(dir, "cursor")) || isFile(filepath.Join(dir, "Cursor")) {
				return true
			}
		}
	}
	return false
}

// cursorEditorProgram says a Windows installed-programs entry named name is
// the Cursor editor itself, not a companion: "Cursor", "Cursor (User)",
// "Cursor (User) 0.48.3" or "Cursor 0.48.3", and not "Cursor BYOK" or
// "Cursor Private Inference", whose installers have their own names.
func cursorEditorProgram(name string) bool {
	s := strings.ToLower(strings.TrimSpace(name))
	after, ok := strings.CutPrefix(s, "cursor")
	if !ok {
		return false
	}
	if after != "" && after[0] != ' ' && after[0] != '\t' && after[0] != '(' {
		return false
	}
	s = strings.TrimSpace(after)
	if strings.HasPrefix(s, "(") {
		end := strings.IndexByte(s, ')')
		if end < 0 {
			return false
		}
		kind := strings.TrimSpace(s[1:end])
		if kind != "user" && kind != "machine" && kind != "all users" {
			return false
		}
		s = s[end+1:]
	}
	s = strings.TrimSpace(s)
	if s == "" {
		return true
	}
	for _, suffix := range []string{"(user)", "(machine)", "(all users)"} {
		if rest, ok := strings.CutSuffix(s, suffix); ok {
			s = strings.TrimSpace(rest)
			break
		}
	}
	if s == "" {
		return true
	}
	return s[0] >= '0' && s[0] <= '9'
}
