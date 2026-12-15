package cursorproxy

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/root462/NovaDesk/internal/edit"
)

// proxyKeys are the Cursor settings takeover writes.
var proxyKeys = []string{
	"http.proxy",
	"http.proxyKerberosServicePrincipal",
	"http.proxySupport",
	"cursor.general.disableHttp2",
	"http.experimental.systemCertificatesV2",
}

const noProxyKey = "http.noProxy"

// escKey escapes dots so edit's JSON path names one flat settings key, as
// VS Code and Cursor write "http.proxy".
func escKey(key string) string { return strings.ReplaceAll(key, ".", `\.`) }

type stashedKey struct {
	Present bool   `json:"present"`
	Raw     string `json:"raw,omitempty"`
}

type settingsStash struct {
	Applied bool                  `json:"applied"`
	Existed bool                  `json:"existed"`
	Keys    map[string]stashedKey `json:"keys"`
}

func settingsStashPath() string { return filepath.Join(StateDir(), "settings-stash.json") }

func loadSettingsStash() (settingsStash, error) {
	var s settingsStash
	b, err := os.ReadFile(settingsStashPath())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("read Cursor settings stash: %w", err)
	}
	return s, nil
}

func saveSettingsStash(s settingsStash) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(settingsStashPath(), b, 0o600)
}

func managedSettingsKeys() []string {
	return append(append([]string(nil), proxyKeys...), noProxyKey)
}

// ApplySettings points Cursor's proxy at proxyURL, keeping what the keys
// held before takeover for RestoreSettings. Comments and formatting in the
// file are left as they are.
func ApplySettings(proxyURL string) error {
	path, err := SettingsPath()
	if err != nil {
		return err
	}
	stash, err := loadSettingsStash()
	if err != nil {
		return err
	}
	if !stash.Applied {
		_, statErr := os.Stat(path)
		stash.Existed = statErr == nil
		stash.Keys = map[string]stashedKey{}
		for _, key := range managedSettingsKeys() {
			raw, ok := edit.GetJSONRaw(path, escKey(key))
			stash.Keys[key] = stashedKey{Present: ok, Raw: raw}
		}
		stash.Applied = true
		if err := saveSettingsStash(stash); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	kvs := []edit.KV{
		{Path: escKey("http.proxy"), Value: proxyURL},
		{Path: escKey("http.proxyKerberosServicePrincipal"), Value: proxyURL},
		{Path: escKey("http.proxySupport"), Value: "on"},
		{Path: escKey("cursor.general.disableHttp2"), Value: true},
		{Path: escKey("http.experimental.systemCertificatesV2"), Value: true},
	}
	if err := edit.SetJSON(path, kvs...); err != nil {
		return err
	}
	return edit.DelJSON(path, escKey(noProxyKey))
}

// SettingsMatch reports whether Cursor's settings point at proxyURL with
// NovaDesk's other proxy keys.
func SettingsMatch(proxyURL string) bool {
	path, err := SettingsPath()
	if err != nil || proxyURL == "" {
		return false
	}
	on, ok := edit.GetJSON(path, escKey("http.proxySupport"))
	if !ok || on != "on" {
		return false
	}
	got, ok := edit.GetJSON(path, escKey("http.proxy"))
	if !ok || got != proxyURL {
		return false
	}
	principal, ok := edit.GetJSON(path, escKey("http.proxyKerberosServicePrincipal"))
	if !ok || principal != proxyURL {
		return false
	}
	for _, key := range []string{"cursor.general.disableHttp2", "http.experimental.systemCertificatesV2"} {
		v, ok := edit.GetJSON(path, escKey(key))
		if !ok || v != "true" {
			return false
		}
	}
	return !edit.HasJSON(path, escKey(noProxyKey))
}

// RestoreSettings puts back the keys as they were before takeover, and
// forgets the stash. It is safe to call when nothing was taken over.
func RestoreSettings() error {
	stash, err := loadSettingsStash()
	if err != nil {
		return err
	}
	if !stash.Applied {
		return nil
	}
	path, err := SettingsPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); statErr == nil {
		for _, key := range managedSettingsKeys() {
			was, ok := stash.Keys[key]
			if !ok || !was.Present {
				if err := edit.DelJSON(path, escKey(key)); err != nil && !errors.Is(err, os.ErrNotExist) {
					return err
				}
				continue
			}
			if err := edit.SetJSON(path, edit.KV{Path: escKey(key), Value: json.RawMessage(was.Raw)}); err != nil {
				return err
			}
		}
		if !stash.Existed {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	stash.Applied = false
	return saveSettingsStash(stash)
}
