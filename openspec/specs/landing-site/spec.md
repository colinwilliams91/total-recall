## Purpose

Give the product's launch channels one URL that shows what Total Recall is, the research behind it, and how to install it — a static GitHub Pages page carrying the thesis, the demo, the citations, and the privacy stance.

## Requirements

### Requirement: The site serves the launch story as one static page
The landing site SHALL be a single static page served at the project's GitHub Pages URL, presenting its sections in order: hero (carrying the install strip), How it works, Demo, The research, Privacy, footer. The page SHALL render completely with JavaScript disabled and with no build step executed at deploy time.

#### Scenario: Sections render in order
- **WHEN** a visitor opens the project's GitHub Pages URL
- **THEN** the hero carries the thesis and the install strip, followed by the how-it-works loop, the demo section, the research citations, and the privacy stance, ending with the footer

#### Scenario: No JavaScript required
- **WHEN** the page is rendered with scripting disabled
- **THEN** every section renders identically — no script, build step, or generator runs to produce or complete the page

### Requirement: Styling comes only from the design tokens
The page's stylesheet SHALL map the design-kit token set into CSS custom properties as the single place colors are defined, and every style rule SHALL consume those semantic variables. No style rule SHALL state a raw color value outside that token mapping. Typography SHALL degrade to the monospace fallback chain when webfonts are unavailable.

#### Scenario: Inspecting the stylesheet finds only token-sourced colors
- **WHEN** the stylesheet is inspected
- **THEN** every color resolves through a custom property that names its design-kit token, and no rule carries an ad-hoc hex value

#### Scenario: Fonts are progressive enhancement
- **WHEN** the page renders with webfonts unavailable or blocked
- **THEN** the monospace fallback chain renders every section readably, with no layout loss

### Requirement: Copy comes from approved sources
The page's product claims SHALL carry only approved wording: the hero thesis and research citations SHALL match the root README's lines verbatim, and any other product claim SHALL match the marketing repo's claims ledger. The page SHALL NOT present outcome numbers that no approved source states.

#### Scenario: Research quotes match the README verbatim
- **WHEN** the research section is compared against the README's three citations
- **THEN** the quotes and their source links match the README's wording exactly

#### Scenario: No invented claims
- **WHEN** the page is reviewed against the claims ledger
- **THEN** every product statement is either README-verbatim or ledger-approved, and no efficacy number appears that no source states

### Requirement: The demo section is honest before the demo GIF exists
Until the demos repo (`total-recall-demos`) re-records its tapes and publishes a hosted GIF, the demo section SHALL render a static preview frame styled with the design tokens whose visible lines match the ask TUI's current golden views, labeled as a preview — not presented as recorded footage. When the hosted GIF exists, the section SHALL accept it with a one-line change.

#### Scenario: Preview frame before the tapes
- **WHEN** the demo section renders before the demos repo has re-recorded its tapes and published the hosted GIF
- **THEN** a token-styled static frame shows the quiz flow's current lines, marked as a preview, and nothing on the page claims to be recorded footage

#### Scenario: One-line swap after the tapes
- **WHEN** the demos repo publishes the re-recorded hosted GIF
- **THEN** replacing the preview with the real footage is a one-line change to the page

### Requirement: How-it-works uses the pinned loop vocabulary and marks the roadmap honestly
The how-it-works section SHALL describe the Recall Loop in the glossary's own terms — commit, Commit Question, Feedback, Bonus Question, the stats view — and SHALL mark Whiteboard Sessions as coming soon without describing it as an available feature.

#### Scenario: Loop naming matches the glossary
- **WHEN** the how-it-works section describes the loop
- **THEN** it names the Commit Question, the Feedback, the Bonus Question, resurfacing, and the stats view in their pinned senses, without renaming or blending them

#### Scenario: Coming-soon is not a feature claim
- **WHEN** Whiteboard Sessions appears in the how-it-works section
- **THEN** it carries a coming-soon marking and at most one descriptive line — nothing presents it as shipping

### Requirement: Deployment is additive and untouched surfaces stay untouched
A merge to main that changes the site's directory SHALL redeploy the page automatically via the repository's Pages workflow. The change SHALL NOT modify the root README or the `docs/` tree, and the page SHALL NOT load analytics or any third-party tracking.

#### Scenario: Merge redeploys
- **WHEN** a commit changing the site's files merges to main
- **THEN** the Pages workflow publishes the update, and the URL serves the new content without manual deployment steps

#### Scenario: Curated trees untouched
- **WHEN** this change's files are inspected
- **THEN** the root README and the `docs/` tree contain no modifications from it

#### Scenario: Zero tracking
- **WHEN** the page is loaded
- **THEN** no analytics, telemetry, or third-party tracking script of any kind runs — the stated privacy stance is the page's own behavior
