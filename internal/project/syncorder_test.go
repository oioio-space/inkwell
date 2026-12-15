package project

import (
	"os"
	"path"
	"strings"
	"sync"
	"testing"

	"github.com/oioio-space/inkwell/internal/store"
)

// orderSyncer records the syncs of the store, in order, and passes them on.
type orderSyncer struct {
	next store.Syncer
	mu   sync.Mutex
	log  []string
}

func (s *orderSyncer) add(e string) {
	s.mu.Lock()
	s.log = append(s.log, e)
	s.mu.Unlock()
}

func (s *orderSyncer) SyncFile(f *os.File) error {
	s.add("file " + f.Name())
	return s.next.SyncFile(f)
}

func (s *orderSyncer) SyncDir(r *os.Root, dir string) error {
	s.add("dir " + path.Join(r.Name(), dir))
	return s.next.SyncDir(r, dir)
}

// TestProjectionSyncsFileThenDirectory (§14.8 steps 1, 3 and 5; model mutant
// ExchangeBeforeMarkDurable): the temporary is synced, then the record of the mark, before the
// publication; then the path's folder and the swap folder; then the final record.
func TestProjectionSyncsFileThenDirectory(t *testing.T) {
	c := textCase(t)
	s := &orderSyncer{next: store.ActiveSyncer}
	store.ActiveSyncer = s
	defer func() { store.ActiveSyncer = s.next }()
	c.p.hooks = &projHooks{beforePublish: func(string) { s.add("publish") }}
	if err := c.write(); err != nil {
		t.Fatal(err)
	}
	dir := c.p.Path()
	owned := path.Join(dir, inkwellDir, ownedDir)
	steps := []struct {
		what string
		ok   func(string) bool
	}{
		{"the temporary synced", func(e string) bool { return strings.HasPrefix(e, "file "+path.Join(dir, swapPath)+"/") }},
		{"the mark's record synced", func(e string) bool { return strings.HasPrefix(e, "file "+owned+"/") }},
		{"its folder synced", func(e string) bool { return strings.HasPrefix(e, "dir "+owned) }},
		{"the publication", func(e string) bool { return e == "publish" }},
		{"the path's folder synced", func(e string) bool { return e == "dir "+dir }},
		{"the swap folder synced", func(e string) bool { return e == "dir "+path.Join(dir, swapPath) }},
		{"the final record synced", func(e string) bool { return strings.HasPrefix(e, "file "+owned+"/") }},
	}
	i := 0
	for _, e := range s.log {
		if i < len(steps) && steps[i].ok(e) {
			i++
		}
	}
	if i < len(steps) {
		t.Errorf("syncs %q: missing %q in order", s.log, steps[i].what)
	}
	// The mark's record is synced before the publication, not after.
	pub := -1
	for j, e := range s.log {
		if e == "publish" {
			pub = j
		}
	}
	marked := false
	for _, e := range s.log[:max(pub, 0)] {
		if strings.HasPrefix(e, "file "+owned+"/") {
			marked = true
		}
	}
	if !marked {
		t.Errorf("syncs %q: no record synced before the publication", s.log)
	}
}
