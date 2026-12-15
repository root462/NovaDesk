package cursorproto

import (
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"

	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"github.com/root462/NovaDesk/internal/testenv"
	"google.golang.org/protobuf/encoding/protowire"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func TestConnectEnvelopeRoundTrip(t *testing.T) {
	msg := &agentv1.GetDefaultModelForCliResponse{Model: &agentv1.ModelDetails{ModelId: "m1", DisplayName: "M1"}}
	frame, err := EncodeMessage(msg)
	if err != nil {
		t.Fatal(err)
	}
	if len(frame) < 5 || frame[0] != 0 || int(frame[1])<<24|int(frame[2])<<16|int(frame[3])<<8|int(frame[4]) != len(frame)-5 {
		t.Fatalf("bad envelope %x", frame[:min(5, len(frame))])
	}
	var got agentv1.GetDefaultModelForCliResponse
	if err := DecodeUnary(frame, &got); err != nil {
		t.Fatal(err)
	}
	if got.GetModel().GetModelId() != "m1" || got.GetModel().GetDisplayName() != "M1" {
		t.Fatalf("decoded %+v", got.GetModel())
	}
	// raw unframed body is accepted too
	raw := frame[5:]
	var rawGot agentv1.GetDefaultModelForCliResponse
	if err := DecodeUnary(raw, &rawGot); err != nil || rawGot.GetModel().GetModelId() != "m1" {
		t.Fatalf("raw decode %+v err %v", rawGot.GetModel(), err)
	}
	end := EncodeEndStream()
	if end[0] != EndStreamFlag || string(end[5:]) != "{}" {
		t.Fatalf("end stream %x", end)
	}
	if _, err := UnaryPayload(end); err == nil {
		t.Fatal("terminal frame accepted as unary")
	}
	errFrame := EncodeErrorEndStream("permission_denied", "nope")
	if errFrame[0] != EndStreamFlag {
		t.Fatalf("error frame flags %x", errFrame[0])
	}
	var payload struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if err := json.Unmarshal(errFrame[5:], &payload); err != nil || payload.Error.Code != "permission_denied" || payload.Error.Message != "nope" {
		t.Fatalf("error payload %s (%v)", errFrame[5:], err)
	}
	frames, err := DecodeFrames(append(append([]byte{}, frame...), end...))
	if err != nil || len(frames) != 2 || frames[1].Flags != EndStreamFlag {
		t.Fatalf("frames %+v err %v", frames, err)
	}
	if _, err := DecodeFrames([]byte{0, 0, 0}); err == nil {
		t.Fatal("truncated envelope decoded")
	}
}

func bidiPayload(data, binary []byte, seq int64, reqID string) []byte {
	var rid []byte
	rid = AppendString(rid, 1, reqID)
	var out []byte
	if data != nil {
		out = AppendString(out, 1, string(data))
	}
	out = AppendBytes(out, 2, rid)
	out = AppendInt64(out, 3, seq)
	if binary != nil {
		out = AppendBytes(out, 4, binary)
	}
	return out
}

func TestDecodeBidiAppend(t *testing.T) {
	msg := []byte("agent-client-message")
	req := bidiPayload([]byte(hex.EncodeToString(msg)), nil, 4, "req-1")
	got, err := DecodeBidiAppend(EncodeEnvelope(0, req))
	if err != nil {
		t.Fatal(err)
	}
	if got.RequestID != "req-1" || got.Seqno != 4 || string(got.Payload) != string(msg) {
		t.Fatalf("hex append %+v", got)
	}
	// data wins over data_binary
	req = bidiPayload([]byte("6162"), []byte("other"), 5, "req-2")
	got, err = DecodeBidiAppend(req)
	if err != nil || string(got.Payload) != "ab" || got.RequestID != "req-2" {
		t.Fatalf("binary append %+v err %v", got, err)
	}
	// binary alone
	req = bidiPayload(nil, msg, 6, "req-3")
	got, err = DecodeBidiAppend(req)
	if err != nil || string(got.Payload) != string(msg) {
		t.Fatalf("data_binary %+v err %v", got, err)
	}
	for name, body := range map[string][]byte{
		"no request id": bidiPayload([]byte("61"), nil, 1, ""),
		"no payload":    bidiPayload(nil, nil, 1, "r"),
		"bad hex":       bidiPayload([]byte("zz"), nil, 1, "r"),
		"truncated":     {0xff},
	} {
		if _, err := DecodeBidiAppend(body); err == nil {
			t.Errorf("%s: decoded without error", name)
		}
	}
}

func fieldNumbers(b []byte) []protowire.Number {
	var out []protowire.Number
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return out
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return out
		}
		out = append(out, num)
		b = b[m:]
	}
	return out
}

func TestEncodeAvailableModelsAndStubs(t *testing.T) {
	model := AvailableModel{
		Name: "hash1", DisplayName: "Model 1", Tooltip: "tip", SupportsImages: true, SupportsThinking: true,
		Parameters: []Parameter{{ID: "context", Name: "Context", Enums: []EnumValue{{Value: "200k", DisplayName: "200K"}}}},
		Variants:   []Variant{{DisplayName: "Model 1 High", IsDefault: true, Params: []ParameterValue{{ID: "context", Value: "200k"}}, LegacySlug: "hash1-200k-high"}},
	}
	body := EncodeAvailableModels([]AvailableModel{model})
	nums := fieldNumbers(body)
	if len(nums) != 2 || nums[0] != 1 || nums[1] != 2 {
		t.Fatalf("top-level fields %v", nums)
	}
	// decode field 2 payload and check its fields include name(1), display(17), images(10), variant(30)
	_, typ, n := protowire.ConsumeTag(body)
	if typ != protowire.BytesType {
		t.Fatal("bad name field type")
	}
	_, m := protowire.ConsumeBytes(body[n:])
	rest := body[n+m:]
	_, typ, n = protowire.ConsumeTag(rest)
	if typ != protowire.BytesType {
		t.Fatal("bad model field type")
	}
	mp, _ := protowire.ConsumeBytes(rest[n:])
	seen := map[protowire.Number]bool{}
	for _, f := range fieldNumbers(mp) {
		seen[f] = true
	}
	for _, want := range []protowire.Number{1, 2, 5, 6, 8, 9, 10, 14, 17, 18, 19, 20, 22, 24, 25, 26, 29, 30, 36, 38, 41, 42} {
		if !seen[want] {
			t.Errorf("AvailableModel missing field %d (seen %v)", want, seen)
		}
	}
	if got := fieldNumbers(EncodeServerConfig()); len(got) != 3 {
		t.Errorf("server config fields %v", got)
	}
	for _, path := range []string{
		"/aiserver.v1.AuthService/GetEmail", "/aiserver.v1.DashboardService/GetMe",
		"/aiserver.v1.DashboardService/GetCurrentPeriodUsage", "/aiserver.v1.NetworkService/IsConnected",
	} {
		if _, ok := EncodeAccountResponse(path); !ok {
			t.Errorf("no local response for %s", path)
		}
	}
	if !json.Valid(StripeProfileJSON) || !strings.Contains(string(StripeProfileJSON), "ultra") {
		t.Error("bad stripe profile json")
	}
	if DefaultModelResponse := EncodeDefaultModelResponse("m"); len(fieldNumbers(DefaultModelResponse)) != 4 {
		t.Errorf("default model fields %v", fieldNumbers(DefaultModelResponse))
	}
}
