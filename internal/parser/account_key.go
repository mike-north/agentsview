package parser

import (
	"crypto/sha256"
	"encoding/hex"
)

// AccountKeyFor names one login without storing its identifiers: a hash of
// the workspace or organization ID, which may be empty, and the user ID. The
// same login gets the same key on every computer.
func AccountKeyFor(workspaceID, userID string) string {
	sum := sha256.Sum256([]byte(workspaceID + "\x00" + userID))
	return hex.EncodeToString(sum[:16])
}

// recordedAccountKey keys the login a transcript names. Without a user ID the
// login is unknown, since people can share a workspace.
func recordedAccountKey(workspaceID, userID string) string {
	if userID == "" {
		return ""
	}
	return AccountKeyFor(workspaceID, userID)
}
