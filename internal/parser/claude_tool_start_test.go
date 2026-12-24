package parser

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const claudeToolStartsFixture = "testdata/data-version-corpus/claude/project/tool_starts.jsonl"

func TestClaudeToolCallsRecordWhenTheyBeganToRun(t *testing.T) {
	t.Parallel()
	results, _, err := claudeParseWithExclusions(t.Context(), claudeToolStartsFixture, "project", "local")
	require.NoError(t, err)
	require.Len(t, results, 1)
	starts := make(map[string]string)
	for _, message := range results[0].Messages {
		for _, call := range message.ToolCalls {
			starts[call.ToolUseID] = ""
			for _, event := range call.ResultEvents {
				assert.Equal(t, "tool_execution", event.Source)
				assert.Equal(t, "started", event.Status)
				assert.Empty(t, event.Content)
				starts[call.ToolUseID] += event.Timestamp.Format(time.RFC3339Nano)
			}
		}
	}
	assert.Equal(t, map[string]string{
		"call-approved": "2026-12-24T10:00:12.25Z",
		"call-late":     "2026-12-24T10:00:21.5Z",
		"call-read":     "",
		"call-refused":  "",
	}, starts)
}
