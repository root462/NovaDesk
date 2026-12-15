//go:build linux

package cursorproxy

import (
	"bytes"
	"crypto/x509"
	"encoding/pem"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// linuxAnchors is where the system's trust store takes a CA, and the
// command that rebuilds it; "" where neither is known. A var for tests.
var linuxAnchors = func() (dir, rebuild string) {
	isDir := func(d string) bool { fi, err := os.Stat(d); return err == nil && fi.IsDir() }
	if _, err := exec.LookPath("update-ca-certificates"); err == nil && isDir("/usr/local/share/ca-certificates") {
		return "/usr/local/share/ca-certificates", "update-ca-certificates"
	}
	if _, err := exec.LookPath("update-ca-trust"); err == nil {
		for _, d := range []string{"/etc/pki/ca-trust/source/anchors", "/etc/ca-certificates/trust-source/anchors"} {
			if isDir(d) {
				return d, "update-ca-trust"
			}
		}
	}
	return "", ""
}

const linuxAnchorName = "novadesk-cursor-ca.crt"

func platformInstallCommand(file string) string {
	dir, rebuild := linuxAnchors()
	if dir == "" {
		return ""
	}
	dst := filepath.Join(dir, linuxAnchorName)
	return "sudo sh -c 'install -m 0644 " + file + " " + dst + " && " + rebuild + "'"
}

// platformTrust cannot raise a privileged prompt silently; it names the
// command to run under sudo.
func platformTrust(file string, _ *x509.Certificate) error {
	cmd := platformInstallCommand(file)
	if cmd == "" {
		return errTrustUnsupported()
	}
	return &UntrustedError{Command: cmd}
}

// UntrustedError tells the user the command to trust the CA.
type UntrustedError struct{ Command string }

func (e *UntrustedError) Error() string {
	if e.Command == "" {
		return "add " + CADir() + "/ca.crt to this computer's trusted certificates, then connect again"
	}
	return "Cursor needs this computer to trust NovaDesk's local certificate first. Run: " + e.Command + ", then connect again"
}

func errTrustUnsupported() error {
	return &UntrustedError{Command: strings.TrimSpace("")}
}

func init() { trustProbe = linuxTrusted }

// linuxTrusted reads the system anchors and bundles each time: Go caches
// its system root pool for the life of the process, so a CA trusted after
// first use would otherwise still read as untrusted.
func linuxTrusted(c *CA) bool {
	cert, _, err := c.Load()
	if err != nil {
		return false
	}
	files := []string{"/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt",
		"/etc/ssl/ca-bundle.pem", "/etc/pki/tls/cacert.pem",
		"/etc/pki/ca-trust/extracted/pem/tls-ca-bundle.pem", "/etc/ssl/cert.pem"}
	if dir, _ := linuxAnchors(); dir != "" {
		files = append([]string{dir + "/" + linuxAnchorName}, files...)
	}
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for {
			var blk *pem.Block
			if blk, b = pem.Decode(b); blk == nil {
				break
			}
			if blk.Type == "CERTIFICATE" && bytes.Equal(blk.Bytes, cert.Raw) {
				return true
			}
		}
	}
	return false
}
