# AGENTS.md

## Build & Verify

| Task | Command |
|------|---------|
| Build | `make build` → `bin/torec(.exe)` |
| Quick rebuild (Windows) | `.\scripts\rebuild.ps1` → `go install ./cmd/torec` to `$GOBIN`, also runs `go vet` |
| Test | `go test ./...` |
| Single test | `go test -run TestName ./path/to/pkg/...` |
| Lint | `golangci-lint run` (must be installed separately; repo config in `.golangci.yml` — errcheck excludes idiomatic resource-teardown patterns (`database/sql` Close/Rollback, read-only file/body closes, debug prints to writers) per issue #67, and skips `_test.go`; strict elsewhere, including unchecked production writes) |
| Tidy deps | `go mod tidy` |

Run order: `go build ./... && go vet ./... && go test ./...`

## Architecture

- **Entrypoint**: `cmd/torec/main.go` (Cobra CLI)
- **Provider factory**: `cmd/torec/wire.go` — lives in cmd layer intentionally to avoid import cycles between `internal/ai` and its adapter sub-packages
- **Daemon**: `torec serve` binds `localhost:7331`; Git hooks are thin HTTP clients that POST to it. Lifecycle: pidfile at `<data-dir>/daemon.pid`, graceful stop via `torec stop` (SIGTERM / `taskkill /PID` best-effort on Windows)
- **Config**: `~/.tr/config.yaml` (user) deep-merged with `.tr.yaml` (repo). `privacy.*` and `ai.*` keys in `.tr.yaml` are silently discarded — those are user-level only. `TR_HOME` env var overrides the data directory (default `~/.tr`) for test/CI isolation
- **Cache**: SQLite at `~/.tr/memory.db` via `modernc.org/sqlite` (pure Go, no CGo) — tables: `concept_registry`, `concepts`, `concept_aliases`, `questions`, `choices`, `selections`, `question_events`, `question_concepts`. Two-layer concept identity: `concept_registry` is user-scoped (one canonical slug per concept, global across repos/branches; aliases are an exact alias → target pressure valve), while `concepts` sightings and all question tables stay scoped per-repo AND per-branch (no global pool; empty `repo`/`branch` refused at the store layer — a scope-failed write never mints a registry identity). `question_concepts` is the provenance join written in the same transaction as each saved question. Integer primary keys are plain `INTEGER PRIMARY KEY` rowid aliases — never `AUTOINCREMENT` (the keyword only buys a `sqlite_sequence` write to guard against id reuse after a delete, and nothing deletes these rows). **Schema migrations are manual**: `Open()` uses `CREATE TABLE IF NOT EXISTS` (no `ALTER TABLE` path); after a schema-changing build, delete `~/.tr/memory.db` (or `$TR_HOME/memory.db`) before starting the daemon — stale schema + `IF NOT EXISTS` = silent half-migration.
- **MCP server**: mounted at `/mcp/` inside the daemon
- **Install & layer model**: six independent layers (binary / user config / user cache / repo config / git hooks / daemon autostart entry) with a small set of explicit leak points. Rebuilding the binary does NOT update installed hook files — re-run `torec repo` for that — nor the autostart entry's baked binary path — re-run `torec init` for that. See [DOCS/ARCHITECTURE/INSTALL_LAYERS.md](DOCS/ARCHITECTURE/INSTALL_LAYERS.md) for the full model, canonical new-user install flow, and the testing simulation rules (scratch must be its own repo; re-`torec repo` after hook-body changes)

### Key packages

| Package | Role |
|---------|------|
| `internal/engine` | HTTP server, hook routes, async pipeline orchestration |
| `internal/ai` | Provider interface + adapters (`anthropic/`, `openai/`) |
| `internal/config` | Two-tier config load, merge, validation |
| `internal/pipeline` | Concept extraction from staged diffs |
| `internal/recall` | Question synthesis from cached concepts |
| `internal/recall/difficulty` | Difficulty resolution: `Resolver` interface with `Static`, `Adaptive`, and `Performance` implementations returning `Resolution` (difficulty + focus concepts + fired signals). A configured `difficulty: adaptive` chains `Performance` (learner tier + weakness focus over windowed answered history) on top of the heuristic resolver; the first-match heuristic table lives in `internal/recall/difficulty/adaptive.go`, the learner composition in `performance.go` |
| `internal/cache` | SQLite concept store |
| `internal/hooks` | Hook installation, script generation, HTTP dispatch |
| `internal/presentation` | Dispatcher interface + terminal adapter |
| `internal/mcp` | MCP tool/resource/prompt registration |

## Conventions

- **Domain model**: the ubiquitous-language glossary is `GLOSSARY.md` at the repo root — vocabulary only, no implementation details; maintained by the repo-local `/total-recall-domain-modeling` skill (`.opencode/skills/total-recall-domain-modeling/`, adapted from the upstream `domain-modeling` skill for this repo's conventions; renamed to coexist with the global install)
- **ADRs**: live in `docs/adr/` under `NNNN-slug.md`; the three qualification tests, house format, OpenSpec ownership split (specs = behavior, change design = full design, ADR = the decision/bet), and append-only rules are defined in [docs/adr/README.md](docs/adr/README.md). A blocking CI gate (`.github/workflows/domain-modeling.yml`) runs the skill over PR diffs and fails the job on domain-modeling findings or audit failure; the developer must resolve findings before merge (require the `domain-modeling` job in the `main` branch-protection rules to enforce at the merge queue). A maintainer who judges remaining findings acceptable may apply the `domain-modeling-waived` PR label — the audit still posts every finding, but the gate degrades to a warning; record the acceptance rationale on the PR and use sparingly
- **No CGo**: SQLite is `modernc.org/sqlite`. Do not introduce `mattn/go-sqlite3` or any CGo dependency
- **Conventional commits**
- **Prompt assets** live under `assets/prompts/` — loaded by the `assets` package at Engine init via `//go:embed` with a runtime override at `<data-dir>/prompts/<name>.md` (`$TR_HOME` when set, else `~/.tr`; edit markdown + restart daemon to tune; no recompile). The shipped asset is the question-generation policy; `torec asset show|reset|sync` (no-arg forms target that sole asset) and the `prompt assets:` section of `torec config show` make overrides observable; stale overrides warn at daemon startup (`prompt-asset.drift-warning-days`, default 90)
- **OpenSpec**: repo uses spec-driven development. Specs: `openspec/specs/`. Changes: `openspec/changes/`. Config: `openspec/config.yaml`
- **Go-to-market plan**: the launch milestone, Waves A–C (install & lifecycle / retention loop / launch assets), branch model (`10-opsx-*`), and definition of market-ready live in [GTM.md](GTM.md) at the repo root — consult it before starting workstreams; individual openspec changes hang off its workstreams
- **Landing site**: `site/` is the GitHub Pages landing page — deployed by `.github/workflows/pages.yml` on merge to main (Pages source: GitHub Actions). Styling maps the design-kit repo's `tokens/tokens.json` into the stylesheet's single custom-properties block; no ad-hoc colors anywhere else on the page. The demo slot's demo-swap seam is the marked comment in `site/index.html` (the demos-repo tapes workstream owns the swap). The root `README.md` and the `docs/` tree are maintainer-curated: changes there are made by the maintainer by hand, not through OpenSpec changes
- **Hooks**: shell scripts in `hooks/` come in `.sh` + `.bat` pairs. The managed installer writes to `.git/hooks/` at `torec repo` time
- **Keep adapters thin**: Core Go Engine is authoritative; hooks, MCP, and presentation are thin clients
- **Don't include** return types or examples in docstrings/comments because it can drift on implementation changes. The code should be self-documenting to an extent. Docstrings should focus on the "why" and "what" rather than the "how".

## Testing

### Framework

All automated tests are Go-native, collocated in `cmd/torec/*_test.go`. No external test runners or Node.js dependencies. The test suite uses three strategies from the Bubble Tea testing model:

| Strategy | What it tests | Key tools |
|----------|--------------|-----------|
| **Model isolation** | State transitions, pure logic, data layer | Direct `Update(msg)` / `View()` calls, `bytes.Buffer` for IO |
| **Headless integration** | Daemon HTTP lifecycle, endpoints | `tea.NewProgram` with `WithInput`/`WithOutput`, `net.Listen` + `engine.Serve()` |
| **Golden file** | Visual regression of TUI views | `testdata/*.golden` compared byte-for-byte |

### Test files

| File | Strategy | Covers |
|------|----------|--------|
| `config_test.go` | Model isolation | Config defaults, merge logic, API key resolution, Show output, auto-create |
| `cache_test.go` | Model isolation | SQLite store: concepts, questions, queue depth, claim/answer |
| `provider_test.go` | Model isolation | `newProvider()` factory routing (anthropic, openai fallback, custom) |
| `ask_test.go` | Model isolation | `askModel` state machine: thinking, question, done, key press, ctrl+c, skip |
| `main_test.go` | Model isolation | Post-commit hook script generation (sentinel, shebang, escaping) |
| `integration_test.go` | Headless integration | Daemon health, hooks (all 3 types), recall next/answer, MCP endpoint |
| `golden_test.go` | Golden file | `askModel.View()` snapshots (thinking, caught-up, question, done) |
| `helpers_test.go` | Shared helper | `captureStderr()` for stderr assertion tests |

### Manual e2e

Two manual tools live under `scripts/e2e/` (see `scripts/e2e/README.md`):
`manual-init.ps1` covers `torec init` TUI flow (huh forms require a real TTY; accessible mode has a `bufio.Scanner` buffering bug), and `adaptive-ab.sh` / `adaptive-ab.ps1` drive the daemon's hook HTTP contract headless as an adaptive-difficulty A/B exploration tool (scratch data dir, real AI provider).

### When adding or extending features

Follow these steps to maintain test coverage:

1. **New Bubble Tea model or state machine** → Add model isolation tests in the relevant `*_test.go` file. Call `Update(msg)` directly, type-assert the result, assert on state/fields. See `ask_test.go` for the pattern.

2. **New HTTP endpoint on the daemon** → Add a headless integration test in `integration_test.go`. Use `startTestDaemon(t)` to spin up the server on a random port, then `mustGET`/`mustPOST` helpers. Seed data via the `*cache.Store` returned by `startTestDaemon`.

3. **New config field or merge rule** → Add a test in `config_test.go`. Call `config.DefaultUserConfig()`, `config.Merge()`, or `config.Show()` with a `bytes.Buffer` and assert on the output.

4. **New cache operation** → Add a test in `cache_test.go`. Use `setupCache(t)` which redirects `~/.tr` to a temp dir via `t.Setenv("HOME", ...)`.

5. **New AI provider** → Add a case to `TestNewProviderRoutesOpenAIFallback` (or `TestNewProviderRoutesAnthropic` if it uses the Anthropic adapter) in `provider_test.go`.

6. **New TUI view or visual change** → Add a golden file test in `golden_test.go`. Run `$env:UPDATE_GOLDEN=1; go test -run TestGolden... ./cmd/torec/...` to generate the snapshot, then re-run without the flag to verify.

7. **New hook script content** → Add a test in `main_test.go` asserting on `buildPostCommitHookScript()` output.

### Golden file workflow

```powershell
# Generate or update golden files
$env:UPDATE_GOLDEN=1; go test -run TestGolden ./cmd/torec/...

# Verify (normal CI run)
go test -run TestGolden ./cmd/torec/...
```

Golden files live in `cmd/torec/testdata/*.golden` and are marked `-text` in `.gitattributes` to prevent CRLF corruption on Windows.

### Key patterns

- **Env isolation**: Use `t.Setenv("HOME", t.TempDir())` and `t.Setenv("USERPROFILE", t.TempDir())` for tests that touch `~/.tr/`
- **Stderr capture**: Use `captureStderr(&buf)` from `helpers_test.go` — call `restore()` before reading the buffer
- **Daemon lifecycle**: `startTestDaemon(t)` returns `(*engine.Server, *cache.Store, baseURL)` — cleanup is automatic via `t.Cleanup`
- **Keyboard simulation**: Use `tea.KeyMsg(tea.Key{Type: tea.KeyRunes, Runes: []rune{'1'}})` for character keys, `tea.KeyMsg(tea.Key{Type: tea.KeyCtrlC})` for Ctrl+C, `tea.KeyMsg(tea.Key{Type: tea.KeyEnter})` for Enter
