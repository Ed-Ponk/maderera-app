package clock_test

import (
	"testing"
	"time"

	"maderera/backend/platform/clock"
)

func TestRealClock_Now(t *testing.T) {
	clk := clock.NewRealClock()
	before := time.Now().UTC()
	now := clk.Now()
	after := time.Now().UTC()

	if now.Before(before) || now.After(after) {
		t.Fatalf("expected RealClock.Now() to be between %v and %v, got %v", before, after, now)
	}
	if now.Location() != time.UTC {
		t.Fatalf("expected RealClock.Now() to be in UTC location, got %v", now.Location())
	}
}

func TestFixedClock_NowAndSet(t *testing.T) {
	initialTime := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	clk := clock.NewFixedClock(initialTime)

	if got := clk.Now(); !got.Equal(initialTime) {
		t.Fatalf("expected %v, got %v", initialTime, got)
	}

	newTime := time.Date(2026, 11, 19, 15, 30, 0, 0, time.UTC)
	clk.Set(newTime)

	if got := clk.Now(); !got.Equal(newTime) {
		t.Fatalf("expected %v, got %v", newTime, got)
	}
}
