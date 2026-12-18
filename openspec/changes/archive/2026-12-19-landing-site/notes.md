# Notes: landing-site — deployment record (tasks 1.4, 3.1)

## Pages enablement (task 1.4)

The one-time enablement was performed via the GitHub REST API on 2026-12-19,
so no maintainer web step remains:

```
POST /repos/colinwilliams91/total-recall/pages   {"build_type": "workflow"}
```

Response confirmed the site: `build_type: workflow`, source branch `main`,
`html_url: https://colinwilliams91.github.io/total-recall/`, HTTPS enforced.
The first deployment happens when this change merges to main (the workflow
fires on `site/**` changes); verify by loading the URL after merge.

## Demo swap seam (task 3.1)

The Demo section's preview frame is replaceable by exactly one line. The
seam is a marked HTML comment in `site/index.html` directly below the
`.demo-frame` block: when the demos repo (`total-recall-demos`) re-records
its tapes and publishes its hosted GIF, delete the frame block and swap in
the commented `<img class="demo-gif" src="…releases/download/demos-v2/…">`
line. Nothing else in the section changes — the caption can stay.

## Post-merge verification (task 4.4, final leg)

After the implementation PR merges and the Pages workflow deploys:

```
curl -fsSL https://colinwilliams91.github.io/total-recall/ | head
```

should return the page's first bytes (`<!DOCTYPE html>` … the hero). Tick
task 4.4 at that point; until then it stays open with the gate and audit
legs already verified.
