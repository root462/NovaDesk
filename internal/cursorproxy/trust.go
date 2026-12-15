package cursorproxy

import (
	"context"
	"crypto/x509"
	"errors"
	"strings"
	"time"

	"github.com/root462/NovaDesk/internal/proc"
)

// ErrTrustCanceled is the system's consent dialog dismissed.
var ErrTrustCanceled = errors.New("certificate trust was canceled")

// trusted reports whether this computer's verifier accepts a leaf signed by
// the CA. A test replaces trustProbe so no real trust store is touched.
var trustProbe = func(c *CA) bool {
	leaf, err := c.leaf("api2.cursor.sh")
	if err != nil || leaf.Leaf == nil {
		return false
	}
	_, err = leaf.Leaf.Verify(x509.VerifyOptions{DNSName: "api2.cursor.sh"})
	return err == nil
}

// trusted is trustedProbe's answer for c.
func trusted(c *CA) bool { return trustProbe(c) }

// trustRun runs a system trust tool; a test stands in for it. macOS may
// wait for a password dialog, so it is bounded like the gateway's.
var trustRun = func(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	return proc.CommandContext(ctx, name, args...).CombinedOutput()
}

func installCommand(file string) string { return platformInstallCommand(file) }

// installTrust adds the CA to the system trust store; a test stands in for
// it so no real trust store is touched.
var installTrust = func(file string, ca *x509.Certificate) error {
	return platformTrust(file, ca)
}

func trustCA(file string, ca *x509.Certificate) error {
	return installTrust(file, ca)
}

func trustCommandErr(file string) error {
	cmd := installCommand(file)
	return errors.New("Cursor needs this computer to trust NovaDesk's local certificate first: run " + cmd + ", then connect again")
}

func lastLine(out []byte) string {
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) == 0 {
		return ""
	}
	return strings.TrimSpace(lines[len(lines)-1])
}
