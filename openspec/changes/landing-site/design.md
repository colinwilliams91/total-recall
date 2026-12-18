# Design: landing-site

## Context

See proposal.md — Why. The facts that shape this design:

- The design-kit repo (`total-recall-design-kit`) is the styling authority:
  `tokens/tokens.json` is framework-independent and canonical; its AGENTS.md
  forbids one-off hex values and ad-hoc component styles. The landing site is
  a *brand surface*, so it consumes the kit directly. The TUI is deliberately
  out of scope: it keeps its existing named-role ANSI theme
  (`cmd/torec/theme.go`, the tr-stats spec's contract) — this change does no
  TUI styling; if the TUI later adopts the kit's tokens, that is a separate
  change through LipGloss's own theming.
- The root README and the `docs/` tree are maintainer-curated; this change
  adds no lines to either.
- Copy authority is already settled: the README's own lines (thesis, the three
  research citations) are maintainer-approved verbatim sources, and the
  marketing repo (`total-recall-marketing`) governs any product claim through
  its claims ledger (`CLAIMS.md` — C13 forbids invented outcome numbers). The
  Whiteboard Sessions roadmap item is named
  in issue #83 ("Whiteboard Sessions" — architectural defense quizzes) and is
  marked coming soon, not described as shipped.
- The demo GIFs belong to the demos repo (`total-recall-demos`), whose vhs
  tapes are stale; re-recording them is a queued, separate workstream (GTM.md
  Wave C1's first item). The Demo section must therefore be complete and
  honest *today* — no fake product footage — while accepting the real GIF
  later as a one-line change.
- Launch-surface vocabulary — "landing site", "front door", "launch channel"
  — is GTM-owned marketing language (GTM.md), deliberately not pinned in
  GLOSSARY.md: the glossary is the product's domain language, and these
  words describe a launch asset, not a domain concept.
- GitHub Pages offers: branch root, branch `/docs` folder, or GitHub Actions
  publishing an arbitrary directory. `docs/` is occupied by curated technical
  docs; the repo root is the whole product.

## Goals / Non-Goals

**Goals:**

- One static page that a launch-channel visitor can read top-to-bottom in
  under a minute: thesis → how it works → demo → research → install → privacy.
- Styling that cannot drift from the design tokens: one mapping of
  `tokens/tokens.json` into CSS custom properties, nothing hand-picked.
- Deployment with zero ongoing machinery: merge to main → Pages serves it.

**Non-Goals** (beyond the proposal's): no theming layer or CSS framework; no
font self-hosting pipeline; no sitemap/SEO tooling; no second page.

## Decisions

### D1 — Site home: `site/` on `main`, deployed by GitHub's official Pages actions

A new top-level `site/` directory holds the page; `.github/workflows/pages.yml`
runs `actions/configure-pages` → `actions/upload-pages-artifact` (path:
`site/`) → `actions/deploy-pages` on merge to main, with a `paths` filter on
`site/` and a concurrency group so overlapping deploys queue instead of
clobbering. The URL is the default Pages host:
`https://colinwilliams91.github.io/total-recall/`.

*Alternatives:* the `/docs` folder mechanism — rejected: `docs/` holds the
curated technical docs, and the branch-folder option would publish that whole
tree; a `gh-pages` branch — rejected: splits site review out of product PRs
and adds branch bookkeeping for one page; hosting in the marketing repo —
rejected by the maintainer: the page is the product's front door and stays in
the product repo, with the marketing repo remaining the copy/claims authority
the page cites.

### D2 — Hand-written static HTML/CSS: no generator, no build, no JavaScript

One `index.html`, one stylesheet, a copied logo asset. No toolchain to
install, no lockfile, nothing to rot before or after launch. The page renders
identically with scripting disabled and with font CDNs unreachable. The
stack bet this carries — no generator, no JavaScript, dark-only, one page,
fixed URL — is recorded as
[docs/adr/0008-landing-site-static-no-build.md](../../docs/adr/0008-landing-site-static-no-build.md).

*Alternatives:* a static-site generator (Hugo/Astro) — rejected: templating
for a single page is a toolchain guarding four sections; everything-inline
single file — rejected: cramped for this many sections and hostile to the
token mapping. *Trade-off accepted:* nav/footer chrome is copy-paste — at one
page there is no repetition to extract.

### D3 — Tokens map once into CSS custom properties

The stylesheet's custom-properties block is the single place colors exist on
the site: each variable cites the design-kit token it mirrors (`--void:
#071311` ← `tokens.json color.foundation.void`, and so on for parchment,
antique gold, electric teal, terminal green, neon magenta, muted text,
circuit gray, and the surfaces). Every rule consumes the semantic variables;
no rule states a hex value. The kit's own rule — "if a color changes, update
the token and Go mapping together" — extends naturally: the site's CSS mapping
joins that same review chain. Typography per the kit: IBM Plex Mono via a
standard stylesheet link with the kit's full monospace fallback chain; Press
Start 2P only for tiny decorative labels. Dark-only; no light mode to build,
no `prefers-color-scheme` branching to maintain.

### D4 — Copy discipline: verbatim sources, pinned vocabulary, honest demo

- Hero and Research: the README's thesis lines and the three citations
  (Stack Overflow 2025, Shen & Tamkin, Anthropic) verbatim, linking to
  `docs/DATA.md` for depth — maintainer-approved wording, cited not forked.
- How it works: the resurfacing loop described in the glossary's own terms —
  commit, Commit Question, Feedback, Bonus Question, the stats view —
  with a **coming soon** chip for Whiteboard Sessions (the issue-#83 name),
  one line, no feature claims.
- Privacy: the no-telemetry stance in the stats proposal's own words
  ("your selections never leave your machine — there is nothing to send"),
  and the page practices it: no analytics, no fonts beyond the one stylesheet
  link, no third-party scripts.
- Demo slot: a static, token-styled quiz frame whose visible lines match the
  ask TUI's golden views (header, prompt, skip hint, Feedback, bonus offer);
  it is decoration in the brand's aesthetic, explicitly a preview. When the
  demos repo re-records its tapes, one line swaps the frame for its hosted
  GIF (release-asset URL, the same convention the README will use).

### D5 — Deployment is additive and reversible

The workflow only publishes `site/`; it never touches README, `docs/`, or any
Go artifact. First enablement is a one-time manual step (repo Settings →
Pages → Source: GitHub Actions) recorded as a task, after which every merge
that changes `site/` redeploys automatically. Rollback is `git revert` of a
site commit — nothing else consumes the page.

## Flows

```
merge to main (site/ changed)
   -> pages.yml: configure-pages -> upload-pages-artifact(site/) -> deploy-pages
   -> https://colinwilliams91.github.io/total-recall/ serves the new bytes

visitor (no JS, any font state)
   -> single HTML pass: hero -> how it works (+ coming-soon chip) -> demo
      frame -> research -> install -> privacy -> footer
```

## Risks / Trade-offs

- [Design-kit tokens change and the site drifts] → the CSS
  custom-properties block cites its token source in a header comment; token
  changes go through the kit's own "update the mapping together" rule, and
  the site mapping is listed in that chain.
- [Pages not yet enabled on first deploy] → the workflow runs and its deploy
  step surfaces the misconfiguration in Actions; the tasks call out the
  one-time Settings step before the first verification.
- [The static demo frame drifts from the real TUI] → its lines are pinned to
  the ask-view golden files today, and the demos-repo tapes workstream
  replaces the frame entirely; until then the frame is labeled a preview, so
  no honest viewer takes it as footage.
- [Launch copy drifts from the claims ledger] → the spec pins the copy
  sources (README verbatim, CLAIMS.md wording, C13's no-invented-numbers
  rule); the domain-modeling audit re-checks vocabulary on every PR.
- [Copy-paste chrome in one page] → accepted (D2); extraction is a local
  refactor if a second page ever justifies it.

## Migration Plan

1. Merge the change; the workflow appears but the first deploy needs the
   one-time Settings → Pages → GitHub Actions enablement (a task, not code).
2. Verify the URL serves the page; the demos-repo tapes workstream later
   swaps the demo image in a one-line follow-up.
3. Rollback: revert the offending site commit, or disable Pages — the site
   is purely additive; no product surface consumes it.
