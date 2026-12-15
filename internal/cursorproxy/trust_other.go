//go:build !windows && !darwin && !linux

package cursorproxy

import (
	"crypto/x509"
	"errors"
)

func platformInstallCommand(string) string { return "" }

func platformTrust(file string, _ *x509.Certificate) error {
	return errors.New("add " + file + " to this system's trusted certificates, then connect again")
}
