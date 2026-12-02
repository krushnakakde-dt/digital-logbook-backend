package auth

import (
	"testing"
	"time"
)

func TestLimiter(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 8, 0, 0, 0, time.UTC)
	l := newLimiter(5, time.Minute)

	for i := 0; i < 4; i++ {
		l.Fail("Ravi", t0.Add(time.Duration(i)*time.Second))
	}
	if l.Blocked("ravi", t0.Add(5*time.Second)) {
		t.Fatal("4 fails must not block")
	}
	l.Fail("RAVI", t0.Add(5*time.Second))
	if !l.Blocked("ravi", t0.Add(6*time.Second)) {
		t.Fatal("5 fails in a minute must block (case does not matter)")
	}
	if l.Blocked("other", t0.Add(6*time.Second)) {
		t.Fatal("another user must not be blocked")
	}
	// The first fail was at t0. After t0+1m it falls out of the window.
	if l.Blocked("ravi", t0.Add(time.Minute+time.Second)) {
		t.Fatal("old fails must expire")
	}
	l.Fail("ravi", t0.Add(70*time.Second))
	l.Reset("ravi")
	if l.Blocked("ravi", t0.Add(71*time.Second)) {
		t.Fatal("reset must clear fails")
	}
}
