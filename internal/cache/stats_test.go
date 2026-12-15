package cache

import (
	"fmt"
	"testing"
	"time"

	// The embedded tzdata keeps LoadLocation working on Windows and in
	// bare containers — the DST tests below must not depend on the host's
	// zoneinfo.
	_ "time/tzdata"
)

// forceLocal swaps the process location for one test and restores it
// afterward — the day-key and streak arithmetic read time.Local. No test
// in this package runs in parallel, so the global is never observed
// mid-swap.
func forceLocal(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("loading %s: %v", name, err)
	}
	orig := time.Local
	time.Local = loc
	t.Cleanup(func() { time.Local = orig })
	return loc
}

// TestDayKeySteppingAcrossMidnightDST pins the day-key steppers against
// America/Havana, whose spring transition falls at midnight (2026-03-08
// 00:00 CST jumps straight to 01:00 CDT — 00:00 itself does not exist).
// Midnight-anchored arithmetic folds onto the wrong day there; noon
// anchoring steps every calendar neighbor correctly, including the gap
// day itself as input.
func TestDayKeySteppingAcrossMidnightDST(t *testing.T) {
	forceLocal(t, "America/Havana")

	tests := []struct {
		name string
		key  string
		next string
		prev string
	}{
		{"day before the gap", "2026-03-06", "2026-03-07", "2026-03-05"},
		{"last day before the gap", "2026-03-07", "2026-03-08", "2026-03-06"},
		{"the gap day itself — midnight does not exist", "2026-03-08", "2026-03-09", "2026-03-07"},
		{"first day after the gap", "2026-03-09", "2026-03-10", "2026-03-08"},
		// Fall-back edge: 2026-11-01 01:00 CDT turns back to 00:00 CST, so
		// midnight is ambiguous (it occurs twice). The calendar neighbors
		// are still one step away.
		{"fall-back day", "2026-11-01", "2026-11-02", "2026-10-31"},
	}
	for _, tc := range tests {
		if got := nextDayKey(tc.key); got != tc.next {
			t.Errorf("%s: nextDayKey(%q) = %q, want %q", tc.name, tc.key, got, tc.next)
		}
		if got := prevDayKey(tc.key); got != tc.prev {
			t.Errorf("%s: prevDayKey(%q) = %q, want %q", tc.name, tc.key, got, tc.prev)
		}
	}

	// Malformed keys pass through untouched.
	if got := nextDayKey("not-a-day"); got != "not-a-day" {
		t.Errorf("nextDayKey(malformed) = %q, want passthrough", got)
	}
	if got := prevDayKey("not-a-day"); got != "not-a-day" {
		t.Errorf("prevDayKey(malformed) = %q, want passthrough", got)
	}
}

// TestStatsDSNEscapesURIReservedPath pins the read-only DSN's URI escaping:
// SQLite percent-decodes `file:` path segments, so %, ?, and # in the data
// directory must travel encoded — while ordinary paths stay byte-identical
// to the unescaped form.
func TestStatsDSNEscapesURIReservedPath(t *testing.T) {
	query := "?mode=ro&_pragma=busy_timeout(" + fmt.Sprint(statsBusyTimeoutMillis) + ")"
	tests := []struct {
		path string
		want string
	}{
		{"/home/u/.tr/memory.db", "file:/home/u/.tr/memory.db" + query},
		{"/tmp/tr#tag/memory.db", "file:/tmp/tr%23tag/memory.db" + query},
		{"/tmp/tr 100%/memory.db", "file:/tmp/tr 100%25/memory.db" + query},
		{"/tmp/a?b/memory.db", "file:/tmp/a%3Fb/memory.db" + query},
	}
	for _, tc := range tests {
		if got := statsDSN(tc.path); got != tc.want {
			t.Errorf("statsDSN(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

// TestStreaksAcrossMidnightDST pins the streak walk across the midnight
// gap: the best-run scan (nextDayKey) and the today-or-yesterday probe
// (prevDayKey) must both step through the transition day. The probe
// regression matters at 00:30 the day after the gap — raw AddDate
// arithmetic lands in the previous day's 23:30 CST and skips the gap day.
func TestStreaksAcrossMidnightDST(t *testing.T) {
	loc := forceLocal(t, "America/Havana")

	// Five consecutive calendar days spanning the transition; "now" is
	// 00:30 on the day after the gap, so today already has its answer.
	days := make(map[string]bool)
	for d := 5; d <= 9; d++ {
		days[fmt.Sprintf("2026-03-%02d", d)] = true
	}
	now := time.Date(2026, 3, 9, 0, 30, 0, 0, loc)
	if current, best := streaks(days, now); current != 5 || best != 5 {
		t.Fatalf("streak across the gap: current=%d best=%d, want 5/5", current, best)
	}

	// The gap day is yesterday and today has no answer yet: the probe must
	// land on 2026-03-08, not skip past it to 2026-03-07.
	onlyGapDay := map[string]bool{"2026-03-08": true}
	if current, best := streaks(onlyGapDay, now); current != 1 || best != 1 {
		t.Fatalf("yesterday-on-gap-day streak: current=%d best=%d, want 1/1", current, best)
	}
}
