package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/colinwilliams91/total-recall/internal/cache"
	"github.com/muesli/termenv"
)

// ── theme degradation (tr-stats) ─────────────────────────────────────────────

// TestThemePinsTerminalSemanticRoles pins the named roles' styling under a
// live color profile: bold header, cyan labels, green good, red miss,
// magenta retention, faint muted — the terminal's own ANSI semantics,
// identical across every color profile that supports color.
func TestThemePinsTerminalSemanticRoles(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	var buf bytes.Buffer
	r := lipgloss.NewRenderer(&buf)
	r.SetColorProfile(termenv.ANSI)
	th := themeForRenderer(r)

	cases := []struct {
		role string
		got  string
		want string
	}{
		{"header", th.header.Render("X"), "\x1b[1mX\x1b[0m"},
		{"accent", th.accent.Render("X"), "\x1b[36mX\x1b[0m"},
		{"good", th.good.Render("X"), "\x1b[32mX\x1b[0m"},
		{"miss", th.miss.Render("X"), "\x1b[31mX\x1b[0m"},
		{"retention", th.retention.Render("X"), "\x1b[35mX\x1b[0m"},
		{"muted", th.muted.Render("X"), "\x1b[2mX\x1b[0m"},
	}
	for _, tc := range cases {
		if tc.got != tc.want {
			t.Fatalf("role %s: got %q, want %q", tc.role, tc.got, tc.want)
		}
	}
}

// TestThemePlainStreamRendersNoEscapes pins the non-TTY degradation: every
// role renders escape-free on a writer that is not a terminal (spec: piped
// output contains no ANSI sequences, statistics unchanged) — the renderer
// resolves the buffer to the plain profile, so future cobra-level capture
// cannot leak ANSI codes into redirected output.
func TestThemePlainStreamRendersNoEscapes(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	th := themeFor(&bytes.Buffer{})

	roles := map[string]string{
		"header":    th.header.Render("X"),
		"accent":    th.accent.Render("X"),
		"good":      th.good.Render("X"),
		"miss":      th.miss.Render("X"),
		"retention": th.retention.Render("X"),
		"muted":     th.muted.Render("X"),
	}
	for name, seq := range roles {
		if strings.ContainsRune(seq, '\033') {
			t.Fatalf("expected role %s escape-free when piped, got %q", name, seq)
		}
	}
}

// TestThemeNoColorDetectionIsHonored pins the inherited NO_COLOR contract
// through the renderer's own detection, with the stream assumed to be a
// terminal: NO_COLOR (non-empty, per the standard) selects plain, and an
// empty NO_COLOR means unset — a color terminal keeps its colors.
func TestThemeNoColorDetectionIsHonored(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")

	t.Run("NO_COLOR set", func(t *testing.T) {
		t.Setenv("NO_COLOR", "1")
		var buf bytes.Buffer
		th := themeForRenderer(lipgloss.NewRenderer(&buf, termenv.WithTTY(true)))
		if got := th.accent.Render("X"); strings.ContainsRune(got, '\033') {
			t.Fatalf("expected plain render under NO_COLOR, got %q", got)
		}
	})
	t.Run("NO_COLOR empty means unset", func(t *testing.T) {
		t.Setenv("NO_COLOR", "")
		var buf bytes.Buffer
		th := themeForRenderer(lipgloss.NewRenderer(&buf, termenv.WithTTY(true)))
		if got := th.accent.Render("X"); !strings.ContainsRune(got, '\033') {
			t.Fatal("expected the color profile with NO_COLOR empty (unset per the standard)")
		}
	})
}

// TestThemeForRealStdoutFollowsItsTTYState pins the real-stream path: go
// test's stdout is piped (not a TTY), so it selects plain exactly as it
// would in a CI/piped environment — and a terminal run would select the
// terminal's colors.
func TestThemeForRealStdoutFollowsItsTTYState(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	th := themeFor(os.Stdout)
	if got := th.accent.Render("X"); strings.ContainsRune(got, '\033') {
		t.Fatalf("expected escape-free render on go test's piped stdout, got %q", got)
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
	renderStats(&buf, snap, themeFor(&buf))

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

// TestRenderStatsColoredPinsRoles pins that a live-color theme wraps the
// section copy through the named roles.
func TestRenderStatsColoredPinsRoles(t *testing.T) {
	snap, _ := seedStatsStore(t)

	var buf bytes.Buffer
	r := lipgloss.NewRenderer(&buf)
	r.SetColorProfile(termenv.ANSI)
	renderStats(&buf, snap, themeForRenderer(r))

	out := buf.String()
	for _, seq := range []string{
		"\x1b[1m📊 Learner stats\x1b[0m", // header: bold
		"\x1b[36mStreak:\x1b[0m",         // accent: cyan labels
		"\x1b[32m2 days\x1b[0m",           // good: green
		"\x1b[2m(best: 2)\x1b[0m",         // muted: faint
		"\x1b[31m0 missed\x1b[0m",         // miss: red
		"\x1b[35mRetention:\x1b[0m",       // retention: magenta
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
	renderStatsZero(&buf, themeFor(&buf))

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
