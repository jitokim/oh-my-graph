package runner

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// envValues returns every value env carries for key, in order, so an
// assertion can tell "set once" from "set twice and the last one wins".
func envValues(env []string, key string) []string {
	var values []string
	for _, kv := range env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			values = append(values, v)
		}
	}
	return values
}

// buildPreparedCmd runs the two steps Run takes before a spawn — the
// protocol's child-env preparation, then buildCmd — without spawning.
func buildPreparedCmd(t *testing.T, r *CLIRunner, spec NodeInvocation) []string {
	t.Helper()
	if err := r.prepareChildEnv(&spec); err != nil {
		t.Fatalf("prepareChildEnv: %v", err)
	}
	return r.buildCmd(context.Background(), spec).Env
}

// TestCodexWorkspaceWrite_GetsAnInWorkspaceGoCache is #457: a workspace-write
// codex node's sandbox makes ~/.cache/go-build and the system temp dir
// read-only, so the engine points GOCACHE and GOTMPDIR inside the node's
// working directory, creates both, and makes git ignore them.
//
// The runner's tests never shell out to git, so "git ignores it" is pinned as
// the .gitignore's content: a lone `*` ignores the directory's every entry,
// the .gitignore itself included.
func TestCodexWorkspaceWrite_GetsAnInWorkspaceGoCache(t *testing.T) {
	cwd := t.TempDir()
	r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string { return []string{"PATH=/usr/bin"} }))

	env := buildPreparedCmd(t, r, NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: "dontAsk"})

	root := filepath.Join(cwd, ".oh-my-graph-go")
	for key, want := range map[string]string{
		"GOCACHE":  filepath.Join(root, "cache"),
		"GOTMPDIR": filepath.Join(root, "tmp"),
	} {
		got := envValues(env, key)
		if !reflect.DeepEqual(got, []string{want}) {
			t.Fatalf("%s = %q, want exactly %q", key, got, want)
		}
		if !filepath.IsAbs(got[0]) || !strings.HasPrefix(got[0], cwd+string(filepath.Separator)) {
			t.Errorf("%s = %q is not an absolute path inside the working directory %q", key, got[0], cwd)
		}
		if info, err := os.Stat(want); err != nil || !info.IsDir() {
			t.Errorf("%s directory %q was not created before the spawn: %v", key, want, err)
		}
	}
	ignore, err := os.ReadFile(filepath.Join(root, ".gitignore"))
	if err != nil {
		t.Fatalf("read .gitignore: %v", err)
	}
	if string(ignore) != "*\n" {
		t.Errorf(".gitignore = %q, want the single line %q", ignore, "*")
	}
	if !containsEnv(env, "PATH=/usr/bin") {
		t.Errorf("the parent environment did not survive: %q", env)
	}
}

// TestCodexWorkspaceWrite_RelativeCwdIsMadeAbsolute: a relative cwd is the
// process's own, and a relative GOCACHE is one Go rejects outright.
func TestCodexWorkspaceWrite_RelativeCwdIsMadeAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string { return nil }))

	env := buildPreparedCmd(t, r, NodeInvocation{Prompt: testPrompt, Cwd: "work", PermissionMode: "acceptEdits"})

	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "work", ".oh-my-graph-go", "cache")
	if got := envValues(env, "GOCACHE"); !reflect.DeepEqual(got, []string{want}) {
		t.Errorf("GOCACHE = %q, want %q", got, want)
	}
}

// TestCodexWorkspaceWrite_OverridesTheOperatorsGoCache: the operator's own
// GOCACHE/GOTMPDIR lie outside the workspace as surely as the defaults do, so
// the engine's values replace them rather than sitting beside them.
func TestCodexWorkspaceWrite_OverridesTheOperatorsGoCache(t *testing.T) {
	cwd := t.TempDir()
	r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string {
		return []string{"GOCACHE=/home/dev/.cache/go-build", "GOTMPDIR=/var/tmp", "HOME=/home/dev"}
	}))

	env := buildPreparedCmd(t, r, NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: "dontAsk"})

	if got, want := envValues(env, "GOCACHE"), []string{filepath.Join(cwd, ".oh-my-graph-go", "cache")}; !reflect.DeepEqual(got, want) {
		t.Errorf("GOCACHE = %q, want only %q", got, want)
	}
	if got, want := envValues(env, "GOTMPDIR"), []string{filepath.Join(cwd, ".oh-my-graph-go", "tmp")}; !reflect.DeepEqual(got, want) {
		t.Errorf("GOTMPDIR = %q, want only %q", got, want)
	}
	if !containsEnv(env, "HOME=/home/dev") {
		t.Errorf("an unrelated variable was dropped: %q", env)
	}
}

// TestCodexWorkspaceWrite_StillScrubsProviderKeys: the added entries go
// through childenv.Scrub with the rest, so the subscription-auth guarantee is
// untouched by them.
func TestCodexWorkspaceWrite_StillScrubsProviderKeys(t *testing.T) {
	r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string {
		return []string{"OPENAI_API_KEY=sk-should-be-scrubbed", "CODEX_API_KEY=sk-should-be-scrubbed", "PATH=/usr/bin"}
	}))

	env := buildPreparedCmd(t, r, NodeInvocation{Prompt: testPrompt, Cwd: t.TempDir(), PermissionMode: "dontAsk"})

	for _, kv := range env {
		if key, _, _ := strings.Cut(kv, "="); key == "OPENAI_API_KEY" || key == "CODEX_API_KEY" {
			t.Errorf("provider API variable leaked into child env: %q", kv)
		}
	}
}

// TestCodexReadOnlyAndFullAccess_GetNoGoCache: a read-only node could not
// write the directories and a danger-full-access node already reaches the
// defaults, so neither gets a variable or a directory.
func TestCodexReadOnlyAndFullAccess_GetNoGoCache(t *testing.T) {
	for _, mode := range []string{"plan", "bypassPermissions"} {
		t.Run(mode, func(t *testing.T) {
			cwd := t.TempDir()
			parent := []string{"GOCACHE=/home/dev/.cache/go-build", "PATH=/usr/bin"}
			r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string { return parent }))

			env := buildPreparedCmd(t, r, NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: mode})

			if !reflect.DeepEqual(env, parent) {
				t.Errorf("child env = %q, want the parent's unchanged %q", env, parent)
			}
			if _, err := os.Stat(filepath.Join(cwd, ".oh-my-graph-go")); !os.IsNotExist(err) {
				t.Errorf("a %s node created .oh-my-graph-go (stat err = %v)", mode, err)
			}
		})
	}
}

// TestClaude_EnvAndArgvUnchangedByTheGoCache: the Go cache is a codex
// sandbox repair; a claude node's environment is the scrubbed parent one and
// its argv is what it was, in every permission mode.
func TestClaude_EnvAndArgvUnchangedByTheGoCache(t *testing.T) {
	parent := []string{"GOCACHE=/home/dev/.cache/go-build", "GOTMPDIR=/var/tmp", "PATH=/usr/bin"}
	for _, mode := range []string{"plan", "acceptEdits", "dontAsk", "bypassPermissions"} {
		t.Run(mode, func(t *testing.T) {
			cwd := t.TempDir()
			r := NewCLIRunner(RuntimeClaude, withEnviron(func() []string { return parent }))
			spec := NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: mode, ResumeSession: "sess-1"}

			before := r.buildCmd(context.Background(), spec).Args
			env := buildPreparedCmd(t, r, spec)
			after := r.buildCmd(context.Background(), spec).Args

			if !reflect.DeepEqual(env, parent) {
				t.Errorf("claude child env = %q, want the parent's unchanged %q", env, parent)
			}
			if !reflect.DeepEqual(before, after) {
				t.Errorf("claude argv changed: %q -> %q", before, after)
			}
			if _, err := os.Stat(filepath.Join(cwd, ".oh-my-graph-go")); !os.IsNotExist(err) {
				t.Errorf("a claude node created .oh-my-graph-go (stat err = %v)", err)
			}
		})
	}
}

// TestCodexWorkspaceWrite_UnpreparableCwdFailsTheNodeNamingThePath: a cwd
// under a regular file cannot hold the directories, and the node fails with
// an error naming the path instead of spawning without the variables. The
// stub records whether it ever ran.
func TestCodexWorkspaceWrite_UnpreparableCwdFailsTheNodeNamingThePath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the stub is a shebang script; this pins the unix path")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ran := filepath.Join(dir, "ran")
	stub := writeStub(t, "#!/bin/sh\ntouch '"+ran+"'\n")
	r := NewCLIRunner(RuntimeCodex, WithBinary(stub))

	cwd := filepath.Join(file, "work")
	_, err := r.Run(context.Background(), NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: "dontAsk"})

	if err == nil {
		t.Fatal("Run succeeded with a working directory under a regular file")
	}
	if want := filepath.Join(cwd, ".oh-my-graph-go"); !strings.Contains(err.Error(), want) {
		t.Errorf("error %q does not name the path %q", err, want)
	}
	if _, statErr := os.Stat(ran); !os.IsNotExist(statErr) {
		t.Error("the child was spawned although its Go directories could not be prepared")
	}
}

// symlinkOrSkip makes link point at target, skipping where the platform will
// not let the test create a symlink.
func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("cannot create a symlink here: %v", err)
	}
}

// prepareCodexGoEnv runs the codex protocol's preparation for a
// workspace-write node in cwd and returns its error.
func prepareCodexGoEnv(cwd string) error {
	r := NewCLIRunner(RuntimeCodex, withEnviron(func() []string { return nil }))
	spec := NodeInvocation{Prompt: testPrompt, Cwd: cwd, PermissionMode: "dontAsk"}
	return r.prepareChildEnv(&spec)
}

// assertRefusedNaming fails unless err is a refusal naming path.
func assertRefusedNaming(t *testing.T, err error, path string) {
	t.Helper()
	if err == nil {
		t.Fatalf("prepareChildEnv followed the symlink at %s instead of refusing it", path)
	}
	if !strings.Contains(err.Error(), path) {
		t.Errorf("error %q does not name the path %q", err, path)
	}
}

// assertEmptyDir fails unless dir exists and holds nothing.
func assertEmptyDir(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Errorf("the engine wrote outside the workspace, into %s: %v", dir, entries)
	}
}

// TestCodexWorkspaceWrite_GitignoreSymlinkOutsideIsRefused: the engine runs
// outside the sandbox, so a .gitignore an earlier node pointed at a file
// outside the workspace must not be overwritten through the link.
func TestCodexWorkspaceWrite_GitignoreSymlinkOutsideIsRefused(t *testing.T) {
	cwd, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "bashrc")
	if err := os.WriteFile(victim, []byte("export KEEP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cwd, ".oh-my-graph-go"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cwd, ".oh-my-graph-go", ".gitignore")
	symlinkOrSkip(t, victim, link)

	assertRefusedNaming(t, prepareCodexGoEnv(cwd), link)

	if got, err := os.ReadFile(victim); err != nil || string(got) != "export KEEP=1\n" {
		t.Errorf("the file outside the workspace changed: %q (err %v)", got, err)
	}
}

// TestCodexWorkspaceWrite_GoDirSymlinkOutsideIsRefused: .oh-my-graph-go
// itself linked outside would put cache/, tmp/ and .gitignore there.
func TestCodexWorkspaceWrite_GoDirSymlinkOutsideIsRefused(t *testing.T) {
	cwd, outside := t.TempDir(), t.TempDir()
	link := filepath.Join(cwd, ".oh-my-graph-go")
	symlinkOrSkip(t, outside, link)

	assertRefusedNaming(t, prepareCodexGoEnv(cwd), link)
	assertEmptyDir(t, outside)
}

// TestCodexWorkspaceWrite_CacheSymlinkOutsideIsRefused: a link one level
// down is refused the same way.
func TestCodexWorkspaceWrite_CacheSymlinkOutsideIsRefused(t *testing.T) {
	cwd, outside := t.TempDir(), t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, ".oh-my-graph-go"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(cwd, ".oh-my-graph-go", "cache")
	symlinkOrSkip(t, outside, link)

	assertRefusedNaming(t, prepareCodexGoEnv(cwd), link)
	assertEmptyDir(t, outside)
}

// TestCodexWorkspaceWrite_SymlinkInsideTheWorkspaceIsRefusedToo: the rule is
// "never follow", not "follow if it stays inside".
func TestCodexWorkspaceWrite_SymlinkInsideTheWorkspaceIsRefusedToo(t *testing.T) {
	cwd := t.TempDir()
	elsewhere := filepath.Join(cwd, "elsewhere")
	for _, dir := range []string{filepath.Join(cwd, ".oh-my-graph-go", "cache"), elsewhere} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(cwd, ".oh-my-graph-go", "tmp")
	symlinkOrSkip(t, elsewhere, link)

	assertRefusedNaming(t, prepareCodexGoEnv(cwd), link)
	assertEmptyDir(t, elsewhere)
}

// TestCodexWorkspaceWrite_NoSymlinkExistingSetupIsReused: a second node in the
// same working directory finds the directories and a correct .gitignore, and
// the .gitignore is left as it was.
func TestCodexWorkspaceWrite_NoSymlinkExistingSetupIsReused(t *testing.T) {
	cwd := t.TempDir()
	if err := prepareCodexGoEnv(cwd); err != nil {
		t.Fatalf("first preparation: %v", err)
	}
	ignore := filepath.Join(cwd, ".oh-my-graph-go", ".gitignore")
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(ignore, old, old); err != nil {
		t.Fatal(err)
	}

	if err := prepareCodexGoEnv(cwd); err != nil {
		t.Fatalf("reusing an existing setup: %v", err)
	}

	info, err := os.Lstat(ignore)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(old) {
		t.Errorf(".gitignore was rewritten (mtime %v, want %v)", info.ModTime(), old)
	}
	if got, err := os.ReadFile(ignore); err != nil || string(got) != "*\n" {
		t.Errorf(".gitignore = %q (err %v), want %q", got, err, "*\n")
	}
}

// TestCodexWorkspaceWrite_NoSymlinkWrongGitignoreIsRewritten: a regular
// .gitignore with other content is put back to `*`.
func TestCodexWorkspaceWrite_NoSymlinkWrongGitignoreIsRewritten(t *testing.T) {
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, ".oh-my-graph-go"), 0o755); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(cwd, ".oh-my-graph-go", ".gitignore")
	if err := os.WriteFile(ignore, []byte("!keep-me\nand-more-than-before\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := prepareCodexGoEnv(cwd); err != nil {
		t.Fatalf("prepareChildEnv: %v", err)
	}

	if got, err := os.ReadFile(ignore); err != nil || string(got) != "*\n" {
		t.Errorf(".gitignore = %q (err %v), want %q", got, err, "*\n")
	}
}

// TestCodexWorkspaceWrite_NoSymlinkHardlinkedGitignoreLeavesOutsideFile: Lstat
// sees a hard link as an ordinary file, so a .gitignore hard-linked to a file
// outside the workspace must be replaced, not written through.
func TestCodexWorkspaceWrite_NoSymlinkHardlinkedGitignoreLeavesOutsideFile(t *testing.T) {
	cwd, outside := t.TempDir(), t.TempDir()
	victim := filepath.Join(outside, "bashrc")
	if err := os.WriteFile(victim, []byte("export KEEP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(cwd, ".oh-my-graph-go"), 0o755); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(cwd, ".oh-my-graph-go", ".gitignore")
	if err := os.Link(victim, ignore); err != nil {
		t.Skipf("cannot create a hard link here: %v", err)
	}

	if err := prepareCodexGoEnv(cwd); err != nil {
		t.Fatalf("prepareChildEnv: %v", err)
	}

	if got, err := os.ReadFile(victim); err != nil || string(got) != "export KEEP=1\n" {
		t.Errorf("the file outside the workspace changed: %q (err %v)", got, err)
	}
	if got, err := os.ReadFile(ignore); err != nil || string(got) != "*\n" {
		t.Errorf(".gitignore = %q (err %v), want %q", got, err, "*\n")
	}
}
