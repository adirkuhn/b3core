// Package memory keeps short-lived state in the memory of a process.
package memory

import (
	"sync"
	"time"

	"github.com/google/uuid"

	apprealtime "github.com/adirkuhn/b3core/application/realtime"
	appstrategy "github.com/adirkuhn/b3core/application/strategy"
)

type liveKey struct {
	user   uuid.UUID
	ticker string
}

type liveEntry struct {
	ideas appstrategy.LiveIdeas
	at    time.Time
}

// LiveIdeas implements appstrategy.LiveKeeper: the last ideas of each user and
// share, at most a bound of them, the one kept first going first. A restart
// forgets them.
type LiveIdeas struct {
	mu      sync.Mutex
	bound   int
	entries map[liveKey]liveEntry
}

var (
	_ appstrategy.LiveKeeper = (*LiveIdeas)(nil)
	_ apprealtime.LiveLegs   = (*LiveIdeas)(nil)
)

// NewLiveIdeas keeps at most bound entries.
func NewLiveIdeas(bound int) *LiveIdeas {
	return &LiveIdeas{bound: max(bound, 1), entries: map[liveKey]liveEntry{}}
}

// Keep implements appstrategy.LiveKeeper.
func (l *LiveIdeas) Keep(user uuid.UUID, ticker string, ideas appstrategy.LiveIdeas, at time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := liveKey{user, ticker}
	if _, known := l.entries[key]; !known && len(l.entries) >= l.bound {
		var oldest liveKey
		first := true
		for k, e := range l.entries {
			if first || e.at.Before(l.entries[oldest].at) {
				oldest, first = k, false
			}
		}
		delete(l.entries, oldest)
	}
	l.entries[key] = liveEntry{ideas, at}
}

// Kept implements appstrategy.LiveKeeper.
func (l *LiveIdeas) Kept(user uuid.UUID, ticker string) (appstrategy.LiveIdeas, time.Time, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[liveKey{user, ticker}]
	return e.ideas, e.at, ok
}

// Legs implements apprealtime.LiveLegs: the tickers of the legs of the ideas
// kept for the user and share at or after a time, once each.
func (l *LiveIdeas) Legs(user uuid.UUID, ticker string, since time.Time) []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.entries[liveKey{user, ticker}]
	if !ok || e.at.Before(since) {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, idea := range e.ideas.Items {
		for _, p := range idea.Priced {
			if !seen[p.Ticker] {
				seen[p.Ticker] = true
				out = append(out, p.Ticker)
			}
		}
	}
	return out
}
