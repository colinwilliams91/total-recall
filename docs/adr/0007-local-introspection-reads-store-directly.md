# Local introspection reads the store directly; the store must permit concurrent readers

The repo's stated convention is that hooks, MCP, and presentation are thin
daemon clients — the Core Go Engine is authoritative and everything else
talks to it over HTTP. `torec stats` breaks that convention deliberately: it
opens `memory.db` in-process and reads it with no daemon contact at all.
The pressure that shaped this: the #56 principle says user-facing
introspection must work with the daemon down, and the stats view is the
purest introspection surface yet — a demo centerpiece that must never fail
because the daemon is mid-pipeline, and must never be able to corrupt or
stall the daemon's writer.

Decision: **the CLI's local introspection (stats today, any future
read-only view) opens the store directly through a read-only connection,
and the store format must permit a concurrent reader.** A daemon HTTP
endpoint was the obvious alternative and was rejected: it adds route +
handler + client + error-path code and recreates the exact #56 failure
mode — the view dies whenever the daemon does. The alternative on the
store side was reading without WAL and accepting stalls during daemon
writes; rejected as the opposite of the goal. The hard-to-reverse part is
the store format: WAL persists in every installed `memory.db` file header
after first enable, and the spec pins the daemon-independent read-only
contract as user-visible behavior — both walk back only with release
churn.

Decisions folded in: (1) WAL journal mode at `Open()` — one additive DSN
pragma next to the existing foreign-keys pragma, so existing files convert
on their next open with no data migration and readers work concurrently
with the daemon's single writer (the exactly-once dequeue semantics ride
`SetMaxOpenConns(1)`, not the journal mode, and are untouched); (2) the
read-only connection is a `file:` URI with `mode=ro` plus a generous
`busy_timeout` as belt-and-braces — write attempts fail at the connection
level, so the stats path can never mutate the store even by accident; (3)
a missing store file reports as not-exist so the CLI renders the zero
state instead of an error — a fresh install is a valid stats state, not a
failure.

Full design, rejected-alternatives detail, and the read-only invariant:
[openspec change](../../openspec/changes/archive/2026-12-16-torec-stats/design.md).

## Consequences

- WAL readers create empty 0-byte `-wal`/`-shm` companions; the invariant
  the spec pins is the `memory.db` bytes, not companion files. Copying
  `memory.db` without its `-wal` mid-write loses at most the
  un-checkpointed tail — noted in `internal/cache/MIGRATION.md`.
- Rollback is cheap on the code side (remove the pragma; SQLite
  checkpoints the `-wal` on clean close) but the already-converted file
  headers stay WAL until individually converted back — treat WAL as the
  standing store format, not a toggle.
- Any future feature that wants a daemon-mediated read (MCP tools, remote
  surfaces) is unaffected: this decision is scoped to same-machine CLI
  introspection, which is precisely where the daemon-dependency hurt.
