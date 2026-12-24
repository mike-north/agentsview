package db

import "context"

// LookupToolCallPositions returns at most two stored calls with a call ID, which
// is enough to tell an unknown, a unique, and a reused ID apart.
func (db *DB) LookupToolCallPositions(
	ctx context.Context, sessionID, toolUseID string,
) ([]ToolCallPosition, error) {
	rows, err := db.getReader().QueryContext(ctx, `
		SELECT m.ordinal, tc.call_index
		FROM tool_calls tc JOIN messages m ON m.id = tc.message_id
		WHERE tc.session_id = ? AND tc.tool_use_id = ? LIMIT 2
	`, sessionID, toolUseID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var positions []ToolCallPosition
	for rows.Next() {
		var position ToolCallPosition
		if err := rows.Scan(&position.MessageOrdinal, &position.CallIndex); err != nil {
			return nil, err
		}
		positions = append(positions, position)
	}
	return positions, rows.Err()
}
