package cursor

import (
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/root462/NovaDesk/internal/cursorproto"
	"github.com/root462/NovaDesk/internal/cursorproxy"
)

// Forwarding to Cursor's real backend, for a user signed in with an official
// account: official models keep working next to NovaDesk's own (account.go
// and route.go). Vars so tests can supply a fake upstream.
var (
	forwardBuffered = cursorproxy.ForwardResponse
	forwardStream   = cursorproxy.Forward
)

// officialFreeTTL is how long a confirmed official Free plan is remembered,
// so a blip in stripe_profile still shows the local Ultra plan the model
// picker needs unlocked.
const officialFreeTTL = 5 * time.Minute

type freeEntitlementCache struct {
	mu     sync.Mutex
	hash   [32]byte
	has    bool
	expiry time.Time
}

var officialFree = &freeEntitlementCache{}

// tokenHash is the hash of an official account's bearer token; ok is false
// for no token or NovaDesk's synthetic local account.
func tokenHash(auth string) ([32]byte, bool) {
	token, ok := strings.CutPrefix(auth, "Bearer ")
	if !ok || token == "" || cursorproxy.UsesLocalToken(auth) {
		return [32]byte{}, false
	}
	return sha256.Sum256([]byte(token)), true
}

func (f *freeEntitlementCache) isConfirmedFree(auth string) bool {
	h, ok := tokenHash(auth)
	if !ok {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.has && f.expiry.After(time.Now()) && f.hash == h {
		return true
	}
	if f.has && !f.expiry.After(time.Now()) {
		f.has = false
	}
	return false
}

// observe records the membership stripe_profile reported for auth, clearing
// it when the plan moved off free. It mirrors BYOK's FreeEntitlementCache.
func (f *freeEntitlementCache) observe(auth, membership string) bool {
	h, ok := tokenHash(auth)
	if !ok {
		return false
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if strings.EqualFold(membership, "free") {
		f.hash, f.has, f.expiry = h, true, time.Now().Add(officialFreeTTL)
	} else if f.has && f.hash == h {
		f.has = false
	}
	return true
}

// serveCatalog answers a model list request. For an official account it
// forwards to Cursor upstream and appends NovaDesk's models to the official
// ones; for NovaDesk's local account (or a failed upstream) it answers with
// NovaDesk's models alone.
func serveCatalog(w http.ResponseWriter, r *http.Request, local []byte) {
	if _, official := tokenHash(r.Header.Get("Authorization")); !official {
		writeProto(w, local)
		return
	}
	resp, err := forwardBuffered(r)
	if err != nil || resp.Status < 200 || resp.Status >= 300 {
		writeProto(w, local)
		return
	}
	merged, ok := mergeUnary(resp.Body, local)
	if !ok {
		writeProto(w, local)
		return
	}
	writeBuffered(w, resp, merged)
}

// mergeUnary appends extra to a unary protobuf reply, wrapping it in
// Cursor's Connect envelope again when the upstream used one.
func mergeUnary(body, extra []byte) ([]byte, bool) {
	if len(body) >= 5 {
		flags := body[0]
		n := int(body[1])<<24 | int(body[2])<<16 | int(body[3])<<8 | int(body[4])
		if n == len(body)-5 {
			if flags != 0 {
				return nil, false
			}
			total := n + len(extra)
			out := make([]byte, 5, 5+total)
			out[0] = 0
			out[1], out[2], out[3], out[4] = byte(total>>24), byte(total>>16), byte(total>>8), byte(total)
			out = append(out, body[5:]...)
			out = append(out, extra...)
			return out, true
		}
	}
	out := make([]byte, 0, len(body)+len(extra))
	out = append(out, body...)
	out = append(out, extra...)
	return out, true
}

func writeBuffered(w http.ResponseWriter, resp *cursorproxy.BufferedResponse, body []byte) {
	h := w.Header()
	for k, vs := range resp.Header {
		switch strings.ToLower(k) {
		case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization",
			"te", "trailer", "transfer-encoding", "upgrade", "content-length":
			continue
		}
		for _, v := range vs {
			h.Add(k, v)
		}
	}
	h.Set("Content-Length", itoa(len(body)))
	w.WriteHeader(resp.Status)
	w.Write(body)
}

func membershipType(body []byte) string {
	var profile struct {
		MembershipType string `json:"membershipType"`
	}
	if json.Unmarshal(body, &profile) != nil {
		return ""
	}
	return strings.TrimSpace(profile.MembershipType)
}

// handleStripeProfile keeps an official account's own identity, but answers
// an officially-Free plan with NovaDesk's Ultra profile: Cursor only offers
// the model picker unlocked for a paid plan, and NovaDesk's models are in
// that picker. Same trick as cursor-byok.
func handleStripeProfile(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	if _, official := tokenHash(auth); !official {
		writeStripeProfile(w, r)
		return
	}
	resp, err := forwardBuffered(r)
	if err != nil {
		if officialFree.isConfirmedFree(auth) {
			writeStripeProfile(w, r)
			return
		}
		http.Error(w, "upstream request failed", http.StatusBadGateway)
		return
	}
	if resp.Status >= 200 && resp.Status < 300 {
		if mt := membershipType(resp.Body); mt != "" {
			if officialFree.observe(auth, mt) && strings.EqualFold(mt, "free") {
				writeStripeProfile(w, r)
				return
			}
		}
		writeBuffered(w, resp, resp.Body)
		return
	}
	if resp.Status >= 500 && officialFree.isConfirmedFree(auth) {
		writeStripeProfile(w, r)
		return
	}
	writeBuffered(w, resp, resp.Body)
}

// handlePlanUsage answers the usage endpoints: NovaDesk's local Ultra plan
// for its own local account or a confirmed official Free account, else
// Cursor's own upstream reply.
func handlePlanUsage(w http.ResponseWriter, r *http.Request, path string) {
	auth := r.Header.Get("Authorization")
	if _, official := tokenHash(auth); !official || officialFree.isConfirmedFree(auth) {
		body, ok := cursorproto.EncodeAccountResponse(path)
		if !ok {
			http.NotFound(w, r)
			return
		}
		writeProto(w, body)
		return
	}
	forwardStream(w, r)
}
