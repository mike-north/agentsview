package sync

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.kenn.io/agentsview/internal/parser"
)

// The start of a call can be stored before the call, after it, or in the same
// sync, and its result can follow in the same sync as the start.
func TestClaudeToolStartsAcrossSyncs(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile("../parser/testdata/data-version-corpus/claude/project/tool_starts.jsonl")
	require.NoError(t, err)
	lines := strings.SplitAfter(strings.TrimSpace(string(data))+"\n", "\n")
	lines = lines[:len(lines)-1]
	type event struct{ Source, Status, Content, Timestamp string }
	type call struct {
		Result string
		Events []event
	}
	parse := func(t *testing.T, step int) map[string]call {
		t.Helper()
		root := t.TempDir()
		path := filepath.Join(root, "-workspace-demo", "0198c0de-0000-4000-8000-000000027100.jsonl")
		require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
		database := openTestDB(t)
		engine := NewEngine(t.Context(), database, EngineConfig{
			AgentDirs: map[parser.AgentType][]string{parser.AgentClaude: {root}},
			Machine:   "local", DisableFilesystemProjectDiscovery: true,
		})
		t.Cleanup(engine.Close)
		for end := min(step, len(lines)); ; end = min(end+step, len(lines)) {
			require.NoError(t, os.WriteFile(path, []byte(strings.Join(lines[:end], "")), 0o600))
			require.Zero(t, engine.SyncAll(t.Context(), nil).Failed)
			if end == len(lines) {
				break
			}
		}
		messages, err := database.GetAllMessages(t.Context(), "0198c0de-0000-4000-8000-000000027100")
		require.NoError(t, err)
		calls := make(map[string]call)
		for _, message := range messages {
			for _, stored := range message.ToolCalls {
				got := call{Result: stored.ResultContent}
				for _, e := range stored.ResultEvents {
					got.Events = append(got.Events, event{e.Source, e.Status, e.Content, e.Timestamp})
				}
				calls[stored.ToolUseID] = got
			}
		}
		return calls
	}
	want := map[string]call{
		"call-approved": {"wrote a", []event{
			{"tool_execution", "started", "", "2026-12-24T10:00:12.25Z"},
			{"tool_result", "", "wrote a", "2026-12-24T10:00:15Z"},
		}},
		"call-late": {"wrote b", []event{
			{"tool_execution", "started", "", "2026-12-24T10:00:21.5Z"},
			{"tool_result", "", "wrote b", "2026-12-24T10:00:22Z"},
		}},
		"call-read": {"a", []event{{"tool_result", "", "a", "2026-12-24T10:00:24.1Z"}}},
		"call-refused": {"The user doesn't want to proceed with this tool use.", []event{
			{"tool_result", "denied", "The user doesn't want to proceed with this tool use.", "2026-12-24T10:00:30Z"},
		}},
	}
	for step := 1; step <= len(lines); step++ {
		assert.Equal(t, want, parse(t, step), "%d records per sync", step)
	}
}
