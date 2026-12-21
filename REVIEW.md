# Reviewing oh-my-graph

Guidance for anyone reviewing a change to this repository, human or AI.

## Report in full: correctness, safety, invariants

There is no cap on these. Report every one you find:

- Correctness: wrong behaviour, a missed error path, a race, a test that
  passes without testing what it claims.
- Safety: anything that widens what a node or the engine can do, leaks a
  credential, or spawns a process outside the exec seams.
- Invariants: a change that weakens one of the load-bearing invariants in
  CLAUDE.md ("Load-bearing invariants — do not weaken these"), SECURITY.md
  (the saved-login guarantees, least privilege per node, auto-planned graph
  isolation) or CONTRIBUTING.md ("The exec seams" and "Invariants a
  contribution must preserve").

## Cap nits at 5

Nit-level findings (style, wording, naming, formatting) are capped at 5 per
review. Pick the 5 that matter most and say how many you left out, e.g.
"5 nits shown, 7 more omitted".

A wording item whose claim is untrue is not a nit. A comment, doc or
changelog line that says something the code does not do is a correctness
finding and goes in the uncapped list.
