//go:build unix

package filelock

import (
	"bufio"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"
)

// childEnv makes the test binary a holder of the lock file it names: it locks the file, prints
// « locked », then waits for its standard input to close.
const childEnv = "INKWELL_FILELOCK_CHILD"

func TestMain(m *testing.M) {
	if name := os.Getenv(childEnv); name != "" {
		os.Exit(runChild(name))
	}
	os.Exit(m.Run())
}

func runChild(name string) int {
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return 2
	}
	if err := TryLock(f); err != nil {
		return 3
	}
	_, _ = os.Stdout.WriteString("locked\n")
	_, _ = bufio.NewReader(os.Stdin).ReadString('\n')
	return 0
}

// open opens name for locking, closed at the end of the test.
func open(t *testing.T, name string) *os.File {
	t.Helper()
	f, err := os.OpenFile(name, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

// TestTryLockHeldAndReleased: a second open file of a held lock gets ErrHeld; closing the first, or
// killing the process that holds it, frees it; a file system without locks fails closed (ErrNoLock,
// never ErrHeld), and any other failure is neither.
func TestTryLockHeldAndReleased(t *testing.T) {
	name := filepath.Join(t.TempDir(), "lease")
	a := open(t, name)
	if err := TryLock(a); err != nil {
		t.Fatalf("TryLock(first) = %v", err)
	}
	b := open(t, name)
	if err := TryLock(b); !errors.Is(err, ErrHeld) {
		t.Fatalf("TryLock(second open file) = %v, want ErrHeld", err)
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	if err := TryLock(b); err != nil {
		t.Fatalf("TryLock after the holder closed = %v, want nil", err)
	}
	_ = b.Close()

	// A holder process killed: the kernel frees its lock.
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^$") // #nosec G204 -- the test binary itself.
	cmd.Env = append(os.Environ(), childEnv+"="+name)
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
	defer func() { _ = in.Close() }()
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "locked\n" {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("child said %q, %v; want locked", line, err)
	}
	c := open(t, name)
	if err := TryLock(c); !errors.Is(err, ErrHeld) {
		t.Errorf("TryLock while another process holds it = %v, want ErrHeld", err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait()
	if err := TryLock(c); err != nil {
		t.Errorf("TryLock after the holder was killed = %v, want nil", err)
	}

	// Fail closed where the file system refuses locks.
	for _, tt := range []struct {
		in   error
		want error
	}{
		{nil, nil},
		{unix.EWOULDBLOCK, ErrHeld},
		{unix.ENOLCK, ErrNoLock},
		{unix.EOPNOTSUPP, ErrNoLock},
	} {
		if got := lockError(tt.in); !errors.Is(got, tt.want) || (tt.want == nil) != (got == nil) {
			t.Errorf("lockError(%v) = %v, want %v", tt.in, got, tt.want)
		}
	}
	if got := lockError(unix.ENOLCK); errors.Is(got, ErrHeld) {
		t.Errorf("lockError(ENOLCK) = %v, also ErrHeld", got)
	}
	if got := lockError(unix.EIO); got == nil || errors.Is(got, ErrNoLock) || errors.Is(got, ErrHeld) {
		t.Errorf("lockError(EIO) = %v, want another error", got)
	}
}

// An invalid file never yields a lock: neither a nil file nor a closed one is « locked », and the
// error is neither ErrHeld nor ErrNoLock, so a caller cannot mistake it for a contended or an
// unlockable file system.
func TestTryLockInvalidFile(t *testing.T) {
	closed := open(t, filepath.Join(t.TempDir(), "lease"))
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		f    *os.File
	}{{"nil", nil}, {"closed", closed}} {
		t.Run(tc.name, func(t *testing.T) {
			err := TryLock(tc.f)
			if err == nil || errors.Is(err, ErrHeld) || errors.Is(err, ErrNoLock) {
				t.Errorf("TryLock(%s file) = %v, want another error", tc.name, err)
			}
		})
	}
}
