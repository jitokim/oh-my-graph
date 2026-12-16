package runner

import (
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// swapHook replaces *hook with fn for the rest of the test.
func swapHook[T any](t *testing.T, hook *T, fn T) {
	t.Helper()
	old := *hook
	*hook = fn
	t.Cleanup(func() { *hook = old })
}

// raceCreateGoIgnore makes the exclusive .gitignore create lose a race: place
// stands in for the other node, then the create reports fs.ErrExist.
func raceCreateGoIgnore(t *testing.T, place func(path string)) {
	swapHook(t, &createGoIgnore, func(root *os.Root, rel string) error {
		place(filepath.Join(root.Name(), rel))
		return &fs.PathError{Op: "open", Path: rel, Err: fs.ErrExist}
	})
}

// writeFileOrFatal writes content to path.
func writeFileOrFatal(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// goIgnoreRaceSetups are the two create paths: the first create (no
// .gitignore yet) and the remove-then-recreate of a wrong one.
func goIgnoreRaceSetups() map[string]func(t *testing.T, cwd string) {
	return map[string]func(t *testing.T, cwd string){
		"first create": func(t *testing.T, cwd string) {
			if err := os.Mkdir(filepath.Join(cwd, codexGoDir), 0o755); err != nil {
				t.Fatal(err)
			}
		},
		"recreate": func(t *testing.T, cwd string) {
			if err := os.Mkdir(filepath.Join(cwd, codexGoDir), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFileOrFatal(t, filepath.Join(cwd, codexGoDir, ".gitignore"), "!wrong\n")
		},
	}
}

// TestCodexGoIgnoreRace_ExistThenStarIsAccepted: (a) the other node created
// the right .gitignore first, so this node's create fails EEXIST and the
// re-check accepts it.
func TestCodexGoIgnoreRace_ExistThenStarIsAccepted(t *testing.T) {
	for name, setup := range goIgnoreRaceSetups() {
		t.Run(name, func(t *testing.T) {
			cwd := t.TempDir()
			setup(t, cwd)
			raceCreateGoIgnore(t, func(path string) { writeFileOrFatal(t, path, "*\n") })

			if err := prepareCodexGoEnv(cwd); err != nil {
				t.Fatalf("a concurrently created `*` .gitignore was refused: %v", err)
			}
			ignore := filepath.Join(cwd, codexGoDir, ".gitignore")
			if got, err := os.ReadFile(ignore); err != nil || string(got) != "*\n" {
				t.Errorf(".gitignore = %q (err %v), want %q", got, err, "*\n")
			}
		})
	}
}

// TestCodexGoIgnoreRace_ExistThenSymlinkIsRefused: (b) what appeared in the
// race is a symlink; it is refused, not followed, and its target is untouched.
func TestCodexGoIgnoreRace_ExistThenSymlinkIsRefused(t *testing.T) {
	for name, setup := range goIgnoreRaceSetups() {
		t.Run(name, func(t *testing.T) {
			cwd, outside := t.TempDir(), t.TempDir()
			victim := filepath.Join(outside, "bashrc")
			writeFileOrFatal(t, victim, "*\n")
			setup(t, cwd)
			raceCreateGoIgnore(t, func(path string) { symlinkOrSkip(t, victim, path) })

			assertRefusedNaming(t, prepareCodexGoEnv(cwd), filepath.Join(cwd, codexGoDir, ".gitignore"))

			if got, err := os.ReadFile(victim); err != nil || string(got) != "*\n" {
				t.Errorf("the symlink's target changed: %q (err %v)", got, err)
			}
		})
	}
}

// TestCodexGoIgnoreRace_ExistThenOtherContentIsRefused: (c) a regular file
// with anything but `*` fails the node as the create's EEXIST did.
func TestCodexGoIgnoreRace_ExistThenOtherContentIsRefused(t *testing.T) {
	for name, setup := range goIgnoreRaceSetups() {
		t.Run(name, func(t *testing.T) {
			cwd := t.TempDir()
			setup(t, cwd)
			raceCreateGoIgnore(t, func(path string) { writeFileOrFatal(t, path, "*\n!keep\n") })

			assertRefusedNaming(t, prepareCodexGoEnv(cwd), filepath.Join(cwd, codexGoDir, ".gitignore"))
		})
	}
}

// TestCodexGoIgnoreRace_RemoveNotExistGoesOnToCreate: the other node removed
// the wrong .gitignore first, so this node's Remove reports fs.ErrNotExist
// and it goes on to create the file.
func TestCodexGoIgnoreRace_RemoveNotExistGoesOnToCreate(t *testing.T) {
	cwd := t.TempDir()
	goIgnoreRaceSetups()["recreate"](t, cwd)
	swapHook(t, &removeGoIgnore, func(root *os.Root, rel string) error {
		if err := root.Remove(rel); err != nil {
			t.Fatal(err)
		}
		return &fs.PathError{Op: "remove", Path: rel, Err: fs.ErrNotExist}
	})

	if err := prepareCodexGoEnv(cwd); err != nil {
		t.Fatalf("a .gitignore already removed by another node failed the node: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(cwd, codexGoDir, ".gitignore")); err != nil || string(got) != "*\n" {
		t.Errorf(".gitignore = %q (err %v), want %q", got, err, "*\n")
	}
}

// TestCodexGoIgnoreRace_RemoveNotExistThenCreateExist: both races in a row —
// the other node removed the file and then created the right one — still
// succeed; a wrong one created in between still fails.
func TestCodexGoIgnoreRace_RemoveNotExistThenCreateExist(t *testing.T) {
	for content, wantOK := range map[string]bool{"*\n": true, "!other\n": false} {
		t.Run(content, func(t *testing.T) {
			cwd := t.TempDir()
			goIgnoreRaceSetups()["recreate"](t, cwd)
			swapHook(t, &removeGoIgnore, func(root *os.Root, rel string) error {
				if err := root.Remove(rel); err != nil {
					t.Fatal(err)
				}
				return &fs.PathError{Op: "remove", Path: rel, Err: fs.ErrNotExist}
			})
			raceCreateGoIgnore(t, func(path string) { writeFileOrFatal(t, path, content) })

			err := prepareCodexGoEnv(cwd)
			if wantOK && err != nil {
				t.Fatalf("prepareChildEnv: %v", err)
			}
			if !wantOK {
				assertRefusedNaming(t, err, filepath.Join(cwd, codexGoDir, ".gitignore"))
			}
		})
	}
}

// TestCodexGoDirRace_MkdirExist: (d) for each of the three directories, a
// Mkdir that loses the race to another node accepts the real directory it
// made and refuses a symlink, whose target stays empty.
func TestCodexGoDirRace_MkdirExist(t *testing.T) {
	for _, rel := range []string{codexGoDir, filepath.Join(codexGoDir, "cache"), filepath.Join(codexGoDir, "tmp")} {
		t.Run(rel+"/directory", func(t *testing.T) {
			cwd := t.TempDir()
			raceMkdirGoDir(t, rel, func(path string) {
				if err := os.Mkdir(path, 0o755); err != nil {
					t.Fatal(err)
				}
			})

			if err := prepareCodexGoEnv(cwd); err != nil {
				t.Fatalf("a concurrently created directory %s was refused: %v", rel, err)
			}
			if info, err := os.Lstat(filepath.Join(cwd, rel)); err != nil || !info.IsDir() {
				t.Errorf("%s is not a directory after preparation: %v", rel, err)
			}
		})
		t.Run(rel+"/symlink", func(t *testing.T) {
			cwd, outside := t.TempDir(), t.TempDir()
			raceMkdirGoDir(t, rel, func(path string) { symlinkOrSkip(t, outside, path) })

			assertRefusedNaming(t, prepareCodexGoEnv(cwd), filepath.Join(cwd, rel))
			assertEmptyDir(t, outside)
		})
	}
}

// raceMkdirGoDir makes the Mkdir of target lose a race: place stands in for
// the other node, then the Mkdir reports fs.ErrExist. Other directories are
// created as usual.
func raceMkdirGoDir(t *testing.T, target string, place func(path string)) {
	swapHook(t, &mkdirGoDir, func(root *os.Root, rel string) error {
		if rel != target {
			return root.Mkdir(rel, 0o755)
		}
		place(filepath.Join(root.Name(), rel))
		return &fs.PathError{Op: "mkdir", Path: rel, Err: fs.ErrExist}
	})
}
