package cursor

import (
	"encoding/json"
	"fmt"
	"strings"

	agentv1 "github.com/root462/NovaDesk/internal/cursorproto/agentv1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func strp(s string) *string { return &s }
func i32p(v int32) *int32   { return &v }
func i64p(v int64) *int64   { return &v }

func modelTools() []oaiTool {
	str := map[string]any{"type": "string"}
	integer := map[string]any{"type": "integer"}
	boolT := map[string]any{"type": "boolean"}
	return []oaiTool{
		{Type: "function", Function: oaiFunctDef{Name: "Shell", Description: "Run a shell command in the user's workspace.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{
				"command": str, "working_directory": str, "description": str, "block_until_ms": integer,
			}, "required": []string{"command"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "Read", Description: "Read a file. Offset is the 1-based first line to return; limit how many lines.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"path": str, "offset": integer, "limit": integer},
			"required": []string{"path"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "Write", Description: "Write a file, replacing its contents.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"path": str, "contents": str},
			"required": []string{"path", "contents"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "Grep", Description: "Search files in the workspace with ripgrep.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{
				"pattern": str, "path": str, "glob": str, "output_mode": str, "-i": boolT,
				"head_limit": integer, "multiline": boolT, "-A": integer, "-B": integer, "-C": integer,
			}, "required": []string{"pattern"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "Glob", Description: "Find files by glob pattern.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"target_directory": str, "glob_pattern": str},
			"required": []string{"glob_pattern"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "Delete", Description: "Delete a file.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"path": str}, "required": []string{"path"},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "TodoWrite", Description: "Update the visible task list.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{
				"merge": boolT,
				"todos": map[string]any{"type": "array", "items": map[string]any{
					"type": "object", "properties": map[string]any{"id": str, "content": str, "status": str},
				}},
			},
		}}},
		{Type: "function", Function: oaiFunctDef{Name: "UpdateCurrentStep", Description: "Show the user what step you are working on now.", Parameters: map[string]any{
			"type": "object", "properties": map[string]any{"current_step": str, "final_summary": str, "completed_subtitle": str},
		}}},
	}
}

func parseToolArgs(raw string) map[string]any {
	out := map[string]any{}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return out
	}
	if json.Unmarshal([]byte(raw), &out) != nil {
		return map[string]any{}
	}
	if out == nil {
		out = map[string]any{}
	}
	return out
}

func argStr(m map[string]any, names ...string) string {
	for _, n := range names {
		if s, ok := m[n].(string); ok && s != "" {
			return s
		}
	}
	return ""
}

func argInt(m map[string]any, names ...string) (int64, bool) {
	for _, n := range names {
		switch v := m[n].(type) {
		case float64:
			return int64(v), true
		case int:
			return int64(v), true
		case int64:
			return v, true
		}
	}
	return 0, false
}

func argBool(m map[string]any, names ...string) (bool, bool) {
	for _, n := range names {
		if b, ok := m[n].(bool); ok {
			return b, true
		}
	}
	return false, false
}

func todoStatus(s string) agentv1.TodoStatus {
	switch strings.ToLower(strings.ReplaceAll(s, "_", "")) {
	case "completed", "done":
		return agentv1.TodoStatus_TODO_STATUS_COMPLETED
	case "inprogress", "active":
		return agentv1.TodoStatus_TODO_STATUS_IN_PROGRESS
	case "cancelled", "canceled":
		return agentv1.TodoStatus_TODO_STATUS_CANCELLED
	default:
		return agentv1.TodoStatus_TODO_STATUS_PENDING
	}
}

// toolCard builds the Cursor ToolCall shown in the UI for one model call.
func toolCard(name, callID string, args map[string]any, modelCallID string) *agentv1.ToolCall {
	tc := &agentv1.ToolCall{ToolCallId: strp(callID)}
	switch strings.ToLower(name) {
	case "shell", "bash":
		tc.Tool = &agentv1.ToolCall_ShellToolCall{ShellToolCall: &agentv1.ShellToolCall{
			Args: &agentv1.ShellArgs{
				Command: argStr(args, "command"), WorkingDirectory: argStr(args, "working_directory"),
				ToolCallId: callID, Timeout: 30000, CloseStdin: true,
				Description: optStr(args, "description"),
			},
			Description: optStr(args, "description"),
		}}
	case "read":
		ra := &agentv1.ReadToolArgs{Path: argStr(args, "path", "file_path", "filePath")}
		if v, ok := argInt(args, "offset"); ok {
			ra.Offset = i32p(int32(v))
		}
		if v, ok := argInt(args, "limit"); ok {
			ra.Limit = i32p(int32(v))
		}
		tc.Tool = &agentv1.ToolCall_ReadToolCall{ReadToolCall: &agentv1.ReadToolCall{Args: ra}}
	case "write":
		content := argStr(args, "contents", "content")
		tc.Tool = &agentv1.ToolCall_EditToolCall{EditToolCall: &agentv1.EditToolCall{
			Args: &agentv1.EditArgs{Path: argStr(args, "path", "file_path", "filePath"), StreamContent: strp(content)},
		}}
	case "grep":
		tc.Tool = &agentv1.ToolCall_GrepToolCall{GrepToolCall: &agentv1.GrepToolCall{Args: grepArgs(callID, args)}}
	case "glob":
		tc.Tool = &agentv1.ToolCall_GlobToolCall{GlobToolCall: &agentv1.GlobToolCall{Args: &agentv1.GlobToolArgs{
			TargetDirectory: optStr(args, "target_directory"), GlobPattern: argStr(args, "glob_pattern", "pattern"),
		}}}
	case "delete":
		tc.Tool = &agentv1.ToolCall_DeleteToolCall{DeleteToolCall: &agentv1.DeleteToolCall{
			Args: &agentv1.DeleteArgs{Path: argStr(args, "path", "file_path", "filePath"), ToolCallId: callID},
		}}
	case "todowrite", "updatecurrentstep":
		// filled by localToolResult
	default:
		tc.Tool = &agentv1.ToolCall_ShellToolCall{ShellToolCall: &agentv1.ShellToolCall{Args: &agentv1.ShellArgs{ToolCallId: callID}}}
	}
	return tc
}

func optStr(m map[string]any, name string) *string {
	if s, ok := m[name].(string); ok && s != "" {
		return &s
	}
	return nil
}

func grepArgs(callID string, args map[string]any) *agentv1.GrepArgs {
	g := &agentv1.GrepArgs{Pattern: argStr(args, "pattern"), ToolCallId: callID}
	if p := argStr(args, "path"); p != "" {
		g.Path = &p
	}
	if v := argStr(args, "glob"); v != "" {
		g.Glob = &v
	}
	if v := argStr(args, "output_mode"); v != "" {
		g.OutputMode = &v
	}
	if v, ok := argBool(args, "-i", "case_insensitive"); ok {
		g.CaseInsensitive = &v
	}
	if v, ok := argInt(args, "head_limit"); ok {
		g.HeadLimit = i32p(int32(v))
	}
	if v, ok := argInt(args, "-A", "context_after"); ok {
		g.ContextAfter = i32p(int32(v))
	}
	if v, ok := argInt(args, "-B", "context_before"); ok {
		g.ContextBefore = i32p(int32(v))
	}
	if v, ok := argInt(args, "-C", "context"); ok {
		g.Context = i32p(int32(v))
	}
	if v, ok := argBool(args, "multiline"); ok {
		g.Multiline = &v
	}
	return g
}

// buildExecMessage makes the ExecServerMessage asking Cursor to run a tool.
func buildExecMessage(id uint32, callID, name string, args map[string]any) (*agentv1.AgentServerMessage, uint32) {
	exec := &agentv1.ExecServerMessage{Id: id, ExecId: callID, AcceptHookAdditionalContexts: func() *bool { b := true; return &b }()}
	switch strings.ToLower(name) {
	case "shell", "bash":
		cmd := argStr(args, "command")
		sa := &agentv1.ShellArgs{
			Command: cmd, WorkingDirectory: argStr(args, "working_directory"), ToolCallId: callID,
			Timeout: 30000, SimpleCommands: []string{cmd}, CloseStdin: true,
			FileOutputThresholdBytes: func() *uint64 { v := uint64(40000); return &v }(),
			Description:              optStr(args, "description"),
		}
		exec.Message = &agentv1.ExecServerMessage_ShellStreamArgs{ShellStreamArgs: sa}
	case "read":
		ra := &agentv1.ReadArgs{Path: argStr(args, "path", "file_path", "filePath"), ToolCallId: callID}
		if v, ok := argInt(args, "offset"); ok {
			ra.Offset = i32p(int32(v))
		}
		if v, ok := argInt(args, "limit"); ok && v > 0 {
			u := uint32(v)
			ra.Limit = &u
		}
		exec.Message = &agentv1.ExecServerMessage_ReadArgs{ReadArgs: ra}
	case "write":
		exec.Message = &agentv1.ExecServerMessage_WriteArgs{WriteArgs: &agentv1.WriteArgs{
			Path: argStr(args, "path", "file_path", "filePath"), FileText: argStr(args, "contents", "content"),
			ToolCallId: callID,
		}}
	case "grep":
		exec.Message = &agentv1.ExecServerMessage_GrepArgs{GrepArgs: grepArgs(callID, args)}
	case "glob":
		mode := "files_with_matches"
		g := &agentv1.GrepArgs{Pattern: "", Glob: optStr2(argStr(args, "glob_pattern", "pattern")), OutputMode: &mode, ToolCallId: callID}
		if p := argStr(args, "target_directory"); p != "" {
			g.Path = &p
		}
		exec.Message = &agentv1.ExecServerMessage_GrepArgs{GrepArgs: g}
	case "delete":
		exec.Message = &agentv1.ExecServerMessage_DeleteArgs{DeleteArgs: &agentv1.DeleteArgs{
			Path: argStr(args, "path", "file_path", "filePath"), ToolCallId: callID,
		}}
	default:
		return nil, 0
	}
	return &agentv1.AgentServerMessage{
		Message: &agentv1.AgentServerMessage_ExecServerMessage{ExecServerMessage: exec},
	}, id
}

func optStr2(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func localToolResult(name string, args map[string]any, callID string) (string, *agentv1.ToolCall) {
	switch strings.ToLower(name) {
	case "todowrite":
		var todos []*agentv1.TodoItem
		if arr, ok := args["todos"].([]any); ok {
			for i, raw := range arr {
				obj, _ := raw.(map[string]any)
				if obj == nil {
					continue
				}
				id := argStr(obj, "id")
				if id == "" {
					id = fmt.Sprintf("%d", i+1)
				}
				todos = append(todos, &agentv1.TodoItem{
					Id: id, Content: argStr(obj, "content"), Status: todoStatus(argStr(obj, "status")),
				})
			}
		}
		merge, _ := argBool(args, "merge")
		card := &agentv1.ToolCall{
			ToolCallId: strp(callID),
			Tool: &agentv1.ToolCall_UpdateTodosToolCall{UpdateTodosToolCall: &agentv1.UpdateTodosToolCall{
				Args: &agentv1.UpdateTodosArgs{Todos: todos, Merge: merge},
				Result: &agentv1.UpdateTodosResult{Result: &agentv1.UpdateTodosResult_Success{Success: &agentv1.UpdateTodosSuccess{
					Todos: todos, TotalCount: int32(len(todos)), WasMerge: merge,
				}}},
			}},
		}
		return fmt.Sprintf("Updated %d todos", len(todos)), card
	case "updatecurrentstep":
		step := argStr(args, "current_step")
		card := &agentv1.ToolCall{
			ToolCallId: strp(callID),
			Tool: &agentv1.ToolCall_CommunicateUpdateToolCall{CommunicateUpdateToolCall: &agentv1.CommunicateUpdateToolCall{
				Args: &agentv1.CommunicateUpdateArgs{
					CurrentStep: optStr(args, "current_step"), FinalSummary: optStr(args, "final_summary"),
					CompletedSubtitle: optStr(args, "completed_subtitle"),
				},
				Result: &agentv1.CommunicateUpdateResult{Result: &agentv1.CommunicateUpdateResult_Success{Success: &agentv1.CommunicateUpdateSuccess{
					CurrentStep: step,
				}}},
			}},
		}
		return "Updated current step", card
	}
	return "", nil
}

// renderExecResult turns an ExecClientMessage into model-visible text and
// error state. done is false while a shell stream is still running.
func renderExecResult(name string, m *agentv1.ExecClientMessage, stdout, stderr *strings.Builder, shellExit *agentv1.ShellStreamExit) (text string, isError bool, done bool) {
	if m == nil {
		return "", true, true
	}
	switch x := m.Message.(type) {
	case *agentv1.ExecClientMessage_ShellStream:
		switch ev := x.ShellStream.Event.(type) {
		case *agentv1.ShellStream_Stdout:
			stdout.WriteString(ev.Stdout.Data)
			return "", false, false
		case *agentv1.ShellStream_Stderr:
			stderr.WriteString(ev.Stderr.Data)
			return "", false, false
		case *agentv1.ShellStream_Exit:
			shellExit = ev.Exit
			var b strings.Builder
			b.WriteString(stdout.String())
			if stderr.Len() > 0 {
				b.WriteString("\n[stderr]\n")
				b.WriteString(stderr.String())
			}
			if ev.Exit.Code != 0 {
				b.WriteString(fmt.Sprintf("\n[exit code %d]", ev.Exit.Code))
			}
			_ = shellExit
			return strings.TrimSpace(b.String()), ev.Exit.Code != 0 || ev.Exit.Aborted, true
		case *agentv1.ShellStream_Rejected:
			return "command rejected: " + ev.Rejected.GetReason(), true, true
		case *agentv1.ShellStream_PermissionDenied:
			return "command permission denied", true, true
		case *agentv1.ShellStream_Backgrounded:
			bg := ev.Backgrounded
			text := fmt.Sprintf("Command moved to background (shell id %d).\n%s", bg.ShellId, stdout.String())
			return strings.TrimSpace(text), false, true
		case *agentv1.ShellStream_SandboxUnsupported:
			return "shell sandbox unsupported", true, true
		default:
			return "", false, false
		}
	case *agentv1.ExecClientMessage_ShellResult:
		if s := x.ShellResult.GetSuccess(); s != nil {
			txt := s.Stdout
			if s.Stderr != "" {
				txt += "\n[stderr]\n" + s.Stderr
			}
			if s.ExitCode != 0 {
				txt += fmt.Sprintf("\n[exit code %d]", s.ExitCode)
			}
			return strings.TrimSpace(txt), false, true
		}
		if f := x.ShellResult.GetFailure(); f != nil {
			txt := f.Stdout
			if f.Stderr != "" {
				txt += "\n[stderr]\n" + f.Stderr
			}
			return strings.TrimSpace(txt) + fmt.Sprintf("\n[exit code %d]", f.ExitCode), true, true
		}
		return protoText(x.ShellResult), true, true
	case *agentv1.ExecClientMessage_ReadResult:
		return renderReadResult(x.ReadResult)
	case *agentv1.ExecClientMessage_RedactedReadResult:
		return renderReadResult(x.RedactedReadResult)
	case *agentv1.ExecClientMessage_WriteResult:
		if s := x.WriteResult.GetSuccess(); s != nil {
			return fmt.Sprintf("Wrote %s (%d lines, %d bytes)", s.Path, s.LinesCreated, s.FileSize), false, true
		}
		return protoText(x.WriteResult), true, true
	case *agentv1.ExecClientMessage_GrepResult:
		return renderGrepResult(x.GrepResult)
	case *agentv1.ExecClientMessage_DeleteResult:
		if s := x.DeleteResult.GetSuccess(); s != nil {
			return "Deleted " + s.Path, false, true
		}
		return protoText(x.DeleteResult), true, true
	default:
		return protoText(m), false, true
	}
}

func renderReadResult(r *agentv1.ReadResult) (string, bool, bool) {
	if s := r.GetSuccess(); s != nil {
		text := ""
		switch o := s.Output.(type) {
		case *agentv1.ReadSuccess_Content:
			text = o.Content
		case *agentv1.ReadSuccess_Data:
			text = string(o.Data)
		default:
			text = protoText(s)
		}
		if s.Truncated {
			text += fmt.Sprintf("\n[truncated; %d total lines]", s.TotalLines)
		}
		return text, false, true
	}
	return protoText(r), true, true
}

func renderGrepResult(r *agentv1.GrepResult) (string, bool, bool) {
	if s := r.GetSuccess(); s != nil {
		var b strings.Builder
		for _, res := range s.WorkspaceResults {
			switch x := res.Result.(type) {
			case *agentv1.GrepUnionResult_Files:
				for _, f := range x.Files.Files {
					b.WriteString(f)
					b.WriteByte('\n')
				}
			case *agentv1.GrepUnionResult_Content:
				for _, fm := range x.Content.Matches {
					for _, m := range fm.Matches {
						fmt.Fprintf(&b, "%s:%d:%s\n", fm.File, m.LineNumber, m.Content)
					}
				}
			case *agentv1.GrepUnionResult_Count:
				for _, c := range x.Count.Counts {
					fmt.Fprintf(&b, "%s:%d\n", c.File, c.Count)
				}
			}
		}
		return strings.TrimSpace(b.String()), false, true
	}
	return protoText(r), true, true
}

func protoText(m any) string {
	pm, ok := m.(proto.Message)
	if !ok {
		return fmt.Sprintf("%v", m)
	}
	b, err := protojson.Marshal(pm)
	if err != nil {
		return fmt.Sprintf("%v", m)
	}
	return string(b)
}
