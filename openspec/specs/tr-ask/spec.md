## Purpose

Surface a single recall question in the interactive terminal after each commit: resolve repo and branch, poll the daemon within the timeout window, render the question with a Thinking animation, capture a keypress, and record the answer or skip scoped to the originating repo and branch.
## Requirements


### Requirement: torec ask exits silently in non-interactive contexts
On startup, `torec ask` SHALL check `term.IsTerminal(int(os.Stdout.Fd()))`. If false (CI/CD, piped output, non-TTY), it SHALL exit 0 immediately with no output.

#### Scenario: Non-TTY context (CI)
- **WHEN** `torec ask` is invoked from a CI pipeline without a TTY
- **THEN** the command exits 0 with no output, no network call, no error


### Requirement: torec ask resolves repo root and branch before sending any request to the daemon
Before polling, `torec ask` SHALL resolve both the current repository root via `hooks.FindRepoRoot()` (which runs `git rev-parse --show-toplevel`) AND the current branch via a new `resolveAskBranch()` helper (which runs `git rev-parse --abbrev-ref HEAD`). The resolved `repo` and `branch` SHALL be sent as query parameters on `GET /recall/next?repo=<...>&branch=<...>` requests. When `FindRepoRoot()` fails (user is not inside a git repo) OR `resolveAskBranch()` returns `""` (detached HEAD), `torec ask` SHALL print an advisory to stderr and exit 0 without sending any HTTP request to the daemon — no "global pool" fallback exists.

#### Scenario: torec ask inside a git repo on a named branch
- **WHEN** `torec ask` is invoked inside `/home/user/myproject` (a git repo) on branch `feature-X`
- **THEN** it sends `GET /recall/next?repo=/home/user/myproject&branch=feature-X`; only questions tagged with that repo AND branch can be dequeued

#### Scenario: torec ask outside a git repo
- **WHEN** `torec ask` is invoked outside any git repository
- **THEN** it prints `[ask] not inside a git repo — skipping this recall window` to stderr and exits 0 without sending any HTTP request (no "global pool" dequeue, no polling)

#### Scenario: torec ask in detached HEAD
- **WHEN** `torec ask` is invoked inside a git repo but `git rev-parse --abbrev-ref HEAD` returns `""` (detached HEAD during rebase, submodule, or CI clone)
- **THEN** it prints `[ask] detached HEAD — no branch context; skipping this recall window` to stderr and exits 0 without sending any HTTP request


### Requirement: torec ask answer and skip POSTs include the resolved repo (branch accepted for symmetry, ID-keyed)
The `POST /recall/answer` endpoint is ID-keyed — the question ID is globally unique across repos and branches, so the `repo` and `branch` query parameters are accepted but do not affect the operation. `torec ask` SHALL include the resolved `repo` on `postAnswer` and `postSkip` POSTs for consistency with the `GET /recall/next` request (the daemon accepts the param symmetrically). The `branch` query parameter MAY be included for symmetry but is not required by the answer endpoint.

#### Scenario: User answers a question
- **WHEN** the user selects a choice on a question that was dequeued for `repo=/path/X` AND `branch=feature-X`
- **THEN** `torec ask` POSTs `{"id":N,"answer_index":K}` to `/recall/answer?repo=/path/X&branch=feature-X&feedback=true` (`branch` included for symmetry only)


### Requirement: torec ask displays a "Thinking." animation while polling
In an interactive TTY, `torec ask` SHALL display a cycling animation: `Thinking.` → `Thinking..` → `Thinking...` → `Thinking.` (reset), advancing one frame every 400ms. The animation SHALL render on a single line.

If no question has arrived and 4 seconds or less remain in the timeout window, `torec ask` SHALL replace the cycling animation with `You're all caught up on your recall questions. Great job 🤖🤖` while continuing to poll.

#### Scenario: Thinking animation cycles while polling an empty queue
- **WHEN** `torec ask` is in the polling state and the queue is empty for the resolved repo AND branch
- **THEN** the animation cycles `Thinking.` → `Thinking..` → `Thinking...` → `Thinking.` on a single line, advancing every 400ms

#### Scenario: Caught-up message replaces animation in final 4 seconds
- **WHEN** 4 seconds or less remain in the timeout window and no question has arrived
- **THEN** the cycling animation is replaced with `You're all caught up on your recall questions. Great job 🤖🤖`


### Requirement: torec ask renders the question and captures a keypress
When `GET /recall/next` returns a question, `torec ask` SHALL clear the animation line and render the question with numbered choices. It SHALL wait for a keypress: any displayed numeric choice selects that answer, `Enter` skips, `q`/`Esc` exits silently. The answer POST SHALL include the `repo` query parameter matching the one used for dequeue (`branch` is included for symmetry, but the answer endpoint is ID-keyed).

#### Scenario: User selects a choice
- **WHEN** the user presses `'2'` with a question displayed
- **THEN** `torec ask` fires `postAnswer(id, answerIndex=1)` with URL `POST /recall/answer?repo=<...>&branch=<...>&feedback=true` and body `{"id":N,"answer_index":1}`


### Requirement: stateFeedback blocks on evaluation and renders "Evaluating..."
After a choice keypress, `torec ask` SHALL transition to `stateFeedback` and render `"Evaluating..."` as a static string. It SHALL block until a `feedbackMsg` is received, then transition to `stateDone` and call `tea.Quit` — unless a Bonus Offer was served for this session, in which case it SHALL instead continue into the Bonus Offer flow (see the bonus requirements below) before reaching `stateDone`.

#### Scenario: Ctrl+C in stateFeedback - clean exit
- **WHEN** the developer presses Ctrl+C while in `stateFeedback`
- **THEN** `torec ask` transitions to `stateDone` and exits; the in-flight HTTP response is discarded

#### Scenario: No Bonus Offer served - session ends after feedback as before
- **WHEN** feedback resolves and no Bonus Offer was served for the session (none due, disabled, or not requested)
- **THEN** `torec ask` transitions to `stateDone` and exits exactly as it does without resurfacing

#### Scenario: Bonus Offer served - session continues after feedback
- **WHEN** feedback resolves and a Bonus Offer was served for the session
- **THEN** `torec ask` continues into the Bonus Offer flow instead of quitting


### Requirement: Post-alt-screen rendering shows verdict and feedback
After the alt-screen closes, `askCmd.RunE` SHALL inspect `am.skipped`, `am.feedbackResult`, and `am.advisory` and print the verdict/feedback/advisory as before. The repo-and-branch-scoping change does not alter this output.

#### Scenario: Verdict and feedback printed after correct answer
- **WHEN** the alt-screen closes after a correct answer with non-empty feedback
- **THEN** `askCmd.RunE` prints the verdict, the `correct_text`, and the feedback prose to stdout

#### Scenario: Skip advisory printed after alt-screen closes
- **WHEN** the user pressed Enter (skip) and the alt-screen closes
- **THEN** `askCmd.RunE` prints `→ Question saved for later.` via `am.skipped`

#### Scenario: Daemon-unreachable advisory printed after alt-screen closes
- **WHEN** the daemon was unreachable and the alt-screen closes
- **THEN** `askCmd.RunE` prints the message stored in `am.advisory`

---


### Requirement: Skip sends postSkip and renders gentle acknowledgement
When the user presses `Enter`, `torec ask` SHALL fire `postSkip(id)` (POST body `{"id":N,"skip":true}` to `/recall/answer?repo=<...>`), transition to `stateDone`, and after the alt-screen closes print `→ Question saved for later.`

#### Scenario: Enter fires postSkip and prints acknowledgement
- **WHEN** the user presses `Enter` with a question displayed
- **THEN** `torec ask` fires `postSkip(id)` (POST body `{"id":N,"skip":true}` to `/recall/answer?repo=<...>`), transitions to `stateDone`, and after the alt-screen closes prints `→ Question saved for later.`


### Requirement: q / Esc - silent exit, no POST
When the user presses `q` or `Esc`, `torec ask` SHALL transition to `stateDone` immediately, make no `POST /recall/answer`, and print nothing. The question remains unclaimed in the queue for its repo and branch.

#### Scenario: q / Esc - silent exit, no POST
- **WHEN** the user presses `q` or `Esc` with a question displayed
- **THEN** `torec ask` transitions to `stateDone` immediately, makes no `POST /recall/answer`, prints nothing, and the question remains unclaimed in the queue for its repo and branch


### Requirement: torec ask shows terminal feedback on timeout and daemon unreachable
If `--timeout N` seconds elapse without a question received, `torec ask` SHALL display the caught-up message during the final 4 seconds, then exit 0 with the message stored in `am.advisory`. If the daemon is not reachable, `torec ask` SHALL store the daemon-unreachable message in `am.advisory` and exit 0.

#### Scenario: Timeout elapsed (no question for the repo and branch)
- **WHEN** 15 seconds pass with an empty queue for the resolved `repo` AND `branch`
- **THEN** `torec ask` shows the caught-up message for the final 4 seconds, exits 0, and prints it via `am.advisory`

#### Scenario: Daemon not running
- **WHEN** `GET /recall/next` returns a connection error
- **THEN** `torec ask` sets `am.advisory` to the daemon-unreachable message, exits 0, and prints it after alt-screen closes


### Requirement: Bonus Offer is presented after the Commit Question resolves
When a Bonus Offer has been served (a due concept returned by the daemon), `torec ask` SHALL present an offer to the user after the Commit Question's feedback renders, clearly framed as a Knowledge-Retention Bonus (not a Commit Question). The offer SHALL accept `y` (accept) and `n` (decline). Pressing `q`/`Esc` at the offer, or session termination of any other kind (Ctrl+C, timeout, closed terminal window), SHALL end the session without recording a decline and without posting anything — the daemon's serve-time defer already stands.

#### Scenario: User accepts with y
- **WHEN** the user presses `y` at the Bonus Offer
- **THEN** the session proceeds to fetch and render the Bonus Question

#### Scenario: User declines with n
- **WHEN** the user presses `n` at the Bonus Offer
- **THEN** the session posts the decline to the daemon, the concept's decline count increments, and the session ends

#### Scenario: Session killed at the offer
- **WHEN** the session terminates while the offer is displayed without an explicit `y` or `n`
- **THEN** nothing is posted, no decline is recorded, and the concept remains eligible after its serve-time defer


### Requirement: The Bonus Question renders and resolves like a Commit Question
After acceptance, `torec ask` SHALL fetch the freshly synthesized Bonus Question and render it with the existing question interaction (numbered choices, Enter to skip, q/Esc silent exit), then render the verdict and feedback through the existing feedback flow. The Bonus Question's selection or skip SHALL be recorded through the same endpoint as Commit Questions.

#### Scenario: Bonus Question answered
- **WHEN** the user selects a choice on the rendered Bonus Question
- **THEN** the selection is recorded via the same POST as Commit Questions, the verdict and feedback render, and afterwards the session ends

#### Scenario: Bonus Question skipped
- **WHEN** the user presses Enter on the Bonus Question
- **THEN** the skip is recorded like any skip, the acknowledgement renders, and afterwards the session ends

#### Scenario: Bonus fetch fails after acceptance
- **WHEN** the user accepts but the Bonus Question cannot be fetched (synthesis or daemon error)
- **THEN** the session ends without rendering a question and without recording a decline — the concept's serve-time defer stands
