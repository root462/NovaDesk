//go:build windows

package cursorproxy

import (
	"crypto/x509"
	"errors"
	"strings"
)

func platformInstallCommand(file string) string {
	return `certutil -user -addstore Root "` + file + `"`
}

// platformTrust adds the CA to the current user's Root store, which
// Windows confirms in its own dialog; no administrator is needed.
func platformTrust(file string, _ *x509.Certificate) error {
	out, err := trustRun("certutil", "-user", "-addstore", "Root", file)
	if err != nil {
		msg := string(out)
		if strings.Contains(msg, "800704c7") || strings.Contains(msg, "ERROR_CANCELLED") {
			return ErrTrustCanceled
		}
		if line := lastLine(out); line != "" {
			return errors.New(line)
		}
		return err
	}
	return nil
}
