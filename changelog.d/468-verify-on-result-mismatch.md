### Fixed

- **An `auto` sink that misses `result_matches` still records its
  `--verify-cmd` build result.** Before, the engine checked the cheap
  predicates first, so a planned sink whose check node replied FINDINGS never
  ran the user's build command. `state.json` then had no build evidence, and
  the goal assessor could not tell a broken tree from a picky check node. Both
  legs of an `auto` run (fresh and `resume`) now pass the sinks that got
  `--verify-cmd` into the new `schedule.Options.VerifyOnResultMismatchNodes`.
  For those nodes the command runs when the reply did not match, and its
  record lands in the node's `verification` field. The verdict does not
  change: the node still FAILs on `result_matches`, with the same retry cause,
  feedback and judgment handling. A passing build never turns it into a PASS,
  and a failing or broken one never replaces the cause. An invalid pattern, an
  `exit_zero` or a `result_min_bytes` failure still skips the verify. It is
  not engine-wide on purpose: hand-written graphs rely on `result_matches`
  gating verify, because their verify commands have side effects.
  `graphs/gated-dev.yaml`'s review verify writes the approval ref
  `refs/omg-approved/...` and must never run for a FINDINGS review,
  `graphs/self-dev.yaml`'s `review-verdict` relies on a FINDINGS reply never
  reaching verify, and merge-shepherd's verifies act too. A `--verify-cmd` is
  the user's own build command, attached by trusted code, and has no such
  role. A `run` of a hand-written graph is unchanged.
  ([#468](https://github.com/jitokim/oh-my-graph/issues/468))
