# Total Recall

A git-integrated memory system: it extracts concepts from your coding work, stores them, and resurfaces them as questions so you have to answer to remember.

## Language

### Content

**Concept**:
A piece of knowledge extracted from the user's changes; the unit that Total Recall stores and expects to resurface.

**Question**:
A synthesized prompt testing the user's recall of a Concept. Choice-based; true/false is expressed as a two-choice question, not a separate type.

**Question Synthesis**:
The engine stage that turns cached Concepts into a queued Question for one synthesis call. A stage inside the Recall Loop, never its name.

**Quiz**:
The user-facing word for a Question: what the user "gets" on a git event. One quiz is one Question — the word adds no separate structure or state.
_Avoid_: treating quiz and Question as different things; "quiz" for engine-side state

**Choice**:
One option of a Question.

**Answer Key**:
The engine's designation of which Choice(s) are correct for a Question. The key always lives on the Choice rows, never as free text on the Question.
_Avoid_: "answer" outside of "Answer Key" phrasing

**Recall Loop**:
The user-facing umbrella for the full cycle: work produces Concepts, Concepts resurface as Questions, and outcomes feed the next round. The boot log's `ARMED` marks the loop configured — never a running daemon; engine language stays stage-specific (Question synthesis, Resurfacing).
_Avoid_: resurfacing loop, Question synthesis (as names for the umbrella)

**Whiteboard Sessions**:
Roadmap vocabulary (issue #83): a planned kind of Quiz about defending architectural reasoning. Not shipped, and its Question shape is not yet designed — this entry is rewritten when the design resolves.

### Difficulty

**Difficulty Level**:
The concrete easy/intermediate/hard value a resolution produces for one synthesis call.
_Avoid_: "tier" as a synonym for the level itself

**Resolution**:
One resolver call's outcome: the Difficulty Level, optional Focus Concepts, and the fired signals carried to the queued-event audit payload.

**Tier**:
A one-level movement of the Difficulty Level driven by learner evidence — escalate or de-escalate, never a fourth value. The `learner-tier` signal marks that the level actually moved: a rule engagement held at a cap (`hard` escalated, `easy` de-escalated) is not a movement and does not signal.

**Baseline**:
The commit-signal resolution (Difficulty Level plus fired signals) the Performance resolver starts from; learner evidence only modulates it. The commit-shape heuristics produce the commit-signal baseline — "shape" names the per-commit input, "signal" names what fired on it.

**Focus Concept**:
A demonstrated-weakness concept the resolver ranks to lead the synthesis feed for one synthesis call. Biasing reorders existing feed rows and never invents content; a Focus Concept absent from the current feed is dropped.

**Working Surface**:
The repo+branch pair a synthesis is scoped to. Sightings and Questions scope to it, and the difficulty tier window reads it; weakness tallies key on user-scoped concept identity and may span surfaces (ADR 0004).
_Avoid_: "surface" without the working- qualifier when scoping matters

### User interaction

**Learner**:
The user as seen through recorded Question outcomes — the evidence base the performance resolver reads. Not a persona: the recorded answered history is the Learner.

**Miss**:
The incorrect outcome of an Answered Question, tallied per linked concept through the provenance join. Misses drive Focus Concept ranking.

**Accuracy**:
The Hit/answered ratio over a window of Answered Questions — a derivative of the Hit and Answered counts, never a separately recorded metric. The stats view renders it as the "Answered (Hit / total)" block, split by Commit Question and Bonus Question origin.

**Hit**:
The correct outcome of an Answered Question, tallied per linked concept through the provenance join.

**Streak**:
A run of consecutive local-calendar days, ending today or yesterday, each containing at least one Answered Question; a skipped-only day breaks the run. The best Streak is the longest such run over all history.

**Covered**:
A concept with at least one Answered Question for the Learner, counted across Working Surfaces (ADR 0004) — the stats view's covered count names distinct concepts in this state. Hit and Miss flags may overlap: a Covered concept can carry both.

**Zero State**:
The stats view's rendering when no Answered Question exists yet — an invitation to make the first commit, never zeros or an error. Not the Cold Start regime: that names the resolver's no-history regime, not a view state.
_Avoid_: empty state, first-day view (for the stats view)

**Selection**:
One user pick: the (Question, Choice) pair recorded when a user answers. A multi-select Question yields multiple Selections; skipping yields none.
_Avoid_: answer, submission (for completed picks)

**Select**:
The user-side verb: the user selects. All user-facing language uses select/selected.
_Avoid_: answer, submit (user-facing phrasing)

**Feedback**:
The ask session's response to an Answered Question — the evaluation (Hit or Miss) with the question's explanation, rendered before the session moves on.

### Delivery

**Delivery Surface**:
The transport that delivers Questions to the user — the terminal TUI, REST, or MCP. Distinct from the Working Surface: one is where the work happens, the other is how the question reaches the user.
_Avoid_: bare "surface" (ambiguates the two)

### Resurfacing

**Resurfacing**:
The mechanism that brings a concept back once through the normal ask session: a Hit seeds resurfacing eligibility for that concept (skips and Misses never seed), the elapsed Retention Interval makes it due, and the session may then offer a bonus. Not a second event source — it rides normal commit events.

**Resurfacing Loop**:
The seeded-eligibility path a Concept rides after a Hit: eligibility, coming Due, the Bonus Offer, and the Exit. Engine-side name for the mechanism behind what the user meets as the Knowledge-Retention Bonus; one of the Recall Loop's stages, never a name for the whole umbrella.
_Avoid_: recall loop (names the product umbrella, not this mechanism)

**Eligible**:
A concept whose resurfacing row exists and has not exited: seeded only by a Hit, user-scoped, so a concept seeded in one repo can come due on a commit in another.

**Retention**:
The stats line naming the resurfacing loop's outcome summary — Bonus Offers served, Bonus Questions Resolved, and the exited split. Distinct from the Retention Interval, which is the schedule that makes concepts due.
_Avoid_: reading the Retention line as anything about the schedule

**Retention Interval**:
The flat schedule that sets when a resurfacing-eligible concept comes due, keyed by the Difficulty Level its question was answered at, with no growth on re-offers. Auxiliary scheduling, not a difficulty system.
_Avoid_: decay time, SM-2

**Due**:
An Eligible concept whose Retention Interval has elapsed — the state a Bonus Offer is made from.

**Bonus Offer**:
The opt-in prompt the ask session makes for one due concept — most-overdue first — after the Commit Question is resolved. Serving it defers the concept one day regardless of the reply; an explicit decline counts toward the three-decline exit.

**Serve-time Defer**:
The one-day defer applied the moment a Bonus Offer is served — regardless of the reply, so killed and declined sessions defer too. An accepted offer supersedes it only by resolving the Bonus Question; an unresolved accept leaves the defer standing.

**Decline**:
The explicit `n` on a Bonus Offer: count-only toward the three-decline exit — the serve-time defer already stands. Distinct from a Skip, which declines to answer a Question.

**Commit Question**:
A Question synthesized from a commit's changed content — the default delivery, in contrast to the Bonus Question. Not a second type; the pair names the origin of a Question's events, not two kinds of Question.
_Avoid_: "commit question" as a second question type

**Bonus Question**:
The fresh question synthesized about a due concept when a Bonus Offer is accepted — concept-level framing with no commit context, delivered through the normal question flow. One term: "resurfaced" is this question's origin marking, not a second question type.
_Avoid_: "resurfaced question" as a separate term

**Resolved**:
A Bonus Question is Resolved once answered or skipped — the same resolution the answered-out Exit recognizes, and the count the stats Retention line reports. Distinct from the difficulty Resolution, which is one resolver call's outcome.
_Avoid_: bare "resolved" for the difficulty outcome

**Knowledge-Retention Bonus**:
The user-facing framing for a Bonus Offer and its Bonus Question — how the ask session presents the pair to the user. One framing phrase, not a third term: engine-side language still says Bonus Offer and Bonus Question.
_Avoid_: "retention question" as a name for the Bonus Question

**Exit**:
A concept leaves the resurfacing loop permanently, as answered-out (its Bonus Question was resolved, answered or skipped) or declined-out (three declines). Exited concepts are never resurrected by later Hits.

### Lifecycle

**Question Event**:
One row in the Question's lifecycle audit log; the source of truth for what happened and when.

**Queued**:
Synthesized and stored, not yet shown to the user.

**Delivered**:
Claimed and presented to the user, awaiting reply.

**Answered**:
A Selection was recorded and grading resolved, atomically with the Selection today.
_Avoid_: graded as a separate user-visible step (not yet built)

**Skipped**:
The user declined to answer, whether or not they ever saw the Question. Event history, not vocabulary, carries the seen/never-seen distinction.

**Cold Start**:
The baseline-only regime before enough answered history exists: the commit-shape heuristics resolve alone — no learner tier, no focus concepts. Marked by the `cold-start` signal.

**Autostart**:
The opt-in arrangement that starts the daemon at login, so recall works across reboots without the user remembering to serve. The installed artifact is the autostart entry — the platform file (a launchd plist, a systemd user unit, or a Windows Startup-folder script) that `torec init` writes and refreshes on re-run. Autostart only launches the daemon; stopping it and restarting it remain the user's lifecycle actions until the next login.

### Git hooks

**Managed Hook**:
A Git hook script Total Recall installed itself, stamped with the managed marker so a later `torec repo` recognizes it and overwrites it in place.

**Chained Hook**:
A user-owned Git hook script that already existed where `torec repo` installs — its body is kept at the top of the Managed Hook, and the recall dispatch follows only if it exits 0. Detected by the absence of the managed marker; never overwritten away.
_Avoid_: wrapped

## Notes

- The word "answer" belongs to the engine only. The user selects; the engine holds the Answer Key.
