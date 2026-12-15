package cursor

import (
	"encoding/json"
	"strings"

	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
)

const defaultSystemPrompt = "You are a coding agent running inside Cursor, served by NovaDesk's local gateway. Use the provided tools to inspect, search and edit the user's workspace when needed. Answer in the user's language. Keep working until the request is handled, then give a concise final answer."

func buildConversation(req *agentv1.AgentRunRequest) (string, []oaiMessage, error) {
	system := defaultSystemPrompt
	if req.CustomSystemPrompt != nil && strings.TrimSpace(*req.CustomSystemPrompt) != "" {
		system = *req.CustomSystemPrompt
	}
	var msgs []oaiMessage
	if req.ConversationState != nil {
		for _, raw := range req.ConversationState.RootPromptMessagesJson {
			if m, ok := checkpointMessage(raw); ok {
				msgs = append(msgs, m...)
			}
		}
	}
	userText := ""
	var prepend []string
	if ua, ok := actionUserMessage(req.Action); ok {
		if ua.UserMessage != nil {
			userText = strings.TrimSpace(ua.UserMessage.Text)
		}
		for _, p := range ua.PrependUserMessages {
			if t := strings.TrimSpace(p.GetText()); t != "" {
				prepend = append(prepend, t)
			}
		}
		if len(msgs) == 0 && ua.ConversationHistory != nil {
			msgs = append(msgs, historyMessages(ua.ConversationHistory)...)
		}
	}
	full := userText
	if len(prepend) > 0 {
		parts := append(prepend, userText)
		full = strings.TrimSpace(strings.Join(parts, "\n\n"))
	}
	if full != "" {
		dup := false
		if n := len(msgs); n > 0 && msgs[n-1].Role == "user" {
			if s, ok := msgs[n-1].Content.(string); ok && strings.TrimSpace(s) == full {
				dup = true
			}
		}
		if !dup {
			msgs = append(msgs, oaiMessage{Role: "user", Content: full})
		}
	}
	// drop a leading duplicate system message from a checkpoint; NovaDesk
	// supplies the system prompt to the model.
	out := msgs[:0]
	for _, m := range msgs {
		if m.Role == "system" {
			continue
		}
		out = append(out, m)
	}
	return system, out, nil
}

func actionUserMessage(action *agentv1.ConversationAction) (*agentv1.UserMessageAction, bool) {
	if action == nil {
		return nil, false
	}
	ua, ok := action.Action.(*agentv1.ConversationAction_UserMessageAction)
	if !ok || ua.UserMessageAction == nil {
		return nil, false
	}
	return ua.UserMessageAction, true
}

type ckptMessage struct {
	Role    string          `json:"role"`
	Content json.RawMessage `json:"content"`
}

type ckptPart struct {
	Type       string          `json:"type"`
	Text       string          `json:"text"`
	ToolCallID string          `json:"toolCallId"`
	ToolName   string          `json:"toolName"`
	Args       json.RawMessage `json:"args"`
	Result     string          `json:"result"`
	IsError    bool            `json:"isError"`
}

func checkpointMessage(raw []byte) ([]oaiMessage, bool) {
	var m ckptMessage
	if json.Unmarshal(raw, &m) != nil || m.Role == "" {
		return nil, false
	}
	switch m.Role {
	case "system":
		return nil, false
	case "user":
		if t := textFromContent(m.Content); t != "" {
			return []oaiMessage{{Role: "user", Content: t}}, true
		}
		return nil, false
	case "assistant":
		var parts []ckptPart
		_ = json.Unmarshal(m.Content, &parts)
		var text strings.Builder
		var calls []oaiToolCall
		for _, p := range parts {
			switch p.Type {
			case "text":
				text.WriteString(p.Text)
			case "tool-call":
				args := strings.TrimSpace(string(p.Args))
				if args == "" || args == "null" {
					args = "{}"
				}
				calls = append(calls, oaiToolCall{ID: p.ToolCallID, Type: "function", Function: oaiToolFunc{Name: p.ToolName, Arguments: args}})
			}
		}
		if text.Len() == 0 && len(calls) == 0 {
			return nil, false
		}
		msg := oaiMessage{Role: "assistant", ToolCalls: calls}
		if text.Len() > 0 {
			msg.Content = text.String()
		}
		return []oaiMessage{msg}, true
	case "tool":
		var parts []ckptPart
		_ = json.Unmarshal(m.Content, &parts)
		if len(parts) == 0 {
			return nil, false
		}
		p := parts[0]
		content := p.Result
		if p.IsError {
			content = "Error: " + content
		}
		return []oaiMessage{{Role: "tool", ToolCallID: p.ToolCallID, Content: content}}, true
	}
	return nil, false
}

func textFromContent(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var parts []ckptPart
	if json.Unmarshal(raw, &parts) == nil {
		var b []string
		for _, p := range parts {
			if p.Type == "text" && strings.TrimSpace(p.Text) != "" {
				b = append(b, p.Text)
			}
		}
		return strings.TrimSpace(strings.Join(b, "\n"))
	}
	return ""
}

func historyMessages(h *agentv1.ConversationHistory) []oaiMessage {
	var out []oaiMessage
	for _, hm := range h.Messages {
		switch m := hm.Message.(type) {
		case *agentv1.ConversationHistoryMessage_User:
			var b []string
			for _, c := range m.User.GetContent() {
				if t := c.GetText(); t != nil && strings.TrimSpace(t.GetText()) != "" {
					b = append(b, t.GetText())
				}
			}
			if t := strings.TrimSpace(strings.Join(b, "\n")); t != "" {
				out = append(out, oaiMessage{Role: "user", Content: t})
			}
		case *agentv1.ConversationHistoryMessage_Assistant:
			var text strings.Builder
			var calls []oaiToolCall
			for _, c := range m.Assistant.GetContent() {
				switch x := c.Content.(type) {
				case *agentv1.ConversationHistoryAssistantContent_Text:
					text.WriteString(x.Text.GetText())
				case *agentv1.ConversationHistoryAssistantContent_ToolCall:
					tc := x.ToolCall
					args := strings.TrimSpace(tc.GetArgsJson())
					if args == "" {
						args = "{}"
					}
					calls = append(calls, oaiToolCall{ID: tc.GetToolCallId(), Type: "function", Function: oaiToolFunc{Name: tc.GetToolName(), Arguments: args}})
				}
			}
			if text.Len() > 0 || len(calls) > 0 {
				msg := oaiMessage{Role: "assistant", ToolCalls: calls}
				if text.Len() > 0 {
					msg.Content = text.String()
				}
				out = append(out, msg)
			}
		case *agentv1.ConversationHistoryMessage_Tool:
			var b []string
			for _, c := range m.Tool.GetContent() {
				if t := c.GetText(); t != nil {
					b = append(b, t.GetText())
				}
			}
			content := strings.Join(b, "\n")
			if m.Tool.GetIsError() {
				content = "Error: " + content
			}
			out = append(out, oaiMessage{Role: "tool", ToolCallID: m.Tool.GetToolCallId(), Content: content})
		}
	}
	return out
}
