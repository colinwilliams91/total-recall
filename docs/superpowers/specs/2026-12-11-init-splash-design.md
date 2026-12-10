# Init splash screen — short design (2026-12-11)

## Intent

`torec init` is the user's first contact with the product, and today it opens
cold on a huh form (`runInit()`, cmd/torec/main.go). Give it a branded
first-run landing moment: a retro "BIOS boot" splash — candidate C from the
2026-12-09 art exploration — in the theme of `docs/MEDIA/TOTAL_RECALL_LOGO_04.png`
(retro pixel-art badge, amber/green/cream).

Mockup (68→40 col, verified character-aligned):

```
  *** TOTAL RECALL :: MEMORY SYSTEMS ***
  --------------------------------------
  checking memory db ................ OK
  loading concept registry .......... OK
  recall loop ....................... ARMED
```

(header gains the build version, e.g. `*** TOTAL RECALL v0.4.2 :: MEMORY SYSTEMS ***`)

## Goals

- A brand moment at first start; the "memory systems online" gag fits the
  daemon/recall domain.
- Feels instant: no artificial delays beyond a ~0.3s typewriter header
  reveal; init still blocks on the first huh form immediately after.
- Cross-platform: pure ASCII, no ANSI-color dependence — renders identically
  in Windows conhost, Windows Terminal, and *nix terminals.

## Non-goals

- No splash in `torec serve` or the ask flow (no golden-file churn).
- No config option to disable the splash, no Bubble Tea component for it —
  plain stdout before/around the form takes over.
- Not first-run-only: rerunning init is rare, and detecting "first run" adds
  state for no gain. The boot screen shows on every `torec init`.

## Approaches considered (art)

A pixel wordmark / B ribbon banner / C CRT boot screen / D code-brain emblem /
E minimal inline. C chosen by the product owner: it leans into the product
joke (memory clearing and arming) and the retro mood without needing color,
while A–D alternatives carried more width, color, or alignment risk.

## Approaches considered (wiring)

1. **Static gag splash:** print the art + version at the top of `runInit()`,
   then the existing flow unchanged. Real step feedback stays in the existing
   ✓ lines ("✓ User config saved to …"). Cheapest, zero behavior change.
2. **Boot-log-as-progress (chosen):** merge splash and feedback so the lines
   flip to OK as init's real steps complete (config → autostart → next
   steps). More delightful — the boot gag becomes honest progress reporting —
   and the huh forms' user-input pacing gives the log natural rhythm for free.
   Costs a small step-log writer and refactoring `runInit()`'s output lines;
   chosen for brand fit ("fun fits our brand").

## Decisions

- New file `cmd/torec/splash.go`: a small boot-log writer plus
  `writeSplashHeader(w io.Writer, version string)`. The writer holds the boot
  lines and flips them as `runInit()`'s real steps complete; init's existing ✓
  lines fold into it (one themed output path, no duplicate feedback).
- Rendered at the very top of `runInit()`, before `checkTorecOnPath()` and the
  first huh form.
- Monochrome; no new dependencies.
- **Animation (chosen):** typewriter reveal on the header (~0.3s total), and
  status flips (`....` → `OK`) rewrite their line in place via `\r` +
  overwrite between form exits — no full TUI, no spinner goroutines. All
  pauses go through one injectable pause function that tests set to zero, so
  the suite stays sleep-free.
- Boot lines map to init's real steps: PATH check, conversation-analysis
  choice, AI provider setup (echoes the chosen provider/model), config write,
  daemon autostart, closing `recall loop ....... ARMED` above the existing
  "Next: torec repo." line.

## Testing

- Model-isolation tests in `main_test.go`: boot-log writer into a
  `bytes.Buffer` with the pause function zeroed — assert line sequence,
  PENDING → OK/SKIPPED flips, and provider/model echo.
- Golden files unaffected (ask flow untouched).

## What's left to the builder

- Exact wording of the boot lines (close to the mockup; final copy at
  implementation time).
- Existing "Next: cd into your project and run torec repo." line stays as-is.
