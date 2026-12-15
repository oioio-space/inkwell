package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/store"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// editedCopy is a device whose arrival wrote the copy of pic.png at theirPicture, then restarted (so that its Files
// remembers no write) with the person's file replaced outside Inkwell by mine. It returns the entry of the node's
// version, the writes and the announcements of the restarted Files, and the network.
type editedCopy struct {
	*arrival
	net   *memnet.Network
	opts  FilesOptions
	entry project.TreeEntry
	w     *writes
	h     *heard
}

func newEditedCopy(t *testing.T, opts FilesOptions, mine []byte) *editedCopy {
	t.Helper()
	net := memnet.New(1, memnet.Faults{})
	a := newArrival(t, net, "b", opts, false)
	e := a.stored(t, "pic.png", theirPicture)
	a.setTree(t, e)
	a.pass(t)
	if got, err := a.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
		t.Fatalf("the copy = %q, %v; want the node's bytes", got, err)
	}
	if err := a.base.WriteFile(a.proj.Dir()+"/pic.png", mine, 0o600); err != nil {
		t.Fatal(err)
	}
	return &editedCopy{arrival: a, net: net, opts: opts, entry: e}
}

// restart closes the Files and opens another over the same project, with the tree set again: the arrival tries the
// node's version at the edited path, as it does after any restart.
func (c *editedCopy) restart(t *testing.T) {
	t.Helper()
	if err := c.files.Close(); err != nil {
		t.Fatal(err)
	}
	c.open(t, c.net, "b2", c.opts, false)
	c.h, c.w = c.listen(), c.countWrites(nil)
	c.setTree(t, c.entry)
}

// wakeups runs n wake-ups of the arrival's loop.
func (c *editedCopy) wakeups(t *testing.T, n int) {
	t.Helper()
	for range n {
		c.files.poke()
		c.pass(t)
	}
}

// wantEdited fails unless pic.png is « edited »: her bytes' SHA-256 and the base.
func wantEdited(t *testing.T, f *Files, mine []byte, base [32]byte) {
	t.Helper()
	st, sum, got, err := f.BlobState("pic.png")
	if err != nil || st != project.BlobEdited || sum != sha256.Sum256(mine) || got != base {
		t.Errorf("BlobState = %v, %x, base %x, %v; want edited, her sum, base %x", st, sum, got, err, base)
	}
}

// BN-11: she replaces the copy outside Inkwell. Its state is « edited », with the base: the arrival, which tries the
// node's version again, is refused, never writes over it and announces it once; « Garder le mien » is accepted for
// an edited path (BN-3's replacement: her bytes stored, served, a pending claim `<node id>|<her content>`); the tree
// with her content adopts the file with no write; after the settle the file is the node's and her content the base.
func TestOutsideReplacePublished(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	c.restart(t)
	c.wakeups(t, 3)
	if calls, ok := c.w.count("pic.png"); calls != 1 || ok != 0 {
		t.Errorf("WriteBlob of the edited pic.png called %d times (%d wrote); want the refused attempt once", calls, ok)
	}
	if got := c.h.got(); !slices.Equal(got, []string{"pic.png"}) {
		t.Errorf("announced %q, want pic.png once", got)
	}
	if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, herPicture) {
		t.Errorf("pic.png = %q, %v; want her bytes untouched", got, err)
	}
	wantEdited(t, c.files, herPicture, c.entry.Hash)

	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, size, err := c.files.ReplaceBlob("pic.png", node)
	mine := pblob.Content{Hash: blob.HashOf(herPicture), Size: int64(len(herPicture))}
	if err != nil || h != mine.Hash || size != mine.Size {
		t.Fatalf("ReplaceBlob of an edited path = %x, %d, %v; want her bytes accepted", h, size, err)
	}
	if !c.files.Blobs().Has(blob.Hash(h)) || !c.files.referenced(blob.Hash(h)) {
		t.Error("her bytes are not stored and served")
	}
	if doc := c.pendingDoc("pic.png"); doc != pblob.ClaimIdentity(node, mine) {
		t.Errorf("pending claim %q, want %q", doc, pblob.ClaimIdentity(node, mine))
	}
	before, err := c.base.Stat(c.proj.Dir() + "/pic.png")
	if err != nil {
		t.Fatal(err)
	}
	c.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size})
	c.pass(t)
	after, err := c.base.Stat(c.proj.Dir() + "/pic.png")
	if err != nil || after.ModTime() != before.ModTime() || after.Size() != before.Size() {
		t.Errorf("pic.png rewritten: %v, %v → %v", err, before.ModTime(), after.ModTime())
	}
	if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, herPicture) {
		t.Errorf("pic.png = %q after the adoption, want her bytes", got)
	}
	if err := c.files.SettleClaim("pic.png", pblob.ClaimIdentity(node, mine), project.SettleAttested); err != nil {
		t.Fatal(err)
	}
	if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
		t.Errorf("BlobState after the settle = %v, %v; want visible", st, err)
	}
	again := []byte("and drawn on once more")
	if err := c.base.WriteFile(c.proj.Dir()+"/pic.png", again, 0o600); err != nil {
		t.Fatal(err)
	}
	wantEdited(t, c.files, again, mine.Hash) // her published content is the base of the next edit
}

// BN-11, LostRace's Go half: the publication's PutBlob is done, then a tree with another version arrives before the
// webview writes G: her file is held (claimed), never written over, and her bytes stay stored.
func TestOutsideReplaceRecheckAtWrite(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	c.restart(t)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := c.files.ReplaceBlob("pic.png", node)
	if err != nil {
		t.Fatal(err)
	}
	other := c.stored(t, "pic.png", []byte("another device's version, arrived first"))
	c.setTree(t, other)
	c.wakeups(t, 3)
	if st, sum, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobHeld || sum != sha256.Sum256(herPicture) {
		t.Errorf("BlobState = %v, %x, %v; want held, her bytes' sum", st, sum, err)
	}
	if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, herPicture) {
		t.Errorf("pic.png = %q, %v; want her bytes never written over", got, err)
	}
	if !c.files.Blobs().Has(blob.Hash(h)) {
		t.Error("her bytes are no longer stored")
	}
	// The lost race leaves the base as it was (BN-11: only an attested publication moves it), in the record on disk.
	if got := rawOwnedRecord(t, c.arrival, "pic.png"); got.Base != hex.EncodeToString(c.entry.Hash[:]) {
		t.Errorf("record base = %q, want the node's first version %x", got.Base, c.entry.Hash)
	}
}

// rawOwnedRecord reads the saved record of the path rel straight from the project's record store.
func rawOwnedRecord(t *testing.T, a *arrival, rel string) (rec struct {
	Hash string `json:"hash"`
	Base string `json:"base"`
},
) {
	t.Helper()
	root, err := a.base.OpenRoot(a.proj.Dir() + "/.inkwell/owned")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = root.Close() }()
	kv, err := store.Open(root)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256([]byte(rel))
	data, err := kv.Load([]string{"f", hex.EncodeToString(sum[:])})
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatal(err)
	}
	return rec
}

// BN-6, BN-11: the publication of an edited path refused by the bound (a file over the limit) or by the project's
// quota: the refusal's error, nothing stored nor claimed, the path still edited and never written over.
func TestOutsideReplaceRefusedStaysHeld(t *testing.T) {
	pid := trust.ProjectID{7}
	big := bytes.Repeat([]byte("x"), 300)
	for _, tc := range []struct {
		name string
		opts blob.Options
		want func(error) bool
	}{
		{"bound", blob.Options{MaxFile: 200}, func(err error) bool { _, ok := errors.AsType[*bridge.TooLargeError](err); return ok }},
		{"quota", blob.Options{MaxProject: 200}, func(err error) bool { return errors.Is(err, bridge.ErrProjectQuota) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newEditedCopy(t, FilesOptions{Project: pid, Blob: tc.opts}, big)
			c.restart(t)
			node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
			if err != nil {
				t.Fatal(err)
			}
			if _, _, err := c.files.ReplaceBlob("pic.png", node); err == nil || !tc.want(err) {
				t.Fatalf("ReplaceBlob = %v, want the %s refusal", err, tc.name)
			}
			if c.files.Blobs().Has(blob.HashOf(big)) {
				t.Error("the refused bytes are stored")
			}
			if doc := c.pendingDoc("pic.png"); doc != "" {
				t.Errorf("a claim %q is pending after the refusal", doc)
			}
			c.wakeups(t, 3)
			if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, big) {
				t.Errorf("pic.png = %d bytes, %v; want her file never written over", len(got), err)
			}
			wantEdited(t, c.files, big, c.entry.Hash)
		})
	}
}

// BN-10, BN-11 (a reader never publishes: Go does not know the role): an edited path that nobody publishes is never
// written over at its version nor at the next one, where it is held; not tried again at each wake-up; pushed once
// per version; « Reprendre la version du projet » (SetAside) moves her bytes aside, opted out, and the copy is
// written once.
func TestReaderOutsideEditHeld(t *testing.T) {
	c := newEditedCopy(t, FilesOptions{}, herPicture)
	c.restart(t)
	c.wakeups(t, 3)
	if calls, ok := c.w.count("pic.png"); calls != 1 || ok != 0 {
		t.Errorf("WriteBlob of the edited path: %d calls, %d wrote; want the refused attempt once", calls, ok)
	}
	if got := c.h.got(); !slices.Equal(got, []string{"pic.png"}) {
		t.Errorf("announced %q, want pic.png once", got)
	}
	next := c.stored(t, "pic.png", []byte("the next version of the node"))
	c.setTree(t, next)
	c.wakeups(t, 3)
	if calls, ok := c.w.count("pic.png"); calls != 2 || ok != 0 {
		t.Errorf("after the next version: %d calls, %d wrote; want one more refused attempt", calls, ok)
	}
	if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobHeld {
		t.Errorf("BlobState at the next version = %v, %v; want held", st, err)
	}
	if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, herPicture) {
		t.Errorf("pic.png = %q, want her bytes", got)
	}
	outcome, name, err := c.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture))
	if err != nil || outcome != project.AsideMoved || name != "pic (ma version).png" {
		t.Fatalf("SetAside = %v, %q, %v; want moved", outcome, name, err)
	}
	c.wakeups(t, 3)
	if got, _ := c.read(t, name); !bytes.Equal(got, herPicture) || !c.files.OptedOut(name) {
		t.Errorf("aside file = %q (opted out %v), want her bytes, opted out", got, c.files.OptedOut(name))
	}
	if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, []byte("the next version of the node")) {
		t.Errorf("pic.png = %q, want the node's version", got)
	}
	if _, ok := c.w.count("pic.png"); ok != 1 {
		t.Errorf("the copy was written %d times, want once", ok)
	}

	// The same edit at the version the arrival wrote (no restart), on a device whose Files still counts the copy as
	// written: moving her file aside makes the copy due again.
	d := newEditedCopy(t, FilesOptions{}, herPicture)
	wantEdited(t, d.files, herPicture, d.entry.Hash)
	d.w = d.countWrites(nil)
	if outcome, _, err := d.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture)); err != nil || outcome != project.AsideMoved {
		t.Fatalf("SetAside of the edited copy = %v, %v; want moved", outcome, err)
	}
	d.wakeups(t, 3)
	if got, _ := d.read(t, "pic.png"); !bytes.Equal(got, theirPicture) {
		t.Errorf("pic.png = %q, want the node's copy written again", got)
	}
	if _, ok := d.w.count("pic.png"); ok != 1 {
		t.Errorf("the copy was written %d times, want once", ok)
	}
}

// BN-11: her undo, in the product order: her publication adopted and settled, « Annuler » sets her bytes aside (UndoAside, not SetAside, which refuses the node's own bytes: at the
// aside name, opted out), then the tree's content goes back to the base: its bytes, still in the store, referenced
// while the undo is offered, are written at the path once.
func TestUndoRepublishesBase(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, size, err := c.files.ReplaceBlob("pic.png", node)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.files.SetReferenced([][bridge.HashSize]byte{h, c.entry.Hash}); err != nil { // the webview keeps the base
		t.Fatal(err)
	}
	mine := pblob.Content{Hash: h, Size: size}
	w := c.countWrites(nil)
	c.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size}) // G has her content
	c.wakeups(t, 2)                                                                               // the arrival adopts her file
	if err := c.files.SettleClaim("pic.png", pblob.ClaimIdentity(node, mine), project.SettleAttested); err != nil {
		t.Fatal(err)
	}
	if !c.files.Blobs().Has(blob.Hash(c.entry.Hash)) || !c.files.referenced(blob.Hash(c.entry.Hash)) {
		t.Fatal("the base's bytes are not stored and referenced: nothing to undo with")
	}
	if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobVisible {
		t.Fatalf("BlobState before the undo = %v, %v; want visible: her file is the node's own", st, err)
	}
	if outcome, _, err := c.files.SetAside("pic.png", "ma version", sha256.Sum256(herPicture)); err != nil || outcome != project.AsideNotHers {
		t.Fatalf("SetAside of the adopted file = %v, %v; want AsideNotHers (it is the node's own bytes)", outcome, err)
	}
	outcome, name, err := c.files.UndoAside("pic.png", "ma version", sha256.Sum256(herPicture))
	if err != nil || outcome != project.AsideMoved || name != "pic (ma version).png" {
		t.Fatalf("UndoAside = %v, %q, %v; want her bytes moved aside", outcome, name, err)
	}
	if got, err := c.read(t, name); err != nil || !bytes.Equal(got, herPicture) || !c.files.OptedOut(name) {
		t.Errorf("aside file = %q, %v (opted out %v); want her bytes, opted out", got, err, c.files.OptedOut(name))
	}
	c.wakeups(t, 3) // nothing is written while the tree still gives her content: the path stays free
	if calls, ok := w.count("pic.png"); calls != 1 || ok != 1 {
		t.Errorf("writes of pic.png before the tree moves: %d calls, %d wrote; want her adoption alone", calls, ok)
	}
	c.setTree(t, c.entry) // the undo's change of G: the content is the base again
	c.wakeups(t, 3)
	if got, err := c.read(t, "pic.png"); err != nil || !bytes.Equal(got, theirPicture) {
		t.Errorf("pic.png = %q, %v; want the base's bytes written back", got, err)
	}
	if calls, ok := w.count("pic.png"); calls != 2 || ok != 2 {
		t.Errorf("writes of pic.png: %d calls, %d wrote or adopted; want her adoption, then the base written once", calls, ok)
	}
	t.Run("base-kept-after-tree-moves", undoKeepsBaseReferenced)
}

// undoKeepsBaseReferenced: the base's bytes outlive the tree that no longer names them: the webview's Referenced
// keeps them, so that the undo has bytes to write back while it is offered, and the garbage collection does not take
// them (a subtest of TestUndoRepublishesBase).
func undoKeepsBaseReferenced(t *testing.T) {
	pid := trust.ProjectID{7}
	c := newEditedCopy(t, FilesOptions{Project: pid}, herPicture)
	node, err := pblob.NodeID(pid, pblob.Content{Hash: c.entry.Hash, Size: c.entry.Size}, "pic.png")
	if err != nil {
		t.Fatal(err)
	}
	h, size, err := c.files.ReplaceBlob("pic.png", node)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.files.SetReferenced([][bridge.HashSize]byte{h, c.entry.Hash}); err != nil {
		t.Fatal(err)
	}
	c.setTree(t, project.TreeEntry{Path: "pic.png", Type: project.NodeBlob, Hash: h, Size: size}) // the tree names hers alone
	if !c.files.referenced(blob.Hash(c.entry.Hash)) || !c.files.Blobs().Has(blob.Hash(c.entry.Hash)) {
		t.Error("the base's bytes are not kept while the undo is offered")
	}
}

// BN-11: a held path is judged again at each new version. Her file is held after another version came; a new version
// whose content is her base again makes it « edited » (and pushed again once); a third version holds it again. A
// latch of an old version does not survive: the path she removed is written at the version that follows.
func TestHeldRejudgedOnNewVersion(t *testing.T) {
	t.Run("versions", func(t *testing.T) {
		c := newEditedCopy(t, FilesOptions{}, herPicture)
		c.h = c.listen()
		c.setTree(t, c.stored(t, "pic.png", []byte("a peer's second version")))
		c.wakeups(t, 2)
		if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobHeld {
			t.Fatalf("BlobState at another version = %v, %v; want held", st, err)
		}
		c.setTree(t, c.entry) // the content is her base again
		c.wakeups(t, 2)
		wantEdited(t, c.files, herPicture, c.entry.Hash)
		c.setTree(t, c.stored(t, "pic.png", []byte("a peer's third version")))
		c.wakeups(t, 2)
		if st, _, _, err := c.files.BlobState("pic.png"); err != nil || st != project.BlobHeld {
			t.Errorf("BlobState at a third version = %v, %v; want held again", st, err)
		}
		if got := c.h.got(); !slices.Equal(got, []string{"pic.png", "pic.png", "pic.png"}) {
			t.Errorf("announced %q, want pic.png once per version", got)
		}
		if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, herPicture) {
			t.Errorf("pic.png = %q, want her bytes untouched", got)
		}
	})
	t.Run("stale-latch", func(t *testing.T) {
		c := newEditedCopy(t, FilesOptions{}, herPicture)
		c.restart(t)
		c.wakeups(t, 1) // held at the node's version
		if err := c.base.Remove(c.proj.Dir() + "/pic.png"); err != nil {
			t.Fatal(err)
		}
		second := []byte("a peer's second version")
		c.setTree(t, c.stored(t, "pic.png", second))
		c.wakeups(t, 1)
		if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, second) {
			t.Fatalf("pic.png = %q, want the second version written (she removed her file)", got)
		}
		c.setTree(t, c.entry) // back to the first version
		c.wakeups(t, 1)
		if got, _ := c.read(t, "pic.png"); !bytes.Equal(got, theirPicture) {
			t.Errorf("pic.png = %q, want the first version again: its old latch must not hold the path", got)
		}
	})
}
