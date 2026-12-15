package plugin

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/root462/NovaDesk/internal/appdir"
	"github.com/root462/NovaDesk/internal/settings"
)

// DefaultDir is the plugins folder used when Settings.PluginDir is empty:
// plugins/ beside the installation on Windows, else plugins/ in novadesk's
// data folder.
func DefaultDir() string { return appdir.PluginsDir() }

var defaultDirMu sync.Mutex

// defaultDir is DefaultDir, moving plugins from the old default folder
// (plugins/ in novadesk's data folder, where versions before the
// installation-folder default kept them) to the new one once. If the move
// fails, the old folder stays in use.
func defaultDir() string {
	def := DefaultDir()
	old := filepath.Join(settings.Dir(), "plugins")
	if sameDir(old, def) {
		return def
	}
	return carryPlugins(def, old)
}

// carryPlugins moves the plugins folder from old to def when def is empty
// and old holds entries; it returns the folder to use.
func carryPlugins(def, old string) string {
	if hasEntries(def) || !hasEntries(old) {
		return def
	}
	defaultDirMu.Lock()
	defer defaultDirMu.Unlock()
	if hasEntries(def) || !hasEntries(old) {
		return def
	}
	parent := filepath.Dir(def)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return old
	}
	stage, err := os.MkdirTemp(parent, ".plugins-migrating-")
	if err != nil {
		return old
	}
	defer os.RemoveAll(stage)
	if fi, err := os.Stat(old); err == nil {
		_ = os.Chmod(stage, fi.Mode().Perm())
	}
	if err := copyTree(old, stage); err != nil {
		return old
	}
	if fi, err := os.Stat(def); err == nil {
		if !fi.IsDir() {
			_ = os.Remove(def)
		} else if ents, err := os.ReadDir(def); err != nil || len(ents) > 0 {
			return def
		} else if err := os.Remove(def); err != nil {
			return old
		}
	} else if !os.IsNotExist(err) {
		return old
	}
	if err := os.Rename(stage, def); err != nil {
		return old
	}
	_ = os.RemoveAll(old)
	return def
}

func sameDir(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func hasEntries(dir string) bool {
	ents, err := os.ReadDir(dir)
	return err == nil && len(ents) > 0
}

// configuredDir is Settings.PluginDir, expanded and cleaned, or "" when the
// default folder is used.
func configuredDir() string {
	d := strings.TrimSpace(settings.Shared().PluginDir)
	if d == "" {
		return ""
	}
	return expandPluginDir(d)
}

func expandPluginDir(d string) string {
	d = strings.TrimSpace(d)
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		if d == "~" {
			return filepath.Clean(home)
		}
		if strings.HasPrefix(d, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(d, `~\`)) {
			return filepath.Clean(filepath.Join(home, d[2:]))
		}
	}
	return filepath.Clean(d)
}

// ChangeDir moves the installed plugins to target and saves it as
// Settings.PluginDir; "" returns to the default folder. Plugin sign-ins,
// the plugin list and their options stay in novadesk's data folder. A
// plugin host already running is stopped so the next load uses the new
// folder.
func ChangeDir(target string) error {
	cur := settings.Load()
	old := Dir()
	newSetting := strings.TrimSpace(target)
	dest := ""
	if newSetting == "" {
		newSetting = ""
		dest = DefaultDir()
	} else {
		newSetting = expandPluginDir(newSetting)
		if !filepath.IsAbs(newSetting) {
			return fmt.Errorf("plugin folder must be an absolute path, not %q", target)
		}
		dest = newSetting
	}
	dest = filepath.Clean(dest)
	if dest == filepath.Clean(old) {
		if newSetting == cur.PluginDir {
			return nil
		}
		cur.PluginDir = newSetting
		if err := settings.Save(cur); err != nil {
			return err
		}
		Restart()
		return nil
	}
	if within(old, dest) || within(dest, old) {
		return fmt.Errorf("the plugin folder can't be inside the current one or contain it")
	}
	if fi, err := os.Stat(dest); err == nil {
		if !fi.IsDir() {
			return fmt.Errorf("%s is not a folder", dest)
		}
		ents, err := os.ReadDir(dest)
		if err != nil {
			return err
		}
		if len(ents) > 0 {
			return fmt.Errorf("the chosen plugin folder isn't empty")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	if err := moveDirContents(old, dest); err != nil {
		return err
	}
	cur.PluginDir = newSetting
	if err := settings.Save(cur); err != nil {
		_ = moveDirContents(dest, old)
		return err
	}
	Restart()
	return nil
}

// moveDirContents moves every entry of from into to, removing from when done.
func moveDirContents(from, to string) error {
	ents, err := os.ReadDir(from)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range ents {
		src, dst := filepath.Join(from, e.Name()), filepath.Join(to, e.Name())
		if err := os.Rename(src, dst); err == nil {
			continue
		}
		if err := copyTree(src, dst); err != nil {
			return err
		}
		if err := os.RemoveAll(src); err != nil {
			return err
		}
	}
	_ = os.Remove(from)
	return nil
}

// copyTree copies a file, symlink or directory (for moves across disks).
func copyTree(src, dst string) error {
	fi, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		if err := os.Symlink(link, dst); err != nil && !os.IsExist(err) {
			return err
		}
		return nil
	}
	if fi.IsDir() {
		if err := os.MkdirAll(dst, fi.Mode().Perm()); err != nil {
			return err
		}
		ents, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		for _, e := range ents {
			if err := copyTree(filepath.Join(src, e.Name()), filepath.Join(dst, e.Name())); err != nil {
				return err
			}
		}
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, fi.Mode().Perm())
	if err != nil {
		return err
	}
	_, cpErr := io.Copy(out, in)
	closeErr := out.Close()
	if cpErr != nil {
		return cpErr
	}
	return closeErr
}
