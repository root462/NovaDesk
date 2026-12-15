package cursor

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/root462/NovaDesk/internal/gateway"
)

type oaiToolCall struct {
	ID       string      `json:"id"`
	Type     string      `json:"type"`
	Function oaiToolFunc `json:"function"`
}

type oaiToolFunc struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type oaiMessage struct {
	Role       string        `json:"role"`
	Content    any           `json:"content,omitempty"`
	ToolCalls  []oaiToolCall `json:"tool_calls,omitempty"`
	ToolCallID string        `json:"tool_call_id,omitempty"`
}

type oaiTool struct {
	Type     string      `json:"type"`
	Function oaiFunctDef `json:"function"`
}

type oaiFunctDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

type modelToolCall struct {
	ID        string
	Name      string
	Arguments string
}

type modelTurn struct {
	Text        string
	Thinking    string
	ModelCallID string
	ToolCalls   []modelToolCall
	Usage       tokenUsage
}

type streamCallbacks struct {
	OnText      func(string) error
	OnThinking  func(string) error
	OnToolStart func(callID, name, modelCallID string) error
	OnToolArgs  func(callID, delta, modelCallID string) error
}

var gatewayBase = gateway.URL

var gatewayClient = &http.Client{Transport: &http.Transport{
	Proxy: nil, ForceAttemptHTTP2: false, IdleConnTimeout: 90 * time.Second,
}}

type chatChunk struct {
	ID      string `json:"id"`
	Choices []struct {
		Delta struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				Index    int    `json:"index"`
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"delta"`
		Message struct {
			Content          string `json:"content"`
			ReasoningContent string `json:"reasoning_content"`
			Reasoning        string `json:"reasoning"`
			ToolCalls        []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens      int64 `json:"prompt_tokens"`
		CompletionTokens  int64 `json:"completion_tokens"`
		CompletionDetails *struct {
			ReasoningTokens int64 `json:"reasoning_tokens"`
		} `json:"completion_tokens_details"`
	} `json:"usage"`
}

func callGateway(ctx context.Context, entryID string, msgs []oaiMessage, tools []oaiTool, cb streamCallbacks) (*modelTurn, error) {
	body := map[string]any{
		"model": entryID, "stream": true, "stream_options": map[string]any{"include_usage": true},
		"messages": msgs,
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	endpoint := gateway.AgentURL(gatewayBase(), AgentID) + "/v1/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+gateway.TokenFor(AgentID))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	resp, err := gatewayClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		msg := strings.TrimSpace(string(b))
		if len(msg) > 500 {
			msg = msg[:500]
		}
		if msg == "" {
			msg = resp.Status
		}
		return nil, fmt.Errorf("model gateway: %s", msg)
	}
	if ct := resp.Header.Get("Content-Type"); strings.Contains(ct, "application/json") {
		return readNonStream(resp.Body, cb)
	}
	return readStream(resp.Body, cb)
}

func readStream(body io.Reader, cb streamCallbacks) (*modelTurn, error) {
	turn := &modelTurn{}
	type accumulating struct {
		id, name, args string
		started        bool
	}
	calls := map[int]*accumulating{}
	var order []int
	sc := bufio.NewScanner(body)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			if data == "[DONE]" {
				break
			}
			continue
		}
		var chunk chatChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.ID != "" && turn.ModelCallID == "" {
			turn.ModelCallID = chunk.ID
		}
		if chunk.Usage != nil {
			turn.Usage.Input = chunk.Usage.PromptTokens
			turn.Usage.Output = chunk.Usage.CompletionTokens
			if chunk.Usage.CompletionDetails != nil {
				turn.Usage.Reason = chunk.Usage.CompletionDetails.ReasoningTokens
			}
		}
		for _, ch := range chunk.Choices {
			d := ch.Delta
			if d.Content != "" {
				turn.Text += d.Content
				if cb.OnText != nil {
					_ = cb.OnText(d.Content)
				}
			}
			thinking := d.ReasoningContent
			if thinking == "" {
				thinking = d.Reasoning
			}
			if thinking != "" {
				turn.Thinking += thinking
				if cb.OnThinking != nil {
					_ = cb.OnThinking(thinking)
				}
			}
			for _, td := range d.ToolCalls {
				acc := calls[td.Index]
				if acc == nil {
					acc = &accumulating{}
					calls[td.Index] = acc
					order = append(order, td.Index)
				}
				if acc.id == "" && td.ID != "" {
					acc.id = td.ID
				}
				if acc.name == "" && td.Function.Name != "" {
					acc.name = td.Function.Name
				}
				if !acc.started && (acc.id != "" || acc.name != "") {
					acc.started = true
					if acc.id == "" {
						acc.id = fmt.Sprintf("call_%d_%d", td.Index, time.Now().UnixNano())
					}
					if cb.OnToolStart != nil {
						_ = cb.OnToolStart(acc.id, acc.name, turn.ModelCallID)
					}
				}
				if td.Function.Arguments != "" {
					acc.args += td.Function.Arguments
					if cb.OnToolArgs != nil && acc.started {
						_ = cb.OnToolArgs(acc.id, td.Function.Arguments, turn.ModelCallID)
					}
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return turn, err
	}
	for _, idx := range order {
		acc := calls[idx]
		if acc.id == "" {
			acc.id = fmt.Sprintf("call_%d", idx)
		}
		turn.ToolCalls = append(turn.ToolCalls, modelToolCall{ID: acc.id, Name: acc.name, Arguments: acc.args})
	}
	return turn, nil
}

func readNonStream(body io.Reader, cb streamCallbacks) (*modelTurn, error) {
	b, err := io.ReadAll(io.LimitReader(body, 8<<20))
	if err != nil {
		return nil, err
	}
	var chunk chatChunk
	if err := json.Unmarshal(b, &chunk); err != nil {
		return nil, err
	}
	turn := &modelTurn{ModelCallID: chunk.ID}
	if chunk.Usage != nil {
		turn.Usage.Input = chunk.Usage.PromptTokens
		turn.Usage.Output = chunk.Usage.CompletionTokens
		if chunk.Usage.CompletionDetails != nil {
			turn.Usage.Reason = chunk.Usage.CompletionDetails.ReasoningTokens
		}
	}
	for _, ch := range chunk.Choices {
		m := ch.Message
		if m.Content != "" {
			turn.Text += m.Content
			if cb.OnText != nil {
				_ = cb.OnText(m.Content)
			}
		}
		thinking := m.ReasoningContent
		if thinking == "" {
			thinking = m.Reasoning
		}
		if thinking != "" {
			turn.Thinking += thinking
			if cb.OnThinking != nil {
				_ = cb.OnThinking(thinking)
			}
		}
		for i, tc := range m.ToolCalls {
			id := tc.ID
			if id == "" {
				id = fmt.Sprintf("call_%d", i)
			}
			turn.ToolCalls = append(turn.ToolCalls, modelToolCall{ID: id, Name: tc.Function.Name, Arguments: tc.Function.Arguments})
			if cb.OnToolStart != nil {
				_ = cb.OnToolStart(id, tc.Function.Name, turn.ModelCallID)
			}
			if cb.OnToolArgs != nil && tc.Function.Arguments != "" {
				_ = cb.OnToolArgs(id, tc.Function.Arguments, turn.ModelCallID)
			}
		}
	}
	return turn, nil
}
