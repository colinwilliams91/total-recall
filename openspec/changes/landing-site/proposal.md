# Proposal: landing-site — the project's front door on GitHub Pages

## Why

GTM Wave C1 calls for "a simple site (or GitHub Pages) carrying the manifesto
thesis", and every launch channel (Show HN, Reddit, MCP directories) needs one
URL that shows what the product is, the research behind it, and how to install.
The README is deliberately contributor-curated and GitHub-rendered docs are not
a launch page; the marketing repo (`total-recall-marketing`) carries the item
in its launch kit as
"Landing page (GitHub Pages): thesis, demo, research citations, install,
privacy stance" — unchecked, and gated on nothing but itself. With Wave B
shipped on main (resurfacing + stats), the page's claims are now demonstrable.

## What Changes

- **New static landing site** in `site/` — one page, hand-written HTML/CSS,
  zero build step, zero JavaScript, served at the project's GitHub Pages URL
  (`colinwilliams91.github.io/total-recall/`). Sections, in order: hero (the
  README's approved thesis lines, verbatim), How it works (the resurfacing
  loop — commit → Commit Question → Feedback, with a Bonus Question
  resurfacing later — plus a Whiteboard Sessions **coming soon** chip), Demo
  (a token-styled static quiz frame until the demos repo re-records its
  tapes, then a one-line swap to its hosted GIF), The research (the README's
  three citations verbatim,
  linking to docs/DATA.md), Install (the `go install` path plus
  Homebrew/Scoop pointers to docs/INSTALL.md), Privacy stance (no telemetry —
  selections never leave the machine), and a footer (GPLv3, Liberapay, repo).
- **Design-kit as the single styling source** — colors and semantic roles come
  from the design-kit repo's `tokens/tokens.json`, mapped once into CSS custom
  properties; no ad-hoc hex values, no component styling outside the token
  set. The page is dark-only (Void surface), IBM Plex Mono with monospace
  fallbacks, pixel fonts for tiny decorative labels only.
- **Deployment via a small workflow** — `.github/workflows/pages.yml` using
  GitHub's official Pages actions, publishing `site/` on merge to main; no
  other branches, no build pipeline, no deploy scripts.
- **Curated surfaces stay untouched** — the root README and the `docs/` tree
  are not modified by this change. The README's future demo GIFs are the
  tapes workstream's slot, added by the maintainer by hand.

### Developer workflow impact

None on the product: no Go code, no config, no daemon surface, no hooks. The
only workflow additions are the Pages deployment running on merge to main and
a one-time repo setting (Settings → Pages → Source: GitHub Actions) that the
tasks call out as a manual step. Nothing runs locally; nothing touches the
commit path.

## Capabilities

### New Capabilities

- `landing-site`: the page's observable contract — the section set and its
  approved copy sources, token-sourced styling, the claims discipline (no
  wording outside the approved ledger, no invented outcome numbers), the demo
  slot's placeholder-then-GIF behavior, and the deployment invariants (serves
  from `site/` on merge; README and `docs/` untouched).

### Modified Capabilities

- *(none)* — the site adds a new surface; no existing capability's behavior
  changes. The TUI keeps its existing named-role ANSI theme (`cmd/torec/theme.go`,
  the tr-stats spec's contract) — no brand-palette work here.

## Impact

- **Code**: `site/index.html`, `site/assets/` (logo from the design-kit's
  assets, one stylesheet carrying the token-mapped custom properties),
  `.github/workflows/pages.yml`.
- **APIs**: none — static files; no daemon routes, no MCP surface.
- **Dependencies**: none. Fonts load via a standard stylesheet link with
  full monospace fallback chains; the page remains entirely readable without
  them or without network access to font CDNs.
- **Downstream**: the marketing repo (`total-recall-marketing`) lands its
  launch-kit landing-page checklist item; the queued demos-repo tapes
  workstream later swaps the demo image to the hosted release-asset URL
  (a one-line change); GTM C1's remaining
  items (launch channels, `v1.0.0` tag) reference this URL.

## Non-goals

- **No README or `docs/` edits** — both are maintainer-curated; this change
  adds no lines to either tree.
- **No static-site generator, no JavaScript, no build step** — one page does
  not earn a toolchain; the site must render identically with scripting
  disabled.
- **No custom domain, no light-mode toggle** — the URL stays the default
  GitHub Pages host; the identity is a dark terminal, full stop.
- **No Whiteboard Sessions feature work** — the site marks it coming soon;
  building it is future roadmap (issue #83), not launch scope.
- **No channel content** — Show HN drafts, Reddit plans, and MCP directory
  listings live in the marketing repo's launch kit, not in this change.
- **No content fork of the claims ledger** — page copy cites the README's
  approved lines and the marketing repo's CLAIMS.md wording; it invents
  nothing, including no outcome numbers (their C13 rule, honored).
- **No analytics or tracking of any kind on the page** — the privacy stance
  is practiced, not just stated.
