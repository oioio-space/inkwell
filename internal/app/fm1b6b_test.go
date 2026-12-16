package app

import (
	"bytes"
	"slices"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
)

// FM1b6b-4: a fetched version tells the stored listener once, as soon as its bytes are in the store and before the
// visible copy is written; the held listener hears no path for a copy that was written.
func TestFM1b6b4StoredListenerHearsAFetchBeforeTheCopy(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, _, b, e := holders(t, memnet.New(1, memnet.Faults{}), data(60_000, 31))
		s := new(heard) // each call of the stored listener: whether pic.png was visible then
		b.files.SetOnStored(func() {
			if _, err := b.read(t, "pic.png"); err == nil {
				s.add("visible")
			} else {
				s.add("not yet")
			}
		})
		h := b.listen()
		b.setTree(t, e)
		waitStored(t, b.filesPeer, 1)
		synctest.Wait()
		if got := s.got(); !slices.Equal(got, []string{"not yet"}) {
			t.Errorf("stored listener calls (file visible at each) = %v, want one call, file not yet visible", got)
		}
		if got, err := b.read(t, "pic.png"); err != nil || len(got) != 60_000 {
			t.Errorf("pic.png = %d bytes, %v; want the copy written after the call", len(got), err)
		}
		if got := h.got(); len(got) != 0 {
			t.Errorf("held listener heard %q for a written copy, want nothing", got)
		}
	})
}

// FM1b6b-4: a fetch that finds no peer stores nothing, so the stored listener is not called.
func TestFM1b6b4NoPeerNoStoredCall(t *testing.T) {
	a := newArrival(t, memnet.New(1, memnet.Faults{}), "b", FilesOptions{}, false)
	s := new(heard)
	a.files.SetOnStored(func() { s.add("called") })
	e := a.stored(t, "pic.png", bytes.Repeat([]byte("x"), 100))
	e.Hash[0] ^= 1 // a version nobody holds
	a.setTree(t, project.TreeEntry{Path: e.Path, Type: e.Type, Hash: e.Hash, Size: e.Size})
	a.pass(t)
	if got := s.got(); len(got) != 0 {
		t.Errorf("stored listener called %d times for a fetch with no peer, want 0", len(got))
	}
}
