package cursor

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
)

const maxToolRounds = 40

// conversationStore keeps the model transcript by Cursor conversation id for
// follow-up turns within this NovaDesk process.
type conversationStore struct {
	mu sync.Mutex
	m  map[string][]oaiMessage
}

var conversations = &conversationStore{m: map[string][]oaiMessage{}}

func (c *conversationStore) get(id string) []oaiMessage {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]oaiMessage(nil), c.m[id]...)
}

func (c *conversationStore) set(id string, msgs []oaiMessage) {
	if id == "" {
		return
	}
	c.mu.Lock()
	c.m[id] = append([]oaiMessage(nil), msgs...)
	c.mu.Unlock()
}

func startRun(s *session, req *agentv1.AgentRunRequest) (*runCtl, error) {
	modelID := ""
	if req.RequestedModel != nil {
		modelID = req.RequestedModel.ModelId
	}
	if modelID == "" && req.ModelDetails != nil {
		modelID = req.ModelDetails.ModelId
	}
	if modelID == "" {
		return nil, errors.New("Cursor Run does not select a model")
	}
	model, ok := Lookup(modelID)
	if !ok {
		return nil, fmt.Errorf("Cursor model %q is not in NovaDesk's catalog", modelID)
	}
	convID := ""
	if req.ConversationId != nil {
		convID = *req.ConversationId
	}
	if convID == "" {
		convID = s.id
	}
	ctx, cancel := context.WithCancel(context.Background())
	ctl := &runCtl{
		cancel: cancel, done: make(chan runOutcome, 1),
		execs: map[uint32]chan execEvent{}, ints: map[uint32]chan *agentv1.InteractionResponse{},
	}
	stored := conversations.get(convID)
	system, built, err := buildConversation(req)
	if err != nil {
		cancel()
		return nil, err
	}
	history := stored
	if len(history) == 0 {
		history = built
	} else {
		// a new user turn: take it from the request action
		if ua, ok := actionUserMessage(req.Action); ok {
			text := ""
			if ua.UserMessage != nil {
				text = strings.TrimSpace(ua.UserMessage.Text)
			}
			var prepend []string
			for _, p := range ua.PrependUserMessages {
				if t := strings.TrimSpace(p.GetText()); t != "" {
					prepend = append(prepend, t)
				}
			}
			if text != "" || len(prepend) > 0 {
				full := text
				if len(prepend) > 0 {
					full = strings.TrimSpace(strings.Join(append(prepend, text), "\n\n"))
				}
				if full != "" {
					dup := len(history) > 0 && history[len(history)-1].Role == "user" && history[len(history)-1].Content == full
					if !dup {
						history = append(history, oaiMessage{Role: "user", Content: full})
					}
				}
			}
		}
	}
	msgs := make([]oaiMessage, 0, len(history)+1)
	if system != "" {
		msgs = append(msgs, oaiMessage{Role: "system", Content: system})
	}
	msgs = append(msgs, history...)
	go func() {
		out := runAgent(ctx, s, ctl, model, convID, msgs)
		ctl.done <- out
	}()
	return ctl, nil
}

func runAgent(ctx context.Context, s *session, ctl *runCtl, model Model, convID string, msgs []oaiMessage) runOutcome {
	tools := modelTools()
	var nextExec uint32 = 1
	for round := 0; round < maxToolRounds; round++ {
		if ctx.Err() != nil {
			return runOutcome{cancelled: true}
		}
		thinkingAt := time.Time{}
		cb := streamCallbacks{
			OnText: func(t string) error {
				s.emitMessage(textDeltaEvent(t))
				return nil
			},
			OnThinking: func(t string) error {
				if thinkingAt.IsZero() {
					thinkingAt = time.Now()
				}
				s.emitMessage(thinkingDeltaEvent(t))
				return nil
			},
			OnToolStart: func(callID, name, modelCallID string) error {
				card := toolCard(name, callID, map[string]any{}, modelCallID)
				s.emitMessage(partialToolCallEvent(callID, card, "", modelCallID))
				return nil
			},
		}
		turn, err := callGateway(ctx, model.Entry.ID, msgs, tools, cb)
		if err != nil {
			if ctx.Err() != nil {
				return runOutcome{cancelled: true}
			}
			return runOutcome{err: err}
		}
		if !thinkingAt.IsZero() {
			ms := int32(time.Since(thinkingAt).Milliseconds())
			if ms < 1 {
				ms = 1
			}
			s.emitMessage(thinkingCompletedEvent(ms))
		}
		if turn.Usage.Output > 0 {
			s.emitMessage(tokenDeltaEvent(int32(turn.Usage.Output)))
		}
		assistant := oaiMessage{Role: "assistant"}
		if turn.Text != "" {
			assistant.Content = turn.Text
		}
		var calls []oaiToolCall
		for _, tc := range turn.ToolCalls {
			calls = append(calls, oaiToolCall{ID: tc.ID, Type: "function", Function: oaiToolFunc{Name: tc.Name, Arguments: tc.Arguments}})
		}
		assistant.ToolCalls = calls
		msgs = append(msgs, assistant)
		save := func() {
			out := make([]oaiMessage, 0, len(msgs))
			for _, m := range msgs {
				if m.Role != "system" {
					out = append(out, m)
				}
			}
			conversations.set(convID, out)
		}
		if len(turn.ToolCalls) == 0 {
			save()
			s.emitMessage(turnEndedEvent(turn.Usage))
			return runOutcome{}
		}
		for _, tc := range turn.ToolCalls {
			if ctx.Err() != nil {
				return runOutcome{cancelled: true}
			}
			text, isErr := executeTool(ctx, s, ctl, &nextExec, tc, turn.ModelCallID)
			if isErr && !strings.HasPrefix(text, "Error") {
				text = "Error: " + text
			}
			if text == "" {
				text = "(no output)"
			}
			msgs = append(msgs, oaiMessage{Role: "tool", ToolCallID: tc.ID, Content: text})
		}
		save()
	}
	return runOutcome{err: errors.New("too many tool rounds")}
}

func executeTool(ctx context.Context, s *session, ctl *runCtl, nextExec *uint32, tc modelToolCall, modelCallID string) (string, bool) {
	args := parseToolArgs(tc.Arguments)
	card := toolCard(tc.Name, tc.ID, args, modelCallID)
	s.emitMessage(toolCallStartedEvent(tc.ID, card, modelCallID))
	if text, localCard := localToolResult(tc.Name, args, tc.ID); localCard != nil {
		now := uint64(time.Now().UnixMilli())
		localCard.StartedAtMs = &now
		localCard.CompletedAtMs = &now
		s.emitMessage(toolCallCompletedEvent(tc.ID, localCard, modelCallID))
		return text, false
	}
	id := *nextExec
	*nextExec++
	msg, _ := buildExecMessage(id, tc.ID, tc.Name, args)
	if msg == nil {
		now := uint64(time.Now().UnixMilli())
		card.CompletedAtMs = &now
		s.emitMessage(toolCallCompletedEvent(tc.ID, card, modelCallID))
		return fmt.Sprintf("unsupported tool %s", tc.Name), true
	}
	ch := ctl.registerExec(id)
	defer ctl.unregisterExec(id)
	s.emitMessage(msg)
	var stdout, stderr strings.Builder
	for {
		select {
		case <-ctx.Done():
			return "tool run was cancelled", true
		case ev := <-ch:
			if ev.err != "" {
				completeCard(s, card, tc.ID, modelCallID)
				return ev.err, true
			}
			if ev.close {
				completeCard(s, card, tc.ID, modelCallID)
				return "Cursor closed the exec stream before returning a result", true
			}
			text, isErr, done := renderExecResult(tc.Name, ev.msg, &stdout, &stderr, nil)
			if !done {
				continue
			}
			completeCard(s, card, tc.ID, modelCallID)
			return text, isErr
		}
	}
}

func completeCard(s *session, card *agentv1.ToolCall, callID, modelCallID string) {
	now := uint64(time.Now().UnixMilli())
	card.CompletedAtMs = &now
	s.emitMessage(toolCallCompletedEvent(callID, card, modelCallID))
}
