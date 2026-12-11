package store

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

// Environment contract between the killer test and its re-executed child.
const (
	childEnv    = "INKWELL_STORE_CHILD"
	childDirEnv = "INKWELL_STORE_CHILD_DIR"
	readyLine   = "ready\n"
)

// runChild is the body of the writer subprocess. Mode "stall" stops between
// the synced temporary file and the Rename; mode "loop" rewrites the file
// forever until it is killed.
func runChild(mode, dir string) error {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	switch mode {
	case "stall":
		ActiveSyncer = stallSyncer{}
		return WriteAtomic(r, "value", bytes.Repeat([]byte("new"), 1<<16), 0o600)
	case "loop":
		_, _ = os.Stdout.WriteString(readyLine)
		for i := 0; ; i++ {
			payload := bytes.Repeat([]byte{byte('a' + i%26)}, 1<<18)
			if err := WriteAtomic(r, "value", payload, 0o600); err != nil {
				return err
			}
		}
	}
	return errors.New("unknown mode " + mode)
}

// stallSyncer syncs the temporary file, then stops before the publication.
type stallSyncer struct{ osSyncer }

func (s stallSyncer) SyncFile(f *os.File) error {
	if err := s.osSyncer.SyncFile(f); err != nil {
		return err
	}
	_, _ = os.Stdout.WriteString(readyLine)
	select {} // killed by the parent
}

// startChild re-executes the test binary as the writer and waits until it
// says it is ready.
func startChild(t *testing.T, mode, dir string) *exec.Cmd {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), childEnv+"="+mode, childDirEnv+"="+dir)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, len(readyLine))
	if _, err := out.Read(buf); err != nil || string(buf) != readyLine {
		t.Fatalf("child not ready: %q, %v", buf, err)
	}
	return cmd
}

func kill(t *testing.T, cmd *exec.Cmd) {
	t.Helper()
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Wait() // "signal: killed"
}

func openTemp(t *testing.T) (*os.Root, string) {
	t.Helper()
	dir := t.TempDir()
	r, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r, dir
}

func TestWriteAtomicReplaces(t *testing.T) {
	r, _ := openTemp(t)
	if err := r.Mkdir("d", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"one", "two"} {
		if err := WriteAtomic(r, "d/f", []byte(v), 0o600); err != nil {
			t.Fatalf("WriteAtomic(%q): %v", v, err)
		}
		got, err := r.ReadFile("d/f")
		if err != nil || string(got) != v {
			t.Fatalf("read back = %q, %v; want %q", got, err, v)
		}
	}
	info, err := r.Stat("d/f")
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != 0o600 {
		t.Errorf("mode = %o, want 600", perm)
	}
	entries, err := fs.ReadDir(r.FS(), "d")
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Errorf("directory has %d entries after write, want only the file", len(entries))
	}
}

func TestWriteAtomicMissingDir(t *testing.T) {
	r, _ := openTemp(t)
	if err := WriteAtomic(r, "nope/f", []byte("x"), 0o600); err == nil {
		t.Fatal("WriteAtomic into a missing directory succeeded")
	}
}

// TestKillDuringWrite is Review Focus 5: SIGKILL between the synced temporary
// file and the Rename leaves the previous value, never a truncated one.
func TestKillDuringWrite(t *testing.T) {
	r, dir := openTemp(t)
	if err := WriteAtomic(r, "value", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	kill(t, startChild(t, "stall", dir))

	got, err := r.ReadFile("value")
	if err != nil || string(got) != "old" {
		t.Fatalf("after kill before rename: %q, %v; want the old value", got, err)
	}
	var leftover int
	entries, _ := fs.ReadDir(r.FS(), ".")
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			leftover++
		}
	}
	if leftover != 1 {
		t.Errorf("%d temporary files left, want exactly the interrupted one", leftover)
	}
}

// TestKillAtRandomTimes kills a writer that never stops, at varying moments:
// whatever is on disk is a complete value, old or new.
func TestKillAtRandomTimes(t *testing.T) {
	r, dir := openTemp(t)
	if err := WriteAtomic(r, "value", bytes.Repeat([]byte{'a'}, 1<<18), 0o600); err != nil {
		t.Fatal(err)
	}
	for i := range 6 {
		cmd := startChild(t, "loop", dir)
		time.Sleep(time.Duration(i*7) * time.Millisecond)
		kill(t, cmd)

		got, err := r.ReadFile("value")
		if err != nil {
			t.Fatalf("round %d: %v", i, err)
		}
		if len(got) != 1<<18 || len(bytes.Trim(got, string(got[:1]))) != 0 {
			t.Fatalf("round %d: value is torn (len %d)", i, len(got))
		}
	}
}

// useSyncer makes Write sync through s until the test ends.
func useSyncer(t *testing.T, s Syncer) {
	t.Helper()
	prev := ActiveSyncer
	ActiveSyncer = s
	t.Cleanup(func() { ActiveSyncer = prev })
}

// recorder is a [Syncer] that logs what it is asked to sync.
type recorder struct {
	osSyncer
	calls []string
}

func (s *recorder) SyncFile(f *os.File) error {
	s.calls = append(s.calls, "file")
	return s.osSyncer.SyncFile(f)
}

func (s *recorder) SyncDir(r *os.Root, dir string) error {
	s.calls = append(s.calls, "dir:"+dir)
	return s.osSyncer.SyncDir(r, dir)
}

func names(t *testing.T, r *os.Root) []string {
	t.Helper()
	entries, err := fs.ReadDir(r.FS(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// COH1a3: a NoReplace write publishes by link(2) and never replaces.
func TestWriteNoReplaceKeepsTheExistingFile(t *testing.T) {
	r, _ := openTemp(t)
	if err := Write(r, "key", strings.NewReader("first"), WriteOptions{Perm: 0o600, NoReplace: true}); err != nil {
		t.Fatalf("Write onto a free name: %v", err)
	}
	err := Write(r, "key", strings.NewReader("second"), WriteOptions{Perm: 0o600, NoReplace: true})
	if !errors.Is(err, fs.ErrExist) {
		t.Fatalf("Write onto an existing name = %v, want fs.ErrExist", err)
	}
	if got, err := r.ReadFile("key"); err != nil || string(got) != "first" {
		t.Errorf("content = %q, %v; want first", got, err)
	}
	if got := names(t, r); len(got) != 1 {
		t.Errorf("directory holds %v, want only key", got)
	}
}

// COH1a3: the temporary file is synced before it is published, the directory
// after; NoSync syncs neither.
func TestWriteSyncsFileThenDirectory(t *testing.T) {
	r, _ := openTemp(t)
	if err := r.Mkdir("d", 0o700); err != nil {
		t.Fatal(err)
	}
	for _, noReplace := range []bool{false, true} {
		rec := &recorder{}
		useSyncer(t, rec)
		name := "d/f"
		if noReplace {
			name = "d/g"
		}
		if err := Write(r, name, strings.NewReader("x"), WriteOptions{Perm: 0o600, NoReplace: noReplace}); err != nil {
			t.Fatal(err)
		}
		if got, want := strings.Join(rec.calls, ","), "file,dir:d"; got != want {
			t.Errorf("NoReplace=%v: syncs = %s, want %s", noReplace, got, want)
		}
	}
	rec := &recorder{}
	useSyncer(t, rec)
	if err := Write(r, "d/h", strings.NewReader("x"), WriteOptions{Perm: 0o600, NoSync: true}); err != nil {
		t.Fatal(err)
	}
	if len(rec.calls) != 0 {
		t.Errorf("NoSync write synced %v", rec.calls)
	}
}

// COH1a3: Check runs before publication; its error publishes nothing.
func TestWriteCheckFailurePublishesNothing(t *testing.T) {
	r, _ := openTemp(t)
	errBad := errors.New("bad content")
	var seen int64
	check := func(size int64) error { seen = size; return errBad }

	err := Write(r, "f", strings.NewReader("abcd"), WriteOptions{Perm: 0o600, Check: check})
	if !errors.Is(err, errBad) {
		t.Fatalf("Write = %v, want the check error", err)
	}
	if seen != 4 {
		t.Errorf("Check saw size %d, want 4", seen)
	}
	if got := names(t, r); len(got) != 0 {
		t.Errorf("directory holds %v after a rejected write", got)
	}

	if err := WriteAtomic(r, "f", []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Write(r, "f", strings.NewReader("new"), WriteOptions{Perm: 0o600, Check: check}); !errors.Is(err, errBad) {
		t.Fatalf("Write over an old file = %v, want the check error", err)
	}
	if got, err := r.ReadFile("f"); err != nil || string(got) != "old" {
		t.Errorf("content = %q, %v; want old", got, err)
	}
	if got := names(t, r); len(got) != 1 {
		t.Errorf("directory holds %v, want only f", got)
	}
}
