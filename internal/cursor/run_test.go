package cursor

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"google.golang.org/protobuf/proto"
)

func TestRunAgentStreamsTextAndEnds(t *testing.T) {
	saveCatalog(t)
	oldBase, oldIdle := gatewayBase, continuationIdle
	continuationIdle = 50 * time.Millisecond
	t.Cleanup(func() { gatewayBase, continuationIdle = oldBase, oldIdle })
	var gotAuth, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth, gotPath = r.Header.Get("Authorization"), r.URL.Path
		var body map[string]any
		json.NewDecoder(r.Body).Decode(&body)
		if body["model"] != "relay/m1" {
			t.Errorf("gateway model = %v", body["model"])
		}
		if body["stream"] != true {
			t.Errorf("gateway stream = %v", body["stream"])
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		fmt.Fprint(w, "data: {\"id\":\"chatcmpl-1\",\"choices\":[{\"delta\":{\"content\":\"Hello\"}}]}\n\n")
		fl.Flush()
		fmt.Fprint(w, "data: {\"id\":\"chatcmpl-1\",\"choices\":[{\"delta\":{\"content\":\" world\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"chatcmpl-1\",\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":10,\"completion_tokens\":5}}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	gatewayBase = func() string { return srv.URL }

	ts := httptest.NewServer(Handler{})
	defer ts.Close()
	req := newRunRequest(t, ts.URL, "req-text", func(seq int64, msg *agentv1.AgentClientMessage) {
		if seq == 0 {
			postAppend(t, ts.URL, "req-text", 0, textRunMessage("relay/m1"))
		}
	})
	frames := readFrames(t, req)
	if gotAuth != "Bearer novadesk-cursor" || gotPath != "/agent/cursor/v1/chat/completions" {
		t.Fatalf("gateway request auth %q path %q", gotAuth, gotPath)
	}
	var texts []string
	var endSeen, turnSeen bool
	for _, f := range frames {
		if f[0]&cursorproto.EndStreamFlag != 0 {
			endSeen = true
			continue
		}
		var m agentv1.AgentServerMessage
		if err := proto.Unmarshal(f[5:], &m); err != nil {
			t.Fatalf("frame payload: %v", err)
		}
		if u := m.GetInteractionUpdate(); u != nil {
			if td := u.GetTextDelta(); td != nil {
				texts = append(texts, td.Text)
			}
			if u.GetTurnEnded() != nil {
				turnSeen = true
				if u.GetTurnEnded().GetOutputTokens() != 5 {
					t.Errorf("turn ended tokens %v", u.GetTurnEnded().GetOutputTokens())
				}
			}
		}
	}
	if strings.Join(texts, "") != "Hello world" || !turnSeen || !endSeen {
		t.Fatalf("texts %v turnEnded %v end %v", texts, turnSeen, endSeen)
	}
}

func TestRunAgentToolLoopShell(t *testing.T) {
	saveCatalog(t)
	oldBase, oldIdle := gatewayBase, continuationIdle
	continuationIdle = 50 * time.Millisecond
	t.Cleanup(func() { gatewayBase, continuationIdle = oldBase, oldIdle })
	var mu sync.Mutex
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		n := calls
		mu.Unlock()
		var body struct {
			Messages []oaiMessage `json:"messages"`
			Tools    []any        `json:"tools"`
		}
		json.NewDecoder(r.Body).Decode(&body)
		if len(body.Tools) == 0 {
			t.Error("tools not sent to gateway")
		}
		w.Header().Set("Content-Type", "text/event-stream")
		fl := w.(http.Flusher)
		if n == 1 {
			fmt.Fprint(w, "data: {\"id\":\"m1\",\"choices\":[{\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call-1\",\"type\":\"function\",\"function\":{\"name\":\"Shell\",\"arguments\":\"{\\\"command\\\":\\\"echo hi\\\"}\"}}]}}]}\n\n")
			fmt.Fprint(w, "data: {\"id\":\"m1\",\"choices\":[{\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n")
			fmt.Fprint(w, "data: [DONE]\n\n")
			return
		}
		foundTool := false
		for _, m := range body.Messages {
			if m.Role == "tool" && m.ToolCallID == "call-1" && strings.Contains(fmt.Sprint(m.Content), "hi") {
				foundTool = true
			}
		}
		if !foundTool {
			t.Errorf("second gateway call lacks tool result: %+v", body.Messages)
		}
		fmt.Fprint(w, "data: {\"id\":\"m2\",\"choices\":[{\"delta\":{\"content\":\"Done\"}}]}\n\n")
		fmt.Fprint(w, "data: {\"id\":\"m2\",\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n")
		fmt.Fprint(w, "data: [DONE]\n\n")
		fl.Flush()
	}))
	defer srv.Close()
	gatewayBase = func() string { return srv.URL }

	ts := httptest.NewServer(Handler{})
	defer ts.Close()
	go func() {
		postAppend(t, ts.URL, "req-tool", 0, textRunMessage("relay/m2"))
	}()
	resp := startRunSSE(t, ts.URL, "req-tool")
	defer resp.Body.Close()
	sawExec := false
	var execID uint32
	var texts []string
	br := newFrameReader(resp.Body)
	seq := int64(1)
	for {
		frame, err := br.next()
		if err != nil {
			t.Fatal(err)
		}
		if frame[0]&cursorproto.EndStreamFlag != 0 {
			break
		}
		var m agentv1.AgentServerMessage
		if err := proto.Unmarshal(frame[5:], &m); err != nil {
			t.Fatal(err)
		}
		if ex := m.GetExecServerMessage(); ex != nil {
			sawExec = true
			execID = ex.Id
			if ex.GetExecId() != "call-1" || ex.GetShellStreamArgs().GetCommand() != "echo hi" {
				t.Fatalf("exec server message %+v", ex)
			}
			// stream stdout then exit as Cursor would
			postAppend(t, ts.URL, "req-tool", seq, execMessage(execID, "call-1", &agentv1.ExecClientMessage{
				Id: execID, ExecId: "call-1",
				Message: &agentv1.ExecClientMessage_ShellStream{ShellStream: &agentv1.ShellStream{
					Event: &agentv1.ShellStream_Stdout{Stdout: &agentv1.ShellStreamStdout{Data: "hi\n"}},
				}},
			}))
			seq++
			postAppend(t, ts.URL, "req-tool", seq, execMessage(execID, "call-1", &agentv1.ExecClientMessage{
				Id: execID, ExecId: "call-1",
				Message: &agentv1.ExecClientMessage_ShellStream{ShellStream: &agentv1.ShellStream{
					Event: &agentv1.ShellStream_Exit{Exit: &agentv1.ShellStreamExit{Code: 0, Cwd: "/tmp"}},
				}},
			}))
			seq++
		}
		if u := m.GetInteractionUpdate(); u != nil {
			if td := u.GetTextDelta(); td != nil {
				texts = append(texts, td.Text)
			}
		}
	}
	if !sawExec {
		t.Fatal("no ExecServerMessage sent")
	}
	if strings.Join(texts, "") != "Done" {
		t.Fatalf("texts %v", texts)
	}
}

func startRunSSE(t *testing.T, base, requestID string) *http.Response {
	t.Helper()
	body := cursorproto.EncodeEnvelope(0, cursorproto.AppendString(nil, 1, requestID))
	resp, err := http.Post(base+"/agent.v1.AgentService/RunSSE", "application/connect+proto", strings.NewReader(string(body)))
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("RunSSE status %d %s", resp.StatusCode, b)
	}
	return resp
}

func newRunRequest(t *testing.T, base, id string, _ func(int64, *agentv1.AgentClientMessage)) *http.Response {
	t.Helper()
	respCh := make(chan *http.Response, 1)
	go func() { respCh <- startRunSSE(t, base, id) }()
	time.Sleep(50 * time.Millisecond)
	postAppend(t, base, id, 0, textRunMessage("relay/m1"))
	select {
	case resp := <-respCh:
		return resp
	case <-time.After(3 * time.Second):
		t.Fatal("RunSSE request did not return headers")
		return nil
	}
}

func textRunMessage(modelID string) *agentv1.AgentClientMessage {
	return &agentv1.AgentClientMessage{Message: &agentv1.AgentClientMessage_RunRequest{RunRequest: &agentv1.AgentRunRequest{
		RequestedModel: &agentv1.RequestedModel{ModelId: ModelHash(modelID)},
		Action: &agentv1.ConversationAction{Action: &agentv1.ConversationAction_UserMessageAction{
			UserMessageAction: &agentv1.UserMessageAction{UserMessage: &agentv1.UserMessage{Text: "hi", MessageId: "u1"}},
		}},
	}}}
}

func execMessage(id uint32, execID string, inner *agentv1.ExecClientMessage) *agentv1.AgentClientMessage {
	return &agentv1.AgentClientMessage{Message: &agentv1.AgentClientMessage_ExecClientMessage{ExecClientMessage: inner}}
}

func postAppend(t *testing.T, base, requestID string, seq int64, msg *agentv1.AgentClientMessage) {
	t.Helper()
	payload, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	rid := cursorproto.AppendString(nil, 1, requestID)
	req := cursorproto.AppendBytes(nil, 2, rid)
	req = cursorproto.AppendInt64(req, 3, seq)
	req = cursorproto.AppendBytes(req, 4, payload)
	frame := cursorproto.EncodeEnvelope(0, req)
	resp, err := http.Post(base+"/aiserver.v1.BidiService/BidiAppend", "application/proto", strings.NewReader(string(frame)))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("BidiAppend status %d %s", resp.StatusCode, b)
	}
}

type frameReader struct {
	r   io.Reader
	buf []byte
}

func newFrameReader(r io.Reader) *frameReader { return &frameReader{r: r} }

func (f *frameReader) next() ([]byte, error) {
	head := make([]byte, 5)
	if _, err := io.ReadFull(f.r, head); err != nil {
		return nil, err
	}
	n := int(head[1])<<24 | int(head[2])<<16 | int(head[3])<<8 | int(head[4])
	payload := make([]byte, n)
	if _, err := io.ReadFull(f.r, payload); err != nil {
		return nil, err
	}
	return append(head, payload...), nil
}

func readFrames(t *testing.T, resp *http.Response) [][]byte {
	t.Helper()
	defer resp.Body.Close()
	br := newFrameReader(resp.Body)
	var out [][]byte
	for {
		f, err := br.next()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, f)
		if f[0]&cursorproto.EndStreamFlag != 0 {
			return out
		}
	}
}
