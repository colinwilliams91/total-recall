# Proposal: torec stats — learner retention statistics view

## Why

The BRIEF positions total-recall as a "data-backed developer tool", but today the
learner has no way to *see* the data: answers accumulate silently in `memory.db`
with nothing to show for a week of engagement. `torec stats` makes the retention
loop visible — streak, accuracy, concepts covered, resurfacing outcomes — which
is both the user's own motivation surface and the evidence behind the launch
marketing (GTM.md Wave B, workstream `10-opsx-e`).

## What Changes

- **New `torec stats` command** — a read-only statistics view computed entirely
  on the fly from the local `memory.db`: streak (current + best), accuracy
  (Hit / answered) over 7-day / 30-day / all-time windows split by origin
  (Commit Questions vs Bonus Questions), distinct concepts covered with
  Hit/Miss split and repository count, and retention outcomes (Bonus Offers
  served / Bonus Questions resolved / Hit, concepts exited answered-out vs
  declined-out).
- **WAL journal mode at store open** — one additive DSN pragma alongside the
  existing foreign-keys pragma, so the CLI can read `memory.db` concurrently
  with the running daemon without locks. Stats is then daemon-independent:
  it works with the daemon down, and while it runs (the #56 principle applied
  to stats).
- **Terminal-semantic coloring** — all stats rendering goes through
  `cmd/torec/theme.go`, a small named-role theme file (accent / good / miss /
  muted / header) of lipgloss styles using the terminal's own ANSI colors
  (green Hits, red Misses, cyan labels, faint secondary text); output
  degrades to plain text when piped or `NO_COLOR` is set, and a terminal
  renders its best supported color profile.
- **Zero state** — a friendly empty view on fresh installs (no answered
  history yet), designed to also serve as the "day 1" demo shot.

### Developer workflow impact

Zero friction added: no new daemon surface, no hook changes, no config. The
command is an explicit, user-invoked read — it prints and exits. Works piped
(unlike `torec ask`, there is no TTY gate). Zero network calls: the privacy
position ("your selections never leave your machine — there is nothing to send")
becomes a spec requirement, quotable on the landing page.

Background vs commit-time: nothing runs in the background and nothing touches
the commit path — stats is pure on-demand reading. No new tables, no writes to
`memory.db` of any kind.

## Capabilities

### New Capabilities

- `tr-stats`: the `torec stats` command family — local read-only aggregation
  (metrics definitions, windows, origin split, retention outcomes),
  daemon-independent read behavior, zero-state presentation, and the
  terminal-semantic plain-stdout rendering with degradation rules.

### Modified Capabilities

- *(none)* — WAL journal mode is store plumbing with no externally observable
  behavior change beyond enabling concurrent reads (captured as a `tr-stats`
  requirement, tested via daemon-write/CLI-read concurrency); the
  `question-events`, `resurfacing`, and `question-store` specs are untouched.

## Impact

- **Code**: `internal/cache/store.go` (WAL DSN pragma; new read-only
  aggregation queries — user-scoped, no repo/branch filter, reusing the
  existing event/selection/concept joins), `cmd/torec/stats.go` (new `stats`
  command), `cmd/torec/theme.go` (the terminal-semantic theme file),
  `internal/cache/MIGRATION.md` note.
- **APIs**: none — no daemon routes, no MCP surface (deliberately deferred to
  the post-1.0 MCP story, issue #68).
- **Dependencies**: lipgloss and termenv — already shipped in the binary
  via the huh forms; the stats theme now uses them directly, so no new
  module enters the build.
- **Downstream**: Wave C launch assets (the stats view is demo material); the
  "data-backed" claim becomes demonstrable.

## Non-goals

- **No telemetry, ever** — zero network calls from the stats path; everything
  is computed from the local `memory.db`.
- **No MCP exposure in v1** — a `recall://stats` resource is tempting but the
  MCP direction is owned by #68 post-1.0.
- **No learner-tier display** — the internal tier is repo+branch scoped; a
  "global tier" would invent semantics.
- **No time-window or repo flags** — one canonical view (7d / 30d / all-time);
  `--repo` / `--since` are fast-follows if asked for.
- **No gamification** — streaks are displayed, never rewarded; no
  leaderboards, no badges (roadmap 4.0 territory, community-requested).
- **No materialized stats state** — no new tables, no snapshots, no
  background aggregation; everything is computed at invocation time.
- **No theming engine, no bespoke palette** — the terminal's own ANSI
  colors through lipgloss styles; nothing to theme-configure, nothing to
  swap in later.
