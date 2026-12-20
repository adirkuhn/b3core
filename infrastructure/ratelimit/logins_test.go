package ratelimit_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
)

// allowed returns how many of n attempts pass.
func allowed(l *ratelimit.Logins, n int, attempt func(i int) (email, address string)) int {
	passed := 0
	for i := range n {
		if l.Take(attempt(i)) {
			passed++
		}
	}
	return passed
}

func TestLoginLimits(t *testing.T) {
	now := time.Now()
	for name, tt := range map[string]struct {
		attempt func(int) (string, string)
		want    int
	}{
		"one email, one address": {func(int) (string, string) { return "a", "1" }, 5},
		"many emails":            {func(i int) (string, string) { return fmt.Sprint(i), "1" }, 30},
		"many addresses":         {func(i int) (string, string) { return "a", fmt.Sprint(i) }, 100},
	} {
		t.Run(name, func(t *testing.T) {
			if got := allowed(ratelimit.NewLogins(func() time.Time { return now }), 200, tt.attempt); got != tt.want {
				t.Errorf("allowed = %d, want %d", got, tt.want)
			}
		})
	}
}

func TestLoginLimitsEnd(t *testing.T) {
	now := time.Now()
	same := func(int) (string, string) { return "a", "1" }
	l := ratelimit.NewLogins(func() time.Time { return now })
	allowed(l, 10, same)
	l.Reset("a", "1")
	if got := allowed(l, 10, same); got != 5 {
		t.Errorf("after a successful login: allowed = %d, want 5", got)
	}
	now = now.Add(15 * time.Minute)
	if got := allowed(l, 10, same); got != 5 {
		t.Errorf("after the window: allowed = %d, want 5", got)
	}
}
