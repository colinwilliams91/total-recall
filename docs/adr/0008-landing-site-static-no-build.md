# The landing site is a hand-written, no-build, no-JS, dark-only page

GTM Wave C1 calls for "a simple site (or GitHub Pages) carrying the manifesto
thesis", and every launch channel (Show HN, Reddit, MCP directories) needs one
stable URL. The obvious 2026 paths all carry machinery: a static-site
generator, a JavaScript framework, a build pipeline, a `gh-pages` branch, a
light-mode toggle. Each is another thing to install, maintain, and explain at
launch time — and the product is a terminal tool whose visual identity is
already tokenized and framework-independent in the design-kit.

The landing site is a handful of static files served by GitHub Pages from
`site/` on `main`: hand-written HTML, one stylesheet that maps the design-kit
tokens to CSS custom properties, no generator, no build step, no JavaScript,
no analytics, dark-only. The page must render completely with scripting
disabled; the privacy stance it states is also its own behavior.

Decisions folded in:

1. `site/` on `main`, deployed by GitHub's official Pages actions — published
   in the same PR flow as product changes. `/docs` was rejected (the curated
   technical docs live there); a `gh-pages` branch was rejected (splits review,
   adds bookkeeping for one page).
2. One page — no nav machinery, nothing to extract; a second page reverses
   this as a local refactor, not a framework adoption.
3. Dark-only — the identity is a dark terminal; no light mode or
   `prefers-color-scheme` branching to build or maintain.
4. The default GitHub Pages URL — no custom domain at launch; channel links
   stay stable without DNS machinery.
5. Zero analytics — the stated no-telemetry stance is the page's own
   behavior, not just its copy.

Full design, rejected-alternatives detail, and implementation tasks:
[openspec change](../../openspec/changes/archive/2026-12-19-landing-site/design.md).

## Consequences

- The demo GIF the launch kit wants arrives as a one-line image swap when
  the demos repo re-records its tapes; nothing else on the page waits on it.
- A future contributor's "obvious fix" — a generator, a light theme, a build
  step, a second page — is exactly what this ADR exists to stop; reversing
  any of these is a new superseding ADR, per house procedure.
