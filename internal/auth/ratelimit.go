package auth

import (
	"strings"
	"sync"
	"time"
)

// limiter counts failed logins per username inside a time window.
// It lives in memory. That is fine: the app runs as one process on one laptop.
type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, fails: map[string][]time.Time{}}
}

func limiterKey(username string) string { return strings.ToLower(strings.TrimSpace(username)) }

// recent drops old failures and returns the ones still inside the window.
func (l *limiter) recent(key string, now time.Time) []time.Time {
	cut := now.Add(-l.window)
	list := l.fails[key]
	i := 0
	for i < len(list) && !list[i].After(cut) {
		i++
	}
	list = list[i:]
	if len(list) == 0 {
		delete(l.fails, key)
	} else {
		l.fails[key] = list
	}
	return list
}

// Blocked is true when the username already has max failures in the window.
func (l *limiter) Blocked(username string, now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.recent(limiterKey(username), now)) >= l.max
}

// Fail records one failed login.
func (l *limiter) Fail(username string, now time.Time) {
	l.mu.Lock()
	defer l.mu.Unlock()
	key := limiterKey(username)
	l.fails[key] = append(l.recent(key, now), now)
}

// Reset clears the failures after a good login.
func (l *limiter) Reset(username string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.fails, limiterKey(username))
}
