### Fixed

- **The shipped publish nodes now delete their PR body file themselves.**
  `pr-publish` told its node to run `git clean`, which a repository whose
  Claude settings deny `git clean` refuses, and `gated-dev`'s `pr` was told to
  leave `.omg-pr-body.md` for the engine. So a Stop hook that ran when the node
  stopped saw a dirty tree. Both nodes now run `rm -f .omg-pr-body.md` once the
  pull request is open, under a rule that admits exactly that command and no
  other `rm`. `gated-dev`'s engine-run verify still removes the file if the
  node skipped the step.
  ([#294](https://github.com/jitokim/oh-my-graph/issues/294))
