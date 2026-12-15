package cursor

import (
	"encoding/json"
	"time"

	"github.com/root462/NovaDesk/internal/cursorproto"
)

func gate(name string, enabled bool) map[string]any {
	rule := "local_disabled"
	if enabled {
		rule = "local_enabled"
	}
	return map[string]any{
		"name":                            name,
		"value":                           enabled,
		"rule_id":                         rule,
		"ruleID":                          rule,
		"group_name":                      rule,
		"groupName":                       rule,
		"secondary_exposures":             []any{},
		"secondaryExposures":              []any{},
		"undelegated_secondary_exposures": []any{},
		"undelegatedSecondaryExposures":   []any{},
		"is_device_based":                 false,
		"isDeviceBased":                   false,
		"id_type":                         "userID",
		"idType":                          "userID",
	}
}

func encodeStatsig() []byte {
	now := time.Now().UnixMilli()
	config := map[string]any{
		"feature_gates": map[string]any{
			"nal_agent_retries":     gate("nal_agent_retries", true),
			"agent_host_local_loop": gate("agent_host_local_loop", false),
		},
		"dynamic_configs": map[string]any{},
		"layer_configs":   map[string]any{},
		"user": map[string]any{
			"userID":    "novadesk_local",
			"customIDs": map[string]any{"localUserID": "novadesk_local"},
		},
		"has_updates": true,
		"hash_used":   "none",
		"sdkParams": map[string]any{
			"stableID":                  "novadesk_local",
			"disableDiagnosticsLogging": true,
		},
		"time": now,
	}
	b, _ := json.Marshal(config)
	out := cursorproto.AppendString(nil, 1, string(b))
	out = cursorproto.AppendInt64(out, 2, now)
	return out
}

func encodePresence(path string) ([]byte, bool) {
	switch path {
	case "/aiserver.v1.RemoteAgentHostPresenceService/GetRemoteControlV2UserSettings",
		"/aiserver.v1.RemoteAgentHostPresenceService/UpdateRemoteControlV2UserSettings":
		var settings []byte
		settings = cursorproto.AppendBool(settings, 2, true)
		var policy []byte
		policy = cursorproto.AppendBool(policy, 1, true)
		policy = cursorproto.AppendBool(policy, 2, true)
		policy = cursorproto.AppendBool(policy, 3, true)
		policy = cursorproto.AppendBool(policy, 4, true)
		var out []byte
		out = cursorproto.AppendBytes(out, 1, settings)
		out = cursorproto.AppendBytes(out, 2, policy)
		return out, true
	case "/aiserver.v1.RemoteAgentHostPresenceService/GetSharedTargetRegistrationState":
		var out []byte
		out = cursorproto.AppendInt32(out, 1, 2)
		out = cursorproto.AppendBool(out, 3, false)
		return out, true
	case "/aiserver.v1.RemoteAgentHostPresenceService/EnableSharedTarget":
		return cursorproto.AppendInt64(nil, 1, 1), true
	case "/aiserver.v1.RemoteAgentHostPresenceService/RevokeSharedTarget",
		"/aiserver.v1.RemoteAgentHostPresenceService/ListPendingControllerApprovals",
		"/aiserver.v1.RemoteAgentHostPresenceService/ListSharedTargets",
		"/aiserver.v1.RemoteAgentHostPresenceService/ListControllers":
		return []byte{}, true
	}
	return nil, false
}
