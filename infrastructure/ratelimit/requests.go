package ratelimit

import (
	"sync"
	"time"
)

const requestWindow = time.Minute

// Requests limits how often somebody sends requests. Like Logins it counts in
// memory, in windows that start with the first request.
type Requests struct {
	now func() time.Time

	mu        sync.Mutex
	counters  map[string]counter
	nextSweep time.Time
}

// NewRequests returns a limiter that uses now as its clock.
func NewRequests(now func() time.Time) *Requests {
	return &Requests{now: now, counters: map[string]counter{}}
}

// Take counts a request unless the limit is reached. It returns how many
// requests are left and when the window ends.
func (l *Requests) Take(key string, limit int) (left int, reset time.Duration, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !now.Before(l.nextSweep) {
		dropExpired(l.counters, now)
		l.nextSweep = now.Add(requestWindow)
	}
	c := l.counters[key]
	if !now.Before(c.resetAt) {
		c = counter{resetAt: now.Add(requestWindow)}
	}
	if c.attempts >= limit {
		return 0, c.resetAt.Sub(now), false
	}
	c.attempts++
	l.counters[key] = c
	return limit - c.attempts, c.resetAt.Sub(now), true
}

func dropExpired(counters map[string]counter, now time.Time) {
	for key, c := range counters {
		if !now.Before(c.resetAt) {
			delete(counters, key)
		}
	}
}
