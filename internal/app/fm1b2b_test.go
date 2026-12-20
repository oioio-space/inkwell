package app

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// logRecord is one line of a recordLog: its message and its attributes, as text.
type logRecord struct {
	msg   string
	attrs map[string]string
}

// recordLog keeps every line logged.
type recordLog struct {
	mu   sync.Mutex
	recs []logRecord
}

func (l *recordLog) Enabled(context.Context, slog.Level) bool { return true }
func (l *recordLog) Handle(_ context.Context, r slog.Record) error {
	rec := logRecord{msg: r.Message, attrs: map[string]string{}}
	r.Attrs(func(a slog.Attr) bool {
		rec.attrs[a.Key] = a.Value.String()
		return true
	})
	l.mu.Lock()
	l.recs = append(l.recs, rec)
	l.mu.Unlock()
	return nil
}
func (l *recordLog) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *recordLog) WithGroup(string) slog.Handler      { return l }

// security returns the security events logged.
func (l *recordLog) security() []logRecord {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.DeleteFunc(slices.Clone(l.recs), func(r logRecord) bool { return r.attrs["event"] != "security" })
}

// wantLog is a bulk lane that records to whom each Want is sent.
type wantLog struct {
	transport.Transport
	mu sync.Mutex
	to []transport.PeerID
}

func (w *wantLog) Send(ctx context.Context, to transport.PeerID, payload []byte) error {
	if m, err := blob.Decode(payload); err == nil {
		if _, ok := m.(blob.Want); ok {
			w.mu.Lock()
			w.to = append(w.to, to)
			w.mu.Unlock()
		}
	}
	return w.Transport.Send(ctx, to, payload)
}

func (w *wantLog) sent() []transport.PeerID {
	w.mu.Lock()
	defer w.mu.Unlock()
	return slices.Clone(w.to)
}

// arrival is a joining device whose lines and Wants are recorded.
type arrival struct {
	*filesPeer
	rec   *recordLog
	wants *wantLog
}

// newArrival starts a device named id whose bulk lane records its Wants; run says whether its Files runs its loop
// (the network tests) or waits for the test's passes (see arrival.pass).
func newArrival(t *testing.T, net *memnet.Network, id transport.PeerID, o FilesOptions, run bool) *arrival {
	t.Helper()
	base, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	proj, err := project.Create(base, "p", "automerge:root")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = proj.Close() })
	a := &arrival{filesPeer: &filesPeer{proj: proj, base: base, log: new(securityLog), id: id}, rec: new(recordLog)}
	a.open(t, net, id, o, run)
	return a
}

// open starts a Files over a's project, on a new bulk lane named id: a restart when a's earlier one is closed.
func (a *arrival) open(t *testing.T, net *memnet.Network, id transport.PeerID, o FilesOptions, run bool) {
	t.Helper()
	if o.Allowed == nil {
		o.Allowed = func(transport.PeerID) bool { return true }
	}
	o.Log = slog.New(a.rec)
	a.wants = &wantLog{Transport: net.JoinBulk(id)}
	f, err := NewFiles(a.proj, a.wants, o)
	if err != nil {
		t.Fatal(err)
	}
	a.files = f
	var wg sync.WaitGroup
	ctx, cancel := context.WithCancel(t.Context())
	if run {
		wg.Go(func() { _ = f.Run(ctx) })
	}
	t.Cleanup(func() {
		cancel()
		wg.Wait()
		_ = f.Close()
	})
}

// pass is one wake-up of the arrival's loop, run by the test: the fetches that are due, to their end. A path
// retried at a wake-up shows as one more write, never as a loop.
func (a *arrival) pass(t *testing.T) {
	t.Helper()
	var wg sync.WaitGroup
	a.files.pump(t.Context(), &wg)
	wg.Wait()
}

// writes counts the writes of visible copies through the Files.writeBlob seam, and can fail them.
type writes struct {
	mu    sync.Mutex
	calls []string // the path of each call
	ok    []string // the path of each call that wrote or adopted
	fail  error    // returned instead of writing, when not nil
}

// countWrites puts w in the seam of a's Files, over the project's WriteBlob.
func (a *arrival) countWrites(fail error) *writes {
	w := &writes{fail: fail}
	write := a.files.writeBlob
	a.files.writeBlob = func(rel string, h [32]byte, src io.Reader) error {
		w.mu.Lock()
		w.calls = append(w.calls, rel)
		fail := w.fail
		w.mu.Unlock()
		if fail != nil {
			return fail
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

func (w *writes) count(rel string) (calls, ok int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return countOf(w.calls, rel), countOf(w.ok, rel)
}

func (w *writes) setFail(err error) {
	w.mu.Lock()
	w.fail = err
	w.mu.Unlock()
}

func countOf(paths []string, rel string) int {
	n := 0
	for _, p := range paths {
		if p == rel {
			n++
		}
	}
	return n
}

// heard records the paths announced through Files.SetOnHeld.
type heard struct {
	mu    sync.Mutex
	paths []string
}

func (h *heard) add(rel string) {
	h.mu.Lock()
	h.paths = append(h.paths, rel)
	h.mu.Unlock()
}

func (h *heard) got() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.paths)
}

// listen records what a's Files announces.
func (a *arrival) listen() *heard {
	h := new(heard)
	a.files.SetOnHeld(h.add)
	return h
}

// stored puts content in a's store, as an arrival would have, and returns the tree entry of a node at rel.
func (a *arrival) stored(t *testing.T, rel string, content []byte) project.TreeEntry {
	t.Helper()
	h, err := a.files.Blobs().PutBytes(content)
	if err != nil {
		t.Fatal(err)
	}
	return project.TreeEntry{Path: rel, Type: project.NodeBlob, Hash: h, Size: int64(len(content))}
}

// setTree projects tree at a.
func (a *arrival) setTree(t *testing.T, tree ...project.TreeEntry) {
	t.Helper()
	if rej, err := a.files.SetTree(tree); err != nil || len(rej) != 0 {
		t.Fatalf("SetTree = %v, %v", rej, err)
	}
}

var (
	herPicture   = []byte("\x89PNG\r\n\x1a\n\xff\xfe her picture, not UTF-8")
	theirPicture = []byte("\x89PNG\r\n\x1a\n the picture the node holds")
)

// hersClaimed is BN-5's held file: she published her own pic.png (claimed, settled), then the tree gave the node
// another version, stored here. It returns the entry of that version.
func (a *arrival) hersClaimed(t *testing.T) project.TreeEntry {
	t.Helper()
	a.writeFile(t, "pic.png", herPicture)
	h, size, err := a.files.PutBlob("pic.png")
	if err != nil {
		t.Fatal(err)
	}
	a.settle(t, "pic.png", h, size)
	theirs := a.stored(t, "pic.png", theirPicture)
	a.setTree(t, theirs)
	return theirs
}

// BN-8: a held path is not a written one, and it is not tried again at the next wake-ups until it is released; it
// is announced once. claimed: her claimed file; visible-then-edited: a visible copy she edits outside Inkwell, then a
// new version arrives.
func TestHeldPathNotRetried(t *testing.T) {
	check := func(t *testing.T, a *arrival, w *writes, h *heard, before int, mine []byte) {
		t.Helper()
		for range 3 {
			a.files.poke()
			a.pass(t)
		}
		if calls, ok := w.count("pic.png"); calls != before+1 || ok != before {
			t.Errorf("WriteBlob of the held pic.png called %d times (%d wrote); want %d, the held attempt once",
				calls, ok, before+1)
		}
		if got := h.got(); !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("announced %q, want pic.png once", got)
		}
		if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, mine) {
			t.Errorf("pic.png = %q, %v; want her bytes untouched", got, err)
		}
		if st, sum, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobHeld || sum != sha256.Sum256(mine) {
			t.Errorf("BlobState = %v, %x, %v; want held, her bytes' sum", st, sum, err)
		}
	}
	t.Run("claimed", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		h := a.listen()
		w := a.countWrites(nil)
		a.hersClaimed(t)
		check(t, a, w, h, 0, herPicture)
	})
	t.Run("visible-then-edited", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		h := a.listen()
		w := a.countWrites(nil)
		a.setTree(t, a.stored(t, "pic.png", theirPicture))
		a.pass(t)
		if calls, ok := w.count("pic.png"); calls != 1 || ok != 1 {
			t.Fatalf("the visible copy: %d calls, %d wrote", calls, ok)
		}
		edit := []byte("she drew on it")
		if err := a.base.WriteFile(a.proj.Dir()+"/pic.png", edit, 0o600); err != nil {
			t.Fatal(err)
		}
		a.setTree(t, a.stored(t, "pic.png", []byte("the next version of the node")))
		check(t, a, w, h, 1, edit)
	})
}

// BN-5, G6: « Prendre la leur » on a held path: Files.SetAside moves her bytes aside, opted out, and releases the
// path, whose copy is then written once.
func TestTakeTheirsWritesTheCopy(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	w := a.countWrites(nil)
	a.hersClaimed(t)
	a.pass(t)
	outcome, name, err := a.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture))
	if err != nil || outcome != project.AsideMoved || name != "pic (ma version).png" {
		t.Fatalf("SetAside = %v, %q, %v; want moved to « pic (ma version).png »", outcome, name, err)
	}
	if got, err := a.read(t, name); err != nil || !bytes.Equal(got, herPicture) {
		t.Errorf("aside file = %q, %v; want her bytes", got, err)
	}
	if !a.files.OptedOut(name) {
		t.Error("the aside file is not opted out")
	}
	for range 3 {
		a.pass(t)
	}
	if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
		t.Errorf("pic.png = %q, %v; want the node's bytes", got, err)
	}
	if _, ok := w.count("pic.png"); ok != 1 {
		t.Errorf("the copy written %d times, want once", ok)
	}

	// The held mark, not a written one, is what a read of the state releases (BN-8): she puts the node's bytes back
	// in her file manager, the state reads « visible », the path is released and the arrival adopts the file.
	b := newArrival(t, memnet.New(1, memnet.Faults{}), "c", FilesOptions{}, false)
	wb := b.countWrites(nil)
	b.hersClaimed(t)
	b.pass(t)
	if err := b.base.WriteFile(b.proj.Dir()+"/pic.png", theirPicture, 0o600); err != nil {
		t.Fatal(err)
	}
	if st, _, _, err := b.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
		t.Fatalf("BlobState after she put the node's bytes back = %v, %v; want visible", st, err)
	}
	b.pass(t)
	if calls, ok := wb.count("pic.png"); calls != 2 || ok != 1 {
		t.Errorf("after the release: %d calls, %d adopted; want the held attempt, then one adoption", calls, ok)
	}
}

// BN-3, BN-5: « Garder le mien » on a held path: ReplaceBlob stores her bytes, claims them as the replacement of the
// node's `content` and serves them; the path stays held until the tree gives it her bytes, which are then adopted
// with no write. A path that is not held is refused.
func TestKeepMineRepublishes(t *testing.T) {
	pid := trust.ProjectID{7}
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{Project: pid}, false)
	w := a.countWrites(nil)
	theirs := a.hersClaimed(t)
	a.pass(t)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: theirs.Hash, Size: theirs.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, size, err := a.files.ReplaceBlob("pic.png", node)
	mine := pblob.Content{Hash: blob.HashOf(herPicture), Size: int64(len(herPicture))}
	if err != nil || h != mine.Hash || size != mine.Size {
		t.Fatalf("ReplaceBlob = %x, %d, %v; want her bytes", h, size, err)
	}
	if !a.files.Blobs().Has(blob.Hash(h)) || !a.files.referenced(blob.Hash(h)) {
		t.Error("her bytes are not stored and served")
	}
	i := slices.IndexFunc(a.proj.PendingClaims(), func(c project.PendingClaim) bool { return c.Path == "pic.png" })
	if i < 0 || !a.proj.PendingClaims()[i].Replace || a.proj.PendingClaims()[i].Doc != pblob.ClaimIdentity(node, mine) {
		t.Errorf("pending claims %+v: want pic.png, a replacement of %s", a.proj.PendingClaims(), node)
	}
	a.pass(t)
	if calls, _ := w.count("pic.png"); calls != 1 {
		t.Errorf("WriteBlob called %d times before the new content; want the held attempt alone", calls)
	}
	before, err := a.base.Stat(a.proj.Dir() + "/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	a.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size})
	a.pass(t)
	after, err := a.base.Stat(a.proj.Dir() + "/pic.png")
	if err != nil || !os.SameFile(before, after) || !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("pic.png rewritten: %v, %v → %v", err, before.ModTime(), after.ModTime())
	}
	if calls, ok := w.count("pic.png"); calls != 2 || ok != 1 {
		t.Errorf("WriteBlob after the new content: %d calls, %d adopted; want one adoption", calls, ok)
	}
	if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
		t.Errorf("BlobState after the adoption = %v, %v; want visible", st, err)
	}
	other := newArrival(t, memnet.New(1, memnet.Faults{}), "c", FilesOptions{Project: pid}, false)
	other.setTree(t, other.stored(t, "pic.png", theirPicture))
	other.pass(t)
	if _, _, err := other.files.ReplaceBlob("pic.png", node); !errors.Is(err, project.ErrNotHeld) {
		t.Errorf("ReplaceBlob of a visible copy = %v, want ErrNotHeld", err)
	}
}

// pushes plays the webview on a store stream served as cmd/inkwell serves it, over f, with f's held paths pushed
// through NotifyExternal.
type pushes struct {
	*storePage
}

func newPushes(t *testing.T, f *Files) *pushes {
	t.Helper()
	srv := bridge.NewStoreServer(f, f, f, slog.New(slog.DiscardHandler))
	f.SetOnHeld(srv.NotifyBlob)
	ctx, cancel := context.WithCancel(t.Context())
	conn := &joinConn{ctx: ctx, cancel: cancel, in: make(chan []byte, 16), sent: make(chan []byte, 16)}
	var wg sync.WaitGroup
	wg.Go(func() { srv.Serve(conn) })
	t.Cleanup(func() { cancel(); wg.Wait() })
	return &pushes{&storePage{t: t, conn: conn}}
}

// external returns the paths pushed as outside changes so far.
func (p *pushes) external() []string {
	p.t.Helper()
	var out []string
	for {
		select {
		case b := <-p.conn.sent:
			r, err := storeReply(b)
			if err != nil {
				p.t.Fatal(err)
			}
			if r.Status == bridge.StatusExternal {
				out = append(out, string(r.Payload))
			}
		default:
			return out
		}
	}
}

// ED-14: a held path is pushed to the webview once, through the store stream's NotifyExternal.
func TestHeldNotifiesWebview(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		page := newPushes(t, a.files)
		synctest.Wait()
		a.hersClaimed(t)
		for range 3 {
			a.pass(t)
		}
		synctest.Wait()
		if got := page.external(); !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("pushed %q, want pic.png once", got)
		}
	})
}

// §14 point 8 (review round 1, major 1): a write the folder cannot make safely is not retried by the arrival; the
// path is unsafe for its version, announced once, and BlobState says so. A new version or path writes again; a
// restart tries once again (the mark lives in memory).
func TestArrivalUnsafeFolderNotRetried(t *testing.T) {
	clock := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
	advance := func(d time.Duration) { mu.Lock(); clock = clock.Add(d); mu.Unlock() }
	setup := func(t *testing.T) (*arrival, *memnet.Network, *writes, *heard, project.TreeEntry) {
		net := memnet.New(1, memnet.Faults{})
		a := newArrival(t, net, "b", FilesOptions{Blob: blob.Options{Now: now}}, false)
		h := a.listen()
		w := a.countWrites(project.ErrNoSafeReplace)
		e := a.stored(t, "pic.png", theirPicture)
		a.setTree(t, e)
		a.pass(t)
		if calls, _ := w.count("pic.png"); calls != 1 {
			t.Fatalf("WriteBlob called %d times, want once", calls)
		}
		return a, net, w, h, e
	}
	t.Run("not-retried", func(t *testing.T) {
		a, _, w, h, e := setup(t)
		for range 3 {
			advance(retryBroken + time.Minute)
			a.files.poke()
			a.pass(t)
		}
		if calls, _ := w.count("pic.png"); calls != 1 {
			t.Errorf("WriteBlob of the unsafe path called %d times past retryBroken, want once", calls)
		}
		if got := h.got(); !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("announced %q, want pic.png once", got)
		}
		if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != project.BlobUnsafe {
			t.Errorf("BlobState = %v, %v; want unsafe", st, err)
		}
		a.files.mu.Lock()
		_, failed := a.files.failed[blob.Ref{Hash: e.Hash, Size: e.Size}]
		a.files.mu.Unlock()
		if failed {
			t.Error("the unsafe blob is in Files.failed: it would be retried")
		}
	})
	t.Run("new-version", func(t *testing.T) {
		a, _, w, _, e := setup(t)
		next := a.stored(t, "pic.png", []byte("the next version of the node"))
		a.setTree(t, next)
		a.pass(t)
		if calls, _ := w.count("pic.png"); calls != 2 {
			t.Errorf("WriteBlob of a new version called %d times in all, want 2", calls)
		}
		e.Path = "copy.png"
		a.setTree(t, next, e)
		a.pass(t)
		if calls, _ := w.count("copy.png"); calls != 1 {
			t.Errorf("WriteBlob of a new path called %d times, want once", calls)
		}
	})
	t.Run("restart", func(t *testing.T) {
		a, net, _, _, e := setup(t)
		if err := a.files.Close(); err != nil {
			t.Fatal(err)
		}
		a.open(t, net, "b2", FilesOptions{Blob: blob.Options{Now: now}}, false)
		w := a.countWrites(project.ErrNoSafeReplace)
		a.setTree(t, e)
		a.pass(t)
		a.pass(t)
		if calls, _ := w.count("pic.png"); calls != 1 {
			t.Errorf("WriteBlob after a restart called %d times, want once again", calls)
		}
	})
}

// Round 2, major: the store server wired over *Files, as cmd/inkwell wires it, answers OpBlobState « unsafe » for a
// path Files holds unsafe: Files.BlobState overrides the project's, which knows nothing of it.
func TestStoreServerBlobStateThroughFiles(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		page := newPushes(t, a.files)
		w := a.countWrites(project.ErrNoSafeReplace)
		a.setTree(t, a.stored(t, "pic.png", theirPicture))
		a.pass(t)
		synctest.Wait()
		if got := page.external(); !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("pushed %q, want pic.png once", got)
		}
		if st, _, _, err := a.proj.BlobState("pic.png"); err != nil || st != project.BlobAbsent {
			t.Fatalf("the project's BlobState = %v, %v; want absent", st, err)
		}
		r := page.call(bridge.OpBlobState, []string{"pic.png"}, nil)
		if r.Status != bridge.StatusOK || len(r.Payload) != 1+sha256.Size || project.BlobState(r.Payload[0]) != project.BlobUnsafe {
			t.Errorf("OpBlobState = %d %x; want OK, « unsafe »", r.Status, r.Payload)
		}
		// FM1b-4f3b: the read, which finds the path absent, does not release it: the folder, not the file, refused
		// the write (spec BN-8, §14 point 8), so the next passes do not try it again.
		a.pass(t)
		a.pass(t)
		if calls, _ := w.count("pic.png"); calls != 1 {
			t.Errorf("WriteBlob of the unsafe path called %d times after its state was read, want once", calls)
		}
	})
}

// holders starts two devices holding content at pic.png, "another" and "writer", and the joiner "b" linked to
// both, its Files running.
func holders(t *testing.T, net *memnet.Network, content []byte) (*filesPeer, *filesPeer, *arrival, project.TreeEntry) {
	t.Helper()
	another := newFilesPeer(t, net, "another", FilesOptions{})
	writer := newFilesPeer(t, net, "writer", FilesOptions{})
	e := another.addBlob(t, "pic.png", content)
	writer.addBlob(t, "pic.png", content)
	for _, p := range []*filesPeer{another, writer} {
		_ = p.files.SetReferenced(hashes([]project.TreeEntry{e}))
	}
	b := newArrival(t, net, "b", FilesOptions{}, true)
	net.Link("another", "b")
	net.Link("writer", "b")
	e.Author = "writer"
	return another, writer, b, e
}

// BN-7: the joiner's first Want goes to the writer the tree names, not to the holder the usual order puts first.
func TestArrivalAsksAuthorFirst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, _, b, e := holders(t, memnet.New(1, memnet.Faults{}), data(60_000, 21))
		b.setTree(t, e)
		waitStored(t, b.filesPeer, 1)
		if got := b.wants.sent(); len(got) == 0 || got[0] != "writer" {
			t.Errorf("Wants sent to %q; want the writer first", got)
		}
	})
}

// BN-9, §8.1: the writer, asked first, forges a slice: it is refused, the fault is the writer's alone, and the
// bytes come from the other holder; the copy equals the source by BLAKE3 and SHA-256.
func TestForgedSliceFromAuthorRefused(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		content := data(2<<20, 22)
		another := newFilesPeer(t, net, "another", FilesOptions{})
		e := another.addBlob(t, "doc.pdf", content)
		_ = another.files.SetReferenced(hashes([]project.TreeEntry{e}))
		writer := net.JoinBulk("writer") // answers every Want with a slice whose proof is altered
		ctx, cancel := context.WithCancel(t.Context())
		var wg sync.WaitGroup
		wg.Go(func() {
			for {
				ev, err := writer.Recv(ctx)
				if err != nil {
					return
				}
				m, _ := blob.Decode(ev.Payload)
				if w, ok := m.(blob.Want); ok {
					if s, err := another.files.Blobs().ReadSlice(blob.Hash(e.Hash), w.Offset, w.Length); err == nil {
						s.Bao[len(s.Bao)-1] ^= 1
						if out, err := blob.Encode(s); err == nil {
							_ = writer.Send(ctx, ev.Peer, out)
						}
					}
				}
			}
		})
		defer func() { cancel(); wg.Wait() }()
		b := newArrival(t, net, "b", FilesOptions{}, true)
		net.Link("another", "b")
		net.Link("writer", "b")
		e.Author = "writer"
		b.setTree(t, e)
		waitStored(t, b.filesPeer, 1)
		synctest.Wait()
		got, err := b.read(t, "doc.pdf")
		if err != nil || sha256.Sum256(got) != sha256.Sum256(content) || blob.HashOf(got) != blob.Hash(e.Hash) {
			t.Fatalf("doc.pdf at b = %d bytes, %v; want the source by SHA-256 and BLAKE3", len(got), err)
		}
		if w := b.wants.sent(); len(w) == 0 || w[0] != "writer" {
			t.Errorf("Wants sent to %q; want the writer first", w)
		}
		var writerFaults int
		for _, r := range b.rec.security() {
			switch r.attrs["peer"] {
			case "writer":
				writerFaults++
			case "another":
				t.Errorf("a fault counted against the honest holder: %+v", r)
			}
		}
		if writerFaults == 0 {
			t.Error("no security event names the writer for its forged slice")
		}
	})
}

// BN-9: a node whose size is not the file's is a size fault: listed, one security line naming the writer, never
// asked for nor written again, no fault for the holder, the partial download dropped; a new version clears it.
func TestSizeFaultNeverRequestedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		content := data(60_000, 23)
		_, _, b, e := holders(t, net, content)
		wrong := e
		wrong.Size++
		b.setTree(t, wrong)
		for i := 0; len(b.files.Status().SizeFaults) == 0; i++ {
			if i == 1000 {
				t.Fatalf("no size fault: %+v", b.files.Status())
			}
			time.Sleep(time.Second)
			synctest.Wait()
		}
		if got := b.files.Status().SizeFaults; !slices.Equal(got, []string{"pic.png"}) {
			t.Errorf("SizeFaults = %q, want pic.png", got)
		}
		sec := b.rec.security()
		if len(sec) != 1 || !strings.Contains(sec[0].attrs["authors"], "writer") || sec[0].attrs["peer"] != "" {
			t.Errorf("security lines %+v; want one, naming the writer, none against a holder", sec)
		}
		asked := len(b.wants.sent())
		for range 3 {
			time.Sleep(retryBroken + retryNoPeer)
			b.files.poke()
			synctest.Wait()
		}
		if got := len(b.wants.sent()); got != asked {
			t.Errorf("%d Wants after the size fault, want none past the %d before", got-asked, asked)
		}
		if _, err := b.read(t, "pic.png"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("pic.png written for a size fault: %v", err)
		}
		partial := b.proj.Dir() + "/.inkwell/blobs/partial/" + blob.Hash(e.Hash).Hex()
		for _, name := range []string{partial, partial + ".map"} {
			if _, err := b.base.Stat(name); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("%s left: %v", name, err)
			}
		}
		b.setTree(t, e) // a new version: the right size
		waitStored(t, b.filesPeer, 1)
		synctest.Wait()
		if got, err := b.read(t, "pic.png"); err != nil || !bytes.Equal(got, content) {
			t.Errorf("pic.png after the new version = %d bytes, %v", len(got), err)
		}
		if got := b.files.Status().SizeFaults; len(got) != 0 {
			t.Errorf("SizeFaults = %q after a new version", got)
		}
	})
}

// BN-9: a size fault is the fault of one version. It is kept while the tree names that version, and forgotten once
// the tree no longer does, so the set never outgrows the tree.
func TestSizeFaultsPrunedWithTheTree(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	right := a.stored(t, "pic.png", theirPicture)
	wrong := right
	wrong.Size++
	faults := func() int {
		a.files.mu.Lock()
		defer a.files.mu.Unlock()
		return len(a.files.sizeFaults)
	}
	a.setTree(t, wrong)
	a.pass(t)
	if n := faults(); n != 1 {
		t.Fatalf("%d size faults after a stored blob of another length, want 1", n)
	}
	a.setTree(t, wrong, a.stored(t, "other.png", herPicture))
	if n := faults(); n != 1 {
		t.Errorf("%d size faults while the tree still names the version, want 1", n)
	}
	a.setTree(t, right)
	if n := faults(); n != 0 {
		t.Errorf("%d size faults once the tree no longer names the version, want 0", n)
	}
}

// Code review 3.2: a held path whose file of hers is no longer there is released by the next BlobState read, which
// finds the path absent or the node's own bytes, and its copy is then written once: she removed her file, she put
// the node's bytes back, or « Prendre la leur » moved her file aside between the write's refusal and the arrival's
// mark, which announces the path, so the webview reads its state.
func TestHeldPathReleasedWhenHerFileLeaves(t *testing.T) {
	released := func(t *testing.T, a *arrival, w *writes, want project.BlobState) {
		t.Helper()
		a.pass(t)
		if _, ok := w.count("pic.png"); ok != 0 {
			t.Fatalf("pic.png written %d times while held, want none", ok)
		}
		if st, _, _, err := a.files.BlobState("pic.png"); err != nil || st != want {
			t.Fatalf("BlobState = %v, %v; want %v", st, err, want)
		}
		for range 3 {
			a.pass(t)
		}
		if _, ok := w.count("pic.png"); ok != 1 {
			t.Errorf("the released path's copy written %d times, want once", ok)
		}
		if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
			t.Errorf("pic.png = %q, %v; want the node's bytes", got, err)
		}
	}
	held := func(t *testing.T, a *arrival) *writes {
		t.Helper()
		w := a.countWrites(nil)
		a.hersClaimed(t)
		a.pass(t)
		if calls, ok := w.count("pic.png"); calls != 1 || ok != 0 {
			t.Fatalf("the held attempt: %d calls, %d wrote; want 1, 0", calls, ok)
		}
		return w
	}
	t.Run("removed", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		w := held(t, a)
		if err := a.base.Remove(a.proj.Dir() + "/pic.png"); err != nil {
			t.Fatal(err)
		}
		released(t, a, w, project.BlobAbsent)
	})
	t.Run("theirs-put-back", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		w := held(t, a)
		a.writeFile(t, "pic.png", theirPicture)
		released(t, a, w, project.BlobVisible)
	})
	t.Run("set-aside-race", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		h := a.listen()
		write := a.files.writeBlob
		var once sync.Once
		a.files.writeBlob = func(rel string, hash [32]byte, src io.Reader) error {
			err := write(rel, hash, src)
			if errors.Is(err, project.ErrExternalEdit) {
				once.Do(func() {
					// « Prendre la leur » lands after the refusal, before the arrival marks the path held.
					out, _, serr := a.files.SetAside(rel, "ma version", sha256.Sum256(herPicture))
					if serr != nil || out != project.AsideMoved {
						t.Errorf("SetAside = %v, %v; want moved", out, serr)
					}
				})
			}
			return err
		}
		w := held(t, a)
		if got := h.got(); !slices.Equal(got, []string{"pic.png"}) {
			t.Fatalf("announced %q, want pic.png once: the webview would not read its state", got)
		}
		released(t, a, w, project.BlobAbsent)
	})
}

// Code review 3.3: a write the project refuses with ErrBlobMoved (its tree no longer gives that version at the
// path: a SetTree between the project's ApplyTree and the arrival's own maps, or a tree the project could not apply)
// waits for the next tree: with the clock standing still, no write again at the next wake-ups and nothing in
// Files.failed; the next SetTree tries it once more.
func TestArrivalBlobMovedWaitsForTree(t *testing.T) {
	clock := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b",
		FilesOptions{Blob: blob.Options{Now: func() time.Time { return clock }}}, false)
	w := a.countWrites(project.ErrBlobMoved)
	e := a.stored(t, "pic.png", theirPicture)
	a.setTree(t, e)
	a.pass(t)
	for range 3 {
		a.files.poke()
		a.pass(t)
	}
	if calls, _ := w.count("pic.png"); calls != 1 {
		t.Errorf("WriteBlob of a moved path called %d times at the next wake-ups, want once", calls)
	}
	a.files.mu.Lock()
	_, failed := a.files.failed[blob.Ref{Hash: e.Hash, Size: e.Size}]
	a.files.mu.Unlock()
	if failed {
		t.Error("the moved path's blob is in Files.failed: it would be retried at retryBroken")
	}
	w.setFail(nil)
	a.setTree(t, e)
	a.pass(t)
	if calls, ok := w.count("pic.png"); calls != 2 || ok != 1 {
		t.Errorf("after the next tree: %d calls, %d wrote; want 2, 1", calls, ok)
	}
}

// BN-9 (code review round 2, finding 1): two nodes of one hash with different sizes, the forged one last in the tree.
// Each version is fetched and judged on its own: the honest path is written, and only the forged version is a size
// fault. stored: the blob is in the store already; fetched: it comes from the holders, the forged version (smaller)
// asked for first.
func TestSizeFaultIsTheForgedVersionAlone(t *testing.T) {
	check := func(t *testing.T, a *arrival, content []byte) {
		t.Helper()
		if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, content) {
			t.Errorf("pic.png = %d bytes, %v; want the honest version written", len(got), err)
		}
		if _, err := a.read(t, "twin.png"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("twin.png written for a forged size: %v", err)
		}
		if got := a.files.Status().SizeFaults; !slices.Equal(got, []string{"twin.png"}) {
			t.Errorf("SizeFaults = %q, want the forged version's twin.png alone", got)
		}
	}
	t.Run("stored", func(t *testing.T) {
		a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
		honest := a.stored(t, "pic.png", theirPicture)
		forged := honest
		forged.Path, forged.Size = "twin.png", honest.Size+1
		a.setTree(t, honest, forged)
		a.pass(t)
		a.pass(t)
		check(t, a, theirPicture)
	})
	t.Run("fetched", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			content := data(60_000, 24)
			_, _, b, e := holders(t, memnet.New(1, memnet.Faults{}), content)
			forged := e
			forged.Path, forged.Size = "twin.png", e.Size-1
			b.setTree(t, e, forged)
			for i := 0; ; i++ {
				_, err := b.read(t, "pic.png")
				if err == nil && len(b.files.Status().SizeFaults) != 0 {
					break
				}
				if i == 1000 {
					t.Fatalf("pic.png: %v; status %+v", err, b.files.Status())
				}
				time.Sleep(time.Second)
				synctest.Wait()
			}
			check(t, b, content)
		})
	})
}

// BN-5 (code review round 2, finding 2): « Prendre la leur » after « Garder le mien » retires the replacement: no
// claim is left pending, and her bytes, stored for the replacement, are no longer served.
func TestTakeTheirsRetiresKeepMine(t *testing.T) {
	pid := trust.ProjectID{7}
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{Project: pid}, false)
	theirs := a.hersClaimed(t)
	a.pass(t)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: theirs.Hash, Size: theirs.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := a.files.ReplaceBlob("pic.png", node)
	if err != nil {
		t.Fatal(err)
	}
	if outcome, _, err := a.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture)); err != nil || outcome != project.AsideMoved {
		t.Fatalf("SetAside = %v, %v; want moved", outcome, err)
	}
	if i := slices.IndexFunc(a.proj.PendingClaims(), func(c project.PendingClaim) bool { return c.Path == "pic.png" }); i >= 0 {
		t.Errorf("pending claim %+v after « Prendre la leur », want none", a.proj.PendingClaims()[i])
	}
	if a.files.referenced(blob.Hash(h)) {
		t.Error("her bytes are still served after « Prendre la leur »")
	}
}
