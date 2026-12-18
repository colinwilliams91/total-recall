# Tasks: landing-site

## 1. Site skeleton, deployed end-to-end (the Pages plumbing is the risk — prove it first)

- [ ] 1.1 Create `site/assets/logo` (copied from the design-kit's assets) and `site/assets/style.css` whose first block maps every design-kit color token into a CSS custom property with a comment citing `tokens/tokens.json` as source — verify every later rule consumes only the semantic variables, and a grep of the stylesheet finds raw hex values only inside that mapping block
- [ ] 1.2 Create `site/index.html` with the hero section carrying the README's thesis lines verbatim — verify the quoted lines byte-match the README's text
- [ ] 1.3 Add `.github/workflows/pages.yml` (official `configure-pages` → `upload-pages-artifact` with `path: site/` → `deploy-pages`, `paths` filter on `site/**`, concurrency group, plus `workflow_dispatch` for manual re-runs) — verify against GitHub's current Pages workflow template and that no other directory is published
- [ ] 1.4 Record the one-time enablement step (repo Settings → Pages → Source: GitHub Actions) in the change notes as a maintainer action — verify by performing it (or confirming it is already set) so the first merge deploys

## 2. Content sections from approved copy

- [ ] 2.1 Add the How-it-works section describing the resurfacing loop in the glossary's pinned terms (commit → Commit Question → Feedback → Bonus Question → the stats view), with a **coming soon** chip for Whiteboard Sessions carrying at most one descriptive line — verify the section's terms against GLOSSARY.md and the chip's naming against issue #83
- [ ] 2.2 Add the Demo section: a static preview frame styled from the tokens whose visible lines (quiz header, choice prompt, skip hint, Feedback, bonus offer) byte-match the current ask-view golden files, labeled as a preview — verify each frame line against `cmd/torec/testdata/TestGoldenAsk*.golden`
- [ ] 2.3 Add the Research section with the README's three citations verbatim plus a link to `docs/DATA.md`, and the Install strip (`go install` path plus Homebrew/Scoop pointing at `docs/INSTALL.md`) — verify the quotes byte-match the README and the install commands match the README's setup block
- [ ] 2.4 Add the Privacy section (the no-telemetry stance in approved wording — "your selections never leave your machine — there is nothing to send") and the footer (GPLv3, Liberapay, repository links) — verify no product claim appears that the README or the marketing repo's claims ledger (`total-recall-marketing/CLAIMS.md`) does not state, and no efficacy number appears anywhere

## 3. Demo swap seam for the demos-repo tapes workstream

- [ ] 3.1 Make the preview frame replaceable by exactly one line: a single marked `<img>`/comment seam in the Demo section — verify the change notes state that the tapes workstream swaps this line for the demos repo's hosted GIF (release-asset URL) and that everything else in the section is untouched by the swap

## 4. Closeout gates

- [ ] 4.1 Verify the static contract: the page contains no `<script>` element and no third-party embed beyond the font stylesheet link — verify with a grep of `site/` and a text-render of the page with fonts blocked
- [ ] 4.2 Verify the untouched-surfaces invariant: `git diff main... -- README.md docs/` is empty for this change — verify by running it and reading nothing
- [ ] 4.3 Add the Unreleased changelog entry (site addition, one short paragraph) and, in AGENTS.md conventions, a one-line landing-site pointer (`site/` + Pages workflow, tokens from the design-kit, README and `docs/` are maintainer-curated) — verify both render and the AGENTS line sits with the other conventions
- [ ] 4.4 Full gate and audits: `go build ./... && go vet ./... && go test ./...` green (nothing product-side changed, but the gate is the gate), domain-modeling audit findings resolved on the PR, and the live URL serves the page after merge — verify each
