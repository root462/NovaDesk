package provider

import (
	"slices"
	"testing"

	"github.com/root462/NovaDesk/internal/update"
)

// The other novadesks an update is asked of are the Remote novadesks switched
// on, each address once, with their keys; nothing else.
func TestUpdateUpstreamsAreRemoteNovaDesks(t *testing.T) {
	azureHome(t)
	for _, p := range []Provider{
		{ID: "nas", Name: "NAS", Preset: RemoteNovaDeskPreset, Anthropic: "http://nas.local:3425", Chat: "http://nas.local:3425/v1",
			Addresses: []string{"http://NAS.local:3425/", "http://100.64.0.7:3425/v1"}, Key: "sk-novadesk-nas"},
		{ID: "off", Name: "Off", Preset: RemoteNovaDeskPreset, Anthropic: "http://off.local:3425", Key: "sk-novadesk-off", Off: true},
		{ID: "keys", Name: "Keys", Preset: RemoteNovaDeskPreset, Chat: "http://studio.local:3425/v1",
			Keys: []KeyAccount{{Name: "a", Key: "sk-novadesk-old", Off: true}, {Name: "b", Key: "sk-novadesk-b"}}},
		{ID: "openrouter", Name: "OpenRouter", Chat: "https://openrouter.ai/api/v1", Key: "sk-or"},
	} {
		if err := Save(p); err != nil {
			t.Fatal(err)
		}
	}
	got := update.Upstreams()
	want := []update.Upstream{
		{Root: "http://nas.local:3425", Key: "sk-novadesk-nas"},
		{Root: "http://100.64.0.7:3425", Key: "sk-novadesk-nas"},
		{Root: "http://studio.local:3425", Key: "sk-novadesk-b"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
}
