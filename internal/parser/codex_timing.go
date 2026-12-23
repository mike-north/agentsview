package parser

import (
	"context"
	"slices"
	"time"

	"github.com/tidwall/gjson"
)

// handleCompletedExecutionTiming records when a command or MCP call ran, or
// that a command was declined. Only the completed item states that: row
// timestamps say when Codex wrote a row, and the gap between a call and its
// output includes the wait for other work.
func (b *codexSessionBuilder) handleCompletedExecutionTiming(
	ctx context.Context, payload gjson.Result,
) {
	item := payload.Get("item")
	switch item.Get("type").Str {
	case "CommandExecution", "McpToolCall":
	default:
		return
	}
	// The item ID is the call ID of the model's own tool call. Commands run
	// inside a code-mode call have IDs of their own, which match no stored call.
	callID := item.Get("id").Str
	var status string
	switch item.Get("status").Str {
	case "completed":
		status = "completed"
	case "failed":
		status = "errored"
	case "declined":
		// A declined command never ran, so it has no start.
		b.appendToolResultEvent(ctx, callID, ParsedToolResultEvent{
			ToolUseID: callID, Source: "tool_execution", Status: "denied",
			Timestamp: time.UnixMilli(payload.Get("completed_at_ms").Int()).UTC(),
		})
		return
	default:
		return
	}
	// started_at_ms is absent from items whose start Codex did not record.
	if !payload.Get("started_at_ms").Exists() || !payload.Get("completed_at_ms").Exists() {
		return
	}
	start := time.UnixMilli(payload.Get("started_at_ms").Int()).UTC()
	end := time.UnixMilli(payload.Get("completed_at_ms").Int()).UTC()
	// The item starts when Codex proposes the call, so its interval includes the
	// wait for approval. duration covers the execution alone.
	if duration := item.Get("duration"); duration.Exists() {
		ran := time.Duration(duration.Get("secs").Int())*time.Second +
			time.Duration(duration.Get("nanos").Int())
		if began := end.Add(-ran); began.After(start) {
			start = began
		}
	}
	if end.Before(start) {
		return
	}
	b.appendToolResultEvent(ctx, callID, ParsedToolResultEvent{
		ToolUseID: callID, Source: "tool_execution", Status: "started", Timestamp: start,
	})
	b.appendToolResultEvent(ctx, callID, ParsedToolResultEvent{
		ToolUseID: callID, Source: "tool_execution", Status: status, Timestamp: end,
	})
}

// IsExecutionTiming reports an update that carries only execution times. Its
// call may be looked up in the archive; any other result needs the parser's
// own target.
func (u ParsedToolCallUpdate) IsExecutionTiming() bool {
	return !slices.ContainsFunc(u.ResultEvents, func(event ParsedToolResultEvent) bool {
		return event.Source != "tool_execution"
	})
}
