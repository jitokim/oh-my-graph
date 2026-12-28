### Changed

- **On Codex, the planner leaves server tests to `--verify-cmd`.** The Codex
  `workspace-write` sandbox denies every socket, loopback binds included, so a
  planned node that runs a test starting a local server (`go test
  ./internal/serve`, for one) replied FAIL on the environment while the
  run's `--verify-cmd`, run on the host, passed. Under `--runtime codex` the
  planner prompt now gains a second paragraph, right after the no-commit one,
  in every cycle, repair and continuation: plan no node that runs such tests
  or a whole suite that contains them, since `--verify-cmd` runs them outside
  the sandbox at the sinks; with no `--verify-cmd`, have the final check node
  say they were not run. Nothing validates this. A Claude run's planner prompt
  is unchanged, and the sandbox limitation itself is unchanged.
  (Refs [#316](https://github.com/jitokim/oh-my-graph/issues/316))
