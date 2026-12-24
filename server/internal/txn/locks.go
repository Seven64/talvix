package txn

import (
	"time"

	"github.com/google/uuid"
)

// LockStaleAfter: Ohne Lebenszeichen gilt eine Sperre nach dieser Zeit als
// verwaist (Serverabsturz) und darf übernommen werden.
const LockStaleAfter = 3 * time.Minute

func LockOwner(userID uuid.UUID) string { return "user:" + userID.String() }
