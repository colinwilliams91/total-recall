# MIGRATION: schema reshape

This change reshapes the `concepts` table into the two-layer identity model
and adds three new tables. The teardown is intentionally destructive and
applies to any `memory.db` created by an earlier build:

- First reshape (prior): dropped `correct_index`, `answer_index`, `answer`,
  `correct`, `delivered_at`, `answered_at`, `queued_at`, `claimed_by`,
  `feedback` as in-row columns, and `choices` as JSON; added `choices`,
  `selections`, and `question_events` tables.
- Second reshape (prior): dropped the free-text correctness-key column
  `correct_answer` and narrowed the `question_type` CHECK constraint to
  `('multiple_choice','multi_select')` (removing `'free_text'`).
- Third reshape (current): two-layer concept identity model. `concepts`
  becomes the repo/branch-scoped sightings table — it gains a `slug` column
  FK'd to the new `concept_registry` table (user-scoped canonical identity;
  `first_seen` minted there). Also added: `concept_aliases` (exact
  alias → target pressure valve) and `question_concepts` (provenance join
  written with each saved question).

The `resurfacing` table (spaced-repetition scheduler) is the exception: it is
a brand-new table only — no existing table is reshaped — so its
`CREATE TABLE IF NOT EXISTS` migrates cleanly against any prior `memory.db`.
No manual reset is required for that addition.

One read-only edge rides on that exception: `torec stats` never creates
schema, so a run against a pre-resurfacing `memory.db` — before the daemon's
first `Open()` has created the table — reads the retention line as zero
instead of erroring; the rest of the view renders normally.

There is no incremental migration path. A stale `concepts` table that still
carries the prose-only shape (no `slug` column) must be torn down: the new
build's sightings inserts reference `concepts.slug`, which cannot exist in
the stale table, so every pipeline save to an existing DB fails loudly. In
general, `cache.Open()`'s `CREATE TABLE IF NOT EXISTS` is a no-op against an
existing table — stale schema + `IF NOT EXISTS` = silent half-migration.

Before running the new build for the first time, delete the data file:

```
rm ~/.tr/memory.db   # or wherever TR_HOME points
```

`cache.Open()` runs `CREATE TABLE IF NOT EXISTS` for the new schema
(`concept_registry`, `concepts` reshaped, `concept_aliases`, `questions`
reshaped, `choices`, `question_events`, `selections`, `question_concepts`).
On an existing `memory.db` with the prior schema, the `CREATE TABLE IF NOT
EXISTS concepts` is a no-op (the prior table already exists), the new
tables are created but unlinkable, and the application will misbehave.
Hence the teardown requirement.

## Non-teardown: WAL journal mode

`cache.Open()`'s DSN now includes `_pragma=journal_mode(WAL)` alongside the
foreign-keys pragma. WAL is the one store-level change that converts an
existing `memory.db` automatically: the mode is persisted in the DB file
header on first open of the new build, so prior databases switch on their
next open — no data migration, no manual reset, no `ALTER`, and no teardown.

Two caveats worth knowing:

- **Copy-without-`-wal`**: a `memory.db` copied mid-write without its `-wal`
  companion loses the un-checkpointed tail (SQLite checkpoints on clean
  close; the daemon drains and closes gracefully on `torec stop`). For a
  local cache this is acceptable — copy the `-wal` file alongside the main
  file, or copy while the daemon is stopped.
- **Rollback**: removing the pragma is enough — SQLite checkpoints the `-wal`
  on clean close, and new files default back to the rollback journal.

## Non-teardown: AUTOINCREMENT dropped from integer keys

Every `INTEGER PRIMARY KEY AUTOINCREMENT` lost its keyword (rowid allocation
is already unique and self-assigning; the keyword only costs a
`sqlite_sequence` write per insert). This is the one schema edit that is NOT
a teardown: `CREATE TABLE IF NOT EXISTS` leaves an existing table's
declaration untouched, so an older database keeps its sequence-backed ids and
behaves exactly as before, while a freshly created one skips the bookkeeping.
Nothing in the store depends on the difference — no row of these tables is
ever deleted, and id-based ordering (`selections` hydration) only needs
insert order, which plain rowid allocation still provides.
