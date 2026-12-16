### Fixed

- **A Codex `workspace-write` node can run Go builds and tests.** Its sandbox
  makes everything outside the workspace read-only, so Go's default build cache
  (`~/.cache/go-build`) and temp dir left `go build` and `go test` failing.
  Before spawning such a node the engine now creates `.oh-my-graph-go/cache`
  and `.oh-my-graph-go/tmp` in its working directory, sets GOCACHE and
  GOTMPDIR there over the operator's own values, and writes a `*` .gitignore
  so git ignores the directory. The cache starts empty in each working
  directory, so the first build is slower. A node whose directories cannot be
  created fails naming the path. If any of these paths is a symlink the engine
  refuses it and fails the node, so a node cannot redirect the engine's writes
  outside the workspace. Two nodes may prepare the same directory at once.
  `read-only` and `danger-full-access` Codex
  nodes and every Claude node are unchanged. A `workspace-write` or `read-only`
  Codex node still cannot commit; that half of #457 stays open.
  ([#457](https://github.com/jitokim/oh-my-graph/issues/457))
