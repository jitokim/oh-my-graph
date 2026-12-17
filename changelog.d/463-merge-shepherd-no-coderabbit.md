### Changed

- **`merge-shepherd` merges on an approval line, green CI and resolved
  threads — CodeRabbit is advisory.** A PR now merges on its current head SHA
  when a PR comment carries a `Reviewed-by:` line in which a 7-40 character
  hex prefix of the head SHA is followed by one space and the word `approved`
  (`<sha> not approved` does not count), and every check-rollup entry
  concluded SUCCESS, SKIPPED or NEUTRAL, with CodeRabbit's entries ignored.
  After the approval gate, `merge` resolves only the open review threads
  whose first comment's author is `coderabbitai`, names each one (path, url)
  in its report, and answers `WITHHELD` without merging if listing or
  resolving fails. The engine never resolves a human's conversation: an
  unresolved thread anyone else started makes `recheck` answer `UNSETTLED`
  and `merge` answer `WITHHELD` without resolving anything, each listing it
  (author, url). A line naming an older SHA does not count. The comment's
  author is not checked, because every agent posts through one GitHub account.
  The `triage` node is gone and no node pushes a commit: the chain is now
  `verify` → `ready-and-wait` → `recheck` → `approve-merge` → `merge`. The
  graph never waits for CodeRabbit, never posts `@coderabbitai review`, and a
  CodeRabbit `CHANGES_REQUESTED` no longer latches the run. A head with no
  approval line answers `LATCHED`, naming the reviewer's approval line as the
  act that unblocks it. `recheck` and `merge` gain `Bash(gh api graphql *)`.
  ([#463](https://github.com/jitokim/oh-my-graph/issues/463))
