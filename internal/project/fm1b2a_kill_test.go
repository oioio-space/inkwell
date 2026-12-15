package project

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"

	"github.com/oioio-space/inkwell/internal/filelock"
)

// TestProjectionKilledMidWrite (§14.8 « Reprise », model mutants NoSettle, NoMark,
// BlindRollForward, ClearMarkBeforeKept): the test binary, re-executed, writes main.typ and is
// ended by os.Exit at one step (no deferred cleanup runs); the project opened again holds her bytes
// at the path or at a reported kept name, records Inkwell's bytes only if they are at the path and
// equal the mark's hash, and keeps no mark and no swap file.
func TestProjectionKilledMidWrite(t *testing.T) {
	type want struct {
		path     string // "old", "next", "hers" or "absent"
		recorded string // "old" or "next"
		kept     bool   // her bytes at a reported kept name
	}
	for _, tt := range []struct {
		sub   string
		after func(t *testing.T, base *os.Root, name string) // what she does before the project opens again
		want  want
	}{
		{"before-mark", nil, want{"old", "old", false}},
		{"after-mark", nil, want{"old", "old", false}},
		{"after-exchange", nil, want{"next", "next", true}},
		{"after-exchange-then-edited", func(t *testing.T, base *os.Root, name string) {
			if err := base.WriteFile(name, hersBytes, 0o600); err != nil {
				t.Fatal(err)
			}
		}, want{"hers", "old", false}},
		{"after-exchange-then-deleted", func(t *testing.T, base *os.Root, name string) {
			if err := base.Remove(name); err != nil {
				t.Fatal(err)
			}
		}, want{"old", "old", false}},
		{"after-fallback-first-rename", nil, want{"old", "old", false}},
		{"before-kept-move", nil, want{"next", "next", true}},
		{"after-publish-absent", nil, want{"next", "old", false}},
		{"replacefile-1177", nil, want{"old", "old", false}},
	} {
		t.Run(tt.sub, func(t *testing.T) {
			c := textCase(t)
			if tt.sub == "after-publish-absent" {
				if err := c.p.root.Remove(MainFile); err != nil {
					t.Fatal(err)
				}
			}
			if err := c.p.Close(); err != nil {
				t.Fatal(err)
			}
			ch := startChild(t, "kill:"+tt.sub, c.base.Name(), c.p.Dir())
			if code := ch.exitCode(t); code != killExit {
				t.Fatalf("child exit %d, want %d (ended in its hook)", code, killExit)
			}
			if tt.after != nil {
				tt.after(t, c.base, c.p.Dir()+"/"+MainFile)
			}
			q, err := Open(c.base, c.p.Dir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = q.Close() })
			got := collect(q)
			bytesOf := map[string][]byte{"old": c.old, "next": c.next, "hers": hersBytes}
			at := readAt(t, q, MainFile)
			if tt.want.path == "absent" && at != nil || tt.want.path != "absent" && !bytes.Equal(at, bytesOf[tt.want.path]) {
				t.Errorf("path holds %q, want %s", at, tt.want.path)
			}
			if rec := q.m.Files[MainFile]; rec != hashOf(bytesOf[tt.want.recorded]) {
				t.Errorf("recorded %s, want the hash of %s", rec, tt.want.recorded)
			}
			if rec := q.m.Files[MainFile]; rec == hashOf(c.next) && !bytes.Equal(at, c.next) {
				t.Error("the new bytes are recorded while the path holds other bytes")
			}
			if rec := q.m.Files[MainFile]; rec == hashOf(hersBytes) {
				t.Error("her bytes are recorded as Inkwell's")
			}
			r := got.all()
			if tt.want.kept {
				if len(r) != 1 || r[0][0] != MainFile || !bytes.Equal(readAt(t, q, r[0][1]), hersBytes) {
					t.Errorf("reports %q, want her bytes kept and reported once", r)
				}
			} else if len(r) != 0 {
				t.Errorf("reports %q, want none", r)
			}
			checkClean(t, q, MainFile)
			if tt.sub == "after-publish-absent" {
				if err := q.WriteProjection(MainFile, []byte("v3\n")); !errors.Is(err, ErrExternalEdit) {
					t.Errorf("next write = %v, want ErrExternalEdit (Inkwell's bytes there are not recorded)", err)
				}
			}
		})
	}
}

// inkwellState is every name under .inkwell/ of dir with its bytes (folders end with /).
func inkwellState(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	root := filepath.Join(dir, inkwellDir)
	err := filepath.WalkDir(root, func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, name)
		if d.IsDir() {
			out[rel+"/"] = ""
			return nil
		}
		b, err := os.ReadFile(name) // #nosec G304 -- a test's own folder.
		out[rel] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func sameState(t *testing.T, what string, got, want map[string]string) {
	t.Helper()
	for k, v := range want {
		if g, ok := got[k]; !ok || g != v {
			t.Errorf("%s: %s changed (present %v)", what, k, ok)
		}
	}
	for k := range got {
		if _, ok := want[k]; !ok {
			t.Errorf("%s: %s appeared", what, k)
		}
	}
}

// replaceLease renames a fresh file over .inkwell/lease of dir, as another program could.
func replaceLease(dir string) error {
	ink := filepath.Join(dir, inkwellDir)
	if err := os.WriteFile(filepath.Join(ink, "lease.fresh"), nil, 0o600); err != nil {
		return err
	}
	return os.Rename(filepath.Join(ink, "lease.fresh"), filepath.Join(ink, leaseFile))
}

// TestProjectLeaseRefusesSecondOpener (§14.8 « Un seul processus par projet », choice 20): a
// second Open or Create of a folder another Project holds fails with ErrProjectBusy before any
// record is read or written; a lease file replaced between the open and the lock is refused; two
// concurrent Creates of one folder give one project; the lease is held for the project's life.
// Two Project values stand for two processes: flock locks an open file.
func TestProjectLeaseRefusesSecondOpener(t *testing.T) {
	t.Run("open", func(t *testing.T) {
		c := textCase(t)
		plantMark(t, c.p, c.rel, []byte("in flight\n"), []byte("in flight\n"), nil)
		dir := c.p.Path()
		before := inkwellState(t, dir)
		loaded := false
		q, err := openWith(c.base, c.p.Dir(), hooked(&projHooks{beforeLoad: func() { loaded = true }}))
		if q != nil || !errors.Is(err, ErrProjectBusy) {
			t.Fatalf("second Open = %v, %v; want ErrProjectBusy", q, err)
		}
		if loaded {
			t.Error("the second opener went on to load the records")
		}
		sameState(t, "second Open", inkwellState(t, dir), before)
	})
	t.Run("create", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		before := inkwellState(t, p.Path())
		loaded := false
		q, err := createIn(base, "p", "p", "", hooked(&projHooks{beforeLoad: func() { loaded = true }}))
		if q != nil || !errors.Is(err, ErrProjectBusy) {
			t.Fatalf("second Create = %v, %v; want ErrProjectBusy", q, err)
		}
		if loaded {
			t.Error("the second creator went on to write")
		}
		sameState(t, "second Create", inkwellState(t, p.Path()), before)
	})
	t.Run("replaced-before-lock", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		dir := p.Path()
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		q, err := openWith(base, "p", hooked(&projHooks{leaseOpened: func() {
			if err := replaceLease(dir); err != nil {
				t.Error(err)
			}
		}}))
		if q != nil || !errors.Is(err, ErrProjectBusy) {
			t.Fatalf("Open with its lease file replaced before the lock = %v, %v; want ErrProjectBusy", q, err)
		}
		if runtime.GOOS == "linux" {
			fds, _ := os.ReadDir("/proc/self/fd")
			for _, fd := range fds {
				if target, _ := os.Readlink("/proc/self/fd/" + fd.Name()); strings.HasPrefix(target, dir) && strings.HasSuffix(target, " (deleted)") {
					t.Errorf("the replaced lease file is still open: %s", target)
				}
			}
		}
		r, err := Open(base, "p")
		if err != nil {
			t.Fatalf("a later Open = %v", err)
		}
		_ = r.Close()
	})
	t.Run("concurrent-create", func(t *testing.T) {
		base := newBase(t)
		// The ID is random: compare with it masked.
		masked := func(p *Project, st map[string]string) map[string]string {
			st[manifestFile] = strings.ReplaceAll(st[manifestFile], p.Meta().ID, "ID")
			return st
		}
		if err := base.Mkdir("lone", 0o700); err != nil {
			t.Fatal(err)
		}
		lone, err := createIn(base, "lone", "t", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		want := masked(lone, inkwellState(t, lone.Path()))
		_ = lone.Close()

		// The second held at beforeLease until the first returned.
		if err := base.Mkdir("held", 0o700); err != nil {
			t.Fatal(err)
		}
		release, done := make(chan struct{}), make(chan error, 1)
		go func() {
			q, err := createIn(base, "held", "t", "", hooked(&projHooks{beforeLease: func() { <-release }}))
			if q != nil {
				_ = q.Close()
				err = errors.New("the second Create succeeded")
			}
			done <- err
		}()
		first, err := createIn(base, "held", "t", "", nil)
		if err != nil {
			t.Fatal(err)
		}
		close(release)
		if err := <-done; !errors.Is(err, ErrProjectBusy) {
			t.Errorf("held second Create = %v, want ErrProjectBusy", err)
		}
		sameState(t, "held second Create", masked(first, inkwellState(t, first.Path())), want)
		_ = first.Close()

		for round := range 20 {
			dir := fmt.Sprintf("r%d", round)
			if err := base.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			var (
				wg      sync.WaitGroup
				barrier = make(chan struct{})
				ps      [2]*Project
				errs    [2]error
			)
			for i := range 2 {
				wg.Go(func() {
					<-barrier
					ps[i], errs[i] = createIn(base, dir, "t", "", nil)
				})
			}
			close(barrier)
			wg.Wait()
			won := 0
			for i := range 2 {
				switch {
				case errs[i] == nil:
					won++
				case !errors.Is(errs[i], ErrProjectBusy):
					t.Errorf("round %d: Create = %v, want success or ErrProjectBusy", round, errs[i])
				}
			}
			if won != 1 {
				t.Fatalf("round %d: %d Creates succeeded, want exactly one", round, won)
			}
			for _, p := range ps {
				if p != nil {
					sameState(t, fmt.Sprintf("round %d", round), masked(p, inkwellState(t, p.Path())), want)
					_ = p.Close()
				}
			}
		}
	})
	t.Run("held-for-life", func(t *testing.T) {
		c := textCase(t)
		for i := range 200 {
			if err := c.p.WriteProjection(MainFile, fmt.Appendf(nil, "v%d\n", i)); err != nil {
				t.Fatal(err)
			}
			if i%20 == 19 {
				runtime.GC()
			}
		}
		ch := startChild(t, "trylock", c.base.Name(), c.p.Dir())
		if got := ch.line(t); got != "held" {
			t.Errorf("another process locking .inkwell/lease: %q, want held", got)
		}
	})
}

// TestProjectLeaseLostStopsWrites (§14.8, choice 20): once another program renamed a fresh file
// over .inkwell/lease, the holder's next projection write and next settlement answer ErrLeaseLost
// before any mark or swap file: .inkwell/ and the path are unchanged. Windows refuses the rename
// over the held file (PL1).
func TestProjectLeaseLostStopsWrites(t *testing.T) {
	c := textCase(t)
	dir := c.p.Path()
	err := replaceLease(dir)
	if runtime.GOOS == "windows" {
		if err == nil {
			t.Fatal("the rename over the held lease file succeeded on Windows")
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	before := inkwellState(t, dir)
	if err := c.write(); !errors.Is(err, ErrLeaseLost) {
		t.Errorf("write = %v, want ErrLeaseLost", err)
	}
	if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.old) {
		t.Errorf("path holds %q", b)
	}
	sameState(t, "after the write", inkwellState(t, dir), before)
	c.p.mu.Lock()
	c.p.swaps[c.rel] = swapMark{Temp: strings.Repeat("A", swapNameLen), Aside: strings.Repeat("B", swapNameLen), Next: hashOf(c.next)}
	err = c.p.settleSwapLocked(c.rel, hashOf(c.old))
	delete(c.p.swaps, c.rel)
	c.p.mu.Unlock()
	if !errors.Is(err, ErrLeaseLost) {
		t.Errorf("settlement = %v, want ErrLeaseLost", err)
	}
	sameState(t, "after the settlement", inkwellState(t, dir), before)
}

// TestProjectLeaseReleased (§14.8, choice 20): the lease is free once the holder closes the
// project, once its process is killed, and while a child process it started still runs (the
// lease's descriptor is close-on-exec, ADR 0037's F12).
func TestProjectLeaseReleased(t *testing.T) {
	t.Run("close", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		q, err := Open(base, "p")
		if err != nil {
			t.Fatalf("Open after Close = %v", err)
		}
		_ = q.Close()
	})
	t.Run("process-death", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		_ = p.Close()
		ch := startChild(t, "hold", base.Name(), "p")
		if got := ch.line(t); got != "open" {
			t.Fatalf("child: %q", got)
		}
		if q, err := Open(base, "p"); !errors.Is(err, ErrProjectBusy) {
			_ = q.Close()
			t.Fatalf("Open while another process holds it = %v, want ErrProjectBusy", err)
		}
		if err := ch.cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		_ = ch.cmd.Wait()
		q, err := Open(base, "p")
		if err != nil {
			t.Fatalf("Open after the holder was killed = %v", err)
		}
		_ = q.Close()
	})
	t.Run("not-inherited", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		ch := startChild(t, "sleep", base.Name(), "p") // started by the holder, still running
		if err := p.Close(); err != nil {
			t.Fatal(err)
		}
		q, err := Open(base, "p")
		if err != nil {
			t.Fatalf("Open while the holder's child runs = %v (the lease was inherited)", err)
		}
		_ = q.Close()
		_ = ch.in.Close()
	})
}

// TestProjectLeaseUnsupportedRefusesOpen (§14.8, choice 20, as R18 for the profile): a file system
// that refuses locks makes Open fail with filelock.ErrNoLock, nothing read or written.
func TestProjectLeaseUnsupportedRefusesOpen(t *testing.T) {
	for _, errno := range []error{syscall.ENOLCK, syscall.EOPNOTSUPP} {
		base := newBase(t)
		p := create(t, base, "p")
		dir := p.Path()
		_ = p.Close()
		before := inkwellState(t, dir)
		loaded := false
		q, err := openWith(base, "p", func(q *Project) {
			q.hooks = &projHooks{beforeLoad: func() { loaded = true }}
			q.sys.lock = func(*os.File) error { return fmt.Errorf("%w: %w", filelock.ErrNoLock, errno) }
		})
		if q != nil || !errors.Is(err, filelock.ErrNoLock) || errors.Is(err, ErrProjectBusy) {
			t.Errorf("Open with %v = %v, %v; want filelock.ErrNoLock", errno, q, err)
		}
		if loaded {
			t.Errorf("Open with %v went on to load the records", errno)
		}
		sameState(t, fmt.Sprint("Open with ", errno), inkwellState(t, dir), before)
		r, err := Open(base, "p")
		if err != nil {
			t.Fatalf("Open after the refusal = %v (the lease file left open)", err)
		}
		_ = r.Close()
	}
}
