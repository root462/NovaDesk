package cursor

import (
	"net/http"
	"strings"

	"github.com/root462/NovaDesk/internal/cursorproto"
	"github.com/root462/NovaDesk/internal/cursorproxy"
)

// Handler answers Cursor's local API paths routed to NovaDesk by the
// takeover proxy.
type Handler struct{}

func init() { cursorproxy.RegisterLocal(Handler{}) }

var forwardWithoutLocalToken = map[string]bool{
	"/aiserver.v1.AuthService/GetEmail":                                true,
	"/aiserver.v1.AuthService/GetUserMeta":                             true,
	"/aiserver.v1.DashboardService/GetMe":                              true,
	"/aiserver.v1.DashboardService/GetTeams":                           true,
	"/aiserver.v1.DashboardService/GetUserProfile":                     true,
	"/aiserver.v1.DashboardService/GetCurrentPeriodUsage":              true,
	"/aiserver.v1.DashboardService/GetUsageLimitStatusAndActiveGrants": true,
	"/aiserver.v1.AiService/AvailableDocs":                             true,
	"/aiserver.v1.DashboardService/GetEffectiveUserPlugins":            true,
	"/aiserver.v1.DashboardService/GetUserPrivacyMode":                 true,
	"/agent.v1.AgentService/UpdateConversationMetadata":                true,
	"/auth/full_stripe_profile":                                        true,
	"/auth/stripe_profile":                                             true,
}

func writeProto(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Type", "application/proto")
	if body == nil {
		body = []byte{}
	}
	w.Header().Set("Content-Length", itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	w.Write(body)
}

func writeConnectError(w http.ResponseWriter, code, message string) {
	w.Header().Set("Content-Type", "application/connect+proto")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connect-Protocol-Version", "1")
	w.WriteHeader(http.StatusOK)
	w.Write(cursorproto.EncodeErrorEndStream(code, message))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

// ServeHTTP dispatches one Cursor API request. Requests that belong to an
// official Cursor sign-in are forwarded upstream unchanged.
func (Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Path
	local := cursorproxy.UsesLocalToken(r.Header.Get("Authorization"))
	if forwardWithoutLocalToken[path] && !local {
		cursorproxy.Forward(w, r)
		return
	}
	if strings.HasPrefix(path, "/aiserver.v1.RemoteAgentHostPresenceService/") {
		if path == "/aiserver.v1.RemoteAgentHostPresenceService/ConnectTarget" {
			writeConnectError(w, "unimplemented", "remote control is not available through NovaDesk")
			return
		}
		if body, ok := encodePresence(path); ok {
			writeProto(w, body)
			return
		}
		cursorproxy.Forward(w, r)
		return
	}
	switch path {
	case "/aiserver.v1.AiService/AvailableModels":
		writeProto(w, EncodeAvailableModels(Models()))
	case "/agent.v1.AgentService/GetUsableModels", "/aiserver.v1.AiService/GetUsableModels":
		body, err := EncodeUsableModels(Models())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeProto(w, body)
	case "/agent.v1.AgentService/GetDefaultModelForCli", "/aiserver.v1.AiService/GetDefaultModelForCli":
		body, err := EncodeDefaultModelForCLI(Models())
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeProto(w, body)
	case "/aiserver.v1.AiService/GetDefaultModel":
		writeProto(w, cursorproto.EncodeDefaultModelResponse(DefaultModelID()))
	case "/aiserver.v1.AiService/GetDefaultModelNudgeData":
		var ids []string
		for _, m := range Models() {
			ids = append(ids, m.Hash)
		}
		writeProto(w, cursorproto.EncodeDefaultModelNudge(ids))
	case "/aiserver.v1.AiService/GetServerConfig", "/aiserver.v1.ServerConfigService/GetServerConfig":
		writeProto(w, cursorproto.EncodeServerConfig())
	case "/aiserver.v1.NetworkService/IsConnected":
		writeProto(w, cursorproto.EncodeEnvelope(0, []byte{}))
	case "/aiserver.v1.AnalyticsService/BootstrapStatsig":
		writeProto(w, encodeStatsig())
	case "/aiserver.v1.AiService/WriteGitCommitMessage":
		writeProto(w, []byte{})
	case "/agent.v1.AgentService/RunSSE":
		handleRunSSE(w, r)
	case "/aiserver.v1.BidiService/BidiAppend":
		handleBidiAppend(w, r)
	case "/aiserver.v1.InferenceService/RunInference",
		"/aiserver.v1.InferenceService/RunInferenceSSE",
		"/aiserver.v1.InferenceService/RunInferencePoll":
		writeConnectError(w, "permission_denied", "Cursor managed inference is not available through NovaDesk")
	case "/auth/full_stripe_profile", "/auth/stripe_profile":
		writeStripeProfile(w, r)
	case "/aiserver.v1.AiService/KnowledgeBaseAdd",
		"/aiserver.v1.AiService/KnowledgeBaseList",
		"/aiserver.v1.AiService/KnowledgeBaseUpdate",
		"/aiserver.v1.AiService/KnowledgeBaseRemove":
		writeProto(w, []byte{})
	default:
		if body, ok := cursorproto.EncodeAccountResponse(path); ok {
			writeProto(w, body)
			return
		}
		cursorproxy.Forward(w, r)
	}
}

func writeStripeProfile(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Access-Control-Allow-Credentials", "true")
		w.Header().Set("Vary", "Origin")
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write(cursorproto.StripeProfileJSON)
}
