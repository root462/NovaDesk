package cursorproxy

import (
	"crypto/x509"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/root462/NovaDesk/internal/testenv"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func trustInTest(t *testing.T, fn func() bool) {
	t.Helper()
	old := trustProbe
	trustProbe = func(*CA) bool { return fn() }
	t.Cleanup(func() { trustProbe = old })
}

func setCursorHome(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(dir, ".config"))
	t.Setenv("APPDATA", filepath.Join(dir, "AppData", "Roaming"))
	t.Setenv("LOCALAPPDATA", filepath.Join(dir, "AppData", "Local"))
}

func TestCAGenerateLoadAndStates(t *testing.T) {
	trusted := true
	trustInTest(t, func() bool { return trusted })
	ca := NewCA(t.TempDir())
	if st, _ := ca.State(); st != CAMissing {
		t.Fatalf("before Initialize: %v, want missing", st)
	}
	if err := ca.Initialize(); err != nil {
		t.Fatal(err)
	}
	cert, key, err := ca.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !cert.IsCA || key == nil {
		t.Fatalf("loaded CA incomplete")
	}
	if st, _ := ca.State(); st != CAReady {
		t.Fatalf("trusted: %v, want ready", st)
	}
	trusted = false
	if st, _ := ca.State(); st != CAUntrusted {
		t.Fatalf("untrusted: %v, want untrusted", st)
	}
	leaf, err := ca.leaf("api2.cursor.sh")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert)
	if _, err := leaf.Leaf.Verify(x509.VerifyOptions{DNSName: "api2.cursor.sh", Roots: roots}); err != nil {
		t.Fatalf("leaf doesn't verify under the CA: %v", err)
	}
	if len(leaf.Certificate) != 2 {
		t.Fatalf("leaf chain length %d", len(leaf.Certificate))
	}
	if os.PathSeparator == '/' {
		info, err := os.Stat(ca.KeyFile())
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Errorf("CA key mode %v is readable by others", info.Mode().Perm())
		}
	}
	os.WriteFile(ca.KeyFile(), []byte("not a key"), 0o600)
	ca2 := NewCA(ca.dir)
	if st, _ := ca2.State(); st != CAInvalid {
		t.Fatalf("corrupt key: %v, want invalid", st)
	}
	if err := ca2.Initialize(); err == nil {
		t.Fatal("Initialize replaced an invalid CA")
	}
}

func TestSettingsTakeoverAndRestorePreservesJSONC(t *testing.T) {
	setCursorHome(t, t.TempDir())
	path, err := SettingsPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	orig := "{\n  // keep this comment\n  \"editor.fontSize\": 14,\n  \"http.proxy\": \"http://old:1\",\n  \"http.noProxy\": \"localhost\",\n  \"cursor.general.disableHttp2\": false,\n}\n"
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	proxyURL := "http://127.0.0.1:4567"
	if err := ApplySettings(proxyURL); err != nil {
		t.Fatal(err)
	}
	if !SettingsMatch(proxyURL) {
		t.Fatal("settings don't match after ApplySettings")
	}
	if SettingsMatch("http://127.0.0.1:9999") {
		t.Fatal("another proxy URL matched")
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "// keep this comment") {
		t.Fatal("ApplySettings dropped the comment")
	}
	if err := RestoreSettings(); err != nil {
		t.Fatal(err)
	}
	raw, _ = os.ReadFile(path)
	text := string(raw)
	for _, want := range []string{"// keep this comment", `"http.proxy": "http://old:1"`, `"http.noProxy": "localhost"`, `"cursor.general.disableHttp2": false`, `"editor.fontSize": 14`} {
		if !strings.Contains(text, want) {
			t.Errorf("restored settings lack %s:\n%s", want, text)
		}
	}
	for _, gone := range []string{"http.experimental.systemCertificatesV2", "http.proxySupport", "http.proxyKerberosServicePrincipal"} {
		if strings.Contains(text, gone) {
			t.Errorf("restored settings still hold %s:\n%s", gone, text)
		}
	}
}

func TestSettingsAppliedWhenFileMissingAndRestored(t *testing.T) {
	setCursorHome(t, t.TempDir())
	path, _ := SettingsPath()
	if err := ApplySettings("http://127.0.0.1:1111"); err != nil {
		t.Fatal(err)
	}
	if !SettingsMatch("http://127.0.0.1:1111") {
		t.Fatal("new settings file doesn't match")
	}
	if err := RestoreSettings(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a settings file existed before takeover but is left after restore: %v", err)
	}
}

func TestAccountInjectRestoreAndOfficialSignIn(t *testing.T) {
	setCursorHome(t, t.TempDir())
	trustInTest(t, func() bool { return true })
	if UsesLocalToken(LocalToken()) || !UsesLocalToken("Bearer "+LocalToken()) {
		t.Fatal("local token recognition is wrong")
	}
	if err := InjectAccount(); err != nil {
		t.Fatal(err)
	}
	db, err := openStateDB()
	if err != nil {
		t.Fatal(err)
	}
	var tok string
	if err := db.QueryRow("SELECT CAST(value AS TEXT) FROM ItemTable WHERE key='cursorAuth/accessToken'").Scan(&tok); err != nil {
		t.Fatal(err)
	}
	if tok != LocalToken() {
		t.Fatalf("injected token %q", tok)
	}
	// reinjection repairs a damaged local membership cache
	db.Exec("UPDATE ItemTable SET value='free' WHERE key='cursorAuth/stripeMembershipType'")
	db.Exec("DELETE FROM ItemTable WHERE key='cursorAuth/stripeMembershipAuthId'")
	db.Close()
	if err := InjectAccount(); err != nil {
		t.Fatal(err)
	}
	db, _ = openStateDB()
	var membership string
	if err := db.QueryRow("SELECT CAST(value AS TEXT) FROM ItemTable WHERE key='cursorAuth/stripeMembershipType'").Scan(&membership); err != nil || membership != "ultra" {
		t.Fatalf("membership %q err %v", membership, err)
	}
	db.Close()
	if err := RestoreAccount(); err != nil {
		t.Fatal(err)
	}
	db, _ = openStateDB()
	var count int
	db.QueryRow("SELECT COUNT(*) FROM ItemTable").Scan(&count)
	db.Close()
	if count != 0 {
		t.Fatalf("%d account rows left after restore", count)
	}
	// an official sign-in is left alone
	db, _ = openStateDB()
	db.Exec("INSERT OR REPLACE INTO ItemTable(key,value) VALUES('cursorAuth/accessToken','official-token')")
	db.Close()
	if err := InjectAccount(); err != nil {
		t.Fatal(err)
	}
	db, _ = openStateDB()
	db.QueryRow("SELECT CAST(value AS TEXT) FROM ItemTable WHERE key='cursorAuth/accessToken'").Scan(&tok)
	db.Close()
	if tok != "official-token" {
		t.Fatalf("official token was overwritten: %q", tok)
	}
}
