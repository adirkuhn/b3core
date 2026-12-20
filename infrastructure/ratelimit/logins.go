// Package ratelimit slows down repeated requests.
package ratelimit

import (
	"sync"
	"time"
)

const (
	loginWindow = 15 * time.Minute

	// A person who mistypes a password.
	maxPerEmailAndAddress = 5
	// One machine that tries many accounts.
	maxPerAddress = 30
	// Many machines that try one account. The limit is high, because reaching
	// it also locks out the owner.
	maxPerEmail = 100
)

type counter struct {
	attempts int
	resetAt  time.Time
}

// Logins limits password guesses. It keeps its counters in memory, so each
// process counts on its own.
type Logins struct {
	now func() time.Time

	mu        sync.Mutex
	counters  map[string]counter
	nextSweep time.Time
}

// NewLogins returns a limiter that uses now as its clock.
func NewLogins(now func() time.Time) *Logins {
	return &Logins{now: now, counters: map[string]counter{}}
}

// Take counts an attempt and reports whether it is allowed.
func (l *Logins) Take(email, address string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)

	limits := map[string]int{
		pairKey(email, address): maxPerEmailAndAddress,
		"address " + address:    maxPerAddress,
		"email " + email:        maxPerEmail,
	}
	for key, limit := range limits {
		if l.counters[key].attempts >= limit && now.Before(l.counters[key].resetAt) {
			return false
		}
	}
	for key := range limits {
		c := l.counters[key]
		if !now.Before(c.resetAt) {
			c = counter{resetAt: now.Add(loginWindow)}
		}
		c.attempts++
		l.counters[key] = c
	}
	return true
}

// Reset forgets the attempts for this email from this address.
func (l *Logins) Reset(email, address string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.counters, pairKey(email, address))
}

// sweep drops old counters, so that the memory does not grow forever.
func (l *Logins) sweep(now time.Time) {
	if now.Before(l.nextSweep) {
		return
	}
	for key, c := range l.counters {
		if !now.Before(c.resetAt) {
			delete(l.counters, key)
		}
	}
	l.nextSweep = now.Add(time.Minute)
}

func pairKey(email, address string) string {
	return "pair " + address + " " + email
}
