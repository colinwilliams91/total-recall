# Design: torec stats

## Context

Facts from the current architecture that shape this design (motivation in
proposal.md — Why):

- Everything the view needs is already persisted: `question_events` (with
  `occurred_at`, event types `answered`/`skipped`, and queued-payload JSON
  carrying `resolved_difficulty` and the `origin: resurfaced` marker),
  `selections` (Hit/Miss per question), `question_concepts` (provenance join
  to user-scoped registry slugs), and the `resurfacing` table (`exit_reason`,
  per-concept counts).
- The store opens with `SetMaxOpenConns(1)` and DSN `_pragma=foreign_keys(1)`
  — single-writer discipline for the daemon's exactly-once dequeue, currently
  with the default rollback journal: a second process reading during a write
  transaction can hit `database is locked`.
- The #56 fix established the principle: user-facing introspection must work
  with the daemon down.

## Goals / Non-Goals

**Goals:**

- A read-only, zero-network, daemon-independent statistics command that can
  never corrupt or stall the daemon.
- Output styled through the terminal's own colors, with degradation owned
  by the styling library.

**Non-Goals:**

- (Proposal Non-goals: no telemetry, no MCP, no tier display, no flags, no
  gamification, no materialized state, no theming engine.)

## Decisions

### D1 — WAL journal mode + read-only CLI connection

One additive DSN pragma at `Open()`: `_pragma=journal_mode(WAL)`, placed
exactly like the existing `_pragma=foreign_keys(1)`. WAL moves writes to a
`-wal` side file and lets readers work concurrently with a writer (a
background checkpoint merges the log back). The setting persists in the DB
file header after first enable. The decision itself — local introspection
reads the store directly, bypassing the daemon thin-client convention — is
recorded as ADR 0007 (see docs/adr/0007-local-introspection-reads-store-directly.md).

The CLI stats path opens the same store read-only (a `file:` URI with
`mode=ro` + a generous `busy_timeout` as belt-and-braces). The
daemon's write behavior is unchanged — WAL affects where writes land, not the
exactly-once dequeue semantics, which are enforced by `SetMaxOpenConns(1)`
inside the daemon's own connection pool and stay untouched.

*Alternatives considered:* daemon HTTP endpoint — rejected: more code (route +
handler + client + error path) and it recreates the #56 failure mode;
direct read without WAL — rejected: stalls during daemon writes, hacky.
WAL is the standard answer for one-writer/many-reader local SQLite and carries
no corruption risk — the failure mode is "reader briefly waits."

### D2 — Pure on-the-fly aggregation in the store layer

New read-only store methods compute the metrics with a handful of queries at
invocation time. **User-scoped by design** — no repo/branch filter anywhere in
the stats path (the point is the learner across projects, per ADR 0004;
`LearnerStats` stays repo/branch-scoped and untouched). No new tables, no
write statements in the stats path, single scan over answered events for
streaks and windows (cheap at any realistic volume).

### D3 — Metric definitions (as specced)

- **Streak**: consecutive local-calendar-day runs of days containing ≥1
  `answered` event; day boundary = local midnight, documented. Skipped-only
  days break the run (a skip is a deferral, not an answer). Best streak =
  longest historical run.
- **Accuracy**: Hit / answered over 7d / 30d / all-time, split by the queued
  event payload's `origin` (`resurfaced` → Bonus Question, else Commit
  Question). Skips and unanswered questions are excluded. The windows are
  rolling spans measured from now, exclusive of the exact cutoff instant —
  the last 7×24 hours — which the "Last 7 days" label renders.
- **Concepts covered**: distinct registry slugs with ≥1 answered question,
  lifetime Hit/Miss split, distinct repositories among them. A display label,
  not a new concept — derivative of the pinned user-scoped concept identity.
- **Retention**: Bonus Offers served (`resurfacing.resurfaced_count`
  totals), accepted-and-resolved (resolved resurfaced-origin questions), Hits
  among them, and exit split (`exit_reason` = answered-out / declined-out).

### D4 — lipgloss styles with the terminal's own colors

`cmd/torec/theme.go` defines the named roles (`header`, `accent`, `good`,
`miss`, `retention`, `muted`) as lipgloss styles: a bold header, cyan
labels, green Hits and streak, red Misses, a magenta retention accent, and
faint secondary text. The colors are the terminal's own ANSI semantics —
not a bespoke palette. No hex values, so every color profile (truecolor,
256, ANSI 16) renders the same intent, and no color-conversion layer sits
between the theme and the bytes the terminal expects: termenv's hex →
truecolor conversion truncates through a float round-trip, which would
silently shift a bespoke hex palette off its spec'd values.

Each theme binds a `lipgloss.NewRenderer` to the stream being rendered, so
degradation is the library's: a non-terminal writer (a pipe, a captured
buffer) resolves to the plain profile — no ANSI by construction — a
terminal resolves to its best supported color profile, and `NO_COLOR`
(non-empty, per the standard) forces plain. lipgloss and termenv already
ship in the binary via the huh forms, so the theme rides existing
dependencies. No theming engine, no config keys.

### D5 — Output layout

Plain sections in the `config --show` house style: `Streak:` line (current +
best), an `Answered (Hit / total)` block with the three windows and the
origin split, a `Concepts:` line, a `Retention:` line, and the zero state on
fresh installs. Exact copy is pinned by tests, not tuned by hand later.

## Flows

```
torec stats
   |
   v
open memory.db read-only (WAL snapshot; no daemon contact)
   |
   v
store.StatsSnapshot():  one pass each over
   answered events  -> streak, windows, origin split
   selections join  -> Hits
   question_concepts-> concepts covered, repos
   resurfacing      -> retention outcomes
   |
   v
theme roles -> plain stdout -> exit 0
```

## Risks / Trade-offs

- [A user copies `memory.db` without its `-wal` companion mid-write] → they
  lose at most the un-checkpointed tail (SQLite checkpoints on clean close;
  the daemon drains and closes gracefully). Acceptable for a local cache;
  noted in MIGRATION.md.
- [The read-only stats connection leaves an empty `-wal`/`-shm` pair behind]
  → unavoidable for any read-only reader of a WAL database (the reader
  opens the shared-memory index). The files carry no data (the `-wal` is
  zero bytes — the main file stays byte-identical, which is what the spec's
  hash scenario pins), are recreated by every connection, and are never
  deleted by the stats path: a concurrent daemon may own them. Stats state
  (rows, events, schema, materialized snapshots) stays absent.
- [Day-boundary semantics surprise someone in another timezone] → local
  midnight, documented in the design and visible in the spec scenario;
  travel-induced streak breaks are honest ones. Day stepping anchors local
  noon so zones whose transition falls at midnight (the spring gap skips
  00:00 itself — Havana, Haiti, Chile) still step exactly one calendar day.
- [A pre-resurfacing store is read by stats before the daemon has run] →
  the retention line degrades to zero instead of failing the view:
  `resurfacing` is the documented non-teardown exception (MIGRATION.md), so
  that store state is supported; the daemon's next `Open()` creates the
  table and the line goes live.
- [Aggregation cost on huge histories] → a few indexed scans over
  answered events; realistic volumes are thousands of rows over years —
  negligible. If it ever matters, the fast-follow is a materialized
  summary, explicitly out of scope.
- [Terminal-default colors vary across terminal palettes and themes] →
  inherent to using the terminal's own ANSI colors: the semantics (green
  good, red miss, faint secondary) carry the meaning, not the exact shade,
  and piped/CI output is plain text regardless.

## Migration Plan

1. Ship: WAL pragma applies on the daemon's next start (and on the first
   `torec stats` run); existing `memory.db` files switch journal mode
   automatically — no data migration, no manual reset, no `ALTER`.
2. Rollback: remove the pragma; SQLite checkpoints the `-wal` on clean
   close and new files default back to rollback journal.

## Open Questions

- Exact section copy — intentionally deferred to implementation with
  test-pinned defaults.
