package cursorproxy

import (
	"net"
	"net/http"
	"strings"
	"sync"
)

// IsCursorHost reports whether host is one of Cursor's backend hosts that
// the takeover proxy intercepts. Every other host is tunneled untouched.
func IsCursorHost(host string) bool {
	host = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
	if host == "api2.cursor.sh" || host == "api3.cursor.sh" {
		return true
	}
	return strings.HasSuffix(host, ".cursor.sh")
}

// HostOnly strips a port and brackets from a host or host:port.
func HostOnly(host string) string {
	host = strings.TrimSpace(host)
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimSuffix(strings.ToLower(strings.Trim(host, "[]")), ".")
}

// IsLocalPath reports whether a Cursor API path is answered by NovaDesk
// rather than forwarded to Cursor's own backend.
func IsLocalPath(path string) bool {
	if strings.HasPrefix(path, "/aiserver.v1.RemoteAgentHostPresenceService/") {
		return true
	}
	_, ok := localPaths[path]
	return ok
}

var localPaths = map[string]struct{}{
	"/agent.v1.AgentService/RunSSE":                                    {},
	"/aiserver.v1.BidiService/BidiAppend":                              {},
	"/aiserver.v1.InferenceService/RunInference":                       {},
	"/aiserver.v1.InferenceService/RunInferenceSSE":                    {},
	"/aiserver.v1.InferenceService/RunInferencePoll":                   {},
	"/aiserver.v1.AiService/AvailableDocs":                             {},
	"/aiserver.v1.DashboardService/GetEffectiveUserPlugins":            {},
	"/aiserver.v1.DashboardService/GetUserPrivacyMode":                 {},
	"/agent.v1.AgentService/UpdateConversationMetadata":                {},
	"/aiserver.v1.AiService/GetServerConfig":                           {},
	"/aiserver.v1.ServerConfigService/GetServerConfig":                 {},
	"/aiserver.v1.AiService/AvailableModels":                           {},
	"/agent.v1.AgentService/GetUsableModels":                           {},
	"/aiserver.v1.AiService/GetUsableModels":                           {},
	"/agent.v1.AgentService/GetDefaultModelForCli":                     {},
	"/aiserver.v1.AiService/GetDefaultModelForCli":                     {},
	"/aiserver.v1.AiService/GetDefaultModel":                           {},
	"/aiserver.v1.AiService/GetDefaultModelNudgeData":                  {},
	"/aiserver.v1.AuthService/GetEmail":                                {},
	"/aiserver.v1.AuthService/GetUserMeta":                             {},
	"/aiserver.v1.DashboardService/GetMe":                              {},
	"/aiserver.v1.DashboardService/GetTeams":                           {},
	"/aiserver.v1.DashboardService/GetUserProfile":                     {},
	"/aiserver.v1.DashboardService/GetCurrentPeriodUsage":              {},
	"/aiserver.v1.DashboardService/GetUsageLimitStatusAndActiveGrants": {},
	"/aiserver.v1.AiService/KnowledgeBaseAdd":                          {},
	"/aiserver.v1.AiService/KnowledgeBaseList":                         {},
	"/aiserver.v1.AiService/KnowledgeBaseUpdate":                       {},
	"/aiserver.v1.AiService/KnowledgeBaseRemove":                       {},
	"/aiserver.v1.AiService/WriteGitCommitMessage":                     {},
	"/aiserver.v1.NetworkService/IsConnected":                          {},
	"/aiserver.v1.AnalyticsService/BootstrapStatsig":                   {},
	"/auth/full_stripe_profile":                                        {},
	"/auth/stripe_profile":                                             {},
}

var localRoute struct {
	mu sync.RWMutex
	h  http.Handler
}

// RegisterLocal installs the handler that answers Cursor's local paths.
func RegisterLocal(h http.Handler) {
	localRoute.mu.Lock()
	localRoute.h = h
	localRoute.mu.Unlock()
}

func localHandler() http.Handler {
	localRoute.mu.RLock()
	defer localRoute.mu.RUnlock()
	return localRoute.h
}
