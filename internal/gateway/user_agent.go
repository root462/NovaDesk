package gateway

import (
	"context"
	"net/http"
	"strings"

	"github.com/root462/NovaDesk/internal/provider"
)

// novadeskUA is the User-Agent novadesk's requests go to a vendor with.
func novadeskUA() string { return "novadesk/" + Version }

// userAgentFor is the User-Agent a request to p goes with, ua being the
// one the request came to novadesk with: the agent's own, as it sent it,
// where p passes it on (provider.PassesUserAgent: a key+URL provider not
// set to go as novadesk, #1851), and novadesk's where it doesn't, where the
// agent sent none, and on novadesk's own
// requests — its classifier's, vision's, search's, the image tool's
// (novadesksOwn) — which no agent sent. A User-Agent the user set among the
// provider's headers is put on after, when the request is signed, and
// stands over either.
func userAgentFor(p provider.Provider, ua string) string {
	if ua != "" && p.PassesUserAgent() && !novadesksOwn(ua) {
		return ua
	}
	return novadeskUA()
}

// novadesksOwn is a User-Agent novadesk's own requests carry: another novadesk's
// (novadesk/…), the classifier's, vision's and search's (novadesk-router/1,
// novadesk-vision/1, novadesk-search/1), and the image tool's, which names the
// agent it draws for before its own (claude-code/2.1.0 novadesk-image/1)
// from what the agent told it, not from a User-Agent the agent sent.
func novadesksOwn(ua string) bool {
	return strings.HasPrefix(ua, "novadesk/") || strings.HasPrefix(ua, "novadesk-") || strings.HasSuffix(ua, " "+DrawAgent)
}

// callerUA is the User-Agent the request ctx is for came with (withCaller),
// or the agent's another novadesk passed it on for; "" when there is none.
func callerUA(ctx context.Context) string {
	c, _ := ctx.Value(callerCtx{}).(caller)
	return c.ua
}

// stampUA puts on req, a request to p that isn't novadesk's own forwarded
// one (an embedding, a drawing, a video), the User-Agent forwardOnce's
// carry: novadesk's, or the agent's where p passes it on. A signed-in
// account's is left to its signing, as before, and another novadesk's is
// set where it is asked.
func stampUA(ctx context.Context, p provider.Provider, h http.Header) {
	if p.Account != nil || p.IsRemoteNovaDesk() {
		return
	}
	h.Set("User-Agent", userAgentFor(p, callerUA(ctx)))
}

// agentUA is the User-Agent of the agent a request with headers in is
// for: the one it came with, or, from another novadesk (novadesk/…), the
// agent's that novadesk named (ClientUAHeader). novadesk's own requests made
// here (novadesk-router/1, …) keep theirs.
func agentUA(ctx context.Context, in http.Header) string {
	ua := in.Get("User-Agent")
	if c, ok := ctx.Value(callerCtx{}).(caller); ok && c.relayed && strings.HasPrefix(ua, "novadesk/") {
		return c.ua
	}
	return ua
}

// passOnUA names, on a request to a remote novadesk, the agent's User-Agent
// ua, for that novadesk to send on as this one would; novadesk's own is
// never named, and a vendor is never sent the header (withCaller takes
// it off what comes in).
func passOnUA(req *http.Request, ua string) {
	req.Header.Del(ClientUAHeader)
	if ua != "" && !novadesksOwn(ua) {
		req.Header.Set(ClientUAHeader, ua)
	}
}
