package cursor

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"github.com/root462/NovaDesk/internal/cursorproxy"
	"github.com/root462/NovaDesk/internal/provider"
	"github.com/root462/NovaDesk/internal/testenv"
	"google.golang.org/protobuf/encoding/protowire"
	"google.golang.org/protobuf/proto"
)

func TestMain(m *testing.M) { testenv.Main(m) }

func saveCatalog(t *testing.T) {
	t.Helper()
	if err := provider.Save(provider.Provider{
		ID: "relay", Name: "Relay", Key: "k", Chat: "http://127.0.0.1:1/v1",
		Models: []string{"m1", "m2"},
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { provider.Save(provider.Provider{ID: "relay", Name: "Relay", Key: "k"}) })
}

func TestModelHashStableAndLookup(t *testing.T) {
	before := ModelHash("relay/m1")
	saveCatalog(t)
	if after := ModelHash("relay/m1"); after != before {
		t.Fatal("ModelHash is not stable")
	}
	if ModelHash("relay/m1") == ModelHash("relay/m2") {
		t.Fatal("two models share a hash")
	}
	models := Models()
	if len(models) != 2 {
		t.Fatalf("models = %+v", models)
	}
	if DefaultModelID() != models[0].Hash {
		t.Fatal("DefaultModelID isn't the first model")
	}
	for _, m := range models {
		if got, ok := Lookup(m.Hash); !ok || got.Entry.ID != m.Entry.ID {
			t.Errorf("Lookup(hash) = %+v ok=%v", got, ok)
		}
		if got, ok := Lookup(m.Entry.ID); !ok || got.Hash != m.Hash {
			t.Errorf("Lookup(id) = %+v ok=%v", got, ok)
		}
	}
	if _, ok := Lookup("no-such-model"); ok {
		t.Fatal("unknown model looked up")
	}
}

func TestCatalogEncoding(t *testing.T) {
	saveCatalog(t)
	models := Models()
	body := EncodeAvailableModels(models)
	var names []string
	var modelMsgs int
	for len(body) > 0 {
		num, typ, n := protowire.ConsumeTag(body)
		if n < 0 {
			t.Fatal("bad tag")
		}
		body = body[n:]
		if typ != protowire.BytesType {
			t.Fatalf("unexpected wire type %d", typ)
		}
		v, m := protowire.ConsumeBytes(body)
		if m < 0 {
			t.Fatal("bad value")
		}
		body = body[m:]
		switch num {
		case 1:
			names = append(names, string(v))
		case 2:
			modelMsgs++
		}
	}
	if len(names) != len(models) || modelMsgs != len(models) {
		t.Fatalf("names %v, models %d", names, modelMsgs)
	}
	for i, m := range models {
		if names[i] != m.Hash {
			t.Errorf("name[%d] = %q, want %q", i, names[i], m.Hash)
		}
	}
	usable, err := EncodeUsableModels(models)
	if err != nil {
		t.Fatal(err)
	}
	var resp agentv1.GetUsableModelsResponse
	if err := proto.Unmarshal(usable, &resp); err != nil {
		t.Fatal(err)
	}
	if len(resp.Models) != len(models) {
		t.Fatalf("usable models %d", len(resp.Models))
	}
	md := resp.Models[0]
	if md.ModelId != models[0].Hash || md.DisplayName != models[0].Name || md.ThinkingDetails == nil || md.GetApiKeyCredentials().GetApiKey() != cliLocalModelAPIKey {
		t.Fatalf("usable model details %+v", md)
	}
	def, err := EncodeDefaultModelForCLI(models)
	if err != nil {
		t.Fatal(err)
	}
	var defResp agentv1.GetDefaultModelForCliResponse
	if err := proto.Unmarshal(def, &defResp); err != nil || defResp.GetModel().GetModelId() != models[0].Hash {
		t.Fatalf("default model %+v err %v", defResp.GetModel(), err)
	}
}

func TestContextOptions(t *testing.T) {
	ctxs := contextOptions(0)
	if len(ctxs) != 5 || defaultContext(0) != "200k" {
		t.Fatalf("standard contexts %+v default %q", ctxs, defaultContext(0))
	}
	if got := defaultContext(500000); got != "500k" {
		t.Errorf("500000 -> %q", got)
	}
	ctxs = contextOptions(123456)
	if len(ctxs) != 6 || ctxs[5].Value != "123456" || !strings.Contains(ctxs[5].DisplayName, "Custom") {
		t.Errorf("custom context %+v", ctxs)
	}
	if defaultContext(123456) != "123456" {
		t.Errorf("custom default %q", defaultContext(123456))
	}
	if formatTokenCount(123456) != "123456" || formatTokenCount(200000) != "200K" || formatTokenCount(1000000) != "1M" {
		t.Error("formatTokenCount wrong")
	}
}

func call(t *testing.T, path, auth string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "https://api2.cursor.sh"+path, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	w := httptest.NewRecorder()
	Handler{}.ServeHTTP(w, req)
	return w
}

func TestRouterLocalRoutes(t *testing.T) {
	saveCatalog(t)
	w := call(t, "/aiserver.v1.AiService/AvailableModels", "", "")
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/proto" || w.Body.Len() == 0 {
		t.Fatalf("available models: %d %s", w.Code, w.Header())
	}
	w = call(t, "/agent.v1.AgentService/GetUsableModels", "", "")
	var usable agentv1.GetUsableModelsResponse
	if w.Code != 200 || proto.Unmarshal(w.Body.Bytes(), &usable) != nil || len(usable.Models) != 2 {
		t.Fatalf("usable models: %d %s", w.Code, w.Body.String())
	}
	w = call(t, "/aiserver.v1.AiService/GetServerConfig", "", "")
	if !bytes.Equal(w.Body.Bytes(), cursorproto.EncodeServerConfig()) {
		t.Fatal("server config differs")
	}
	w = call(t, "/aiserver.v1.NetworkService/IsConnected", "", "")
	if !bytes.Equal(w.Body.Bytes(), cursorproto.EncodeEnvelope(0, []byte{})) {
		t.Fatalf("IsConnected body %x", w.Body.Bytes())
	}
	w = call(t, "/aiserver.v1.AiService/GetDefaultModel", "", "")
	if !bytes.Equal(w.Body.Bytes(), cursorproto.EncodeDefaultModelResponse(DefaultModelID())) {
		t.Fatal("default model differs")
	}
	w = call(t, "/aiserver.v1.RemoteAgentHostPresenceService/GetSharedTargetRegistrationState", "", "")
	if !bytes.Equal(w.Body.Bytes(), []byte{0x08, 2, 0x18, 0}) {
		t.Fatalf("presence state %x", w.Body.Bytes())
	}
	token := "Bearer " + cursorproxy.LocalToken()
	w = call(t, "/aiserver.v1.AuthService/GetEmail", token, "")
	if w.Code != 200 || !bytes.Contains(w.Body.Bytes(), []byte("cursor@ai.com")) {
		t.Fatalf("get email %d %q", w.Code, w.Body.Bytes())
	}
	w = call(t, "/auth/stripe_profile", token, "")
	if w.Code != 200 || !strings.Contains(w.Header().Get("Content-Type"), "application/json") || !json.Valid(w.Body.Bytes()) {
		t.Fatalf("stripe profile %d %q", w.Code, w.Body.Bytes())
	}
	w = call(t, "/aiserver.v1.AnalyticsService/BootstrapStatsig", token, "")
	if w.Code != 200 || w.Body.Len() == 0 {
		t.Fatalf("statsig %d", w.Code)
	}
	conf := firstStringField(t, w.Body.Bytes(), 1)
	if !strings.Contains(conf, "nal_agent_retries") || !strings.Contains(conf, "agent_host_local_loop") {
		t.Fatalf("statsig config %s", conf)
	}
	w = call(t, "/aiserver.v1.InferenceService/RunInference", token, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "permission_denied") {
		t.Fatalf("RunInference %d %s", w.Code, w.Body.String())
	}
	w = call(t, "/agent.v1.AgentService/RunSSE", token, "")
	if w.Code != 400 || !strings.Contains(w.Body.String(), "request_id") {
		t.Fatalf("RunSSE without request id: %d %s", w.Code, w.Body.String())
	}
}

func firstStringField(t *testing.T, b []byte, want protowire.Number) string {
	t.Helper()
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			t.Fatal("bad tag")
		}
		b = b[n:]
		if typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				t.Fatal("bad value")
			}
			if num == want {
				return string(v)
			}
			b = b[m:]
			continue
		}
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			t.Fatal("bad field")
		}
		b = b[m:]
	}
	t.Fatalf("no field %d", want)
	return ""
}
