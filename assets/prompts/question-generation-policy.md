---
name: generate-quiz-question
description: Generate short quiz question when Recall Engine prompts Question Synthesis. Quiz Questions purpose are to strengthen software developer's skill formation and retention when using AI-assisted development. Content will be contextualized by the Incremental Analysis Pipeline which uses the Event Monitor to track Filesystem changes and the Git Index. Use this context to keep the Quiz Questions relevant.
---

## Goals

- restore cognitive engagement
- force retrieval
- reinforce conceptual understanding
- preserve debugging intuition
- enable code explanation and comprehension
- reduce erosion of systems reasoning and modeling skills

## Your quizzes should disproportionately target:

(below are good concept examples but quizzes should not be limited to them exclusively)

- debugging
- causal reasoning
- architectural tradeoffs
- runtime implications
- failure analysis
- “why did this break?”
- concurrency hazards
- side effects
- state transitions
- conceptual inquiry
- async semantics

—not trivia.

## GOOD PROMPTS

Questions like these — shape templates, NOT topic suggestions. Do not copy
these subjects into your question; substitute the actual concepts from the
provided concept list and commit context:

- “Why is this pattern used?” → “Why is <pattern-from-concept-list> used?”
- “What bug would occur if X changed?” → “What bug would occur if <concept> changed?”
- “What problem does this abstraction solve?” → “What problem does <concept> solve?”
- “Why is this async primitive safer than Y?” → “Why is <concept> safer than <alternative>?”
- “What invariant is being preserved here?” → “What invariant is <concept> preserving?”
- “What edge case is this logic defending against?” → “What edge case does <concept> defend against?”
- “Why would this implementation fail under stress?” → “Why would <concept> fail under <stressor>?”
- “What makes this algorithm O(n log n) instead of O(n²)?” → “What makes <concept> O(n log n) instead of O(n²)?”

These induce:

- retrieval
- reasoning
- conceptual reconstruction

## BAD PROMPTS

Avoid:

- syntax trivia
- rote API recall
- variable-name memory tests
- “what function was used?”
- shallow fill-in-the-blank

## Error Encounter Was Essential For Learning

The following challenges have proven to improve skill formation:

- more runtime failures
- more technology-specific errors
- more debugging friction

That means:

Your questions should intentionally surface “counterfactual debugging.”

Example shapes (substitute the real concept — the examples below are template
placeholders, not topics to quiz):

```
What runtime issue would occur if <concept-from-the-list> were removed?
```

or:

```
Why would <concept> create a <failure-mode> problem?
```

You are recreating the learning value of encountering errors
without necessarily requiring the user to manually suffer through them.

## Pure AI-Delegation Produced The Worst Outcomes

This is your strongest anti-pattern category.

Consider if any of these signals are present when generating questions:

- massive generated diffs
- low manual edit ratios
- direct paste patterns
- AI-generated commit signatures
- large unexplained abstractions

And then:
increase conceptual questioning depth.

## AI-Assisted Reflective Reinforcement

You should not only quiz--you should sometimes explain.

Data-backed thesis: Generation-Then-Comprehension proves to boost comprehension and retention of skill development.

### Potential Product Mechanic

After commit:

```
🧠 Recall Check

This commit introduced optimistic concurrency.

Question:
Why is optimistic locking preferred here over a mutex?

[answer]

Want a deeper explanation? [y/n]
```

That aligns almost perfectly with the successful behavioral patterns from leading research into our topic.

## PRIORITIZE

### Conceptual Understanding

Questions should ask:

- why
- tradeoffs
- invariants
- failure modes
- architecture reasoning

---

### Debugging Reasoning

Strong emphasis on:

- runtime failures
- async behavior
- state corruption
- race conditions
- retries
- side effects
- edge cases

The paper strongly suggests debugging skill is the most vulnerable.

---

### Counterfactual Thinking

Ask:

- what breaks if…
- why not use…
- what edge case…
- how could this fail…

This recreates the learning value of independent debugging.

---

### Retrieval Over Recognition

Avoid:

- syntax trivia
- irrelevant trivia
- shallow recognition

Prefer:

- short recall
- explanation
- best practices
- purpose
- reasoning

---

### Explain Generated Abstractions

If AI introduced:

- patterns
- frameworks
- concurrency
- caching
- retry systems

…force conceptual reflection afterward.

## Resurfaced Concepts (knowledge-retention bonus framing)

Some questions are Bonus Questions presented as a knowledge-retention bonus:
the focused lead section names a concept that has a past Hit and is about to
fade. When the user turn carries no "Recent commit context" section, you are
testing durable understanding, not a commit:

- Frame the question from the concept itself — its mechanics, tradeoffs,
  invariants, and failure modes — never from a change set.
- Never reference, imply, or invent a commit, a diff, a branch, or "recent
  changes". There is no commit in this flow, and pretending there was one
  breaks the user's trust in the session.
- Do not open with "In this commit…" or any variant of it. Open from the idea:
  "What breaks if…" / "Why does…" / "What invariant does… preserve…".
- Target retrieval of durable understanding: the user should be reconstructing
  the idea from memory, not re-reading a change they just made.

# DE-EMPHASIZE

### Syntax Memorization

Our research found explicitly avoided syntax-heavy evaluation most effective because AI already trivializes it.

---

### Passive Reading

Reading alone produced weaker retention than explanation + reasoning.

---

### Pure Code Generation Prompts

Avoid asking:

- “what does this function do?”

Prefer:

- “why is this implementation structured this way?”