package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/colinwilliams91/total-recall/internal/cache"
	"github.com/spf13/cobra"
)

func statsCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "stats",
		Short: "Show your learner statistics: streak, accuracy, concepts covered, retention",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runStats(cmd.OutOrStdout())
		},
	}
}

// runStats renders the learner statistics view to w, themed for that
// stream. It opens memory.db read-only (no daemon contact, no writes,
// zero network) and computes everything on the fly; a store with no
// answered history — or no store file at all — renders the friendly zero
// state and exits successfully.
func runStats(w io.Writer) error {
	ro, err := cache.OpenReadOnly()
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			renderStatsZero(w, themeFor(w))
			return nil
		}
		return fmt.Errorf("opening memory store: %w", err)
	}
	// Read-only handle — nothing to flush, so the close error is
	// unactionable. Explicitly ignored for errcheck (project types stay
	// out of its exclusion list, issue #67).
	defer func() { _ = ro.Close() }()

	snap, err := ro.StatsSnapshot(context.Background(), time.Now())
	if err != nil {
		return fmt.Errorf("computing stats: %w", err)
	}
	if !snap.HasHistory() {
		renderStatsZero(w, themeFor(w))
		return nil
	}

	renderStats(w, snap, themeFor(w))
	return nil
}

// renderStats writes the D5 layout: Streak line (current + best), the
// Answered (Hit / total) block with the three windows and the origin split,
// the Concepts line, and the Retention line. Section copy is pinned by
// tests, not tuned by hand later.
func renderStats(w io.Writer, snap cache.StatsSnapshot, t theme) {
	fmt.Fprintf(w, "%s\n\n", t.header.Render("📊 Learner stats"))

	fmt.Fprintf(w, "%s %s %s\n\n",
		t.accent.Render("Streak:"),
		t.good.Render(daysLabel(snap.StreakCurrent)),
		t.muted.Render(fmt.Sprintf("(best: %d)", snap.StreakBest)))

	fmt.Fprintf(w, "%s\n", t.accent.Render("Answered (Hit / total):"))
	answeredRow(w, t, snap.Answered.Windows[cache.Window7Days], "Last 7 days:")
	answeredRow(w, t, snap.Answered.Windows[cache.Window30Days], "Last 30 days:")
	answeredRow(w, t, snap.Answered.Windows[cache.WindowAllTime], "All time:")
	fmt.Fprintln(w)

	c := snap.Concepts
	fmt.Fprintf(w, "%s %d covered · %s · %s · %s\n",
		t.accent.Render("Concepts:"),
		c.Distinct,
		t.good.Render(fmt.Sprintf("%d hit", c.HitAtLeastOnce)),
		t.miss.Render(fmt.Sprintf("%d missed", c.MissAtLeastOnce)),
		t.muted.Render(fmt.Sprintf("%d %s", c.Repos, reposLabel(c.Repos))))

	r := snap.Retention
	fmt.Fprintf(w, "%s %d served · %d resolved (%d hit) · %s\n",
		t.retention.Render("Retention:"),
		r.Served, r.Resolved, r.ResolvedHit,
		t.muted.Render(fmt.Sprintf("%d answered-out / %d declined-out", r.AnsweredOut, r.DeclinedOut)))
}

// answeredRow writes one window's row: "  <label> <hit>/<total>  (commit
// h/a · bonus h/a)".
func answeredRow(w io.Writer, t theme, win cache.AccuracyWindow, label string) {
	fmt.Fprintf(w, "  %s %s %s\n",
		t.accent.Render(fmt.Sprintf("%-13s", label)),
		t.good.Render(fmt.Sprintf("%d/%d", win.Hit(), win.Answered())),
		t.muted.Render(fmt.Sprintf("(commit %d/%d · bonus %d/%d)",
			win.CommitHit, win.CommitAnswered, win.BonusHit, win.BonusAnswered)))
}

// renderStatsZero writes the friendly first-day view: no streak, no accuracy
// rows, an invitation to make the first commit.
func renderStatsZero(w io.Writer, t theme) {
	fmt.Fprintf(w, "%s\n\n", t.header.Render("📊 Learner stats"))
	fmt.Fprintf(w, "No answered questions yet.\n\n")
	fmt.Fprintf(w, "Make a commit in a Total Recall-enabled repo — the recall question\n")
	fmt.Fprintf(w, "that follows starts your streak on day one.\n")
}

// daysLabel pluralizes the streak: "1 day", "4 days".
func daysLabel(n int) string {
	if n == 1 {
		return "1 day"
	}
	return fmt.Sprintf("%d days", n)
}

// reposLabel pluralizes the repository count: "1 repo", "2 repos".
func reposLabel(n int) string {
	if n == 1 {
		return "repo"
	}
	return "repos"
}
