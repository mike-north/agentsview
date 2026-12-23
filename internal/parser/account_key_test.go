package parser

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	claudeOwnerFixture = "testdata/data-version-corpus/claude/project/session_owner.jsonl"
	codexOwnerFixture  = "testdata/data-version-corpus/codex/2026/12/23/rollout-2026-12-23T11-00-00-0198c0de-0000-7000-8000-000000026003.jsonl"

	// The first 16 bytes of sha256(organization, NUL, account).
	claudeOwnerKey = "90f61a864ffcae00a3247773c52bd4d1"
	// The first 16 bytes of sha256("workspace-synthetic-1\x00user-synthetic-1").
	codexOwnerKey = "ba85eb6e8da98dfd6f7d59b12388a761"
)

func TestClaudeSessionKeepsCreatingLogin(t *testing.T) {
	t.Parallel()
	results, _, err := claudeParseWithExclusions(t.Context(), claudeOwnerFixture, "project", "local")
	require.NoError(t, err)
	require.Len(t, results, 1)
	assert.Equal(t, claudeOwnerKey, results[0].Session.AccountKey,
		"a later login that resumes the session does not take it over")
}

func TestClaudeAppendedOwner(t *testing.T) {
	t.Parallel()
	const head = `{"type":"user","timestamp":"2026-12-23T11:00:00Z","uuid":"u1","message":{"role":"user","content":"start"}}` + "\n"
	const owner = `{"type":"session-owner","accountUuid":"account","organizationUuid":"organization","sessionId":"s"}` + "\n"
	for _, tc := range []struct {
		name, stored, appended string
		wantErr                error
	}{
		{name: "first owner needs the full parser", appended: owner, wantErr: ErrClaudeIncrementalNeedsFullParse},
		{name: "a known owner stays incremental", stored: claudeOwnerKey, appended: owner},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "session.jsonl")
			require.NoError(t, os.WriteFile(path, []byte(head+tc.appended), 0o600))
			_, _, _, consumed, err := claudeParseSessionFrom(t.Context(), path, int64(len(head)), claudeIncrementalScan{
				startOrdinal: 1, lastEntryUUID: "u1", stored: claudeStoredIdentity{accountKey: tc.stored},
			})
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.EqualValues(t, len(tc.appended), consumed)
		})
	}
}

func TestCodexSessionKeepsCreatingLogin(t *testing.T) {
	t.Parallel()
	content, err := os.ReadFile(codexOwnerFixture)
	require.NoError(t, err)
	session, _ := runCodexParserTest(t, filepath.Base(codexOwnerFixture), string(content), false)
	require.NotNil(t, session)
	assert.Equal(t, codexOwnerKey, session.AccountKey)
}

func TestRecordedAccountKeyNeedsUser(t *testing.T) {
	t.Parallel()
	assert.Empty(t, recordedAccountKey("workspace", ""), "a workspace alone does not name a login")
	assert.NotEqual(t, recordedAccountKey("one", "user"), recordedAccountKey("two", "user"))
}
