package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/colinwilliams91/total-recall/internal/cache"
)

// ── theme degradation (tr-stats) ─────────────────────────────────────────────

// TestSelectThemeColoredUnderTTY pins the colored palette: a TTY stdout with
// NO_COLOR unset selects the truecolor design-kit roles.
func TestSelectThemeColoredUnderTTY(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	th := selectTheme(true)

	if th.header != "\033[1m\033[38;2;230;165;31m" {
		t.Fatalf("expected header = bold Antique Gold, got %q", th.header)
	}
	if th.accent != "\033[38;2;37;199;174m" {
		t.Fatalf("expected accent = Electric Teal, got %q", th.accent)
	}
	if th.good != "\033[38;2;58;209;139m" {
		t.Fatalf("expected good = Terminal Green, got %q", th.good)
	}
	if th.miss != "\033[38;2;214;90;66m" {
		t.Fatalf("expected miss = Alert Red, got %q", th.miss)
	}
	if th.retention != "\033[38;2;240;45;121m" {
		t.Fatalf("expected retention = Neon Magenta, got %q", th.retention)
	}
	if th.muted != "\033[38;2;163;166;142m" {
		t.Fatalf("expected muted = Muted Text, got %q", th.muted)
	}
	if th.reset != "\033[0m" {
		t.Fatalf("expected reset escape, got %q", th.reset)
	}
}

// TestSelectThemePipedDegradesToPlain pins the non-TTY degradation: every
// role is escape-free when stdout is piped (spec: piped output contains no
// ANSI sequences, statistics unchanged).
func TestSelectThemePipedDegradesToPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	th := selectTheme(false)

	for name, seq := range map[string]string{
		"header": th.header, "accent": th.accent, "good": th.good,
		"miss": th.miss, "retention": th.retention, "muted": th.muted, "reset": th.reset,
	} {
		if strings.ContainsRune(seq, '\033') {
			t.Fatalf("expected role %s escape-free when piped, got %q", name, seq)
		}
	}
}

// TestSelectThemeNoColorRespected pins NO_COLOR: plain text even on a TTY
// (spec: NO_COLOR output identical in content to the piped case).
func TestSelectThemeNoColorRespected(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	th := selectTheme(true)
	if th != plainTheme() {
		t.Fatalf("expected the plain palette under NO_COLOR, got %+v", th)
	}
}

// TestThemeForNonFileWriterIsPlain pins the writer-aware selection: a
// buffer — or any captured pipe — can never receive escapes, even with
// NO_COLOR unset. The theme follows the rendered stream, not the process
// stdout, so future cobra-level capture cannot leak ANSI codes.
func TestThemeForNonFileWriterIsPlain(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	var buf bytes.Buffer
	if themeFor(&buf) != plainTheme() {
		t.Fatal("expected the plain palette for a non-file writer")
	}
}

// TestThemeForRealStdoutFollowsItsTTYState pins the file path: go test's
// stdout is piped (not a TTY), so the real file selects plain exactly as
// it would in a CI/piped environment — and a terminal run would select
// the truecolor roles.
func TestThemeForRealStdoutFollowsItsTTYState(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if themeFor(os.Stdout) != plainTheme() {
		t.Fatal("expected the plain palette for go test's piped stdout")
	}
}

// ── stats view rendering (tr-stats) ──────────────────────────────────────────

// seedStatsStore seeds a store whose snapshot has one Hit on each of the
// last two days in one repo, plus one Bonus offer served with one
// declined-out exit — enough to pin every section's copy and values.
func seedStatsStore(t *testing.T) (cache.StatsSnapshot, *cache.Store) {
	t.Helper()
	t.Setenv("TR_HOME", t.TempDir())
	s, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	t.Cleanup(func() { s.Close() })

	now := time.Now()
	seedAnswered(t, s, "/repo/alpha", "main", "alpha hit", true,
		[]cache.ConceptRef{{Slug: "alpha_concept", Weight: 0.9}}, "", now)
	seedAnswered(t, s, "/repo/alpha", "main", "alpha yesterday hit", true,
		[]cache.ConceptRef{{Slug: "alpha_concept", Weight: 0.9}}, "", now.AddDate(0, 0, -1))
	// One resolved Bonus Question (Hit) exercises the retention line.
	seedAnswered(t, s, "/repo/alpha", "main", "bonus hit", true, nil, cache.ResurfacedOrigin, now)
	setResurfacingTotals(t, "declined_out_concept", "declined-out", 2)

	snap, err := s.StatsSnapshot(context.Background(), now)
	if err != nil {
		t.Fatalf("StatsSnapshot: %v", err)
	}
	return snap, s
}

// TestRenderStatsPinsLayout is the 2.2 verification: the D5 layout's section
// copy and values are pinned against a seeded store, rendered plain.
func TestRenderStatsPinsLayout(t *testing.T) {
	snap, _ := seedStatsStore(t)

	var buf bytes.Buffer
	renderStats(&buf, snap, plainTheme())

	out := buf.String()
	want := []string{
		"📊 Learner stats",
		"Streak: 2 days (best: 2)",
		"Answered (Hit / total):",
		"Last 7 days:",
		"Last 30 days:",
		"All time:",
		"3/3",
		"commit 2/2 · bonus 1/1",
		"Concepts: 1 covered · 1 hit · 0 missed · 1 repo",
		"Retention: 2 served · 1 resolved (1 hit) · 0 answered-out / 1 declined-out",
	}
	for _, line := range want {
		if !strings.Contains(out, line) {
			t.Fatalf("expected pinned copy %q in:\n%s", line, out)
		}
	}
	// The plain theme carries no escapes.
	if strings.ContainsRune(out, '\033') {
		t.Fatalf("expected escape-free output under the plain theme, got:\n%s", out)
	}
}

// TestRenderStatsColoredPinsRoles pins that the colored theme's escapes
// wrap the section labels through the named roles.
func TestRenderStatsColoredPinsRoles(t *testing.T) {
	snap, _ := seedStatsStore(t)

	var buf bytes.Buffer
	renderStats(&buf, snap, colorizedTheme())

	out := buf.String()
	for _, seq := range []string{
		"\033[1m\033[38;2;230;165;31m", // header: bold Antique Gold
		"\033[38;2;37;199;174m",        // accent: Electric Teal
		"\033[38;2;58;209;139m",        // good: Terminal Green
		"\033[38;2;240;45;121m",        // retention: Neon Magenta
		"\033[0m",                      // reset
	} {
		if !strings.Contains(out, seq) {
			t.Fatalf("expected colored output to carry %q, got:\n%s", seq, out)
		}
	}
}

// TestRenderStatsZeroStatePinsCopy pins the 3.1 zero state: friendly
// first-day view, no streak or accuracy rows, invitation to commit.
func TestRenderStatsZeroStatePinsCopy(t *testing.T) {
	var buf bytes.Buffer
	renderStatsZero(&buf, plainTheme())

	out := buf.String()
	if strings.Contains(out, "Streak:") || strings.Contains(out, "Answered") ||
		strings.Contains(out, "Concepts:") || strings.Contains(out, "Retention:") {
		t.Fatalf("expected no metric sections in the zero state, got:\n%s", out)
	}
	if !strings.Contains(out, "No answered questions yet.") {
		t.Fatalf("expected the empty-history line, got:\n%s", out)
	}
	if !strings.Contains(out, "Make a commit") {
		t.Fatalf("expected the first-commit invitation, got:\n%s", out)
	}
}

// TestRunStatsZeroStateExitsClean covers the 3.1 command-level behavior: an
// existing store with only unanswered/skipped questions renders the zero
// state and returns nil (exit 0).
func TestRunStatsZeroStateExitsClean(t *testing.T) {
	t.Setenv("TR_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "1")
	s, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	seedSkipped(t, s, "/repo/test", "main", "only a skip", nil, "", time.Now())
	s.Close()

	var buf bytes.Buffer
	if err := runStats(&buf); err != nil {
		t.Fatalf("runStats: %v", err)
	}
	if !strings.Contains(buf.String(), "No answered questions yet.") {
		t.Fatalf("expected the zero state, got:\n%s", buf.String())
	}
}

// TestRunStatsMissingStoreRendersZeroState covers the fresh-install case:
// no memory.db file at all is a zero state, not an error.
func TestRunStatsMissingStoreRendersZeroState(t *testing.T) {
	t.Setenv("TR_HOME", t.TempDir())
	t.Setenv("NO_COLOR", "1")

	var buf bytes.Buffer
	if err := runStats(&buf); err != nil {
		t.Fatalf("runStats with no store file: %v", err)
	}
	if !strings.Contains(buf.String(), "No answered questions yet.") {
		t.Fatalf("expected the zero state, got:\n%s", buf.String())
	}
}

// TestRunStatsSurvivesURIReservedDataDirectory pins the file: URI escaping
// end to end: a data directory whose name carries # and % (both legal on
// POSIX and Windows) must round-trip through the read-only DSN — SQLite
// percent-decodes file: URI segments, so raw reserved bytes would fail the
// open with a confusing error.
func TestRunStatsSurvivesURIReservedDataDirectory(t *testing.T) {
	weird := filepath.Join(t.TempDir(), "tr 100% #odd")
	if err := os.Mkdir(weird, 0o750); err != nil {
		t.Fatalf("creating the reserved-character data directory: %v", err)
	}
	t.Setenv("TR_HOME", weird)
	t.Setenv("NO_COLOR", "1")

	s, err := cache.Open()
	if err != nil {
		t.Fatalf("cache.Open: %v", err)
	}
	seedAnswered(t, s, "/repo/test", "main", "answered question", true, nil, "", time.Now())
	s.Close()

	var buf bytes.Buffer
	if err := runStats(&buf); err != nil {
		t.Fatalf("runStats against the reserved-character directory: %v", err)
	}
	if !strings.Contains(buf.String(), "Streak: 1 day") {
		t.Fatalf("expected the rendered view, got:\n%s", buf.String())
	}
}
