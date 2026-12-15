// Package cursor answers Cursor's local agent protocol with NovaDesk's
// model catalog and, from M2 on, NovaDesk gateway inference.
package cursor

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"

	"github.com/root462/NovaDesk/internal/provider"
)

// AgentID is the id Cursor's requests take in NovaDesk: its catalog,
// gateway token and stored usage.
const AgentID = "cursor"

// Model is one NovaDesk catalog entry as Cursor sees it.
type Model struct {
	Hash  string
	Entry provider.Entry
	Name  string
}

// ModelHash is the stable Cursor model id for a NovaDesk catalog entry.
func ModelHash(entryID string) string {
	sum := sha256.Sum256([]byte("novadesk-cursor-model\x00" + entryID))
	return hex.EncodeToString(sum[:])
}

// Models lists the catalog entries Cursor is shown, in catalog order.
func Models() []Model {
	shown := provider.ShownFor(AgentID)
	if len(shown) == 0 {
		return nil
	}
	labels := provider.LabelsFor(AgentID, shown)
	out := make([]Model, 0, len(shown))
	for i, e := range shown {
		name := e.Name
		if i < len(labels) && labels[i] != "" {
			name = labels[i]
		}
		if name == "" {
			name = e.ID
		}
		out = append(out, Model{Hash: ModelHash(e.ID), Entry: e, Name: name})
	}
	return out
}

// Lookup finds a model by its Cursor hash, or by NovaDesk's own id for a
// client that sent one.
func Lookup(id string) (Model, bool) {
	if base, _, ok := strings.Cut(id, "["); ok {
		id = base
	}
	for _, m := range Models() {
		if m.Hash == id || m.Entry.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// DefaultModelID is the first Cursor model hash, "" when the catalog is empty.
func DefaultModelID() string {
	if ms := Models(); len(ms) > 0 {
		return ms[0].Hash
	}
	return ""
}

type contextOption struct {
	Value       string
	DisplayName string
}

func parseTokenCount(v string) (int, bool) {
	v = strings.ToLower(strings.TrimSpace(v))
	mult := 1
	switch {
	case strings.HasSuffix(v, "k"):
		v, mult = strings.TrimSuffix(v, "k"), 1000
	case strings.HasSuffix(v, "m"):
		v, mult = strings.TrimSuffix(v, "m"), 1000000
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, false
	}
	return n * mult, true
}

func formatTokenCount(tokens int) string {
	switch {
	case tokens >= 1000000 && tokens%1000000 == 0:
		return strconv.Itoa(tokens/1000000) + "M"
	case tokens >= 1000 && tokens%1000 == 0:
		return strconv.Itoa(tokens/1000) + "K"
	default:
		return strconv.Itoa(tokens)
	}
}

var baseContexts = []contextOption{
	{"200k", "200K"}, {"356k", "356K"}, {"500k", "500K"}, {"800k", "800K"}, {"1m", "1M"},
}

func contextOptions(tokens int) []contextOption {
	out := append([]contextOption(nil), baseContexts...)
	if tokens > 0 {
		dup := false
		for _, c := range out {
			if n, ok := parseTokenCount(c.Value); ok && n == tokens {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, contextOption{
				Value:       strconv.Itoa(tokens),
				DisplayName: formatTokenCount(tokens) + " (Custom)",
			})
		}
	}
	return out
}

func defaultContext(tokens int) string {
	if tokens > 0 {
		for _, c := range baseContexts {
			if n, ok := parseTokenCount(c.Value); ok && n == tokens {
				return c.Value
			}
		}
		return strconv.Itoa(tokens)
	}
	return "200k"
}

var efforts = []contextOption{
	{"low", "Low"}, {"medium", "Medium"}, {"high", "High"}, {"xhigh", "Extra High"}, {"max", "Max"},
}
