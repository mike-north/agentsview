package sync

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"go.kenn.io/agentsview/internal/db"
	"go.kenn.io/agentsview/internal/parser"
)

// A full write stores the session row, with the new file size and message
// count, before the messages. When the messages never land, the row must not
// make the unfinished session look current, or no later sync repairs it.
func TestInterruptedFullWriteIsRepaired(t *testing.T) {
	t.Parallel()
	const id = "interrupted"
	message := func(role string, n int) string {
		content := fmt.Sprintf(`"message %d"`, n)
		if role == "assistant" {
			content = fmt.Sprintf(`[{"type":"text","text":"message %d"}]`, n)
		}
		return fmt.Sprintf(`{"type":%q,"timestamp":"2026-12-20T10:00:%02dZ","uuid":"u%d","parentUuid":"u%d","sessionId":%q,"cwd":"/work/project","message":{"role":%q,"content":%s}}`,
			role, n, n, n-1, id, role, content)
	}
	for _, route := range []string{"sync", "single"} {
		t.Run(route, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			path := filepath.Join(root, "-work-project", id+".jsonl")
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
			first := strings.Replace(message("user", 1), `"parentUuid":"u0"`, `"parentUuid":null`, 1)
			require.NoError(t, os.WriteFile(path, []byte(first+"\n"+message("assistant", 2)+"\n"), 0o600))
			database := openTestDB(t)
			newEngine := func() *Engine {
				engine := NewEngine(t.Context(), database, EngineConfig{
					AgentDirs: map[parser.AgentType][]string{parser.AgentClaude: {root}},
					Machine:   "local", DisableFilesystemProjectDiscovery: true,
				})
				t.Cleanup(engine.Close)
				return engine
			}
			engine := newEngine()
			require.Equal(t, 1, engine.SyncAll(t.Context(), nil).Synced)

			// The late agent setting needs a full parse, and the trigger stops
			// that parse's write between the session row and its messages.
			file, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
			require.NoError(t, err)
			_, err = file.WriteString(message("user", 3) + "\n" + message("assistant", 4) + "\n" +
				`{"type":"agent-setting","agentSetting":"reviewer","sessionId":"` + id + `"}` + "\n")
			require.NoError(t, err)
			require.NoError(t, file.Close())
			execTestSQL(t, database, `CREATE TRIGGER stop_messages BEFORE INSERT ON messages
				BEGIN SELECT RAISE(ABORT, 'interrupted'); END`)
			if route == "single" {
				require.Error(t, engine.SyncSingleSession(id))
			} else {
				require.Equal(t, 1, engine.SyncAll(t.Context(), nil).Failed)
			}
			engine.Close()
			require.Len(t, messageContents(t, database, id), 2)
			execTestSQL(t, database, `DROP TRIGGER stop_messages`)

			stats := newEngine().SyncAll(t.Context(), nil)
			assert.Zero(t, stats.Failed)
			assert.Equal(t, []string{"message 1", "message 2", "message 3", "message 4"},
				messageContents(t, database, id))
		})
	}
}

func execTestSQL(t *testing.T, database *db.DB, statement string) {
	t.Helper()
	require.NoError(t, database.Update(t.Context(), func(tx *sql.Tx) error {
		_, err := tx.ExecContext(t.Context(), statement)
		return err
	}))
}
