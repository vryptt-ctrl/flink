package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	l := NewLimiter(2, time.Minute)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	l.now = func() time.Time { return now }

	key := "ip|user"
	if ok, _ := l.Allow(key); !ok {
		t.Fatal("first attempt should be allowed")
	}
	l.Fail(key)
	l.Fail(key)

	if ok, retry := l.Allow(key); ok {
		t.Fatal("limit reached, attempt should be denied")
	} else if retry <= 0 {
		t.Fatal("retry duration must be positive")
	}

	now = now.Add(2 * time.Minute)
	if ok, _ := l.Allow(key); !ok {
		t.Fatal("after the window passes it should be allowed again")
	}

	l.Fail(key)
	l.Reset(key)
	if ok, _ := l.Allow(key); !ok {
		t.Fatal("after reset it should be allowed")
	}
}
