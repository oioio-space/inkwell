package app

// Block FM1b-4f3b: one state per blob path in Go's arrival (spec §4.10.2 BN-8, BN-10; plan
// docs/plans/2026-12-20-fm1b4f3b-blob-path-state.md; model docs/protocol/tla/BlobArrival.tla, configuration
// BlobArrivalRemove).

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// marksOf returns a copy of the marks of f: what the arrival learnt of each path for its version.
func marksOf(f *Files) map[string]pathMark {
	f.mu.Lock()
	defer f.mu.Unlock()
	return maps.Clone(f.marks)
}

// writesBy is [arrival.countWrites] whose failure is chosen at each call: fail returns the error the write returns
// instead of writing, or nil to write through the project's WriteBlob.
func (a *arrival) writesBy(fail func(rel string, h [32]byte) error) *writes {
	w := new(writes)
	write := a.files.writeBlob
	a.files.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
		w.mu.Lock()
		w.calls = append(w.calls, rel)
		w.mu.Unlock()
		if err := fail(rel, h); err != nil {
			return err
		}
		err := write(rel, h, src)
		if err == nil {
			w.mu.Lock()
			w.ok = append(w.ok, rel)
			w.mu.Unlock()
		}
		return err
	}
	return w
}

// FM1b4f3b-1, BN-8's two « tenu » rows read by BlobState (model: ReleaseHeld, HeldGoneReleased, HeldVisibleReleased;
// mutants HeldGoneKeepsHeld, HeldVisibleKeepsHeld).
//
// gone is D1: pic.png written, then she edits it, and a peer copies the image to copy.png, a second path of the same
// version. The written pic.png is not tried again (one state per path: before the fix the try held it while it stayed
// written). She removes her file; once BlobState reads it absent, the copy is written exactly once more.
//
// visible: the copy she edited when the next version arrives at pic.png: held, announced. She puts back
// exactly the node's bytes; BlobState reads it visible: the path is released and adopted, nothing written (the same
// file, one WriteBlob that adopts), no WriteBlob at any later pass, and it is no longer held (a written mark).
func TestHeldAndWrittenReleased(t *testing.T) {
	t.Run("gone", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		w := a.countWrites(nil)
		e := a.stored(t, "pic.png", theirPicture)
		a.setTree(t, e)
		a.pass(t)
		a.writeFile(t, "pic.png", []byte("she drew on it"))
		cp := e
		cp.Path = "copy.png"
		a.setTree(t, e, cp)
		a.pass(t)
		if _, ok := w.count("copy.png"); ok != 1 {
			t.Fatalf("copy.png written %d times, want once", ok)
		}
		if err := a.base.Remove(a.proj.Dir() + "/pic.png"); err != nil {
			t.Fatal(err)
		}
		if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobAbsent {
			t.Fatalf("BlobState after she removed her file = %v, %v; want absent", st, err)
		}
		for range 3 {
			a.pass(t)
		}
		if _, ok := w.count("pic.png"); ok != 2 {
			t.Errorf("pic.png written %d times in all, want 2: once more after its absence was read", ok)
		}
		if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
			t.Errorf("pic.png = %q, %v; want the node's bytes", got, err)
		}
	})
	t.Run("visible", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		h := a.listen()
		w := a.countWrites(nil)
		a.setTree(t, a.stored(t, "pic.png", []byte("\x89PNG the version before")))
		a.pass(t)
		a.writeFile(t, "pic.png", herPicture)
		e := a.stored(t, "pic.png", theirPicture)
		a.setTree(t, e)
		a.pass(t)
		if calls, ok := w.count("pic.png"); calls != 2 || ok != 1 {
			t.Fatalf("pic.png: %d calls, %d wrote; want the first version written, then the held attempt", calls, ok)
		}
		if got := h.got(); !slices.Equal(got, []string{"pic.png"}) {
			t.Fatalf("announced %q, want pic.png once: the path is not held", got)
		}
		a.writeFile(t, "pic.png", theirPicture)
		before, err := a.base.Stat(a.proj.Dir() + "/pic.png")
		if err != nil {
			t.Fatal(err)
		}
		if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
			t.Fatalf("BlobState after she put the node's bytes back = %v, %v; want visible", st, err)
		}
		for range 3 {
			a.pass(t)
		}
		if calls, ok := w.count("pic.png"); calls != 3 || ok != 2 {
			t.Errorf("after the visible read: %d calls, %d wrote or adopted; want one adoption more", calls-2, ok-1)
		}
		if after, err := a.base.Stat(a.proj.Dir() + "/pic.png"); err != nil || !os.SameFile(before, after) {
			t.Errorf("pic.png replaced (%v): the node's bytes she put back are adopted, nothing written", err)
		}
		v := blob.Ref{Hash: e.Hash, Size: e.Size}
		if got := marksOf(a.files)["pic.png"]; got.v != v || got.st != pathWritten {
			t.Errorf("mark of pic.png = %+v, want written for its version: no longer held", got)
		}
		if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
			t.Errorf("BlobState = %v, %v; want visible", st, err)
		}
	})
}

// FM1b4f3b-2, BN-10 (D2): a written copy deleted outside Inkwell is written again once BlobState reads it absent:
// the same tree, no restart, no new version (model: Release, mutant ReleaseKeepsDone).
func TestDeletedCopyRewritten(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	w := a.countWrites(nil)
	a.setTree(t, a.stored(t, "pic.png", theirPicture))
	a.pass(t)
	if err := a.base.Remove(a.proj.Dir() + "/pic.png"); err != nil {
		t.Fatal(err)
	}
	if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobAbsent {
		t.Fatalf("BlobState after she deleted the copy = %v, %v; want absent", st, err)
	}
	for range 3 {
		a.pass(t)
	}
	if _, ok := w.count("pic.png"); ok != 2 {
		t.Errorf("pic.png written %d times in all, want 2: once more after its absence was read", ok)
	}
	if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
		t.Errorf("pic.png = %q, %v; want the node's bytes", got, err)
	}
}

// FM1b4f3b-3, BN-10 (D4, WrittenOncePerPath): two paths of one version, the second refused for a reason that leaves
// it due (the version retried after retryBroken). The written path is never tried again: exactly one WriteBlob for
// it, whatever the retries of the other.
func TestWrittenPathNotRetried(t *testing.T) {
	clock := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{Blob: blob.Options{Now: now}}, false)
	full := errors.New("no space left on device")
	w := a.writesBy(func(rel string, _ [32]byte) error {
		if rel == "copy.png" {
			return full
		}
		return nil
	})
	e := a.stored(t, "pic.png", theirPicture)
	cp := e
	cp.Path = "copy.png"
	a.setTree(t, e, cp)
	a.pass(t)
	for range 3 {
		mu.Lock()
		clock = clock.Add(retryBroken + time.Minute)
		mu.Unlock()
		a.pass(t)
	}
	if calls, _ := w.count("copy.png"); calls < 2 {
		t.Fatalf("the refused copy.png tried %d times, want it retried", calls)
	}
	if calls, ok := w.count("pic.png"); calls != 1 || ok != 1 {
		t.Errorf("WriteBlob of the written pic.png: %d calls, %d wrote; want exactly one", calls, ok)
	}
}

// FM1b4f3b-5: the error of a visible copy's write decides the path's state, in one pure function.
func TestPathStateOfWriteError(t *testing.T) {
	for _, c := range []struct {
		name string
		err  error
		want pathState
	}{
		{"written or adopted", nil, pathWritten},
		{"her file", fmt.Errorf("%w: %q", project.ErrExternalEdit, "pic.png"), pathHeld},
		{"unsafe folder", fmt.Errorf("write: %w", project.ErrNoSafeReplace), pathUnsafe},
		{"moved", fmt.Errorf("%w: %q", project.ErrBlobMoved, "pic.png"), pathOutdated},
		{"rotten blob", project.ErrBlobMismatch, 0},
		{"blob missing", blob.ErrNotFound, 0},
		{"any other", errors.New("no space left on device"), 0},
	} {
		if got := pathStateOf(c.err); got != c.want {
			t.Errorf("%s: pathStateOf(%v) = %v, want %v", c.name, c.err, got, c.want)
		}
	}
}

// machinePaths and machineVersions are the paths and the node versions of FM1b4f3b-4's trees; herBytes is what she
// writes at a path: never a version of the node.
var (
	machinePaths    = []string{"a.png", "b.png", "c.png"}
	machineVersions = [][]byte{[]byte("\x89PNG version one of the node"), []byte("\x89PNG the second version, longer")}
	herBytes        = []byte("her own drawing, not the node's")
)

// planned is the outcome of the next write at a path, drawn by the machine: err instead of writing (nil: the
// project's WriteBlob), after a tree set during the write when tree is not nil.
type planned struct {
	err  error
	tree map[string]int
}

// pathMachine is FM1b4f3b-4's arrival and what the test knows of it.
type pathMachine struct {
	a        *arrival
	ctx      context.Context
	versions []blob.Ref // of machineVersions, all stored
	asides   int

	clock atomic.Int64 // the arrival's clock, in Unix nanoseconds: read under f.mu, so never under mu

	mu     sync.Mutex         // guards the fields below: the writes run on the fetches' goroutines
	tree   map[string]int     // the last tree set: path -> index in machineVersions
	trees  int                // the trees set so far
	plans  map[string]planned // the outcome of the next write at each path
	tried  map[string]int     // the trees set when the last write at each path began
	faults []string           // what the writes found wrong
}

// newPathMachine opens an arrival in a new folder under root, with every version of machineVersions stored, its
// writes through the machine.
func newPathMachine(rt *rapid.T, root string) *pathMachine {
	dir, err := os.MkdirTemp(root, "check")
	if err != nil {
		rt.Fatal(err)
	}
	base, err := os.OpenRoot(dir)
	if err != nil {
		rt.Fatal(err)
	}
	proj, err := project.Create(base, "p", "automerge:root")
	if err != nil {
		rt.Fatal(err)
	}
	m := &pathMachine{ctx: rt.Context(), tree: map[string]int{}, plans: map[string]planned{}, tried: map[string]int{}}
	m.clock.Store(time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC).UnixNano())
	m.a = &arrival{filesPeer: &filesPeer{proj: proj, base: base, log: new(securityLog), id: "b"}, rec: new(recordLog)}
	m.a.wants = &wantLog{Transport: memnet.New(1, memnet.Faults{}).JoinBulk("b")}
	f, err := NewFiles(proj, m.a.wants, FilesOptions{
		Allowed: func(transport.PeerID) bool { return true },
		Log:     slog.New(m.a.rec),
		Blob:    blob.Options{Now: m.now},
	})
	if err != nil {
		rt.Fatal(err)
	}
	m.a.files = f
	rt.Cleanup(func() {
		_ = f.Close()
		_ = proj.Close()
		_ = base.Close()
		_ = os.RemoveAll(dir)
	})
	for _, content := range machineVersions {
		h, err := f.Blobs().PutBytes(content)
		if err != nil {
			rt.Fatal(err)
		}
		m.versions = append(m.versions, blob.Ref{Hash: h, Size: int64(len(content))})
	}
	m.a.writesBy(m.write)
	return m
}

func (m *pathMachine) now() time.Time { return time.Unix(0, m.clock.Load()).UTC() }

// setTreeLocked sets tree at the arrival, less the paths the project refuses (her file is at a path the tree did not
// give: the entries collide). The caller holds m.mu.
func (m *pathMachine) setTreeLocked(tree map[string]int) error {
	var entries []project.TreeEntry
	for _, rel := range slices.Sorted(maps.Keys(tree)) {
		v := m.versions[tree[rel]]
		entries = append(entries, project.TreeEntry{Path: rel, Type: project.NodeBlob, Hash: v.Hash, Size: v.Size})
	}
	rej, err := m.a.files.SetTree(entries)
	if err != nil {
		return fmt.Errorf("SetTree(%v) = %v: %w", tree, rej, err)
	}
	tree = maps.Clone(tree)
	for _, r := range rej {
		delete(tree, r.Path)
	}
	m.tree, m.trees = tree, m.trees+1
	return nil
}

// write is the arrival's write of a visible copy (the writeBlob seam): never at a path marked for this version, and
// its outcome the one planned for the path, if any.
func (m *pathMachine) write(rel string, h [32]byte) error {
	mark, marked := marksOf(m.a.files)[rel]
	m.mu.Lock()
	defer m.mu.Unlock()
	if marked && mark.v.Hash == h {
		m.faults = append(m.faults, fmt.Sprintf("WriteBlob at %s, marked %+v for this version", rel, mark))
	}
	m.tried[rel] = m.trees
	p, ok := m.plans[rel]
	if !ok {
		return nil
	}
	delete(m.plans, rel)
	if p.tree != nil {
		if err := m.setTreeLocked(p.tree); err != nil {
			m.faults = append(m.faults, err.Error())
		}
	}
	return p.err
}

func drawTree(rt *rapid.T, label string) map[string]int {
	tree := map[string]int{}
	for _, rel := range machinePaths {
		if i := rapid.IntRange(-1, len(machineVersions)-1).Draw(rt, label+" "+rel); i >= 0 {
			tree[rel] = i
		}
	}
	return tree
}

func (m *pathMachine) disk(rel string) string { return m.a.proj.Dir() + "/" + rel }

// The actions: a tree, a pass of the arrival, the outcome of a later write, her file operations outside Inkwell
// (remove, create at a free path, give the node's bytes back, « Prendre la leur ») and a read of the path's state.

func (m *pathMachine) setTree(rt *rapid.T) {
	tree := drawTree(rt, "tree")
	m.mu.Lock()
	defer m.mu.Unlock()
	if err := m.setTreeLocked(tree); err != nil {
		rt.Fatal(err)
	}
}

func (m *pathMachine) pass(*rapid.T) {
	var wg sync.WaitGroup
	m.a.files.pump(m.ctx, &wg)
	wg.Wait()
}

// plan draws the outcome of the next write at each path: none planned (the project's WriteBlob), or an error, or a
// write through, after a tree set during the write (the same one, or another) or not.
func (m *pathMachine) plan(rt *rapid.T) {
	outcomes := []error{
		nil, project.ErrExternalEdit, project.ErrNoSafeReplace, project.ErrBlobMoved,
		errors.New("no space left on device"),
	}
	for _, rel := range machinePaths {
		i := rapid.IntRange(-1, len(outcomes)-1).Draw(rt, "plan "+rel)
		if i < 0 {
			continue
		}
		var tree map[string]int
		switch rapid.IntRange(0, 2).Draw(rt, "plan tree "+rel) {
		case 1: // the same tree again, during the write
			m.mu.Lock()
			tree = maps.Clone(m.tree)
			m.mu.Unlock()
		case 2:
			tree = drawTree(rt, "plan tree "+rel)
		}
		m.mu.Lock()
		m.plans[rel] = planned{err: outcomes[i], tree: tree}
		m.mu.Unlock()
	}
}

func (m *pathMachine) remove(rt *rapid.T) {
	rel := rapid.SampledFrom(machinePaths).Draw(rt, "remove")
	if err := m.a.base.Remove(m.disk(rel)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		rt.Fatal(err)
	}
}

// create is her new file at a path with no file. The watcher's report of the path's removal reaches the page first,
// which reads its state: a file she writes over a copy whose removal is unread is an edit of that copy (BN-11), out
// of this machine.
func (m *pathMachine) create(rt *rapid.T) {
	rel := rapid.SampledFrom(machinePaths).Draw(rt, "create")
	if _, err := m.a.base.Stat(m.disk(rel)); !errors.Is(err, fs.ErrNotExist) {
		return // a file is there: nothing to do
	}
	_, _, _, _ = m.a.files.BlobState(rel)
	if err := m.a.base.WriteFile(m.disk(rel), herBytes, 0o600); err != nil {
		rt.Fatal(err)
	}
}

// giveBack puts the node's bytes at a path of the tree (model: GiveBack).
func (m *pathMachine) giveBack(rt *rapid.T) {
	rel := rapid.SampledFrom(machinePaths).Draw(rt, "give back")
	m.mu.Lock()
	i, ok := m.tree[rel]
	m.mu.Unlock()
	if !ok {
		return // not in the tree: nothing to do
	}
	if err := m.a.base.WriteFile(m.disk(rel), machineVersions[i], 0o600); err != nil {
		rt.Fatal(err)
	}
}

func (m *pathMachine) setAside(rt *rapid.T) {
	rel := rapid.SampledFrom(machinePaths).Draw(rt, "set aside")
	b, err := m.a.base.ReadFile(m.disk(rel))
	if err != nil {
		return // no file: nothing to do
	}
	m.asides++
	_, _, _ = m.a.files.SetAside(rel, fmt.Sprint("aside ", m.asides), sha256.Sum256(b))
}

func (m *pathMachine) read(rt *rapid.T) {
	_, _, _, _ = m.a.files.BlobState(rapid.SampledFrom(machinePaths).Draw(rt, "read"))
}

// check is the invariant after every action: no write at a marked path, every mark for the tree's version at its
// path, and an outdated mark only from a write begun since the last tree.
func (m *pathMachine) check(rt *rapid.T) {
	marks := marksOf(m.a.files)
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.faults) != 0 {
		rt.Fatalf("%q", m.faults)
	}
	for rel, mark := range marks {
		if i, ok := m.tree[rel]; !ok || m.versions[i] != mark.v {
			rt.Fatalf("mark of %s = %+v, the tree gives %v (%v)", rel, mark, i, ok)
		}
		if mark.st == pathOutdated && m.tried[rel] != m.trees {
			rt.Fatalf("%s outdated by a write begun at tree %d, %d trees set", rel, m.tried[rel], m.trees)
		}
	}
}

// quiesce is the executable HolderYields: no more planned outcome, the waits over, every path of the tree read (so
// every removal is read), the passes settled. Then, with no exemption, every path of the tree is marked, and every
// written one holds the node's bytes on disk.
func (m *pathMachine) quiesce(rt *rapid.T) {
	m.mu.Lock()
	clear(m.plans)
	m.clock.Add(int64(retryBroken + time.Minute))
	tree := maps.Clone(m.tree)
	m.mu.Unlock()
	for _, rel := range slices.Sorted(maps.Keys(tree)) {
		if _, _, _, err := m.a.files.BlobState(rel); err != nil {
			rt.Fatalf("BlobState(%s): %v", rel, err)
		}
	}
	for range 3 {
		m.pass(rt)
	}
	m.check(rt)
	marks := marksOf(m.a.files)
	for rel, i := range tree {
		mark, ok := marks[rel]
		if !ok {
			rt.Fatalf("%s (version %d) unmarked at quiescence: never written, held or refused", rel, i)
		}
		if mark.st != pathWritten {
			continue
		}
		if got, err := m.a.base.ReadFile(m.disk(rel)); err != nil || !bytes.Equal(got, machineVersions[i]) {
			rt.Fatalf("%s written for version %d, but holds %q (%v)", rel, i, got, err)
		}
	}
}

// FM1b4f3b-4: a rapid state machine over trees, write outcomes (the writeBlob seam, a tree set during a write
// included), removals and creations outside Inkwell, the node's bytes given back, BlobState reads and SetAside.
func TestOnePathStateMachine(t *testing.T) {
	root := t.TempDir()
	rapid.Check(t, func(rt *rapid.T) {
		m := newPathMachine(rt, root)
		rt.Repeat(map[string]func(*rapid.T){
			"tree":     m.setTree,
			"pass":     m.pass,
			"plan":     m.plan,
			"remove":   m.remove,
			"create":   m.create,
			"giveBack": m.giveBack,
			"setAside": m.setAside,
			"read":     m.read,
			"":         m.check,
		})
		m.quiesce(rt)
	})
}

// A BlobState read releases only the mark its read of the disk judged: a mark set while the read was in flight (the
// copy written, or her file found held, after the read found the path absent) postdates what was read, and stays.
// Releasing it would write the copy a second time without a release (WrittenOncePerPath), or drop a held path.
func TestBlobStateReadDoesNotReleaseALaterMark(t *testing.T) {
	for _, c := range []struct {
		name string
		fail error
		want pathState
	}{{"written", nil, pathWritten}, {"held", project.ErrExternalEdit, pathHeld}} {
		t.Run(c.name, func(t *testing.T) {
			a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
			w := a.countWrites(c.fail)
			e := a.stored(t, "pic.png", theirPicture)
			a.setTree(t, e)
			var once sync.Once
			a.files.onRead = func(string) { once.Do(func() { a.pass(t) }) } // the arrival marks the path meanwhile
			if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobAbsent {
				t.Fatalf("BlobState = %v, %v; want absent, read before the write", st, err)
			}
			v := blob.Ref{Hash: e.Hash, Size: e.Size}
			if got := marksOf(a.files)["pic.png"]; got.v != v || got.st != c.want {
				t.Errorf("mark of pic.png after the read = %+v, want %v for its version: set after the read, kept", got, c.want)
			}
			for range 3 {
				a.pass(t)
			}
			if calls, _ := w.count("pic.png"); calls != 1 {
				t.Errorf("WriteBlob of pic.png called %d times, want once: no release, no second write", calls)
			}
		})
	}
}
