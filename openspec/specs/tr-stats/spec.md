## Purpose

Make the learner's retention record visible: a local, read-only `torec stats` view over the answered-question history (streak, accuracy by window and origin, concepts covered, resurfacing outcomes) that works with or without the daemon, never touches the network, and renders as themed plain stdout using the terminal's own colors.

## Requirements

### Requirement: torec stats reads locally and is daemon-independent
The `torec stats` command SHALL compute all statistics from the local `memory.db` file via a read-only connection, with zero network calls. It SHALL work identically whether the daemon is running or not.

#### Scenario: Daemon is not running
- **WHEN** the user runs `torec stats` with no daemon on localhost:7331
- **THEN** the statistics render normally from the local file — no connection attempt, no daemon-unreachable advisory

#### Scenario: Daemon is running and mid-write
- **WHEN** the user runs `torec stats` while the daemon is answering questions (concurrent write in progress)
- **THEN** the read completes without a locking error — the store's journal mode permits a concurrent reader, and the view may reflect a snapshot a few milliseconds old

#### Scenario: No network access
- **WHEN** `torec stats` runs on a machine with no network connectivity
- **THEN** the output is identical to the connected case — no telemetry, no update checks, no provider calls

### Requirement: Stats are computed read-only, leaving no trace
The `torec stats` command SHALL NOT write to `memory.db` — no scheduler rows, no events, no schema changes — and SHALL leave the database file byte-identical after a run (a read-only WAL reader may create empty 0-byte `-wal`/`-shm` companion files, which carry no data; the `memory.db` content itself is the invariant). Every statistic SHALL be computed on the fly at invocation time; no materialized stats tables or snapshots exist.

#### Scenario: Stats leaves the store byte-identical
- **WHEN** `torec stats` runs against a `memory.db` snapshot and the file is hashed before and after
- **THEN** the store state is unchanged — statistics are pure reads

### Requirement: Streak counts consecutive days with an answered question
The streak SHALL be the number of consecutive calendar days (local time) ending today or yesterday that each contain at least one answered question (an `answered` question event; skipped-only days do not count). The best streak SHALL be the longest such run over all history.

#### Scenario: Active streak
- **WHEN** the user answered at least one question on each of the last 6 consecutive days
- **THEN** the streak displays 6 days

#### Scenario: Skip-only day does not extend the streak
- **WHEN** the user only skipped questions yesterday but answered today
- **THEN** the streak counts only the days with answers — a skipped-only day breaks the run

### Requirement: Accuracy is reported over three fixed windows split by origin
The accuracy SHALL be Hit / answered questions over three labeled windows — last 7 days, last 30 days, all time — split into Commit Questions and Bonus Questions by the question's queued-event origin marker (`resurfaced` vs none). Questions skipped or never answered are not Answered and SHALL NOT count toward accuracy.

#### Scenario: Origin split reflects resurfaced provenance
- **WHEN** the user answered 10 commit questions (8 Hit) and 2 Bonus Questions (1 Hit) in the last 7 days
- **THEN** the 7-day row shows commit questions 8/10 and Bonus Questions 1/2 — the two populations are never blended

### Requirement: Concepts covered aggregates the learner across repositories
The concepts-covered count SHALL be the number of distinct user-scoped concept identities with at least one answered question across all repositories, split by lifetime outcome (Hit at least once / Miss at least once may overlap), plus the number of distinct repositories the answered questions came from. The label is derivative, not a second concept: "concepts covered" names exactly those distinct user-scoped concept identities (Working Surface, ADR 0004) with ≥1 answered question.

#### Scenario: Cross-repo coverage
- **WHEN** the learner answered questions covering concept X in repo A and concept Y in repos A and B
- **THEN** concepts covered shows 2, and the repository count shows 2 — the coverage count follows the Learner (user-grained, per ADR 0004)

### Requirement: Retention outcomes summarize the resurfacing loop
The retention line SHALL report: Bonus Offers served, Bonus Questions resolved, and Hits among them, plus the number of concepts exited as answered-out and as declined-out.

#### Scenario: Retention line matches loop state
- **WHEN** 7 bonus offers were served, 4 resolved (3 Hit), and 1 concept exited declined-out
- **THEN** the retention line reports 7 served, 4 resolved (3 Hit), and the exited split 4 answered-out / 1 declined-out

#### Scenario: Pre-resurfacing store reads zero retention
- **WHEN** `torec stats` runs against a `memory.db` created before the resurfacing table existed (the read-only path never creates schema)
- **THEN** the retention line reports zero served, resolved, and exits, and the rest of the view renders normally — no raw SQL error

### Requirement: Zero State renders a friendly view
When no answered history exists, `torec stats` SHALL render a friendly Zero State (no streak, no accuracy rows, an invitation to make the first commit) rather than zeros, an error, or an empty screen.

#### Scenario: Fresh install
- **WHEN** `torec stats` runs against a `memory.db` with no answered questions
- **THEN** the Zero State renders and the command exits 0

### Requirement: Output renders plain stdout themed with the terminal's own colors
The output SHALL be plain stdout in the `torec config --show` house style (aligned sections, no TUI), styled through named roles (accent, good, miss, muted, header, retention) defined as lipgloss styles in the theme file `cmd/torec/theme.go`, colored with the terminal's own ANSI semantics — never a bespoke palette. Styling SHALL bind to the rendered stream: when the stream is not a TTY or `NO_COLOR` is set (non-empty, per the standard), output SHALL be plain text with no ANSI sequences; a terminal SHALL render its best supported color profile.

#### Scenario: Piped output degrades to plain text
- **WHEN** `torec stats` output is piped to another command
- **THEN** the output contains no ANSI escape sequences and the statistics are unchanged

#### Scenario: NO_COLOR is respected
- **WHEN** the user runs `torec stats` with `NO_COLOR` set in the environment
- **THEN** the output is plain text, identical in content to the piped case
