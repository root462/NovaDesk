package plugin

import (
	"context"
	"path/filepath"
	"testing"
	"time"
)

// The host passes novadesk.searchCards === true to loaded plugins so a chat-only
// plugin can feature-detect novadesk_search SSE card support without changing
// output for older novadesk or OpenCode.
func TestPluginHostAdvertisesSearchCards(t *testing.T) {
	sandbox(t)
	t.Setenv("FAKE_CHAT_ONLY", "1")
	t.Setenv("FAKE_SEARCH_CARDS", "1")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	abs, _ := filepath.Abs("testdata/fake/index.js")
	if _, err := Add(ctx, abs); err != nil {
		t.Fatal(err)
	}
	ps, err := Providers(ctx)
	if err != nil || len(ps) != 1 {
		t.Fatalf("Providers = %+v, %v", ps, err)
	}
	if !ps[0].Searches {
		t.Fatalf("host did not advertise novadesk.searchCards === true to plugin: %+v", ps[0])
	}
}
