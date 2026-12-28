### Fixed

- **An `auto` plan can no longer ship a PASS/FAIL check node that nothing
  reads.** The planner could write a node whose prompt says to reply PASS or
  FAIL but whose `success_check` had no `result_matches`. When that node
  replied FAIL, it still exited 0, so the engine recorded PASS. The planner
  prompt already asked for a whole-reply pin, but no code enforced it. Plan
  validation now refuses a planned node whose prompt names both bare words
  `PASS` and `FAIL` when it declares no `result_matches` (a missing
  `success_check` counts). The refusal goes back to the planner in the existing
  single repair round, asking for `"exit_zero": true` beside the whole-reply
  pin, or a prefix verdict for a node that must keep a report. A node that
  already declares `result_matches`, a node citing a shipped reusable shape
  (every shipped one already carries its pin), and a hand-written graph under
  `run` are unchanged. A user's own fragment under `<graph dir>/fragments/`
  whose node asks for PASS/FAIL without `result_matches` is now skipped from
  the reuse catalog with reason `planner-refused field`, the same skip any
  planner-refused field already gets.
  ([#470](https://github.com/jitokim/oh-my-graph/issues/470))
