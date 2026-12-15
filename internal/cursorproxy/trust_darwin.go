//go:build darwin

package cursorproxy

import (
	"crypto/x509"
	"errors"
	"os"
	"path/filepath"
	"strings"
)

func loginKeychain() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	k := filepath.Join(home, "Library", "Keychains", "login.keychain-db")
	if _, err := os.Stat(k); err != nil {
		return ""
	}
	return k
}

func trustArgs(file string) []string {
	args := []string{"add-trusted-cert", "-r", "trustRoot", "-p", "ssl"}
	if k := loginKeychain(); k != "" {
		args = append(args, "-k", k)
	}
	return append(args, file)
}

func platformInstallCommand(file string) string {
	if k := loginKeychain(); k != "" {
		return `security add-trusted-cert -r trustRoot -p ssl -k "` + k + `" "` + file + `"`
	}
	return `sudo security add-trusted-cert -d -r trustRoot -p ssl -k /Library/Keychains/System.keychain "` + file + `"`
}

// platformTrust trusts the CA in the login keychain for SSL alone; macOS
// asks for the user's password in its own dialog.
func platformTrust(file string, _ *x509.Certificate) error {
	out, err := trustRun("security", trustArgs(file)...)
	if err == nil {
		return nil
	}
	msg := strings.TrimSpace(string(out))
	low := strings.ToLower(msg)
	if strings.Contains(low, "canceled by the user") || strings.Contains(low, "cancelled by the user") {
		return ErrTrustCanceled
	}
	if strings.Contains(low, "no user interaction was possible") {
		return errors.New("macOS can't ask for your password in this session: run this in Terminal on the Mac itself: " + platformInstallCommand(file))
	}
	if msg != "" {
		return errors.New(msg)
	}
	return err
}
