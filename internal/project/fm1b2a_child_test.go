package project

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/oioio-space/inkwell/internal/filelock"
)

// The re-executed test binary of the FM1b-2a crash and lease tests: it opens the project
// $INKWELL_PROJECT_CHILD_DIR of the folder $INKWELL_PROJECT_CHILD_BASE and acts as its mode says.
const (
	childModeEnv = "INKWELL_PROJECT_CHILD"
	childBaseEnv = "INKWELL_PROJECT_CHILD_BASE"
	childDirEnv  = "INKWELL_PROJECT_CHILD_DIR"
	// killExit is the exit code of a child ended by os.Exit inside a hook: no deferred cleanup ran.
	killExit = 7
)

// runChild is the body of the child. Modes: « kill:<subtest> » writes main.typ and is ended by
// os.Exit in the subtest's hook; « hold » opens the project, says « open », and holds it until its
// standard input closes; « trylock » locks .inkwell/lease and says « held », « free » or the error;
// « sleep » waits for its standard input to close.
func runChild(mode string) int {
	if mode == "sleep" {
		_, _ = io.Copy(io.Discard, os.Stdin)
		return 0
	}
	baseDir, dir := os.Getenv(childBaseEnv), os.Getenv(childDirEnv)
	if mode == "trylock" {
		f, err := os.OpenFile(filepath.Join(baseDir, dir, inkwellDir, leaseFile), os.O_RDWR, 0o600)
		if err == nil {
			err = filelock.TryLock(f)
		}
		switch {
		case err == nil:
			fmt.Println("free")
		case errors.Is(err, filelock.ErrHeld):
			fmt.Println("held")
		default:
			fmt.Println("error", err)
		}
		return 0
	}
	base, err := os.OpenRoot(baseDir)
	if err != nil {
		fmt.Println("error", err)
		return 2
	}
	p, err := Open(base, dir)
	if err != nil {
		fmt.Println("error", err)
		return 2
	}
	if mode == "hold" {
		fmt.Println("open")
		_, _ = io.Copy(io.Discard, os.Stdin)
		return 0
	}
	sub, ok := cutKill(mode)
	if !ok {
		return 2
	}
	p.hooks = killHooks(p, sub)
	err = p.WriteProjection(MainFile, []byte("v2\n"))
	fmt.Println("the write ended without the kill:", err)
	return 3
}

func cutKill(mode string) (string, bool) {
	const prefix = "kill:"
	if len(mode) <= len(prefix) || mode[:len(prefix)] != prefix {
		return "", false
	}
	return mode[len(prefix):], true
}

// killHooks ends the child at the step the subtest names, after her edit when it has one; a step
// inside a system call is set on p.sys.
func killHooks(p *Project, sub string) *projHooks {
	die := func(string) { os.Exit(killExit) }
	edit := func(rel string) { _ = p.root.WriteFile(rel, hersBytes, 0o600) }
	switch sub {
	case "before-mark":
		return &projHooks{afterPrepare: die}
	case "after-mark":
		return &projHooks{afterMark: die}
	case "after-exchange", "before-kept-move":
		h := &projHooks{beforePublish: edit, afterPublish: die}
		if sub == "before-kept-move" {
			h.afterPublish, h.beforeKept = nil, die
		}
		return h
	case "after-fallback-first-rename":
		p.sys.exchange = noExchange
		p.sys.rename = func(src, dst string) error {
			err := p.renameNative(src, dst)
			if err == nil && src == MainFile {
				os.Exit(killExit)
			}
			return err
		}
		return nil
	case "replacefile-1177":
		// ReplaceFileW killed once the replaced file is at the backup name: the state 1177 leaves.
		p.sys.replaceFile = replaceCode(func(rel, _, backup string) uint32 {
			if p.renameNative(rel, backup) == nil {
				os.Exit(killExit)
			}
			return codeUnableToMoveTwice
		})
		return nil
	}
	return &projHooks{afterPublish: die} // after-exchange-then-edited, -then-deleted, after-publish-absent
}

// child is a running re-executed test binary.
type child struct {
	cmd *exec.Cmd
	in  io.WriteCloser
	out *bufio.Reader
}

// startChild starts the test binary in mode on the project dir of baseDir.
func startChild(t *testing.T, mode, baseDir, dir string) *child {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^$") // #nosec G204 -- the test binary itself.
	cmd.Env = append(os.Environ(), childModeEnv+"="+mode, childBaseEnv+"="+baseDir, childDirEnv+"="+dir)
	in, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	c := &child{cmd: cmd, in: in, out: bufio.NewReader(out)}
	t.Cleanup(func() {
		_ = in.Close()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	return c
}

// line reads the next line the child prints.
func (c *child) line(t *testing.T) string {
	t.Helper()
	s, err := c.out.ReadString('\n')
	if err != nil {
		t.Fatalf("child: %q, %v", s, err)
	}
	return s[:len(s)-1]
}

// exitCode waits for the child and returns its exit code.
func (c *child) exitCode(t *testing.T) int {
	t.Helper()
	rest, _ := io.ReadAll(c.out)
	err := c.cmd.Wait()
	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		if ee.ExitCode() != killExit {
			t.Logf("child said %q", rest)
		}
		return ee.ExitCode()
	}
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("child said %q", rest)
	return 0
}
