package cursorproto

import (
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// LocalAccountEmail is the synthetic email Cursor displays after takeover.
const LocalAccountEmail = "cursor@ai.com"

// LocalAccountAuthID is the synthetic account id used by the local token.
const LocalAccountAuthID = "cursor-local-user"

// EncodeServerConfig is aiserver.v1.GetServerConfigResponse. It disables
// Cursor's HTTP/2 transport so all agent traffic stays on HTTP/1.1 through
// NovaDesk's proxy.
func EncodeServerConfig() []byte {
	var out []byte
	out = AppendString(out, 6, "novadesk_cursor_local_agent_v1")
	out = AppendInt32(out, 7, 1)
	out = AppendBool(out, 28, true)
	return out
}

// EncodeDefaultModelResponse is aiserver.v1.GetDefaultModelResponse.
func EncodeDefaultModelResponse(modelID string) []byte {
	var out []byte
	out = AppendString(out, 1, modelID)
	out = AppendString(out, 2, modelID)
	out = AppendBool(out, 3, false)
	out = AppendString(out, 4, "")
	return out
}

// EncodeDefaultModelNudge is GetDefaultModelNudgeDataResponse.
func EncodeDefaultModelNudge(modelIDs []string) []byte {
	var out []byte
	out = AppendString(out, 1, "0")
	out = AppendBool(out, 2, false)
	for _, id := range modelIDs {
		out = AppendString(out, 3, id)
	}
	out = AppendString(out, 4, "")
	return out
}

// BidiAppend is one decoded aiserver.v1.BidiAppendRequest.
type BidiAppend struct {
	RequestID string
	Seqno     int64
	Payload   []byte
}

// DecodeBidiAppend parses a BidiAppend request body (unary or enveloped).
// Cursor sends the raw AgentClientMessage as hex data or data_binary; like
// the reference implementation, data wins when both are present.
func DecodeBidiAppend(body []byte) (BidiAppend, error) {
	payload, err := UnaryPayload(body)
	if err != nil {
		return BidiAppend{}, err
	}
	var out BidiAppend
	var data, dataBinary []byte
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return out, fmt.Errorf("BidiAppend: malformed tag")
		}
		payload = payload[n:]
		switch {
		case num == 1 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return out, fmt.Errorf("BidiAppend: malformed data")
			}
			data, payload = v, payload[m:]
		case num == 2 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return out, fmt.Errorf("BidiAppend: malformed request_id")
			}
			out.RequestID = decodeBidiRequestID(v)
			payload = payload[m:]
		case num == 3 && typ == protowire.VarintType:
			v, m := protowire.ConsumeVarint(payload)
			if m < 0 {
				return out, fmt.Errorf("BidiAppend: malformed append_seqno")
			}
			out.Seqno, payload = int64(v), payload[m:]
		case num == 4 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return out, fmt.Errorf("BidiAppend: malformed data_binary")
			}
			dataBinary, payload = v, payload[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, payload)
			if m < 0 {
				return out, fmt.Errorf("BidiAppend: malformed field %d", num)
			}
			payload = payload[m:]
		}
	}
	if out.RequestID == "" {
		return out, fmt.Errorf("BidiAppend request_id is required")
	}
	switch {
	case len(data) > 0:
		decoded, err := hex.DecodeString(string(data))
		if err != nil {
			return out, fmt.Errorf("invalid BidiAppend hex: %w", err)
		}
		out.Payload = decoded
	case len(dataBinary) > 0:
		out.Payload = dataBinary
	default:
		return out, fmt.Errorf("BidiAppend contains no AgentClientMessage")
	}
	return out, nil
}

func decodeBidiRequestID(payload []byte) string {
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			return ""
		}
		payload = payload[n:]
		if num == 1 && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(payload)
			if m < 0 {
				return ""
			}
			return string(v)
		}
		m := protowire.ConsumeFieldValue(num, typ, payload)
		if m < 0 {
			return ""
		}
		payload = payload[m:]
	}
	return ""
}

// EncodeAccountResponse returns the local protobuf answer for an account or
// compatibility RPC path. ok is false for paths it does not answer.
func EncodeAccountResponse(path string) (body []byte, ok bool) {
	switch path {
	case "/aiserver.v1.AuthService/GetEmail", "/aiserver.v1.AuthService/GetUserMeta":
		var out []byte
		out = AppendString(out, 1, LocalAccountEmail)
		out = AppendInt32(out, 2, 3)
		if strings.HasSuffix(path, "GetUserMeta") {
			out = AppendInt32(out, 3, 1)
		}
		return out, true
	case "/aiserver.v1.DashboardService/GetMe":
		var out []byte
		out = AppendString(out, 1, LocalAccountAuthID)
		out = AppendInt32(out, 2, 1)
		out = AppendString(out, 3, LocalAccountEmail)
		out = AppendString(out, 4, "Cursor")
		out = AppendString(out, 5, "Local")
		out = AppendString(out, 8, time.Now().UTC().Format(time.RFC3339))
		out = AppendBool(out, 9, false)
		out = AppendString(out, 11, "personal")
		out = AppendString(out, 12, "US")
		return out, true
	case "/aiserver.v1.DashboardService/GetUserProfile":
		var out []byte
		out = AppendBool(out, 4, true)
		out = AppendString(out, 5, "PUBLIC")
		return out, true
	case "/aiserver.v1.DashboardService/GetTeams",
		"/aiserver.v1.AiService/AvailableDocs",
		"/aiserver.v1.DashboardService/GetEffectiveUserPlugins",
		"/aiserver.v1.DashboardService/GetUserPrivacyMode",
		"/agent.v1.AgentService/UpdateConversationMetadata",
		"/aiserver.v1.NetworkService/IsConnected",
		"/aiserver.v1.AiService/KnowledgeBaseList":
		return []byte{}, true
	case "/aiserver.v1.DashboardService/GetCurrentPeriodUsage":
		return encodePeriodUsage(), true
	case "/aiserver.v1.DashboardService/GetUsageLimitStatusAndActiveGrants":
		return encodeUsageLimitStatus(), true
	case "/aiserver.v1.AiService/KnowledgeBaseAdd",
		"/aiserver.v1.AiService/KnowledgeBaseUpdate",
		"/aiserver.v1.AiService/KnowledgeBaseRemove",
		"/aiserver.v1.AnalyticsService/BootstrapStatsig":
		return []byte{}, true
	}
	return nil, false
}

func encodePeriodUsage() []byte {
	now := time.Now().UnixMilli()
	var plan []byte
	plan = AppendInt32(plan, 1, 0)
	plan = AppendInt32(plan, 2, 20000)
	plan = AppendInt32(plan, 4, 20000)
	plan = AppendInt32(plan, 5, 20000)
	plan = AppendBool(plan, 6, false)
	plan = AppendString(plan, 7, "NovaDesk local account is active.")
	plan = AppendInt32(plan, 8, 0)
	plan = AppendInt32(plan, 9, 0)
	var out []byte
	out = AppendInt64(out, 1, now-30*24*3600*1000)
	out = AppendInt64(out, 2, now+10*365*24*3600*1000)
	out = AppendBytes(out, 3, plan)
	out = AppendBytes(out, 4, AppendString(nil, 8, "user"))
	out = AppendInt32(out, 5, 99999999)
	out = AppendBool(out, 6, true)
	out = AppendString(out, 7, "Local account active")
	out = AppendString(out, 11, "Local account active")
	out = AppendString(out, 12, "Local account active")
	return out
}

func encodeUsageLimitStatus() []byte {
	var status []byte
	status = AppendBool(status, 1, false)
	status = AppendBool(status, 6, true)
	status = AppendBool(status, 8, false)
	return AppendBytes(nil, 1, status)
}

// StripeProfileJSON is the local subscription profile for /auth/stripe_profile.
var StripeProfileJSON = json.RawMessage(`{
  "membershipType": "ultra",
  "individualMembershipType": "ultra",
  "subscriptionStatus": "active",
  "lastPaymentFailed": false,
  "pendingCancellationDate": null,
  "daysRemainingOnTrial": 0,
  "paymentId": "cursor-local-user",
  "isTeamMember": false
}`)
