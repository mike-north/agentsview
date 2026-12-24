package parser

import (
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/tidwall/gjson"
)

// claudeToolStarts maps a tool call's ID to the time it began to run. Claude Code
// writes a call-started record once a call that can change something is allowed
// to run, so the time excludes the wait for approval. Calls that only read
// have no such record, which says nothing about whether they ran.
type claudeToolStarts map[string]time.Time

func (s claudeToolStarts) note(entryType string, line []byte) {
	if entryType == "call-started" {
		s[strings.Clone(gjson.GetBytes(line, "toolUseId").Str)] = extractTimestampBytes(line)
	}
}

// addTo gives each call its start as the first of its events.
func (s claudeToolStarts) addTo(calls []ParsedToolCall) {
	for i := range calls {
		startedAt, ok := s[calls[i].ToolUseID]
		if !ok {
			continue
		}
		calls[i].ResultEvents = slices.Insert(calls[i].ResultEvents, 0, ParsedToolResultEvent{
			ToolUseID: calls[i].ToolUseID, Source: "tool_execution", Status: "started", Timestamp: startedAt,
		})
	}
}

// missingFrom returns the started calls that are not in calls.
func (s claudeToolStarts) missingFrom(calls map[string]struct{}) []string {
	var missing []string
	for _, id := range slices.Sorted(maps.Keys(s)) {
		if _, ok := calls[id]; !ok {
			missing = append(missing, id)
		}
	}
	return missing
}

func (s claudeToolStarts) lacksAny(calls map[string]struct{}) bool {
	for id := range calls {
		if _, ok := s[id]; !ok {
			return true
		}
	}
	return false
}

// links reports the starts of calls that an earlier sync stored. A start whose
// call has not arrived yet matches no stored call, and the sync that reads the
// call looks back for it.
func (s claudeToolStarts) links(ids []string) []ClaudeSubagentLink {
	links := make([]ClaudeSubagentLink, 0, len(ids))
	for _, id := range ids {
		links = append(links, ClaudeSubagentLink{ToolUseID: id, StartedAt: s[id]})
	}
	return links
}

func claudeToolUseIDs(entries []dagEntry) map[string]struct{} {
	ids := make(map[string]struct{})
	for _, e := range entries {
		if e.entryType != "assistant" {
			continue
		}
		gjson.Get(e.line, "message.content").ForEach(func(_, part gjson.Result) bool {
			if id := part.Get("id").Str; id != "" && part.Get("type").Str == "tool_use" {
				ids[strings.Clone(id)] = struct{}{}
			}
			return true
		})
	}
	return ids
}
