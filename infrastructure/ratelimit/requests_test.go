package ratelimit_test

import (
	"testing"
	"time"

	"github.com/adirkuhn/b3core/infrastructure/ratelimit"
)

func TestRequests(t *testing.T) {
	now := time.Date(2026, 12, 18, 12, 0, 20, 0, time.UTC)
	l := ratelimit.NewRequests(func() time.Time { return now })
	for want := 1; want >= 0; want-- {
		if left, reset, ok := l.Take("ana", 2); !ok || left != want || reset != time.Minute {
			t.Errorf("Take() = %d, %v, %v, want %d left", left, reset, ok, want)
		}
	}
	now = now.Add(45 * time.Second)
	if left, reset, ok := l.Take("ana", 2); ok || left != 0 || reset != 15*time.Second {
		t.Errorf("after the limit: %d, %v, %v", left, reset, ok)
	}
	if _, _, ok := l.Take("bia", 2); !ok {
		t.Error("another user is blocked")
	}
	if _, _, ok := l.Take("ana", 5); !ok {
		t.Error("a higher limit has no effect")
	}
	now = now.Add(15 * time.Second)
	if left, _, ok := l.Take("ana", 2); !ok || left != 1 {
		t.Errorf("in the next window: %d, %v", left, ok)
	}
}
