package sync

import (
	"context"

	"go.kenn.io/agentsview/internal/parser"
)

// resolveCodexTimingUpdates finds the stored calls that late timing belongs to.
// A completed item can follow its call by more than the parser's cursor keeps.
// Timing for an unknown ID, such as a command inside a code-mode call, is
// dropped. ok is false for a reused ID, which only a full parse can place.
func (e *Engine) resolveCodexTimingUpdates(
	ctx context.Context, sessionID string, updates []parser.ParsedToolCallUpdate,
) (resolved []parser.ParsedToolCallUpdate, ok bool, err error) {
	for _, update := range updates {
		if !update.TargetKnown {
			positions, err := e.db.LookupToolCallPositions(ctx, sessionID, update.ToolUseID)
			if err != nil {
				return nil, false, err
			}
			switch len(positions) {
			case 0:
				continue
			case 1:
				update.MessageOrdinal = positions[0].MessageOrdinal
				update.CallIndex = positions[0].CallIndex
				update.TargetKnown = true
			default:
				return nil, false, nil
			}
		}
		resolved = append(resolved, update)
	}
	return resolved, true, nil
}
