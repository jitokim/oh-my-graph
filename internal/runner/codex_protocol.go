package runner

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const defaultCodexBinary = "codex"

type codexProtocol struct{}

func (codexProtocol) runtime() Runtime { return RuntimeCodex }
func (codexProtocol) binary() string   { return defaultCodexBinary }

// appendsCompoundShellRule is always false: CompoundShellRule answers how
// Claude's dontAsk matches a Bash prefix rule, which codex has no counterpart
// of, and codex's argv never carries it (#380).
func (codexProtocol) appendsCompoundShellRule(NodeInvocation) bool { return false }

// costIncludesResumedSession is always false: codex reports no USD total at
// all (CostUnknown), so there is no figure for the scheduler to correct.
func (codexProtocol) costIncludesResumedSession(NodeInvocation) bool { return false }

func (codexProtocol) prepareSession(_ *NodeInvocation) string {
	return ""
}

func (codexProtocol) sessionFromLine(line []byte) string {
	var event codexEvent
	if json.Unmarshal(line, &event) == nil && event.Type == "thread.started" {
		return event.ThreadID
	}
	return ""
}

// buildArgs deliberately ignores NodeInvocation.Model, and this silence is a
// decision rather than an omission. Codex carries the SAME defect Claude did —
// `--ignore-user-config` above withholds $CODEX_HOME/config.toml, which is where
// the operator's `model` key lives — and the mechanism to repair it exists
// (`codex exec` takes a model flag, and `-c model="..."` overrides the same
// key). It is not used, for one reason: no codex node's model is observable in
// this repository's corpus at all — a codex thread writes no
// ~/.claude/projects transcript — so shipping it would be a fix for a
// population nobody has measured. It also needs a second foreign schema in a
// second format (TOML, and the repo has no dependency for one).
//
// So Codex is the documented-asymmetry runtime here, beside ADR 0009's session
// limits and ADR 0026's budget_usd (ADR 0037 §2.6): docs/LIMITATIONS.md states
// the absence where the user meets it, and the research above is written down
// here and in ADR 0037 §2.6 so the next person does not re-derive it. The
// follow-up itself is carried in the operator's private backlog (oh-my-graph-hq
// notes/open.md), not in the public tracker.
func (codexProtocol) buildArgs(spec NodeInvocation) []string {
	args := []string{
		"exec",
		"--json",
		"--color", "never",
		"--skip-git-repo-check",
		"--sandbox", CodexSandbox(spec.PermissionMode),
		"--config", `approval_policy="never"`,
	}
	if spec.Policy.SettingSources != nil {
		args = append(args,
			"--ignore-user-config",
			"--ignore-rules",
			"--config", "project_doc_max_bytes=0",
			"--config", "mcp_servers={}",
		)
	}
	if spec.ResumeSession != "" {
		return append(args, "resume", spec.ResumeSession, spec.Prompt)
	}
	return append(args, spec.Prompt)
}

// CodexSandbox is the filesystem sandbox Codex receives for one graph
// permission_mode. It is exported so the CLI can describe the exact policy it
// will execute instead of presenting Claude's granular tool grants as if
// Codex enforced them.
func CodexSandbox(permissionMode string) string {
	switch permissionMode {
	case "plan":
		return "read-only"
	case "bypassPermissions":
		return "danger-full-access"
	default:
		return "workspace-write"
	}
}

// codexGoDir is the directory, relative to a workspace-write node's working
// directory, that holds the Go build cache and temp dir the engine points the
// node's child at (#457).
const codexGoDir = ".oh-my-graph-go"

// prepareChildEnv gives a workspace-write node a Go build cache and Go temp dir
// INSIDE its working directory, and returns the GOCACHE and GOTMPDIR entries
// that point there. The sandbox makes everything outside the workspace
// read-only, so Go's defaults (~/.cache/go-build and the system temp dir) leave
// such a node unable to build or test any Go at all (#457).
//
// Both directories are created before the spawn, because Go refuses a GOTMPDIR
// that does not exist, and a `.gitignore` holding `*` makes git ignore the
// directory and everything in it, itself included — written as a file, so
// nothing touches `.git` and no process is started. The cache starts empty in
// every working directory, so a node's first build is a cold one.
//
// This runs in the engine, outside the sandbox, on paths an earlier node or
// the repository itself controls. So everything under the working directory
// goes through an os.Root opened on it, and each of the four paths is Lstat-ed
// parent first and refused if it is a symlink — even one pointing inside the
// workspace — or the wrong kind of file: a node cannot redirect the engine's
// writes outside the workspace. A missing directory is created one level at a
// time, and an existing `.gitignore` already holding `*` is left untouched.
//
// Two nodes may prepare the same working directory at once. When a create
// finds its path already made by the other one, the path is Lstat-ed once
// more: a real directory, or a regular `.gitignore` holding exactly `*`, is
// accepted; anything else fails as before. A `.gitignore` the other node
// already removed is simply created.
//
// The sandbox itself is unchanged: a read-only node cannot write the
// directories and a danger-full-access node can already reach the defaults,
// so neither gets anything here. Any failure is returned naming the path, and
// the node fails rather than spawning without the variables.
func (codexProtocol) prepareChildEnv(spec NodeInvocation) (env []string, err error) {
	if CodexSandbox(spec.PermissionMode) != "workspace-write" {
		return nil, nil
	}
	cwd, err := filepath.Abs(spec.Cwd)
	if err != nil {
		return nil, fmt.Errorf("codex run: resolve working directory %q for the Go cache: %w", spec.Cwd, err)
	}
	goDir := filepath.Join(cwd, codexGoDir)
	if err := os.MkdirAll(cwd, 0o755); err != nil {
		return nil, fmt.Errorf("codex run: create Go directory %s: %w", goDir, err)
	}
	root, err := os.OpenRoot(cwd)
	if err != nil {
		return nil, fmt.Errorf("codex run: create Go directory %s: %w", goDir, err)
	}
	defer func() {
		if closeErr := root.Close(); closeErr != nil && err == nil {
			env, err = nil, fmt.Errorf("codex run: close %s: %w", cwd, closeErr)
		}
	}()
	for _, rel := range []string{codexGoDir, filepath.Join(codexGoDir, "cache"), filepath.Join(codexGoDir, "tmp")} {
		if err := ensureGoDir(root, rel); err != nil {
			return nil, fmt.Errorf("codex run: create Go directory %s: %w", filepath.Join(cwd, rel), err)
		}
	}
	ignore := filepath.Join(codexGoDir, ".gitignore")
	if err := ensureGoIgnore(root, ignore); err != nil {
		return nil, fmt.Errorf("codex run: write %s: %w", filepath.Join(cwd, ignore), err)
	}
	return []string{"GOCACHE=" + filepath.Join(goDir, "cache"), "GOTMPDIR=" + filepath.Join(goDir, "tmp")}, nil
}

// ensureGoDir makes rel a real directory under root: an existing directory is
// kept, a missing one is created (its parent already checked), and a symlink
// or non-directory is refused without being followed. A Mkdir that finds rel
// already there — another node preparing the same working directory got to it
// first — re-Lstats it once, and accepts it only as a real directory.
func ensureGoDir(root *os.Root, rel string) error {
	info, err := root.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		err = mkdirGoDir(root, rel)
		if err == nil {
			return nil
		}
		if !errors.Is(err, fs.ErrExist) {
			return err
		}
		info, err = root.Lstat(rel)
	}
	if err != nil {
		return err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return errors.New("refusing a symlink")
	case !info.IsDir():
		return fmt.Errorf("exists and is not a directory (mode %s)", info.Mode())
	}
	return nil
}

// mkdirGoDir, createGoIgnore and removeGoIgnore are the three steps another
// node preparing the same working directory can race; tests swap them to
// stage that race deterministically.
var (
	mkdirGoDir     = func(root *os.Root, rel string) error { return root.Mkdir(rel, 0o755) }
	createGoIgnore = func(root *os.Root, rel string) error { return writeGoIgnore(root, rel, os.O_CREATE|os.O_EXCL) }
	removeGoIgnore = func(root *os.Root, rel string) error { return root.Remove(rel) }
)

// codexGoIgnore is the .gitignore content that makes git ignore the Go
// directory and everything in it, itself included.
const codexGoIgnore = "*\n"

// ensureGoIgnore makes rel a regular file under root holding codexGoIgnore. A
// file already holding it is left untouched; a symlink or non-regular file is
// refused. Any other regular file is removed and a fresh one created in its
// place, never truncated: it may be a hard link to a file outside the
// workspace, and removing only drops the directory entry. Creation is
// exclusive, so it does not follow a symlink put there since the Lstat.
//
// Two nodes may prepare the same working directory at once. A Remove that
// finds the file already gone goes on to the create, and a create that finds
// the file already there (see ensureFreshGoIgnore) re-checks it once.
func ensureGoIgnore(root *os.Root, rel string) error {
	holds, err := goIgnoreHolds(root, rel)
	if errors.Is(err, fs.ErrNotExist) {
		return ensureFreshGoIgnore(root, rel)
	}
	if err != nil || holds {
		return err
	}
	if err := removeGoIgnore(root, rel); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return ensureFreshGoIgnore(root, rel)
}

// ensureFreshGoIgnore creates rel exclusively. If it already exists — another
// node created it between this node's check and its create — it is Lstat-ed
// once more and accepted only as a regular file, not a symlink, holding
// exactly codexGoIgnore; anything else fails as the create did. There is no
// retry loop.
func ensureFreshGoIgnore(root *os.Root, rel string) error {
	err := createGoIgnore(root, rel)
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	holds, checkErr := goIgnoreHolds(root, rel)
	if checkErr != nil {
		return checkErr
	}
	if !holds {
		return err
	}
	return nil
}

// goIgnoreHolds Lstats rel under root, refuses a symlink or non-regular file,
// and reports whether the file holds exactly codexGoIgnore, reading at most
// one byte more than that.
func goIgnoreHolds(root *os.Root, rel string) (bool, error) {
	info, err := root.Lstat(rel)
	if err != nil {
		return false, err
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		return false, errors.New("refusing a symlink")
	case !info.Mode().IsRegular():
		return false, fmt.Errorf("exists and is not a regular file (mode %s)", info.Mode())
	}
	f, err := root.Open(rel)
	if err != nil {
		return false, err
	}
	content, err := io.ReadAll(io.LimitReader(f, int64(len(codexGoIgnore))+1))
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return false, err
	}
	return string(content) == codexGoIgnore, nil
}

func writeGoIgnore(root *os.Root, rel string, flag int) error {
	f, err := root.OpenFile(rel, os.O_WRONLY|flag, 0o644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(codexGoIgnore)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	return err
}

type codexEvent struct {
	Type     string          `json:"type"`
	ThreadID string          `json:"thread_id"`
	Item     codexItem       `json:"item"`
	Usage    TokenUsage      `json:"usage"`
	Error    json.RawMessage `json:"error"`
}

type codexItem struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (codexProtocol) parse(stdout, stderr []byte, sessionStarted func(string)) (NodeOutcome, error) {
	return parseCodexJSONL(stdout, stderr, sessionStarted)
}

func parseCodexJSONL(stdout, stderr []byte, sessionStarted func(string)) (NodeOutcome, error) {
	trimmed := strings.TrimSpace(string(stdout))
	if trimmed == "" {
		return NodeOutcome{}, codexOutputError("codex produced no output", trimmed, stderr, nil)
	}

	outcome := NodeOutcome{CostUnknown: true}
	terminal := false
	failed := false
	for index, line := range strings.Split(trimmed, "\n") {
		var event codexEvent
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return NodeOutcome{}, codexOutputError(fmt.Sprintf("codex output line %d was not a JSON event", index+1), trimmed, stderr, err)
		}
		switch event.Type {
		case "thread.started":
			if event.ThreadID == "" {
				return NodeOutcome{}, codexOutputError("codex thread.started omitted thread_id", trimmed, stderr, nil)
			}
			if outcome.SessionID == "" {
				outcome.SessionID = event.ThreadID
				if sessionStarted != nil {
					sessionStarted(event.ThreadID)
				}
			}
		case "item.completed":
			if event.Item.Type == "agent_message" {
				outcome.Result = event.Item.Text
			}
		case "turn.completed":
			terminal = true
			outcome.Usage = event.Usage
		case "turn.failed":
			terminal = true
			failed = true
			outcome.ExitCode = 1
			outcome.FailureCause = codexFailureMessage(event.Error)
		}
	}
	if outcome.SessionID == "" {
		return NodeOutcome{}, codexOutputError("codex output contained no thread.started event", trimmed, stderr, nil)
	}
	if !terminal {
		return NodeOutcome{}, codexOutputError("codex output contained no terminal turn event", trimmed, stderr, nil)
	}
	if !failed && strings.TrimSpace(outcome.Result) == "" {
		return NodeOutcome{}, codexOutputError("codex completed without an agent message", trimmed, stderr, nil)
	}
	return outcome, nil
}

func codexFailureMessage(raw json.RawMessage) string {
	if len(raw) == 0 {
		return "codex turn failed"
	}
	var object struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &object) == nil && object.Message != "" {
		return flattenLines(object.Message)
	}
	var message string
	if json.Unmarshal(raw, &message) == nil && message != "" {
		return flattenLines(message)
	}
	return flattenLines(string(raw))
}

func codexOutputError(reason, output string, stderr []byte, err error) *NodeOutputError {
	return &NodeOutputError{
		Runtime: string(RuntimeCodex),
		Reason:  reason,
		Output:  output,
		Stderr:  tailOf(stderr, maxStderrInError),
		Err:     err,
	}
}
