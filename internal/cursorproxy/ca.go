// Package cursorproxy works the local side of connecting Cursor: a local
// CA and HTTPS proxy that answers Cursor's agent calls in NovaDesk, the
// Cursor settings and account takeover, and restoring them on disconnect.
package cursorproxy

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/root462/NovaDesk/internal/settings"
)

// CAState is where the local CA stands.
type CAState string

const (
	CAMissing   CAState = "missing"
	CAUntrusted CAState = "untrusted"
	CAReady     CAState = "ready"
	CAInvalid   CAState = "invalid"
)

// CADir is where the Cursor takeover CA lives: its certificate and key.
func CADir() string { return filepath.Join(settings.Dir(), "cursor-ca") }

// CA manages the local certificate authority that signs Cursor's hosts.
type CA struct {
	dir  string
	mu   sync.Mutex
	cert *x509.Certificate
	key  *rsa.PrivateKey
}

// NewCA is a CA rooted at dir.
func NewCA(dir string) *CA { return &CA{dir: dir} }

// DefaultCA is the CA in settings.Dir()/cursor-ca.
func DefaultCA() *CA { return NewCA(CADir()) }

// CertFile is the CA's PEM certificate.
func (c *CA) CertFile() string { return filepath.Join(c.dir, "ca.crt") }

// KeyFile is the CA's PEM private key.
func (c *CA) KeyFile() string { return filepath.Join(c.dir, "ca.key") }

// Fingerprint is the CA's SHA-256, once loaded.
func (c *CA) Fingerprint() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cert == nil {
		return ""
	}
	return Fingerprint(c.cert.Raw)
}

// Fingerprint is der's SHA-256 in lower-case hex.
func Fingerprint(der []byte) string {
	sum := sha256.Sum256(der)
	return hex.EncodeToString(sum[:])
}

// SHA1Hex is der's SHA-1 in upper-case hex, as certutil and security name
// certificates.
func SHA1Hex(der []byte) string {
	sum := sha1.Sum(der)
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// Load reads and checks the CA's certificate and key.
func (c *CA) Load() (*x509.Certificate, *rsa.PrivateKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cert != nil && c.key != nil {
		return c.cert, c.key, nil
	}
	certPEM, err := os.ReadFile(c.CertFile())
	if err != nil {
		return nil, nil, err
	}
	keyPEM, err := os.ReadFile(c.KeyFile())
	if err != nil {
		return nil, nil, err
	}
	cert, key, err := parseCA(certPEM, keyPEM)
	if err != nil {
		return nil, nil, err
	}
	c.cert, c.key = cert, key
	return cert, key, nil
}

func parseCA(certPEM, keyPEM []byte) (*x509.Certificate, *rsa.PrivateKey, error) {
	cb, _ := pem.Decode(certPEM)
	if cb == nil || cb.Type != "CERTIFICATE" {
		return nil, nil, errors.New("CA certificate is not PEM")
	}
	cert, err := x509.ParseCertificate(cb.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse CA certificate: %w", err)
	}
	kb, _ := pem.Decode(keyPEM)
	if kb == nil {
		return nil, nil, errors.New("CA private key is not PEM")
	}
	var key *rsa.PrivateKey
	if k, err := x509.ParsePKCS8PrivateKey(kb.Bytes); err == nil {
		rk, ok := k.(*rsa.PrivateKey)
		if !ok {
			return nil, nil, errors.New("CA private key is not RSA")
		}
		key = rk
	} else if rk, err := x509.ParsePKCS1PrivateKey(kb.Bytes); err == nil {
		key = rk
	} else {
		return nil, nil, errors.New("parse CA private key")
	}
	if !cert.IsCA || !cert.BasicConstraintsValid {
		return nil, nil, errors.New("CA certificate is not a certificate authority")
	}
	if time.Now().After(cert.NotAfter) || time.Now().Before(cert.NotBefore) {
		return nil, nil, errors.New("CA certificate is outside its validity period")
	}
	pub, ok := cert.PublicKey.(*rsa.PublicKey)
	if !ok || pub.N.Cmp(key.N) != 0 || pub.E != key.E {
		return nil, nil, errors.New("CA certificate and private key do not match")
	}
	return cert, key, nil
}

// State says whether the CA is missing, untrusted, ready or invalid.
func (c *CA) State() (CAState, error) {
	_, _, err := c.Load()
	if err != nil {
		if _, statErr := os.Stat(c.CertFile()); errors.Is(statErr, os.ErrNotExist) {
			if _, keyErr := os.Stat(c.KeyFile()); errors.Is(keyErr, os.ErrNotExist) {
				return CAMissing, nil
			}
		}
		if errors.Is(err, os.ErrNotExist) {
			return CAInvalid, nil
		}
		return CAInvalid, nil
	}
	if !trusted(c) {
		return CAUntrusted, nil
	}
	return CAReady, nil
}

// Initialize makes the CA when none exists; an incomplete or invalid pair
// is an error, never silently replaced.
func (c *CA) Initialize() error {
	st, _ := c.State()
	switch st {
	case CAInvalid:
		return errors.New("the Cursor CA files are incomplete or invalid: remove " + c.dir + " and connect again")
	case CAMissing:
		return c.generate()
	}
	return nil
}

func (c *CA) generate() error {
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		return err
	}
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return err
	}
	serial, err := randomSerial()
	if err != nil {
		return err
	}
	now := time.Now()
	tpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "NovaDesk Cursor Local CA",
			Organization: []string{"NovaDesk"},
		},
		NotBefore:             now.Add(-5 * time.Minute),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		return err
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
	if err := writeAtomic(c.KeyFile(), keyPEM, 0o600); err != nil {
		return err
	}
	if err := writeAtomic(c.CertFile(), certPEM, 0o644); err != nil {
		os.Remove(c.KeyFile())
		return err
	}
	c.mu.Lock()
	c.cert, c.key = nil, nil
	c.mu.Unlock()
	return nil
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func writeAtomic(path string, data []byte, mode os.FileMode) error {
	temp := path + ".tmp"
	if err := os.WriteFile(temp, data, mode); err != nil {
		return err
	}
	if err := os.Chmod(temp, mode); err != nil {
		os.Remove(temp)
		return err
	}
	if err := os.Rename(temp, path); err != nil {
		os.Remove(temp)
		return err
	}
	return os.Chmod(path, mode)
}

// InstallCommand is the command that trusts the CA by hand.
func (c *CA) InstallCommand() string { return installCommand(c.CertFile()) }

// Trust adds the CA to this computer's trust store. On platforms that show
// a consent dialog it runs that command; elsewhere it returns an error
// naming InstallCommand.
func (c *CA) Trust() error {
	cert, _, err := c.Load()
	if err != nil {
		return err
	}
	return trustCA(c.CertFile(), cert)
}
