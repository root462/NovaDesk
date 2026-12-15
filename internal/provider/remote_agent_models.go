package provider

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

// RemoteAgentModelsPath is where a remote novadesk tells the models its
// agents are on (KoiLx0 on X: several computers on one remote novadesk, each
// setting every agent's models again by hand, and again after each change
// there). It is answered as the Library is: to the computer itself and to
// a full-access key of a novadesk shared on the local network.
const RemoteAgentModelsPath = "/v1/novadesk/agent-models"

// RemoteAgentModelsWait is how long a remote novadesk has to tell its picks.
const RemoteAgentModelsWait = 8 * time.Second

const errRemoteNoAgentModels = "remote novadesk doesn't tell its agents' models; update novadesk on that computer"

// AgentModels is what a novadesk tells of its agents' models: by agent id,
// each model field's key and the catalog ref it is on there (group/smart,
// deepseek/deepseek-chat).
type AgentModels struct {
	Agents map[string]map[string]string `json:"agents"`
}

// RemotePicks is one Remote novadesk's AgentModels, under its provider id
// here: a ref there is Provider+"/"+ref in this novadesk's catalog.
type RemotePicks struct {
	Provider string
	Agents   map[string]map[string]string
}

// pickedNovaDesks are the Remote novadesks whose agents' picks are followed:
// on, with an address and a key, and not this novadesk itself.
func pickedNovaDesks() []Provider {
	var out []Provider
	for _, p := range storedFile().Providers {
		// a Remote novadesk's preset is as saved (normalize never makes
		// one), so every other provider is passed by before normalize,
		// which built each one's maps again on every look
		if p.Preset != RemoteNovaDeskPreset || strings.TrimSpace(p.Anthropic) == "" {
			continue
		}
		if p = normalize(p); !hasEndpoint(p) {
			continue
		}
		if p.IsRemoteNovaDesk() && !p.Off && p.Anthropic != "" && p.Key != "" && !p.SelfLeftOut() {
			out = append(out, p)
		}
	}
	return out
}

// HasPickedNovaDesk reports whether a Remote novadesk's picks could be asked:
// a caller with nothing to follow asks no one.
func HasPickedNovaDesk() bool { return len(pickedNovaDesks()) > 0 }

// RemoteAgentPicks asks every Remote novadesk, in the order they were added,
// the models its agents are on. One that can't tell (unreachable, older,
// a held key) is left out, its error in errs by provider id.
func RemoteAgentPicks(ctx context.Context) (out []RemotePicks, errs map[string]error) {
	for _, p := range pickedNovaDesks() {
		b, err := remoteBodyAs(ctx, p, http.MethodGet, RemoteAgentModelsPath, RemoteAgentModelsWait, 1<<20, errRemoteNoAgentModels)
		var m AgentModels
		if err == nil {
			err = json.Unmarshal(b, &m)
		}
		if err != nil {
			if errs == nil {
				errs = map[string]error{}
			}
			errs[p.ID] = err
			continue
		}
		out = append(out, RemotePicks{Provider: p.ID, Agents: m.Agents})
	}
	return out, errs
}
