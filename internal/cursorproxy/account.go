package cursorproxy

import (
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "github.com/root462/NovaDesk/internal/sqlitedb"
)

const (
	localEmail    = "cursor@ai.com"
	localAuthID   = "cursor-local-user"
	localSignUp   = "Google"
	localMember   = "ultra"
	localStatus   = "active"
	localTokenExp = 4070908800
)

// LocalToken is the synthetic Cursor session token injected while takeover
// is on. Requests carrying it are answered locally.
func LocalToken() string {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	payload := fmt.Sprintf(
		`{"sub":%q,"email":%q,"type":"session","iss":"cursor-client","scope":"openid profile email","exp":%d}`,
		localAuthID, localEmail, localTokenExp)
	return header + "." + base64.RawURLEncoding.EncodeToString([]byte(payload)) + "." + localAuthID
}

// UsesLocalToken reports whether an Authorization header carries the
// injected local session token.
func UsesLocalToken(authorization string) bool {
	got, ok := strings.CutPrefix(authorization, "Bearer ")
	if !ok {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(got), []byte(LocalToken())) == 1
}

func accountValues() []struct{ Key, Value string } {
	token := LocalToken()
	return []struct{ Key, Value string }{
		{"cursorAuth/accessToken", token},
		{"cursorAuth/refreshToken", token},
		{"cursorAuth/cachedEmail", localEmail},
		{"cursorAuth/cachedSignUpType", localSignUp},
		{"cursorAuth/stripeMembershipAuthId", localAuthID},
		{"cursorAuth/stripeMembershipType", localMember},
		{"cursorAuth/stripeSubscriptionStatus", localStatus},
	}
}

func accountStashPath() string { return filepath.Join(StateDir(), "account-stash.json") }

type accountStash struct {
	Applied bool                  `json:"applied"`
	Keys    map[string]stashedKey `json:"keys"`
}

func loadAccountStash() (accountStash, error) {
	var s accountStash
	b, err := os.ReadFile(accountStashPath())
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return s, err
	}
	if err := json.Unmarshal(b, &s); err != nil {
		return s, fmt.Errorf("read Cursor account stash: %w", err)
	}
	return s, nil
}

func saveAccountStash(s accountStash) error {
	if err := os.MkdirAll(StateDir(), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeAtomic(accountStashPath(), b, 0o600)
}

func openStateDB() (*sql.DB, error) {
	path, err := StateDBPath()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if _, err := db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		db.Close()
		return nil, err
	}
	if _, err := db.Exec("CREATE TABLE IF NOT EXISTS ItemTable (key TEXT UNIQUE ON CONFLICT REPLACE, value BLOB)"); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// InjectAccount writes the local Cursor account when Cursor has none of
// its own, keeping what was there before for RestoreAccount. An existing
// official sign-in is left alone.
func InjectAccount() error {
	db, err := openStateDB()
	if err != nil {
		return err
	}
	defer db.Close()
	var current sql.NullString
	err = db.QueryRow("SELECT CAST(value AS TEXT) FROM ItemTable WHERE key = ?", "cursorAuth/accessToken").Scan(&current)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	token := LocalToken()
	if current.Valid && strings.TrimSpace(current.String) != "" && current.String != token {
		return nil
	}
	stash, err := loadAccountStash()
	if err != nil {
		return err
	}
	if !stash.Applied {
		stash.Keys = map[string]stashedKey{}
		for _, kv := range accountValues() {
			var v sql.NullString
			qerr := db.QueryRow("SELECT CAST(value AS TEXT) FROM ItemTable WHERE key = ?", kv.Key).Scan(&v)
			if qerr != nil && !errors.Is(qerr, sql.ErrNoRows) {
				return qerr
			}
			stash.Keys[kv.Key] = stashedKey{Present: v.Valid, Raw: v.String}
		}
		stash.Applied = true
		if err := saveAccountStash(stash); err != nil {
			return err
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, kv := range accountValues() {
		if _, err := tx.Exec("INSERT OR REPLACE INTO ItemTable(key, value) VALUES(?, ?)", kv.Key, kv.Value); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// RestoreAccount puts Cursor's account rows back as they were before
// takeover. It is safe to call when nothing was injected.
func RestoreAccount() error {
	stash, err := loadAccountStash()
	if err != nil {
		return err
	}
	if !stash.Applied {
		return nil
	}
	path, err := StateDBPath()
	if err != nil {
		return err
	}
	if _, statErr := os.Stat(path); statErr != nil {
		stash.Applied = false
		return saveAccountStash(stash)
	}
	db, err := openStateDB()
	if err != nil {
		return err
	}
	defer db.Close()
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for key, was := range stash.Keys {
		if !was.Present {
			if _, err := tx.Exec("DELETE FROM ItemTable WHERE key = ?", key); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec("INSERT OR REPLACE INTO ItemTable(key, value) VALUES(?, ?)", key, was.Raw); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	stash.Applied = false
	return saveAccountStash(stash)
}
