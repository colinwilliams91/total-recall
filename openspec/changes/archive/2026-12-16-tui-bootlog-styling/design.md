# Design: TUI boot-log styling

Status: implemented on `xx-style-tui-splash` (PR for the splash landed behind
this change). This document absorbs the original design exploration
(`docs/superpowers/specs/2026-12-11-init-splash-design.md`, removed in the
same commit) and folds in the two follow-up styling passes that rode on the
same branch.

## Intent

Give the installer flow a branded first-run landing moment and one output
voice across `torec init` and `torec repo`: a retro "BIOS boot" treatment in
the theme of docs/MEDIA/TOTAL_RECALL_LOGO_04.png (retro pixel-art badge,
amber/green/cream).

## Naming

Two names, one feature, pinned once here: the **splash** is the typewriter
header moment (`writeSplashHeader`) — the landing reveal, and nothing more.
The **boot log** is the step lines that follow (`writeBootStep`) — the
progress output; "boot line" names one of them. The whole experience is the
boot log; phrases like "splash header" name only the header moment. Both
renderers live in `cmd/torec/splash.go` — the file was created for the splash
and grew the step renderer, and the name was kept to avoid churn.

## Boot-log vocabulary

```
  *** TOTAL RECALL dev :: MEMORY SYSTEMS ***      <- typewriter header
  ----------------------------------------        <- rule (widens with version)
  torec on PATH..................... OK          <- step lines: label,
  conversation analysis............. ENABLED         animated dot leader,
  ai provider....................... anthropic / claude-sonnet-4
  user config....................... /home/colin/.tr/config.yaml
  daemon autostart.................. OFF             status at a fixed
  recall loop....................... ARMED           column (36)
```

## Approaches considered (art)

Five candidates were generated and character-verified in the exploration:
A pixel wordmark / B ribbon banner / C CRT boot screen / D code-brain emblem /
E minimal inline. **C chosen by the product owner**: it leans into the
product joke (memory systems clearing and arming) and the retro mood without
needing color, while the alternatives carried more width, color, or alignment
risk.

## Approaches considered (wiring)

1. **Static gag splash** — print the art + version at the top of `runInit()`,
   existing flow unchanged. Cheapest, zero behavior change.
2. **Boot-log-as-progress (chosen)** — the lines flip in as init's real steps
   complete, so the boot gag is honest reporting rather than fiction, and the
   huh forms' user-input pacing gives the log natural rhythm for free. Costs a
   small step-log writer and folding `runInit()`'s `✓` lines into it.

**Animation (chosen):** ~0.3s typewriter header reveal plus per-line dot
leaders that reveal dot by dot as each step completes. All pauses go through
two package vars (`typeDelay`, `dotDelay`) that tests zero out, keeping the
suite sleep-free. In-place status rewriting was evaluated and rejected —
sequential-only printing is conhost-safe with zero cursor control.

## Decisions

- `cmd/torec/splash.go` owns the vocabulary: `writeSplashHeader(w, version)`,
  `writeBootStep(w, label, status)`, and `typeOut`. Plain functions, no
  state, no new dependencies.
- The boot log replaces `runInit`'s and `runInitAutostart`'s `✓`/prose
  feedback lines; the autostart `⚠` advisories stay prose and print after
  their boot line.
- **Confirm alignment:** `cmd/torec/form.go`'s `confirmField` helper routes
  every huh Confirm through `WithButtonAlignment(lipgloss.Left)`. Root cause:
  huh centers the button row inside each field's rendered block, and blocks
  are only as wide as each field's own prompt text — so different description
  lengths meant different button columns.
- **Repo tail:** `runRepo`'s post-form summary renders as boot lines (repo
  config path, per-hook INSTALLED / INSTALLED (chained), hooks dir, `daemon`
  pointer to `torec serve`, post-commit INSTALLED). `hooks.InstallEnabled`
  returns `[]HookInstall{Name, Chained}` instead of printing — presentation
  moves to the cmd layer per the repo's adapters-thin rule; the two callers
  (runRepo, one integration test) were updated in the same change.
- The `📬` post-commit note and all `⚠` warnings intentionally stay prose:
  they are explanations, not status.

## Testing

- Model-isolation tests in `cmd/torec/main_test.go` (splash header content,
  typewriter transparency at zero delay, status-column alignment, long-label
  leader, provider status echo, confirm button column consistency across the
  three real repo prompts — verified to fail against huh's default centering).
- `internal/hooks/install_test.go` covers `InstallEnabled`'s return shape:
  enabled filtering, chained detection, zero-hook case.
- Golden files unaffected (ask flow untouched).

## What's left to the builder

Nothing — implemented. If pacing feels off in real use, the knobs are
`typeDelay` and `dotDelay` at the top of `cmd/torec/splash.go`.
