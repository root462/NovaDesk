package gateway

import (
	"strings"
	"testing"
)

// EKvan on Discord: a remote novadesk's 401 reached its user through the
// novadesk that sent the key, as "remote host: the API key ending in 521d
// is not an enabled novadesk gateway key". It says where that novadesk's keys
// are, so the user knows where to turn one on or copy one.
func TestRefusedKeySaysWhereKeysAre(t *testing.T) {
	msg := refusedKey("sk-novadesk-key-0123456789abcdef521d")
	if !strings.Contains(msg, "ending in 521d") || !strings.Contains(msg, "Gateway → Gateway keys") {
		t.Fatalf("refusal: %q", msg)
	}
	if strings.Contains(msg, "0123456789") {
		t.Fatalf("the refusal gives the key away: %q", msg)
	}
}
