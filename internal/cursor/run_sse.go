package cursor

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"github.com/root462/NovaDesk/internal/cursorproto"
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"google.golang.org/protobuf/proto"
)

// runSSERouteWait is how long RunSSE waits for the turn's first BidiAppend,
// which picks the model and so the route (as cursor-byok waits for too).
const runSSERouteWait = 5 * time.Second

func handleRunSSE(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	requestID, err := cursorproto.DecodeBidiRequestID(body)
	if err != nil || requestID == "" {
		http.Error(w, "RunSSE request_id is required", http.StatusBadRequest)
		return
	}
	if routes.wait(requestID, runSSERouteWait) == routeUpstream {
		r.Body = io.NopCloser(bytes.NewReader(body))
		forwardStream(w, r)
		return
	}
	sess := sessions.getOrCreate(requestID)
	subID, history, ch := sess.subscribe()
	defer sess.unsubscribe(subID)

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connect-Protocol-Version", "1")
	w.WriteHeader(http.StatusOK)
	flusher, _ := w.(http.Flusher)
	flush := func() {
		if flusher != nil {
			flusher.Flush()
		}
	}
	flush()
	writeFrame := func(frame []byte) bool {
		if _, err := w.Write(frame); err != nil {
			return false
		}
		flush()
		return true
	}
	for _, frame := range history {
		if !writeFrame(frame) {
			sess.Disconnect()
			return
		}
		if len(frame) > 0 && frame[0]&cursorproto.EndStreamFlag != 0 {
			return
		}
	}
	for {
		select {
		case frame, ok := <-ch:
			if !ok {
				return
			}
			if !writeFrame(frame) {
				sess.Disconnect()
				return
			}
			if len(frame) > 0 && frame[0]&cursorproto.EndStreamFlag != 0 {
				return
			}
		case <-r.Context().Done():
			sess.Disconnect()
			return
		}
	}
}

func handleBidiAppend(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 64<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	req, err := cursorproto.DecodeBidiAppend(body)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	var msg agentv1.AgentClientMessage
	if err := proto.Unmarshal(req.Payload, &msg); err != nil {
		http.Error(w, "invalid AgentClientMessage: "+err.Error(), http.StatusBadRequest)
		return
	}
	local := true
	if id := runModelID(&msg); id != "" {
		local = isLocalModel(id)
	} else if rt, ok := routes.lookup(req.RequestID); ok {
		local = rt == routeLocal
	}
	if !local {
		routes.set(req.RequestID, routeUpstream)
		r.Body = io.NopCloser(bytes.NewReader(body))
		forwardStream(w, r)
		return
	}
	routes.set(req.RequestID, routeLocal)
	sess := sessions.getOrCreate(req.RequestID)
	sess.appendMsg(req.Seqno, &msg)
	writeProto(w, []byte{})
}
