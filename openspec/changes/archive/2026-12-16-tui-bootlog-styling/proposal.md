# Proposal: TUI boot-log styling — init splash, confirm alignment, repo summary

## Why

`torec init` opened cold on a huh form, and `torec repo`'s install summary was a
mix of `✓`-prefixed prose lines — no brand moment at first contact, and two
commands with two output voices. This is Wave A polish (install & lifecycle,
GTM.md "launch-blocking polish" tier): the installer flow is the product's
first impression, and it now reads as one coherent retro BIOS experience that
matches the pixel-art brand (docs/MEDIA/TOTAL_RECALL_LOGO_04.png).

## What Changes

- **Splash header + boot log on `torec init`** — the splash is a typewriter-revealed
  `*** TOTAL RECALL <version> :: MEMORY SYSTEMS ***` header; the boot log is each real
  init step (PATH check, privacy choice, AI provider, config write, daemon
  autostart) rendering as a boot line the moment it completes, closing on
  `recall loop ... ARMED`. The gag doubles as honest progress reporting; the
  old `✓` feedback lines fold into the boot log.
- **Shared renderer** — `cmd/torec/splash.go` owns `writeSplashHeader` and
  `writeBootStep` (label, animated dot leader, status at a fixed column).
  Sequential-only output, no cursor control — conhost-safe — with reveal
  pauses as package vars tests zero out.
- **Left-aligned confirm buttons** — a shared `confirmField` helper routes
  every huh Confirm (3 in `torec repo`, 2 in `torec init`) through
  `WithButtonAlignment(lipgloss.Left)`; huh's default centering put each
  Yes/No pair at a different column whenever prompt widths differed.
- **Boot-log install summary on `torec repo`** — repo config path, per-hook
  INSTALLED/(chained) lines, hooks dir, daemon pointer, and the post-commit
  install render as boot lines. The `📬` note and `⚠` warnings stay prose.
- **Core stays presentation-free** — `hooks.InstallEnabled` now returns
  structured `HookInstall{Name, Chained}` results instead of printing
  `✓`/`↪` lines itself; the cmd layer renders them ("keep adapters thin").

## Non-goals

- No splash in `torec serve` or the ask flow (golden files untouched).
- No config option to disable or theme the boot log.
- No first-run-only gating — the boot screen shows on every `torec init`.
- No vertical Yes/No stacking — huh's Confirm is always a horizontal row;
  left alignment is the supported fix.
- No animation beyond the light reveals (header typewriter, dot leaders);
  no spinner goroutines, no Bubble Tea component — plain stdout.

## Impact

Developer workflow is unchanged mechanically — same prompts, same defaults,
same files written. The change is entirely presentational, with one internal
API shift (`InstallEnabled` return type) whose two callers were updated in
the same change.
