package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const claudeRequestTimesFixture = "testdata/data-version-corpus/claude/project/request_times.jsonl"

func claudeRequestTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.Parse(time.RFC3339Nano, value)
	require.NoError(t, err)
	return parsed
}

func assistantMessages(messages []ParsedMessage) []ParsedMessage {
	var out []ParsedMessage
	for _, message := range messages {
		if message.Role == RoleAssistant {
			out = append(out, message)
		}
	}
	return out
}

func TestClaudeRequestSentAt(t *testing.T) {
	t.Parallel()
	results, _, err := claudeParseWithExclusions(t.Context(), claudeRequestTimesFixture, "project", "local")
	require.NoError(t, err)
	require.Len(t, results, 1)
	replies := assistantMessages(results[0].Messages)
	require.Len(t, replies, 3)

	assert.True(t, replies[0].RequestSentAt.Equal(claudeRequestTime(t, "2026-12-23T10:00:03Z")),
		"a retried request starts at the attempt that was answered, got %s", replies[0].RequestSentAt)
	assert.True(t, replies[0].Timestamp.Equal(claudeRequestTime(t, "2026-12-23T10:00:09Z")),
		"the message time stays the last record's")
	assert.True(t, replies[1].RequestSentAt.Equal(claudeRequestTime(t, "2026-12-23T10:00:11Z")))
	assert.True(t, replies[2].RequestSentAt.IsZero(), "a response whose request record is absent stays unknown")
	for _, message := range results[0].Messages {
		if message.Role == RoleUser {
			assert.True(t, message.RequestSentAt.IsZero())
		}
	}
}

func TestClaudeRequestSentAtAcrossAppend(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(claudeRequestTimesFixture)
	require.NoError(t, err)
	lines := strings.SplitAfter(string(data), "\n")
	request := -1
	for i, line := range lines {
		if strings.Contains(line, `"id":"request-3"`) {
			request = i
		}
	}
	require.Positive(t, request)
	filler := `{"type":"last-prompt","lastPrompt":"` + strings.Repeat("x", claudeRequestLookback) + `"}` + "\n"
	for _, tc := range []struct {
		name, between string
		dropRequest   bool
		want          time.Time
		wantErr       error
	}{
		{name: "request stored by an earlier sync", want: claudeRequestTime(t, "2026-12-23T10:00:11Z")},
		{name: "request beyond the read-back window", between: filler, wantErr: ErrClaudeIncrementalNeedsFullParse},
		{name: "request absent from the file", dropRequest: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			head := strings.Join(lines[:request+1], "") + tc.between
			if tc.dropRequest {
				head = strings.Join(lines[:request], "")
			}
			path := filepath.Join(t.TempDir(), "session.jsonl")
			require.NoError(t, os.WriteFile(path, []byte(head+lines[request+1]), 0o600))
			messages, _, _, _, err := claudeParseSessionFrom(t.Context(), path, int64(len(head)), claudeIncrementalScan{
				startOrdinal: 3, lastEntryUUID: "0198c0de-0000-4000-8000-000000025905",
			})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, messages, 1)
			assert.True(t, messages[0].RequestSentAt.Equal(tc.want), "got %s", messages[0].RequestSentAt)
		})
	}
}
