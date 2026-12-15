package cursor

import (
	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
)

func interactionServerUpdate(u *agentv1.InteractionUpdate) *agentv1.AgentServerMessage {
	return &agentv1.AgentServerMessage{
		Message: &agentv1.AgentServerMessage_InteractionUpdate{InteractionUpdate: u},
	}
}

func textDeltaEvent(text string) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_TextDelta{
			TextDelta: &agentv1.TextDeltaUpdate{Text: text},
		},
	})
}

func thinkingDeltaEvent(text string) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_ThinkingDelta{
			ThinkingDelta: &agentv1.ThinkingDeltaUpdate{Text: text},
		},
	})
}

func thinkingCompletedEvent(ms int32) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_ThinkingCompleted{
			ThinkingCompleted: &agentv1.ThinkingCompletedUpdate{ThinkingDurationMs: ms},
		},
	})
}

func tokenDeltaEvent(tokens int32) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_TokenDelta{
			TokenDelta: &agentv1.TokenDeltaUpdate{Tokens: tokens},
		},
	})
}

func heartbeatEvent() *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_Heartbeat{Heartbeat: &agentv1.HeartbeatUpdate{}},
	})
}

type tokenUsage struct {
	Input  int64
	Output int64
	Reason int64
}

func turnEndedEvent(u tokenUsage) *agentv1.AgentServerMessage {
	t := &agentv1.TurnEndedUpdate{}
	if u.Input > 0 {
		t.InputTokens = &u.Input
	}
	if u.Output > 0 {
		t.OutputTokens = &u.Output
	}
	if u.Reason > 0 {
		t.ReasoningTokens = &u.Reason
	}
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_TurnEnded{TurnEnded: t},
	})
}

func partialToolCallEvent(callID string, tc *agentv1.ToolCall, argsDelta, modelCallID string) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_PartialToolCall{
			PartialToolCall: &agentv1.PartialToolCallUpdate{
				CallId: callID, ToolCall: tc, ArgsTextDelta: argsDelta, ModelCallId: modelCallID,
			},
		},
	})
}

func toolCallCompletedEvent(callID string, tc *agentv1.ToolCall, modelCallID string) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_ToolCallCompleted{
			ToolCallCompleted: &agentv1.ToolCallCompletedUpdate{
				CallId: callID, ToolCall: tc, ModelCallId: modelCallID,
			},
		},
	})
}

func toolCallStartedEvent(callID string, tc *agentv1.ToolCall, modelCallID string) *agentv1.AgentServerMessage {
	return interactionServerUpdate(&agentv1.InteractionUpdate{
		Message: &agentv1.InteractionUpdate_ToolCallStarted{
			ToolCallStarted: &agentv1.ToolCallStartedUpdate{
				CallId: callID, ToolCall: tc, ModelCallId: modelCallID,
			},
		},
	})
}
