package parser

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/testjsonl"
)

func TestClaudeDeniedAndCancelledToolStatus(t *testing.T) {
	t.Parallel()
	call := `{"type":"assistant","timestamp":"2026-12-20T10:00:01Z","uuid":"a1","parentUuid":"u1","message":{"id":"m1","role":"assistant","model":"claude-opus-5-5","content":[{"type":"tool_use","id":"toolu_1","name":"Bash","input":{"command":"make deploy"}}]}}`
	result := func(isError, fields string) string {
		return `{"type":"user","timestamp":"2026-12-20T10:00:09Z","uuid":"u2","parentUuid":"a1",` + fields +
			`"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"synthetic result","is_error":` + isError + `}]}}`
	}
	for _, tc := range []struct {
		name, isError, fields, want string
	}{
		{"success", "false", ``, ""},
		{"failure", "true", ``, "errored"},
		{"rule, hook, or mode denial", "true", `"toolDenialKind":"permission-rule",`, "denied"},
		{"person refuses the call", "true", `"toolDenialKind":"user-rejected","toolDenialBeforeRun":true,`, "denied"},
		{"auto mode blocks the call", "true", `"toolDenialKind":"automode-blocked",`, "denied"},
		{"auto mode cannot check the call", "true", `"toolDenialKind":"automode-unavailable",`, "denied"},
		{"no one to ask", "true", `"toolDenialKind":"user-rejected","permissionDecision":{"decision":"reject","source":"config"},`, "denied"},
		{"person stops the running call", "true", `"toolDenialKind":"user-rejected","toolCallEnded":"stopped_during_run",`, "cancelled"},
		{"older record that fits both", "true", `"toolDenialKind":"user-rejected",`, "errored"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			prefix := testjsonl.JoinJSONL(testjsonl.ClaudeUserJSON("deploy", "2026-12-20T10:00:00Z", "/workspace/demo"), call)
			line := result(tc.isError, tc.fields) + "\n"

			_, messages := runClaudeParserTest(t, "", prefix+line)
			var results []ParsedToolResult
			for _, message := range messages {
				results = append(results, message.ToolResults...)
			}
			require.Len(t, results, 1)
			assert.Equal(t, tc.want, results[0].Status, "full parse")

			// The result can arrive after its call was stored.
			path := createTestFile(t, "append.jsonl", prefix)
			file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
			require.NoError(t, err)
			_, err = file.WriteString(line)
			require.NoError(t, err)
			require.NoError(t, file.Close())
			_, links, _, _, err := callParseClaudeSessionFromWithLinks(path, int64(len(prefix)), 2, "")
			require.NoError(t, err)
			require.Len(t, links, 1)
			assert.Equal(t, tc.want, links[0].ResultStatus, "append")
		})
	}
}
