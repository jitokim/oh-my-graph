package main

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// scripts/check.sh, the Claude Code Stop hook, and its rule that a check which
// already passed on a commit is not run again there. The real script runs under
// a real sh and git, in a scratch repository one commit ahead of origin/main;
// the check command only counts its runs, and `go` is a fake whose output a
// case can change. Everything a case steers the run with lives outside the
// repository, so that it never makes the tree dirty.

const lockedFile = "x_acceptance_test.go"

// checkHook is a scratch repository plus the control directory beside it:
//
//	runs        one line per run of the check command
//	fail        while present, the check command exits 1
//	during      while present, a script the check command runs in the repository
//	go-version  what the fake `go version` prints
//	go-env      what the fake `go env` prints
//	go-fail     while present, the `go` subcommand it names exits 127
//	git-fail    while present, a git command line containing its text exits 1
//	git-head    while present, what git answers when asked for HEAD's commit
//	git-race    while present, a script run just before the hook's strict git status
type checkHook struct {
	*scriptRepo
	ctl     string
	command string
	script  string   // the check.sh to run; a relative path is resolved by the shell
	env     []string // added to the hook's environment
}

func newCheckHook(t *testing.T) *checkHook {
	t.Helper()
	h := &checkHook{scriptRepo: newScriptRepo(t), ctl: t.TempDir()}
	h.script = filepath.Join(h.dir, "scripts", "check.sh")
	h.write(lockedFile, "package x\n")
	h.commit("locked file")
	h.git("update-ref", "refs/remotes/origin/main", "HEAD")
	h.branch()
	h.write("work.txt", "work\n")
	h.commit("work")

	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	h.control("go-version", "go version go1.0.0 test/test")
	h.control("go-env", "\ntestos\ntestarch\n1")
	h.control("check", `echo run >>'`+h.ctl+`/runs'
if [ -f '`+h.ctl+`/during' ]; then . '`+h.ctl+`/during'; fi
echo check output
[ ! -f '`+h.ctl+`/fail' ]
`)
	// The fake go answers only in the repository root, where go.mod would be.
	h.executable("go", `[ -d scripts ] || exit 1
if [ -f '`+h.ctl+`/go-fail' ] && [ "$(cat '`+h.ctl+`/go-fail')" = "$1" ]; then exit 127; fi
case "$*" in
version) cat '`+h.ctl+`/go-version' ;;
"env GOFLAGS GOOS GOARCH CGO_ENABLED") cat '`+h.ctl+`/go-env' ;;
*) exit 2 ;;
esac
`)
	h.executable("git", `if [ -f '`+h.ctl+`/git-fail' ]; then
	case "$*" in *"$(cat '`+h.ctl+`/git-fail')"*) exit 1 ;; esac
fi
if [ -f '`+h.ctl+`/git-head' ]; then
	case "$*" in *'HEAD^{commit}'*) cat '`+h.ctl+`/git-head'; exit 0 ;; esac
fi
if [ -f '`+h.ctl+`/git-race' ]; then
	case "$*" in *--untracked-files=all*) . '`+h.ctl+`/git-race' ;; esac
fi
exec '`+realGit+`' "$@"
`)
	h.command = "sh '" + filepath.Join(h.ctl, "check") + "'"
	return h
}

func (h *checkHook) control(name, body string) {
	h.t.Helper()
	if err := os.WriteFile(filepath.Join(h.ctl, name), []byte(body), 0o644); err != nil {
		h.t.Fatal(err)
	}
}

func (h *checkHook) executable(name, body string) {
	h.t.Helper()
	bin := filepath.Join(h.ctl, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+body), 0o755); err != nil {
		h.t.Fatal(err)
	}
}

// clear takes a control file away again.
func (h *checkHook) clear(name string) {
	h.t.Helper()
	if err := os.Remove(filepath.Join(h.ctl, name)); err != nil {
		h.t.Fatal(err)
	}
}

// remove deletes a file of the repository.
func (h *checkHook) remove(rel string) {
	h.t.Helper()
	if err := os.Remove(filepath.Join(h.dir, rel)); err != nil {
		h.t.Fatal(err)
	}
}

// chmod changes the mode of path until the test ends. It skips the test for root,
// whom a missing permission does not stop.
func (h *checkHook) chmod(path string, mode os.FileMode) {
	h.t.Helper()
	if os.Geteuid() == 0 {
		h.t.Skip("root ignores file permissions")
	}
	info, err := os.Stat(path)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(func() {
		if err := os.Chmod(path, info.Mode().Perm()); err != nil {
			h.t.Errorf("restore the mode of %s: %v", path, err)
		}
	})
}

// makeUnreadableDir adds an untracked file in a directory git cannot open, and
// proves the premise: git status exits 0 with nothing on stdout.
func (h *checkHook) makeUnreadableDir() {
	h.t.Helper()
	h.write("sec/new.go", "package sec\n")
	h.chmod(filepath.Join(h.dir, "sec"), 0)
	out, err := h.cmd("git", "status", "--porcelain", "--untracked-files=all").Output()
	if err != nil || len(out) != 0 {
		h.t.Fatalf("premise: git status should list nothing and exit 0, got %v:\n%s", err, out)
	}
}

// stopIn fires the hook as Claude Code does, with the session's JSON on stdin.
func (h *checkHook) stopIn(dir string) (int, string) {
	h.t.Helper()
	cmd := h.cmd(posixShell(), h.script)
	cmd.Dir = dir
	cmd.Env = append(cmd.Env,
		"PATH="+filepath.Join(h.ctl, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"TMPDIR="+h.ctl, "CHECK_CMD="+h.command, "CLAUDE_PROJECT_DIR=")
	cmd.Env = append(cmd.Env, h.env...)
	cmd.Stdin = strings.NewReader(`{"session_id":"s1","permission_mode":"default"}`)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		h.t.Fatalf("check.sh: %v", err)
	}
	if stdout.Len() > 0 {
		h.t.Errorf("the hook printed on stdout: %q", stdout.String())
	}
	return cmd.ProcessState.ExitCode(), stderr.String()
}

func (h *checkHook) runs() int {
	h.t.Helper()
	body, err := os.ReadFile(filepath.Join(h.ctl, "runs"))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		h.t.Fatal(err)
	}
	return strings.Count(string(body), "run\n")
}

// wantStop fires the hook and wants its exit code, whether the check command
// ran, and its exact stderr.
func (h *checkHook) wantStop(what string, code int, ran bool, stderr string) {
	h.t.Helper()
	before := h.runs()
	gotCode, gotStderr := h.stopIn(h.dir)
	if gotCode != code {
		h.t.Fatalf("%s: exit = %d, want %d\nstderr:\n%s", what, gotCode, code, gotStderr)
	}
	if got := h.runs() > before; got != ran {
		h.t.Fatalf("%s: check command ran = %v, want %v", what, got, ran)
	}
	if gotStderr != stderr {
		h.t.Fatalf("%s: stderr = %q, want %q", what, gotStderr, stderr)
	}
}

func (h *checkHook) wantRun(what string) {
	h.t.Helper()
	h.wantStop(what, 0, true, "")
}

func (h *checkHook) wantSkip(what string) {
	h.t.Helper()
	h.wantStop(what, 0, false, "")
}

func (h *checkHook) wantFail(what, attempt string) {
	h.t.Helper()
	h.wantStop(what, 2, true, "check failed: `"+h.command+"` (attempt "+attempt+" of 3)\ncheck output\n")
}

// recordPass leaves a recorded pass for HEAD and proves that it skips, so that
// a later run of the check is explained by what the case did in between.
func (h *checkHook) recordPass() {
	h.t.Helper()
	h.wantRun("the first stop")
	h.wantSkip("a stop after a recorded pass")
}

func (h *checkHook) recordPath() string {
	h.t.Helper()
	return filepath.Join(h.dir, ".git", "oh-my-graph-check", h.git("rev-parse", "HEAD"))
}

func (h *checkHook) wantNoRecords() {
	h.t.Helper()
	entries, err := os.ReadDir(filepath.Dir(h.recordPath()))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		h.t.Fatal(err)
	}
	for _, e := range entries {
		h.t.Errorf("unexpected file in the record directory: %s", e.Name())
	}
}

// wantPlainStatusClean proves the case's premise: an ordinary git status does
// not see the change, so only the script's stricter look can.
func (h *checkHook) wantPlainStatusClean() {
	h.t.Helper()
	if out := h.git("status", "--porcelain"); out != "" {
		h.t.Fatalf("premise: plain git status should see nothing, got:\n%s", out)
	}
}

func TestCheckScriptSkipsACommitThatPassed(t *testing.T) {
	h := newCheckHook(t)
	h.wantRun("the first stop")
	h.wantSkip("the second stop")
	h.wantSkip("the third stop")
	if got := h.runs(); got != 1 {
		t.Errorf("check ran %d times, want 1", got)
	}
	// One record, named by the commit, and no temporary file left beside it.
	entries, err := os.ReadDir(filepath.Dir(h.recordPath()))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != h.git("rev-parse", "HEAD") {
		t.Errorf("record directory holds %v, want only the commit's record", entries)
	}
}

func TestCheckScriptSkipsFromASubdirectory(t *testing.T) {
	h := newCheckHook(t)
	sub := filepath.Join(h.dir, "changelog.d")
	for i := 0; i < 2; i++ {
		if code, stderr := h.stopIn(sub); code != 0 || stderr != "" {
			t.Fatalf("stop %d: exit %d, stderr %q", i+1, code, stderr)
		}
	}
	if got := h.runs(); got != 1 {
		t.Errorf("check ran %d times, want 1", got)
	}
}

// The script may be named relative to the directory the hook is started in,
// which need not be the repository root. Its content must still be found.
func TestCheckScriptSkipsWhenNamedRelativeToASubdirectory(t *testing.T) {
	h := newCheckHook(t)
	h.script = filepath.Join("..", "scripts", "check.sh")
	for i := 0; i < 2; i++ {
		if code, stderr := h.stopIn(filepath.Join(h.dir, "changelog.d")); code != 0 || stderr != "" {
			t.Fatalf("stop %d: exit %d, stderr %q", i+1, code, stderr)
		}
	}
	if got := h.runs(); got != 1 {
		t.Errorf("check ran %d times, want 1", got)
	}
}

func TestCheckScriptKeepsOneRecordPerWorktree(t *testing.T) {
	h := newCheckHook(t)
	h.recordPass()
	lane := filepath.Join(t.TempDir(), "lane")
	h.git("worktree", "add", "-q", "--detach", lane)
	stopInLane := func(what string, wantCode, wantRuns int) {
		t.Helper()
		if code, stderr := h.stopIn(lane); code != wantCode {
			t.Fatalf("%s: exit %d, want %d, stderr %q", what, code, wantCode, stderr)
		}
		if got := h.runs(); got != wantRuns {
			t.Fatalf("%s: check ran %d times in all, want %d", what, got, wantRuns)
		}
	}
	stopInLane("the first stop in the worktree", 0, 2)
	stopInLane("the second stop in the worktree", 0, 2)
	record := filepath.Join(h.dir, ".git", "worktrees", "lane", "oh-my-graph-check", h.git("rev-parse", "HEAD"))
	if _, err := os.Stat(record); err != nil {
		t.Errorf("the worktree should have its own record: %v", err)
	}

	// A failure in the worktree removes its record, not the main one's.
	if err := os.WriteFile(filepath.Join(lane, "new.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h.control("fail", "")
	stopInLane("the failing stop in the worktree", 2, 3)
	h.clear("fail")
	if _, err := os.Stat(record); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the failure left the worktree's record behind (stat: %v)", err)
	}
	h.wantSkip("the stop in the main working tree")
}

// A pass says nothing about a hook that has changed since. The case edits a copy
// of the script outside the repository, so the tree stays clean.
func TestCheckScriptRunsAgainAfterItChanged(t *testing.T) {
	newCopy := func(t *testing.T) *checkHook {
		h := newCheckHook(t)
		h.control("check-copy.sh", h.read("scripts/check.sh"))
		h.script = filepath.Join(h.ctl, "check-copy.sh")
		return h
	}
	t.Run("between two stops", func(t *testing.T) {
		h := newCopy(t)
		h.recordPass()
		h.control("check-copy.sh", h.read("scripts/check.sh")+"# changed\n")
		h.wantRun("the stop after the script changed")
		h.wantSkip("the stop after a pass with the changed script")
	})
	t.Run("during the check", func(t *testing.T) {
		h := newCopy(t)
		h.control("during", "echo '# changed' >>'"+h.script+"'\n")
		h.wantRun("the stop that changes the script")
		h.wantNoRecords()
	})
}

// What `make local` builds must be ignored by this repository's own .gitignore,
// or a real pass would always find the tree dirty and never be recorded.
func TestCheckScriptRecordsAPassThatBuiltTheBinary(t *testing.T) {
	h := newCheckHook(t)
	ignore, err := os.ReadFile(filepath.Join("..", "..", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	h.write(".gitignore", string(ignore))
	h.commit("the real .gitignore")
	h.control("during", "mkdir -p bin && echo binary >bin/oh-my-graph\n")
	h.recordPass()
	if !h.exists("bin/oh-my-graph") {
		t.Error("premise: the check should have built bin/oh-my-graph")
	}
}

// The test suite leaves .oh-my-graph-go directories behind, each hidden by its
// own untracked .gitignore.
func TestCheckScriptRecordsAPassThatMadeGoCaches(t *testing.T) {
	for _, dir := range []string{".oh-my-graph-go", "cmd/x/.oh-my-graph-go"} {
		t.Run(dir, func(t *testing.T) {
			h := newCheckHook(t)
			h.control("during", "mkdir -p "+dir+"/cache/00 && echo '*' >"+dir+"/.gitignore && echo entry >"+dir+"/cache/00/entry\n")
			h.recordPass()
			if !h.exists(dir + "/cache/00/entry") {
				t.Error("premise: the check should have made the cache")
			}
		})
	}
}

// Every path here is ignored, so a plain git status is clean, and none of them
// is one of the two places an ignored file may be.
func TestCheckScriptRunsAgainAfterAnIgnoredFile(t *testing.T) {
	const ignore = "hidden.go\nbin\nBIN\n.oh-my-graph-go\n"
	write := func(rel string) func(h *checkHook) {
		return func(h *checkHook) { h.write(rel, "new\n") }
	}
	symlink := func(rel string) func(h *checkHook) {
		return func(h *checkHook) {
			target := filepath.Join(h.ctl, "target")
			if err := os.Mkdir(target, 0o755); err != nil {
				h.t.Fatal(err)
			}
			h.control("target/new", "new\n")
			if err := os.Symlink(target, filepath.Join(h.dir, rel)); err != nil {
				h.t.Fatal(err)
			}
		}
	}
	for name, tc := range map[string]struct {
		env    string
		change func(h *checkHook)
	}{
		"a file":                           {change: write("hidden.go")},
		"a file in a tracked directory":    {change: write("changelog.d/hidden.go")},
		"bin below the root":               {change: write("q/bin/new")},
		"a plain file named bin":           {change: write("bin")},
		"a symlink named bin":              {change: symlink("bin")},
		"a plain file named as the cache":  {change: write(".oh-my-graph-go")},
		"a nested file named as the cache": {change: write("q/.oh-my-graph-go")},
		"a symlink named as the cache":     {change: symlink(".oh-my-graph-go")},
		"a file, under literal pathspecs":  {"GIT_LITERAL_PATHSPECS=1", write("hidden.go")},
		"BIN, under ignore-case pathspecs": {"GIT_ICASE_PATHSPECS=1", write("BIN/new")},
		"q/bin, under no-glob pathspecs":   {"GIT_NOGLOB_PATHSPECS=1", write("q/bin/new")},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			h.write(".gitignore", ignore)
			h.commit("ignore files")
			if tc.env != "" {
				h.env = append(h.env, tc.env)
			}
			h.recordPass()
			tc.change(h)
			h.wantPlainStatusClean()
			h.wantRun("the stop after the ignored file")
			h.wantRun("another stop with the ignored file there")
		})
	}
}

func TestCheckScriptRunsAgainAfter(t *testing.T) {
	type step = func(h *checkHook)
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	for name, tc := range map[string]struct{ before, change step }{
		"a new commit": {change: func(h *checkHook) {
			h.git("commit", "-q", "--allow-empty", "-m", "more")
		}},
		"a modified file": {change: func(h *checkHook) { h.write("work.txt", "changed\n") }},
		"a staged file": {change: func(h *checkHook) {
			h.write("new.txt", "new\n")
			h.git("add", "new.txt")
		}},
		"an untracked file": {change: func(h *checkHook) { h.write("new.txt", "new\n") }},
		"an untracked file hidden by status.showUntrackedFiles": {
			before: func(h *checkHook) { h.git("config", "status.showUntrackedFiles", "no") },
			change: func(h *checkHook) {
				h.write("new.txt", "new\n")
				h.wantPlainStatusClean()
			},
		},
		"an untracked file hidden by core.excludesFile": {
			before: func(h *checkHook) {
				h.control("excludes", "new.txt\n")
				h.git("config", "core.excludesFile", filepath.Join(h.ctl, "excludes"))
			},
			change: func(h *checkHook) {
				h.write("new.txt", "new\n")
				h.wantPlainStatusClean()
			},
		},
		"an untracked file hidden by info/exclude": {
			before: func(h *checkHook) { h.write(".git/info/exclude", "new.txt\n") },
			change: func(h *checkHook) {
				h.write("new.txt", "new\n")
				h.wantPlainStatusClean()
			},
		},
		"a build in bin/ hidden only by info/exclude": {
			before: func(h *checkHook) { h.write(".git/info/exclude", "/bin/\n") },
			change: func(h *checkHook) {
				h.write("bin/new", "new\n")
				h.wantPlainStatusClean()
			},
		},
		"an untracked directory that ignores itself": {change: func(h *checkHook) {
			h.write("extra/.gitignore", "*\n")
			h.write("extra/new.go", "package extra\n")
			h.wantPlainStatusClean()
		}},
		"an untracked directory git cannot open": {change: (*checkHook).makeUnreadableDir},
		"a mode change hidden by core.fileMode": {
			before: func(h *checkHook) { h.git("config", "core.fileMode", "false") },
			change: func(h *checkHook) {
				if err := os.Chmod(filepath.Join(h.dir, "work.txt"), 0o755); err != nil {
					h.t.Fatal(err)
				}
				h.wantPlainStatusClean()
			},
		},
		"an edit hidden by core.trustctime": {
			before: func(h *checkHook) {
				h.git("config", "core.trustctime", "false")
				h.git("config", "core.checkStat", "minimal")
				if err := os.Chtimes(filepath.Join(h.dir, "work.txt"), old, old); err != nil {
					h.t.Fatal(err)
				}
				h.git("update-index", "--refresh")
			},
			change: func(h *checkHook) {
				// git compares ctime in whole seconds, so leave the one it recorded.
				time.Sleep(1100 * time.Millisecond)
				h.write("work.txt", "WORK\n") // the same size, and the same mtime:
				if err := os.Chtimes(filepath.Join(h.dir, "work.txt"), old, old); err != nil {
					h.t.Fatal(err)
				}
				h.wantPlainStatusClean()
			},
		},
		"an assume-unchanged file": {change: func(h *checkHook) {
			h.git("update-index", "--assume-unchanged", "work.txt")
			h.write("work.txt", "changed\n")
			h.wantPlainStatusClean()
		}},
		"a skip-worktree file": {change: func(h *checkHook) {
			h.git("update-index", "--skip-worktree", "work.txt")
			h.write("work.txt", "changed\n")
			h.wantPlainStatusClean()
		}},
		"a different check command": {change: func(h *checkHook) { h.command += " other" }},
		"a different go version": {change: func(h *checkHook) {
			h.control("go-version", "go version go2.0.0 test/test")
		}},
		"a different go env": {change: func(h *checkHook) {
			h.control("go-env", "-tags=x\ntestos\ntestarch\n1")
		}},
		"git status failing": {change: func(h *checkHook) { h.control("git-fail", "--untracked-files=all") }},
		"git ls-files failing on untracked files": {change: func(h *checkHook) {
			h.control("git-fail", "--exclude-per-directory")
		}},
		"git ls-files failing on ignored files": {change: func(h *checkHook) {
			h.control("git-fail", "ls-files --others -- ")
		}},
		"git failing to hash the script":      {change: func(h *checkHook) { h.control("git-fail", "hash-object") }},
		"git ls-files failing on index flags": {change: func(h *checkHook) { h.control("git-fail", "ls-files -v") }},
		"an emptied record": {change: func(h *checkHook) {
			if err := os.Truncate(h.recordPath(), 0); err != nil {
				h.t.Fatal(err)
			}
		}},
		"a cut record": {change: func(h *checkHook) {
			info, err := os.Stat(h.recordPath())
			if err != nil {
				h.t.Fatal(err)
			}
			if err := os.Truncate(h.recordPath(), info.Size()-2); err != nil {
				h.t.Fatal(err)
			}
		}},
		"a record of garbage": {change: func(h *checkHook) {
			if err := os.WriteFile(h.recordPath(), []byte("\x00garbage\n"), 0o644); err != nil {
				h.t.Fatal(err)
			}
		}},
		"a removed record": {change: func(h *checkHook) {
			if err := os.Remove(h.recordPath()); err != nil {
				h.t.Fatal(err)
			}
		}},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			if tc.before != nil {
				tc.before(h)
			}
			h.recordPass()
			tc.change(h)
			h.wantRun("the stop after " + name)
		})
	}
}

// A failure takes the commit's record with it, whatever it was recorded under.
// Each case fails the check on the recorded commit in a state the record does
// not match, goes back to the recorded state, and wants the check to run.
func TestCheckScriptFailureRemovesTheRecord(t *testing.T) {
	type step = func(h *checkHook)
	for name, tc := range map[string]struct{ change, restore step }{
		"with a dirty tree": {
			func(h *checkHook) { h.write("new.txt", "new\n") },
			func(h *checkHook) { h.remove("new.txt") },
		},
		"under another command": {
			func(h *checkHook) { h.command += " other" },
			func(h *checkHook) { h.command = strings.TrimSuffix(h.command, " other") },
		},
		"under another go version": {
			func(h *checkHook) { h.control("go-version", "go version go2.0.0 test/test") },
			func(h *checkHook) { h.control("go-version", "go version go1.0.0 test/test") },
		},
		"with no go that works": {
			func(h *checkHook) { h.control("go-fail", "version") },
			func(h *checkHook) { h.clear("go-fail") },
		},
		"after the check moved HEAD": {
			func(h *checkHook) {
				h.write("new.txt", "new\n")
				h.control("during", "git commit -q --allow-empty -m during\n")
			},
			func(h *checkHook) {
				h.clear("during")
				h.remove("new.txt")
				h.git("checkout", "-q", "--detach", "HEAD~1")
			},
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			h.recordPass()
			tc.change(h)
			h.control("fail", "")
			h.wantFail("the failing stop", "1")
			h.clear("fail")
			tc.restore(h)
			h.wantRun("the stop back in the recorded state")
			h.wantSkip("the stop after the new pass")
		})
	}
}

// The failure belongs to the commit the check moved HEAD to as well, so that
// commit loses its record too.
func TestCheckScriptFailureRemovesTheRecordOfTheCommitItMovedTo(t *testing.T) {
	h := newCheckHook(t)
	first := h.git("rev-parse", "HEAD")
	h.git("commit", "-q", "--allow-empty", "-m", "second")
	second := h.git("rev-parse", "HEAD")
	h.recordPass()

	h.git("checkout", "-q", "--detach", first)
	h.control("during", "git checkout -q --detach "+second+"\n")
	h.control("fail", "")
	h.wantFail("the stop that moves HEAD and fails", "1")
	h.clear("during")
	h.clear("fail")
	if got := h.git("rev-parse", "HEAD"); got != second {
		t.Fatalf("premise: the check should have moved HEAD to %s, got %s", second, got)
	}
	h.wantRun("the stop on the commit it moved to")
}

// HEAD moves after the hook read it and before it looks at the tree: the clean
// tree is then another commit's, and the first one's record says nothing of it.
func TestCheckScriptRunsWhenHeadMovesWhileItLooks(t *testing.T) {
	h := newCheckHook(t)
	h.recordPass()
	first := h.git("rev-parse", "HEAD")
	h.control("git-race", "git commit -q --allow-empty -m race\n")
	h.wantRun("the stop during which HEAD moves")
	if h.git("rev-parse", "HEAD") == first {
		t.Fatal("premise: HEAD should have moved")
	}
}

func TestCheckScriptDoesNotRecordWithADirectoryGitCannotOpen(t *testing.T) {
	h := newCheckHook(t)
	h.makeUnreadableDir()
	h.wantRun("the first stop")
	h.wantRun("the second stop")
	h.wantNoRecords()
}

func TestCheckScriptGivingUpRecordsNothing(t *testing.T) {
	h := newCheckHook(t)
	h.control("fail", "")
	for _, attempt := range []string{"1", "2", "3"} {
		h.wantFail("attempt "+attempt, attempt)
	}
	h.wantStop("the give-up stop", 0, true,
		"check still failing: `"+h.command+"` — limit of 3 attempts reached; stopping so the user can look.\n")
	h.wantNoRecords()
	h.clear("fail")
	h.wantRun("the stop after giving up")
}

func TestCheckScriptDoesNotRecordWhenSomethingChangesDuringTheCheck(t *testing.T) {
	t.Run("a file made", func(t *testing.T) {
		h := newCheckHook(t)
		h.control("during", "echo new >new.txt\n")
		h.wantRun("the stop that makes a file")
		h.clear("during")
		h.remove("new.txt")
		h.wantRun("the stop after the file is gone")
		h.wantSkip("the stop after a pass that made no file")
	})
	t.Run("a file removed", func(t *testing.T) {
		h := newCheckHook(t)
		h.write("new.txt", "new\n")
		h.control("during", "unlink new.txt\n")
		h.wantRun("the stop that began dirty")
		h.clear("during")
		h.wantRun("the stop after a pass that began dirty")
		h.wantSkip("the stop after a pass that was clean throughout")
	})
	t.Run("a commit made", func(t *testing.T) {
		h := newCheckHook(t)
		first := h.git("rev-parse", "HEAD")
		h.control("during", "git commit -q --allow-empty -m during\n")
		h.wantRun("the stop that makes a commit")
		h.clear("during")
		if h.git("rev-parse", "HEAD") == first {
			t.Fatal("premise: the check should have moved HEAD")
		}
		h.wantRun("the stop on the new commit")
		h.git("checkout", "-q", "--detach", first)
		h.wantRun("the stop back on the original commit")
	})
	t.Run("the go version", func(t *testing.T) {
		h := newCheckHook(t)
		h.control("during", "echo go version go2.0.0 test/test >'"+h.ctl+"/go-version'\n")
		h.wantRun("the stop that changes go")
		h.wantNoRecords()
	})
}

func TestCheckScriptNeverSkipsWithoutAWorkingGo(t *testing.T) {
	for name, breakGo := range map[string]func(h *checkHook){
		"go version fails":          func(h *checkHook) { h.control("go-fail", "version") },
		"go env fails":              func(h *checkHook) { h.control("go-fail", "env") },
		"go version prints nothing": func(h *checkHook) { h.control("go-version", "") },
		"go env prints nothing":     func(h *checkHook) { h.control("go-env", "") },
	} {
		t.Run(name+", from the start", func(t *testing.T) {
			h := newCheckHook(t)
			breakGo(h)
			h.wantRun("the first stop")
			h.wantRun("the second stop")
			h.wantNoRecords()
		})
		t.Run(name+", after a recorded pass", func(t *testing.T) {
			h := newCheckHook(t)
			h.recordPass()
			breakGo(h)
			h.wantRun("the stop without go")
		})
	}
}

func TestCheckScriptDoesNotRecordWhenItCannotHashItself(t *testing.T) {
	h := newCheckHook(t)
	h.control("git-fail", "hash-object")
	h.wantRun("the first stop")
	h.wantRun("the second stop")
	h.wantNoRecords()
}

// HEAD's sha names a file and is compared, so only a full object name will do.
func TestCheckScriptWantsAFullObjectNameForHead(t *testing.T) {
	sha1 := strings.Repeat("0123456789abcdef", 3)[:40]
	for name, head := range map[string]string{
		"nothing":         "",
		"an abbreviation": sha1[:12],
		"39 digits":       sha1[:39],
		"41 digits":       sha1 + "0",
		"upper case":      strings.ToUpper(sha1),
		"a letter past f": sha1[:39] + "g",
		"an accent":       sha1[:38] + "é",
		"a path":          "../" + sha1[:37],
		"two lines":       sha1[:20] + "\n" + sha1[:19],
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			h.control("git-head", head+"\n")
			h.wantRun("the first stop")
			h.wantRun("the second stop")
			h.wantNoRecords()
		})
	}
	for name, head := range map[string]string{
		"40 digits": sha1,
		"64 digits": strings.Repeat("0123456789abcdef", 4),
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			h.control("git-head", head+"\n")
			h.recordPass()
		})
	}
}

// A record that cannot be written costs a run of the check, and nothing else:
// the exit code and stderr are those of a hook without records.
func TestCheckScriptSurvivesAnUnusableRecordPath(t *testing.T) {
	for name, block := range map[string]func(h *checkHook){
		"a file where the directory goes": func(h *checkHook) {
			h.write(".git/oh-my-graph-check", "in the way\n")
		},
		"a directory where the record goes": func(h *checkHook) {
			if err := os.MkdirAll(h.recordPath(), 0o755); err != nil {
				h.t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			block(h)
			h.wantRun("the first stop")
			h.wantRun("the second stop")
			if left, err := os.ReadDir(h.recordPath()); err == nil && len(left) != 0 {
				t.Errorf("a record was moved inside the directory: %v", left)
			}
			h.control("fail", "")
			h.wantFail("a failing stop", "1")
		})
	}
}

// A record that cannot be removed does not change how a failing check ends: the
// same exit code, and not a word more on stderr.
func TestCheckScriptSurvivesARecordItCannotRemove(t *testing.T) {
	// failOn records a pass, takes permissions away, and fails the check there
	// with a dirty tree, because on a clean one the record would skip it.
	failOn := func(t *testing.T, lock func(h *checkHook, record string)) *checkHook {
		h := newCheckHook(t)
		h.recordPass()
		record := h.recordPath()
		lock(h, record)
		if err := os.Remove(record); err == nil {
			t.Fatal("premise: the record should not be removable")
		}
		h.write("new.txt", "new\n")
		h.control("fail", "")
		h.wantFail("the failing stop", "1")
		h.clear("fail")
		h.remove("new.txt")
		return h
	}
	t.Run("a read-only directory", func(t *testing.T) {
		h := failOn(t, func(h *checkHook, record string) { h.chmod(filepath.Dir(record), 0o555) })
		h.wantRun("the stop back in the recorded state")
	})
	// Nothing can retire this record, so only the failing stop is asserted.
	t.Run("a read-only directory and record", func(t *testing.T) {
		failOn(t, func(h *checkHook, record string) {
			h.chmod(record, 0o444)
			h.chmod(filepath.Dir(record), 0o555)
		})
	})
}

const lockFailure = "acceptance-lock check failed (attempt 1 of 3): acceptance tests are locked and must be restored to their state at the merge base with origin/main. Changed locked paths:\n  " + lockedFile + "\n"

// The tree is clean and the commit has a valid record, so only the order of the
// two steps makes this fail: the lock is checked before the skip.
func TestCheckScriptLockFailsACommitWithARecordedPass(t *testing.T) {
	h := newCheckHook(t)
	base := h.git("rev-parse", "refs/remotes/origin/main")
	h.write(lockedFile, "package changed\n")
	h.commit("change the locked file")
	// While origin/main has the change too, the lock holds and the pass counts.
	h.git("update-ref", "refs/remotes/origin/main", "HEAD")
	h.write("work.txt", "more work\n")
	h.commit("more work")
	h.recordPass()

	h.git("update-ref", "refs/remotes/origin/main", base)
	h.wantStop("the stop with the lock broken", 2, false, lockFailure)
}

// A lock nobody could check is doubt, so a recorded pass does not skip then. The
// last stop proves that the record was good all along.
func TestCheckScriptRunsWhenTheLockCannotBeChecked(t *testing.T) {
	type step = func(h *checkHook)
	for name, tc := range map[string]struct {
		note            string
		disable, repair step
	}{
		"no merge base": {
			"note: acceptance-lock check skipped: no merge base with origin/main.\n",
			func(h *checkHook) {
				h.git("update-ref", "refs/test/base", "refs/remotes/origin/main")
				h.git("update-ref", "-d", "refs/remotes/origin/main")
			},
			func(h *checkHook) { h.git("update-ref", "refs/remotes/origin/main", "refs/test/base") },
		},
		"git diff fails": {
			"note: acceptance-lock check skipped: git diff against the merge base failed.\n",
			func(h *checkHook) { h.control("git-fail", "--diff-filter=MD") },
			func(h *checkHook) { h.clear("git-fail") },
		},
	} {
		t.Run(name, func(t *testing.T) {
			h := newCheckHook(t)
			h.recordPass()
			tc.disable(h)
			h.wantStop("the first stop without the lock check", 0, true, tc.note)
			h.wantStop("the second stop without the lock check", 0, true, tc.note)
			tc.repair(h)
			h.wantSkip("the stop with the lock checked again")
		})
	}
}

func TestCheckScriptSkipClearsTheAttemptCounter(t *testing.T) {
	h := newCheckHook(t)
	h.recordPass()
	// A lock failure counts an attempt and leaves the record alone.
	h.write(lockedFile, "package changed\n")
	h.wantStop("the stop with the lock broken", 2, false, lockFailure)
	counter := filepath.Join(h.ctl, "oh-my-graph-check", "s1.count")
	if _, err := os.Stat(counter); err != nil {
		t.Fatalf("premise: the lock failure should have counted an attempt: %v", err)
	}
	h.write(lockedFile, "package x\n")
	h.wantSkip("the stop with the lock restored")
	if _, err := os.Stat(counter); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the skip left the attempt counter behind (stat: %v)", err)
	}
}
