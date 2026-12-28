### Changed

- **On Codex, the planner leaves server tests to `--verify-cmd`.** The Codex
  `workspace-write` sandbox denies every socket, loopback binds included, so a
  planned node that runs a test starting a local server (`go test
  ./internal/serve`, for one) replied FAIL on the environment while the
  run's `--verify-cmd`, run on the host, passed. Under `--runtime codex` the
  planner prompt now gains a second paragraph, right after the no-commit one,
  in every cycle, repair and continuation. With a `--verify-cmd`, server tests
  go there, since the engine runs it outside the sandbox at the sinks, and no
  node runs them or a whole suite that contains them. With no `--verify-cmd`,
  a done-list command that runs server tests makes the final check node reply
  FAIL with the `UNRUNNABLE: <command>` line, which stops the goal loop, and
  the reply tells you to re-run with `--verify-cmd`. Nothing validates this. A Claude run's planner prompt
  is unchanged, and the sandbox limitation itself is unchanged.
  (Refs [#316](https://github.com/jitokim/oh-my-graph/issues/316))
