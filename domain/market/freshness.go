package market

import (
	"time"

	"github.com/adirkuhn/b3core/domain/calendar"
)

// Outdated tells whether the last session of an asset is older than the
// session before the day. The close of the previous session is current until
// the import of today's, but anything older means that sessions are missing.
func Outdated(last, day time.Time) bool {
	return last.Before(calendar.PreviousSession(day))
}
