package cursor

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"github.com/root462/NovaDesk/internal/cursorproxy"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func stubBuffered(t *testing.T, fn func(*http.Request) (*cursorproxy.BufferedResponse, error)) *[]string {
	t.Helper()
	var paths []string
	old := forwardBuffered
	forwardBuffered = func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		paths = append(paths, r.URL.Path)
		return fn(r)
	}
	t.Cleanup(func() { forwardBuffered = old })
	return &paths
}

func stubStream(t *testing.T, fn func(http.ResponseWriter, *http.Request)) *[]string {
	t.Helper()
	var paths []string
	old := forwardStream
	forwardStream = func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.URL.Path)
		if fn != nil {
			fn(w, r)
			return
		}
		w.Write([]byte("upstream"))
	}
	t.Cleanup(func() { forwardStream = old })
	return &paths
}

func upstreamAvailable() []byte {
	payload := cursorproto.AppendString(nil, 1, "claude-official")
	payload = cursorproto.AppendBytes(payload, 2, []byte{1, 2, 3})
	return cursorproto.EncodeEnvelope(0, payload)
}

func namesOfCatalog(t *testing.T, body []byte) []string {
	t.Helper()
	payload, err := cursorproto.UnaryPayload(body)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for len(payload) > 0 {
		num, typ, n := protowire.ConsumeTag(payload)
		if n < 0 {
			t.Fatal("bad tag")
		}
		payload = payload[n:]
		if typ != protowire.BytesType {
			t.Fatalf("wire type %d", typ)
		}
		v, m := protowire.ConsumeBytes(payload)
		if m < 0 {
			t.Fatal("bad value")
		}
		payload = payload[m:]
		if num == 1 {
			names = append(names, string(v))
		}
	}
	return names
}

func TestOfficialCatalogMergesLocalModels(t *testing.T) {
	saveCatalog(t)
	paths := stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		if r.Header.Get("Authorization") != "Bearer official-token" {
			t.Errorf("Authorization = %q", r.Header.Get("Authorization"))
		}
		return &cursorproxy.BufferedResponse{
			Status: 200, Header: http.Header{"Content-Type": {"application/proto"}}, Body: upstreamAvailable(),
		}, nil
	})
	w := call(t, "/aiserver.v1.AiService/AvailableModels", "Bearer official-token", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/proto" {
		t.Fatalf("available models: %d %s", w.Code, w.Header())
	}
	names := namesOfCatalog(t, w.Body.Bytes())
	want := []string{"claude-official", ModelHash("relay/m1"), ModelHash("relay/m2")}
	if strings.Join(names, ",") != strings.Join(want, ",") {
		t.Fatalf("names %v, want %v", names, want)
	}
	if len(*paths) != 1 {
		t.Fatalf("upstream calls %v", *paths)
	}

	// GetUsableModels merges the same way.
	usable, _ := proto.Marshal(&agentv1.GetUsableModelsResponse{Models: []*agentv1.ModelDetails{{ModelId: "claude-official", DisplayName: "Claude"}}})
	stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		return &cursorproxy.BufferedResponse{
			Status: 200, Header: http.Header{"Content-Type": {"application/proto"}}, Body: cursorproto.EncodeEnvelope(0, usable),
		}, nil
	})
	w = call(t, "/agent.v1.AgentService/GetUsableModels", "Bearer official-token", "")
	payload, err := cursorproto.UnaryPayload(w.Body.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var got agentv1.GetUsableModelsResponse
	if err := proto.Unmarshal(payload, &got); err != nil {
		t.Fatalf("merged usable: %v (%d bytes)", err, w.Body.Len())
	}
	if len(got.Models) != 3 || got.Models[0].ModelId != "claude-official" {
		t.Fatalf("usable models %d %+v", len(got.Models), got.Models)
	}

	// An upstream failure still lists NovaDesk's own models.
	stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		return nil, errors.New("offline")
	})
	w = call(t, "/aiserver.v1.AiService/AvailableModels", "Bearer official-token", "")
	if names := namesOfCatalog(t, w.Body.Bytes()); len(names) != 2 || names[0] != ModelHash("relay/m1") {
		t.Fatalf("fallback names %v", names)
	}
}

func TestLocalAccountSkipsUpstream(t *testing.T) {
	saveCatalog(t)
	paths := stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		t.Error("local account asked upstream")
		return nil, errors.New("no upstream")
	})
	for _, auth := range []string{"", "Bearer " + cursorproxy.LocalToken()} {
		w := call(t, "/aiserver.v1.AiService/AvailableModels", auth, "")
		if names := namesOfCatalog(t, w.Body.Bytes()); len(names) != 2 {
			t.Fatalf("names %v", names)
		}
	}
	if len(*paths) != 0 {
		t.Fatalf("upstream calls %v", *paths)
	}
}

func TestOfficialFreePlanShowsUltra(t *testing.T) {
	old := officialFree
	officialFree = &freeEntitlementCache{}
	t.Cleanup(func() { officialFree = old })
	const auth = "Bearer official-free-token"

	stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		if r.URL.Path != "/auth/stripe_profile" {
			t.Errorf("path %s", r.URL.Path)
		}
		return &cursorproxy.BufferedResponse{
			Status: 200, Header: http.Header{"Content-Type": {"application/json"}},
			Body: []byte(`{"membershipType":"free","subscriptionStatus":"active"}`),
		}, nil
	})
	w := call(t, "/auth/stripe_profile", auth, "")
	var profile struct {
		MembershipType string `json:"membershipType"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &profile); err != nil || profile.MembershipType != "ultra" {
		t.Fatalf("stripe profile %d %s", w.Code, w.Body.Bytes())
	}

	// With the free plan confirmed, usage answers locally and stays Ultra
	// even when upstream blips.
	streams := stubStream(t, nil)
	w = call(t, "/aiserver.v1.DashboardService/GetCurrentPeriodUsage", auth, "")
	if w.Code != 200 || w.Body.Len() == 0 {
		t.Fatalf("period usage %d %q", w.Code, w.Body.Bytes())
	}
	if len(*streams) != 0 {
		t.Fatalf("usage forwarded upstream: %v", *streams)
	}
	stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		return nil, errors.New("offline")
	})
	w = call(t, "/auth/stripe_profile", auth, "")
	if !strings.Contains(w.Body.String(), `"ultra"`) {
		t.Fatalf("cached free stripe profile %s", w.Body.Bytes())
	}

	// A paid official plan is passed through untouched.
	const paid = "Bearer official-pro-token"
	stubBuffered(t, func(r *http.Request) (*cursorproxy.BufferedResponse, error) {
		return &cursorproxy.BufferedResponse{
			Status: 200, Header: http.Header{"Content-Type": {"application/json"}},
			Body: []byte(`{"membershipType":"pro"}`),
		}, nil
	})
	w = call(t, "/auth/stripe_profile", paid, "")
	if strings.TrimSpace(w.Body.String()) != `{"membershipType":"pro"}` {
		t.Fatalf("paid stripe profile %s", w.Body.Bytes())
	}
	streams = stubStream(t, nil)
	_ = call(t, "/aiserver.v1.DashboardService/GetCurrentPeriodUsage", paid, "")
	if len(*streams) != 1 {
		t.Fatalf("paid usage not forwarded: %v", *streams)
	}
}

func postAppendBody(t *testing.T, requestID, modelID string) string {
	t.Helper()
	msg := &agentv1.AgentClientMessage{Message: &agentv1.AgentClientMessage_RunRequest{RunRequest: &agentv1.AgentRunRequest{
		RequestedModel: &agentv1.RequestedModel{ModelId: modelID},
	}}}
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	rid := cursorproto.AppendString(nil, 1, requestID)
	req := cursorproto.AppendBytes(nil, 2, rid)
	req = cursorproto.AppendInt64(req, 3, 0)
	req = cursorproto.AppendBytes(req, 4, payload)
	return string(cursorproto.EncodeEnvelope(0, req))
}

func TestRunRoutesByModel(t *testing.T) {
	saveCatalog(t)
	streams := stubStream(t, nil)

	official := postAppendBody(t, "req-official", "claude-official")
	w := call(t, "/aiserver.v1.BidiService/BidiAppend", "Bearer official-token", official)
	if w.Code != 200 || w.Body.String() != "upstream" {
		t.Fatalf("official BidiAppend %d %q", w.Code, w.Body.String())
	}
	if rt, ok := routes.lookup("req-official"); !ok || rt != routeUpstream {
		t.Fatalf("official route %v %v", rt, ok)
	}
	// RunSSE for that turn follows to upstream with its body intact.
	sse := cursorproto.EncodeEnvelope(0, cursorproto.AppendString(nil, 1, "req-official"))
	w = call(t, "/agent.v1.AgentService/RunSSE", "Bearer official-token", string(sse))
	if w.Body.String() != "upstream" {
		t.Fatalf("official RunSSE %d %q", w.Code, w.Body.String())
	}
	if len(*streams) != 2 {
		t.Fatalf("upstream forwards %v", *streams)
	}

	// A NovaDesk model's turn stays local.
	local := postAppendBody(t, "req-local", ModelHash("relay/m1"))
	w = call(t, "/aiserver.v1.BidiService/BidiAppend", "Bearer official-token", local)
	if w.Code != 200 || w.Body.String() == "upstream" {
		t.Fatalf("local BidiAppend %d %q", w.Code, w.Body.String())
	}
	if rt, ok := routes.lookup("req-local"); !ok || rt != routeLocal {
		t.Fatalf("local route %v %v", rt, ok)
	}
	if len(*streams) != 2 {
		t.Fatalf("local turn forwarded: %v", *streams)
	}
}
