package cache

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Window indexes for the three fixed accuracy windows: last 7 days,
// last 30 days, all time.
const (
	Window7Days = iota
	Window30Days
	WindowAllTime
	windowCount
)

// StatsSnapshot is the read-only learner statistics aggregation over the
// answered-question history. Every field is user-scoped — no repo/branch
// filter anywhere (the point is the learner across projects, per ADR 0004).
// Computed entirely on the fly at invocation time; there is no materialized
// stats state.
type StatsSnapshot struct {
	StreakCurrent int
	StreakBest    int

	Answered  AnsweredAccuracy
	Concepts  ConceptsCovered
	Retention RetentionOutcomes
}

// HasHistory reports whether any answered question exists — the zero-state
// gate. A history with answers but no active streak still renders the full
// view; only a completely unanswered history renders the first-day view.
func (s StatsSnapshot) HasHistory() bool {
	return s.Answered.Windows[WindowAllTime].Answered() > 0
}

// AnsweredAccuracy is the Hit/answered accuracy over the three fixed windows,
// each split by the question's queued-event origin marker (resurfaced →
// Bonus Question, blank → Commit Question).
type AnsweredAccuracy struct {
	// Windows is indexed by the window constants: [Window7Days],
	// [Window30Days], [WindowAllTime].
	Windows [windowCount]AccuracyWindow
}

// AccuracyWindow is one window's answered/Hit counts, split by origin.
// Skips and unanswered questions never enter a window.
type AccuracyWindow struct {
	CommitAnswered int
	CommitHit      int
	BonusAnswered  int
	BonusHit       int
}

// Answered is the window's total answered count across both origins.
func (w AccuracyWindow) Answered() int { return w.CommitAnswered + w.BonusAnswered }

// Hit is the window's total Hit count across both origins.
func (w AccuracyWindow) Hit() int { return w.CommitHit + w.BonusHit }

// ConceptsCovered is the learner's cross-repo concept coverage: distinct
// user-scoped concept identities with at least one answered question, split
// by lifetime outcome (Hit at least once / Miss at least once may overlap),
// plus the number of distinct repositories the answered questions came from.
type ConceptsCovered struct {
	Distinct        int
	HitAtLeastOnce  int
	MissAtLeastOnce int
	Repos           int
}

// RetentionOutcomes summarizes the resurfacing loop: Bonus Offers served
// (serve-time defers included), Bonus Questions resolved (answered or
// skipped — the same resolution the answered-out exit recognizes), Hits
// among the resolved, and the terminal exit split.
type RetentionOutcomes struct {
	Served      int
	Resolved    int
	ResolvedHit int
	AnsweredOut int
	DeclinedOut int
}

// MemoryPath returns the path of the default memory store file — the same
// file cache.Open() would use — without creating any directory or file.
// TR_HOME-aware, matching the store's data-directory resolution.
func MemoryPath() (string, error) {
	if env := os.Getenv("TR_HOME"); env != "" {
		return filepath.Join(env, defaultDBFilename), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("finding home directory: %w", err)
	}
	return filepath.Join(home, ".tr", defaultDBFilename), nil
}

// statsBusyTimeoutMillis is the read-only connection's belt-and-braces wait
// before a lock error: with WAL a reader never blocks on a writer, so this
// only ever fires on a stalled writer, and waiting is strictly better than
// failing the user's stats view.
const statsBusyTimeoutMillis = 5000

// statsDSN appends the read-only connection's URI mode and the busy_timeout
// pragma. mode=ro makes write attempts fail at the connection level — the
// stats path can never corrupt or mutate the store, even by accident. The
// `file:` prefix is required for the URI mode parameter to reach SQLite (a
// bare path has its query string stripped by the driver before open). The
// path is percent-escaped because SQLite decodes `file:` URI segments: a
// data directory containing %, ?, or # must not travel raw (a raw ? would
// start the query, # the fragment, % a decoded byte).
func statsDSN(path string) string {
	escaped := strings.NewReplacer("%", "%25", "?", "%3F", "#", "%23").Replace(path)
	return "file:" + escaped + "?mode=ro&_pragma=busy_timeout(" + fmt.Sprint(statsBusyTimeoutMillis) + ")"
}

// OpenReadOnly opens the existing memory store at the default path
// (TR_HOME-aware) through a read-only connection for the stats path. It
// never runs schema creation and never writes: a missing store file is
// reported as an error wrapping os.ErrNotExist so the caller can render the
// zero state instead.
func OpenReadOnly() (*Store, error) {
	path, err := MemoryPath()
	if err != nil {
		return nil, err
	}
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return nil, fmt.Errorf("memory store at %s: %w", path, os.ErrNotExist)
	}

	db, err := sql.Open("sqlite", statsDSN(path))
	if err != nil {
		return nil, fmt.Errorf("opening memory store read-only at %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

// StatsSnapshot computes the learner statistics snapshot read-only. now is
// the reference instant for the accuracy windows and the streak's day
// boundaries (local midnight); callers pass time.Now().
//
// Read-only: no writes, no schema statements, no new tables — every statistic
// is derived at invocation time from question_events, selections, the
// question_concepts provenance join, and the resurfacing scheduler table.
func (s *Store) StatsSnapshot(ctx context.Context, now time.Time) (StatsSnapshot, error) {
	var snap StatsSnapshot

	// The accuracy windows are rolling spans measured from now, exclusive
	// at the boundary (the t.After checks below): an answer exactly
	// cutoff-ago is the first excluded one, so the "Last 7 days" label
	// means the last 7×24 hours, not a calendar-aligned week.
	cutoff7 := now.AddDate(0, 0, -7)
	cutoff30 := now.AddDate(0, 0, -30)

	answeredDays := make(map[string]bool)
	repos := make(map[string]bool)

	// One scan over the answered history covers the streak, the three
	// windows, the origin split, the distinct repos, and the retention
	// resolved/Hit counts (the resurfaced-origin slice of the same rows).
	// The queued-events join assumes exactly one 'queued' row per
	// question: SaveQuestionWithResolution writes the question and its
	// single queued event in one transaction, and no path re-queues a
	// claimed question, so the join never fans out. If that schema ever
	// loosens, this scan — and the skipped scan in retentionTotals —
	// would double-count silently.
	rows, err := s.db.QueryContext(ctx, `
SELECT e.occurred_at, q.repo, qe.payload, `+questionCorrectnessSQL+`
FROM questions q
JOIN question_events e  ON e.question_id  = q.id AND e.event_type  = 'answered'
JOIN question_events qe ON qe.question_id = q.id AND qe.event_type = 'queued'
WHERE q.status = 'answered'`)
	if err != nil {
		return snap, fmt.Errorf("querying answered history: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var occurredAt string
		var repo string
		var payload sql.NullString
		var correct int
		if err := rows.Scan(&occurredAt, &repo, &payload, &correct); err != nil {
			return snap, fmt.Errorf("scanning answered history row: %w", err)
		}
		t := parseOccurredAt(occurredAt)
		answeredDays[localDateKey(t)] = true
		repos[repo] = true

		origin := parseQueuedEventPayload(payload).Origin
		w := &snap.Answered.Windows[WindowAllTime]
		switch {
		case origin == ResurfacedOrigin:
			w.BonusAnswered++
			if correct != 0 {
				w.BonusHit++
			}
			snap.Retention.Resolved++
			if correct != 0 {
				snap.Retention.ResolvedHit++
			}
		default:
			w.CommitAnswered++
			if correct != 0 {
				w.CommitHit++
			}
		}

		if t.After(cutoff7) {
			w7 := &snap.Answered.Windows[Window7Days]
			if origin == ResurfacedOrigin {
				w7.BonusAnswered++
				if correct != 0 {
					w7.BonusHit++
				}
			} else {
				w7.CommitAnswered++
				if correct != 0 {
					w7.CommitHit++
				}
			}
		}
		if t.After(cutoff30) {
			w30 := &snap.Answered.Windows[Window30Days]
			if origin == ResurfacedOrigin {
				w30.BonusAnswered++
				if correct != 0 {
					w30.BonusHit++
				}
			} else {
				w30.CommitAnswered++
				if correct != 0 {
					w30.CommitHit++
				}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return snap, err
	}

	snap.StreakCurrent, snap.StreakBest = streaks(answeredDays, now)

	// Concepts covered: provenance slugs of answered questions, grouped by
	// registry identity with their lifetime Hit/Miss tallies. The coverage
	// query knows nothing of repos, so the count rides in after it.
	coverage, err := s.conceptsCovered(ctx)
	if err != nil {
		return snap, err
	}
	snap.Concepts = coverage
	snap.Concepts.Repos = len(repos)

	retention, err := s.retentionTotals(ctx)
	if err != nil {
		return snap, err
	}
	snap.Retention.Served = retention.served
	snap.Retention.AnsweredOut = retention.answeredOut
	snap.Retention.DeclinedOut = retention.declinedOut
	// The answered scan already counted the resolved-and-answered Bonus
	// Questions; skipped ones resolve too (the answered-out exit recognizes
	// both) and are counted here.
	snap.Retention.Resolved += retention.skippedResolved

	return snap, nil
}

// localDateKey projects an instant onto its local calendar day, the day
// boundary the streak counts across (local midnight, documented — travel
// breaks a streak honestly).
func localDateKey(t time.Time) string {
	l := t.Local()
	return fmt.Sprintf("%04d-%02d-%02d", l.Year(), l.Month(), l.Day())
}

// streaks computes the current and best streak from the set of local calendar
// days that contain at least one answered event. The current streak counts
// back from today, or from yesterday when today has no answer yet (answering
// later today keeps the run alive) — a skipped-only day never extends it.
func streaks(answeredDays map[string]bool, now time.Time) (current, best int) {
	if len(answeredDays) == 0 {
		return 0, 0
	}

	today := localDateKey(now)
	probe := today
	if !answeredDays[probe] {
		probe = prevDayKey(today)
	}
	for answeredDays[probe] {
		current++
		probe = prevDayKey(probe)
	}

	keys := make([]string, 0, len(answeredDays))
	for k := range answeredDays {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	run := 0
	for i, k := range keys {
		if i == 0 || nextDayKey(keys[i-1]) != k {
			run = 1
		} else {
			run++
		}
		if run > best {
			best = run
		}
	}
	return current, best
}

// dayNoon parses a calendar-day key as local noon. Noon exists on every
// real day — DST transitions never touch midday — so it is the safe anchor
// for ±1-day arithmetic: parsing the key at midnight instead would, in
// zones whose spring transition falls at 00:00 (Havana and peers skip
// 00:00 itself), normalize the nonexistent instant back into the previous
// day's 23:00 and fold the step onto the wrong day.
func dayNoon(key string) (time.Time, error) {
	return time.ParseInLocation("2006-01-02 15:04", key+" 12:00", time.Local)
}

// nextDayKey / prevDayKey step between local calendar-day keys by way of
// the day's local noon — noon is DST-neutral, so ±1 day arithmetic never
// lands on a 23/25-hour day boundary, and a midnight-gap transition
// cannot fold a step back onto the same day. A malformed key passes
// through unchanged rather than corrupting a streak walk.
func nextDayKey(key string) string {
	noon, err := dayNoon(key)
	if err != nil {
		return key
	}
	return localDateKey(noon.AddDate(0, 0, 1))
}

func prevDayKey(key string) string {
	noon, err := dayNoon(key)
	if err != nil {
		return key
	}
	return localDateKey(noon.AddDate(0, 0, -1))
}

// conceptsCovered reads the distinct provenance slugs of answered questions
// with their lifetime Hit/Miss tallies. A concept is covered by ≥1 answered
// question regardless of outcome; the Hit/Miss flags may overlap.
func (s *Store) conceptsCovered(ctx context.Context) (ConceptsCovered, error) {
	var out ConceptsCovered
	rows, err := s.db.QueryContext(ctx, `
SELECT qc.slug, SUM(correct), COUNT(*)
FROM (
  SELECT q.id AS id, `+questionCorrectnessSQL+` AS correct
  FROM questions q
  JOIN question_events e ON e.question_id = q.id AND e.event_type = 'answered'
  WHERE q.status = 'answered'
) a
JOIN question_concepts qc ON qc.question_id = a.id
GROUP BY qc.slug`)
	if err != nil {
		return out, fmt.Errorf("querying concepts covered: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var slug string
		var hits, answers int
		if err := rows.Scan(&slug, &hits, &answers); err != nil {
			return out, fmt.Errorf("scanning concepts covered row: %w", err)
		}
		out.Distinct++
		if hits > 0 {
			out.HitAtLeastOnce++
		}
		if answers-hits > 0 {
			out.MissAtLeastOnce++
		}
	}
	return out, rows.Err()
}

// retentionTotals reads the resurfacing scheduler's serve and exit totals,
// plus the count of skipped Bonus Questions (they resolve the offer without
// being answered, so they never appear in the answered-history scan).
type retentionTotals struct {
	served          int
	answeredOut     int
	declinedOut     int
	skippedResolved int
}

func (s *Store) retentionTotals(ctx context.Context) (retentionTotals, error) {
	var out retentionTotals

	// A store written before the resurfacing feature has no resurfacing
	// table, and this read-only path never creates schema. The retention
	// line degrades to zero rather than failing the whole view: the
	// table's CREATE TABLE IF NOT EXISTS is the documented non-teardown
	// exception (MIGRATION.md), so a pre-resurfacing store plus a stats
	// run is a supported state — the daemon's next Open() brings the
	// table, and the loop's counts, to life.
	var hasResurfacing bool
	if err := s.db.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM sqlite_master WHERE type='table' AND name='resurfacing')`,
	).Scan(&hasResurfacing); err != nil {
		return out, fmt.Errorf("checking resurfacing table: %w", err)
	}
	if hasResurfacing {
		row := s.db.QueryRowContext(ctx, `
SELECT COALESCE(SUM(resurfaced_count), 0),
       COALESCE(SUM(CASE WHEN exit_reason = ? THEN 1 ELSE 0 END), 0),
       COALESCE(SUM(CASE WHEN exit_reason = ? THEN 1 ELSE 0 END), 0)
FROM resurfacing`, ExitAnsweredOut, ExitDeclinedOut)
		if err := row.Scan(&out.served, &out.answeredOut, &out.declinedOut); err != nil {
			return out, fmt.Errorf("querying resurfacing totals: %w", err)
		}
	}

	// The queued-events join carries the same one-row-per-question
	// assumption as the answered scan above.
	skipRows, err := s.db.QueryContext(ctx, `
SELECT qe.payload
FROM questions q
JOIN question_events e  ON e.question_id  = q.id AND e.event_type  = 'skipped'
JOIN question_events qe ON qe.question_id = q.id AND qe.event_type = 'queued'
WHERE q.status = 'skipped'`)
	if err != nil {
		return out, fmt.Errorf("querying skipped questions: %w", err)
	}
	defer skipRows.Close()
	for skipRows.Next() {
		var payload sql.NullString
		if err := skipRows.Scan(&payload); err != nil {
			return out, fmt.Errorf("scanning skipped question row: %w", err)
		}
		if parseQueuedEventPayload(payload).Origin == ResurfacedOrigin {
			out.skippedResolved++
		}
	}
	return out, skipRows.Err()
}
