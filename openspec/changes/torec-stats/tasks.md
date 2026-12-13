# Tasks: torec stats

## 1. Store foundation (WAL + aggregation)

- [x] 1.1 Add the WAL DSN pragma to `Open()` next to the foreign-keys pragma and verify an existing `memory.db` opens and converts without data loss (test opens a pre-WAL DB with legacy rows, reopens, verifies rows survive and journal mode is WAL) — update `internal/cache/MIGRATION.md` with the WAL note (including the copy-without-`-wal` caveat)
- [x] 1.2 Implement the read-only open path used by the CLI (`mode=ro` + `busy_timeout`) and verify it refuses writes while succeeding on reads
- [x] 1.3 Implement `StatsSnapshot()` read-only aggregation per D3 (streak + best over `answered` events by local calendar day, accuracy windows 7d/30d/all-time split by queued-payload `origin`, distinct concepts with Hit/Miss split + distinct repos, retention served/resolved/Hit + exit split) — verify with `cache_test.go` table-driven cases per the spec's metric scenarios, and a concurrency integration test: daemon-store writer mid-transaction + CLI read-only reader succeed simultaneously (WAL proof)

## 2. Presentation

- [x] 2.1 Create `cmd/torec/theme.go` with the named roles (accent/good/miss/muted/header/retention) as lipgloss styles using the terminal's own ANSI colors, and degradation rules (non-TTY or `NO_COLOR` → plain, resolved by the renderer bound to the rendered stream) — verify with model-isolation tests: the role styling under a live color profile, escape-free when piped or `NO_COLOR` set
- [x] 2.2 Implement the `torec stats` command wiring (Cobra command, opens the store read-only, renders the D5 layout: Streak line, Answered block with windows + origin split, Concepts line, Retention line) — verify with `bytes.Buffer` rendering tests pinning section copy and values against seeded stores

## 3. Edge states

- [x] 3.1 Implement and verify the zero state: empty history renders the friendly first-day view and exits 0 (model-isolation + golden file per the repo's golden workflow if the view warrants one)
- [x] 3.2 Verify the read-only guarantee end to end: hash a seeded `memory.db`, run `torec stats`, re-hash — byte-identical (spec's "leaves no trace" scenario)

## 4. End-to-end validation

- [x] 4.1 Headless e2e: start the daemon (integration harness), drive a commit question to an answer, run `torec stats` against the same DB with the daemon still running and mid-pipeline — correct numbers, no lock errors; then stop the daemon and confirm identical output without it
- [x] 4.2 Manual e2e with a scratch `TR_HOME` and real usage: several commits over distinct days (manipulate one answered event's `occurred_at` for a multi-day streak), one skipped, one accepted Bonus Offer — record the rendered view in the change notes for the launch demo
- [x] 4.3 `GLOSSARY.md` gains the Streak entry in this change; extend it if further terms crystallize during implementation; verify the domain-modeling audit passes
- [x] 4.4 Full gate: `go build ./... && go vet ./... && go test ./...` green; changelog entry under Unreleased
