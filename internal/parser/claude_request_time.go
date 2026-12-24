package parser

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// claudeRequestLookback bounds how far an incremental parse reads back for a
// request record. Claude Code writes only small state records between a request
// and the first record of its response.
const claudeRequestLookback = 1 << 20

// claudeRequestTimes maps an api-request record's id to its time. Claude Code
// writes a new api-request record for every attempt, and the records of a
// response name the attempt that succeeded in requestRef.
type claudeRequestTimes map[string]time.Time

func (r claudeRequestTimes) note(entryType string, line []byte) {
	if entryType == "api-request" {
		r[strings.Clone(gjson.GetBytes(line, "id").Str)] = extractTimestampBytes(line)
	}
}

func claudeRequestRef(entryType string, line []byte) string {
	if entryType != "assistant" {
		return ""
	}
	return gjson.GetBytes(line, "requestRef").Str
}

// readClaudeRecordsBefore notes the requests and tool starts in the records that
// end before offset, up to claudeRequestLookback. It reports whether it read from
// the start of the file.
func readClaudeRecordsBefore(
	ctx context.Context, path string, offset int64,
	requests claudeRequestTimes, toolStarts claudeToolStarts,
) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	f, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("open %s: %w", path, err)
	}
	defer f.Close()
	start := max(offset-claudeRequestLookback, 0)
	data, err := io.ReadAll(io.NewSectionReader(f, start, offset-start))
	if err != nil {
		return false, fmt.Errorf("reading %s before offset %d: %w", path, offset, err)
	}
	// A first line cut by the window is not valid JSON.
	for line := range bytes.Lines(data) {
		if !bytes.Contains(line, []byte(`"api-request"`)) && !bytes.Contains(line, []byte(`"call-started"`)) ||
			!gjson.ValidBytes(line) {
			continue
		}
		entryType := gjson.GetBytes(line, "type").Str
		requests.note(entryType, line)
		toolStarts.note(entryType, line)
	}
	return start == 0, nil
}
