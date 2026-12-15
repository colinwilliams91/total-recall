# Notes: torec stats — rendered view for the launch demo (task 4.2)

Manual e2e driven headless against a scratch `TR_HOME` with the real
OpenRouter provider (`openai/gpt-4o-mini` — the `deepseek-v4-flash` slug
turned out to be a reasoning model that intermittently returns empty
`content`, breaking synthesis). The daemon's HTTP contract drove the whole
loop the ask TUI would drive, per the `scripts/e2e/adaptive-ab.sh` pattern:

- Four commit questions answered as Hits on four distinct days: three
  backdated (`question_events.occurred_at` moved −3, −2, −1 days, the
  manipulation task 4.2 names) plus one answered today → Streak 4.
- One question skipped on the −1 day: excluded from accuracy (5/5, not 6/6)
  and neutral to the streak (that day still has answers).
- One accepted Bonus Offer: the −3 day's concept (`function_signature`)
  made due by backdating its `next_eligible_after` (the stand-in for
  waiting out the Retention Interval), served via `GET /recall/bonus`
  (serve-time defer + `resurfaced_count`), accepted via
  `POST /recall/bonus/accept` (origin `resurfaced` on the queued payload),
  resolved as a Hit → `answered-out` exit.

## The plain (piped) view

```
📊 Learner stats

Streak: 4 days (best: 4)

Answered (Hit / total):
  Last 7 days:  5/5 (commit 4/4 · bonus 1/1)
  Last 30 days: 5/5 (commit 4/4 · bonus 1/1)
  All time:     5/5 (commit 4/4 · bonus 1/1)

Concepts: 11 covered · 11 hit · 0 missed · 1 repo
Retention: 1 served · 1 resolved (1 hit) · 1 answered-out / 0 declined-out
```

## The TTY view (truecolor roles, escapes annotated)

```
<ESC>[1m<ESC>[38;2;230;165;31m📊 Learner stats<ESC>[0m      ← bold Antique Gold

<ESC>[38;2;37;199;174mStreak:<ESC>[0m <ESC>[38;2;58;209;139m4 days<ESC>[0m
<ESC>[38;2;163;166;142m(best: 4)<ESC>[0m                    ← Electric Teal / Terminal Green / Muted Text

<ESC>[38;2;37;199;174mAnswered (Hit / total):<ESC>[0m
  <ESC>[38;2;37;199;174mLast 7 days: <ESC>[0m <ESC>[38;2;58;209;139m5/5<ESC>[0m
  <ESC>[38;2;163;166;142m(commit 4/4 · bonus 1/1)<ESC>[0m    ← window rows aligned

<ESC>[38;2;37;199;174mConcepts:<ESC>[0m 11 covered · <ESC>[38;2;58;209;139m11 hit<ESC>[0m ·
<ESC>[38;2;214;90;66m0 missed<ESC>[0m · <ESC>[38;2;163;166;142m1 repo<ESC>[0m

<ESC>[38;2;240;45;121mRetention:<ESC>[0m 1 served · 1 resolved (1 hit) ·
<ESC>[38;2;163;166;142m1 answered-out / 0 declined-out<ESC>[0m  ← Neon Magenta label
```

(The raw pty capture also carries the terminal's own `ESC]11;?` /
`ESC[6n` color probe queries from the pty handshake — not emitted by
`torec stats`.)

## Re-theme (review round)

The TTY capture above records the original bespoke truecolor palette
("Antique Gold", "Electric Teal", and peers), retired in a later review
round: the theme now styles through lipgloss using the terminal's own ANSI
semantics — bold header, cyan labels, green Hits, red Misses, magenta
retention accent, faint secondary text. The plain piped view above is
unchanged byte-for-byte; a TTY now renders the terminal's native colors,
degrading through the library to 256/16-color profiles where the terminal
lacks truecolor.

## Daemon-independence

`torec stats` after `kill`-ing the daemon rendered byte-identical output
(verified in the same session; the headless integration test
`TestStatsDaemonUpThenDownIdenticalOutput` pins the same property).
