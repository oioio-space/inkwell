package project

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"path"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
)

// FM1b-2a: one projection write for texts and blobs (spec §14 point 8, BN-10, ED-7; plan
// docs/plans/2026-12-14-fm1b-blobs-on-join.md §8.2; model docs/protocol/tla/ProjectionWrite.tla).

// hersBytes are the bytes the person's editor writes during a projection write.
var hersBytes = []byte("her edit, saved meanwhile\n")

// projCase is one writer of the primitive over a project: rel holds old, and write puts next there.
type projCase struct {
	name      string
	p         *Project
	base      *os.Root
	rel       string
	old, next []byte
	owned     bool
	write     func() error
}

// textCase: WriteProjection of main.typ, written once already.
func textCase(t *testing.T) projCase {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	if err := p.WriteProjection(MainFile, []byte("v1\n")); err != nil {
		t.Fatal(err)
	}
	next := Encode(Text{Encoding: EncodingUTF8, EOL: SystemEOL(), Body: "v2\n"})
	return projCase{
		name: "text", p: p, base: base, rel: MainFile, old: readAt(t, p, MainFile), next: next, owned: true,
		write: func() error { return p.WriteProjection(MainFile, []byte("v2\n")) },
	}
}

// writebackCase: WriteBack of a text file of hers Go does not own.
func writebackCase(t *testing.T) projCase {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	old := []byte("hers v1\n")
	if err := p.root.WriteFile("notes.md", old, 0o600); err != nil {
		t.Fatal(err)
	}
	return projCase{
		name: "writeback", p: p, base: base, rel: "notes.md", old: old, next: []byte("merged\n"),
		write: func() error { return p.WriteBack("notes.md", sha256.Sum256(old), []byte("merged\n")) },
	}
}

// blobCase: WriteBlob of a new version of a blob written once already.
func blobCase(t *testing.T) projCase {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	d1, d2 := bytes.Repeat([]byte("PNG1"), 1000), bytes.Repeat([]byte("PNG2"), 1500)
	e1, e2 := blobEntry("img/a.png", d1), blobEntry("img/a.png", d2)
	if _, err := p.ApplyTree([]TreeEntry{e1}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBlob(e1.Path, e1.Hash, bytes.NewReader(d1)); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree([]TreeEntry{e2}); err != nil {
		t.Fatal(err)
	}
	return projCase{
		name: "blob", p: p, base: base, rel: e2.Path, old: d1, next: d2, owned: true,
		write: func() error { return p.WriteBlob(e2.Path, e2.Hash, bytes.NewReader(d2)) },
	}
}

func allCases() []func(*testing.T) projCase {
	return []func(*testing.T) projCase{textCase, writebackCase, blobCase}
}

// readAt reads rel of the project folder; nil when absent.
func readAt(t *testing.T, p *Project, rel string) []byte {
	t.Helper()
	b, err := p.root.ReadFile(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// writeAt writes data at rel as her editor would, in place.
func writeAt(t *testing.T, p *Project, rel string, data []byte) {
	t.Helper()
	if err := p.root.WriteFile(rel, data, 0o600); err != nil {
		t.Error(err)
	}
}

// swapFiles lists .inkwell/swap.
func swapFiles(t *testing.T, p *Project) []string {
	t.Helper()
	entries, err := os.ReadDir(p.root.Name() + "/" + swapPath)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

// rawRecord is the record of rel on disk; nil without one.
func rawRecord(t *testing.T, p *Project, rel string) []byte {
	t.Helper()
	b, err := p.records.Load(ownedKey(rel))
	if err != nil {
		return nil
	}
	return b
}

// reports collects the kept files p reports.
type reports struct {
	mu  sync.Mutex
	got [][2]string
}

func (r *reports) add(rel, kept string) {
	r.mu.Lock()
	r.got = append(r.got, [2]string{rel, kept})
	r.mu.Unlock()
}

func (r *reports) all() [][2]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.got)
}

func collect(p *Project) *reports {
	r := &reports{}
	p.setDisplacedSink(r.add)
	return r
}

// checkClean asserts that no mark is left on rel and that the swap folder is empty.
func checkClean(t *testing.T, p *Project, rel string) {
	t.Helper()
	if names := swapFiles(t, p); len(names) != 0 {
		t.Errorf("%s holds %q, want it empty", swapPath, names)
	}
	if _, ok := p.swaps[rel]; ok {
		t.Errorf("a swap mark is left on %s in memory", rel)
	}
	if rec := rawRecord(t, p, rel); bytes.Contains(rec, []byte(`"swap"`)) {
		t.Errorf("the record of %s keeps a swap mark: %s", rel, rec)
	}
}

// checkRecorded asserts what Go recorded for rel: the hash of want (owned paths only).
func checkRecorded(t *testing.T, c projCase, want []byte) {
	t.Helper()
	if !c.owned {
		if _, owned := c.p.m.Files[c.rel]; owned {
			t.Errorf("%s: Go owns %s after a write back", c.name, c.rel)
		}
		return
	}
	if got := c.p.m.Files[c.rel]; got != hashOf(want) {
		t.Errorf("%s: recorded %s, want the hash of %q", c.name, got, want[:min(len(want), 12)])
	}
}

// TestProjectionRecheckRefusesEditDuringWrite (§14.8 step 2, model mutant NoRecheck): an edit made
// after the temporary is synced is found by the recheck: nothing is published, her bytes stay at
// the path, the temporary is gone and the record and its mark are as before.
func TestProjectionRecheckRefusesEditDuringWrite(t *testing.T) {
	for _, mk := range allCases() {
		c := mk(t)
		t.Run(c.name, func(t *testing.T) {
			before := rawRecord(t, c.p, c.rel)
			ran := false
			c.p.hooks = &projHooks{afterPrepare: func(rel string) { ran = true; writeAt(t, c.p, rel, hersBytes) }}
			if err := c.write(); !errors.Is(err, ErrExternalEdit) {
				t.Errorf("write = %v, want ErrExternalEdit", err)
			}
			if !ran {
				t.Error("the write never reached the primitive (afterPrepare did not run)")
			}
			if got := readAt(t, c.p, c.rel); !bytes.Equal(got, hersBytes) {
				t.Errorf("path holds %q, want her bytes", got)
			}
			checkClean(t, c.p, c.rel)
			if after := rawRecord(t, c.p, c.rel); !bytes.Equal(after, before) {
				t.Errorf("record %s, want it unchanged %s", after, before)
			}
		})
	}
}

// TestProjectionExchangeKeepsReplacedFile (§14.8 steps 3 and 4, model mutants PlainRename and
// RemoveUnjudged): an edit made after the recheck is displaced by the exchange, judged hers, and
// kept at the first suffixed name, opted out (FD-7), reported once; the record takes the new bytes
// and no mark remains.
func TestProjectionExchangeKeepsReplacedFile(t *testing.T) {
	for _, mk := range allCases() {
		c := mk(t)
		t.Run(c.name, func(t *testing.T) {
			got := collect(c.p)
			c.p.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, c.p, rel, hersBytes) }}
			if err := c.write(); err != nil {
				t.Fatalf("write = %v", err)
			}
			if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.next) {
				t.Errorf("path holds %q, want the new bytes", b)
			}
			kept := SuffixedName(c.rel, keptTag, 1)
			if b := readAt(t, c.p, kept); !bytes.Equal(b, hersBytes) {
				t.Errorf("%s holds %q, want her bytes", kept, b)
			}
			if !c.p.OptedOut(kept) {
				t.Errorf("%s is not opted out (FD-7)", kept)
			}
			if r := got.all(); len(r) != 1 || r[0] != [2]string{c.rel, kept} {
				t.Errorf("reports %q, want one (%s, %s)", r, c.rel, kept)
			}
			checkRecorded(t, c, c.next)
			checkClean(t, c.p, c.rel)
		})
	}
}

// TestProjectionReplacedEqualRemoved (§14.8 step 4): without an edit the displaced file is
// Inkwell's previous one: removed, nothing kept, nothing reported.
func TestProjectionReplacedEqualRemoved(t *testing.T) {
	c := textCase(t)
	got := collect(c.p)
	if err := c.write(); err != nil {
		t.Fatal(err)
	}
	if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.next) {
		t.Errorf("path holds %q", b)
	}
	if r := got.all(); len(r) != 0 {
		t.Errorf("reports %q, want none", r)
	}
	if b := readAt(t, c.p, SuffixedName(c.rel, keptTag, 1)); b != nil {
		t.Errorf("a kept file holds %q", b)
	}
	checkRecorded(t, c, c.next)
	checkClean(t, c.p, c.rel)
}

// TestProjectionAbsentPublishedWithoutReplace (§14.8 step 3): a path absent at the recheck and
// created before the publication is never replaced: ErrExternalEdit, her file intact.
func TestProjectionAbsentPublishedWithoutReplace(t *testing.T) {
	p := create(t, newBase(t), "p") // main.typ owned, never written: absent
	p.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, p, rel, hersBytes) }}
	if err := p.WriteProjection(MainFile, []byte("v1\n")); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("WriteProjection = %v, want ErrExternalEdit", err)
	}
	if b := readAt(t, p, MainFile); !bytes.Equal(b, hersBytes) {
		t.Errorf("path holds %q, want her bytes", b)
	}
	if p.m.Files[MainFile] != "" {
		t.Errorf("recorded %s, want nothing", p.m.Files[MainFile])
	}
	checkClean(t, p, MainFile)
}

// TestProjectionDeletedBeforeExchange (BN-10): a file deleted after the recheck is published
// without replacement; nothing is kept.
func TestProjectionDeletedBeforeExchange(t *testing.T) {
	c := textCase(t)
	got := collect(c.p)
	c.p.hooks = &projHooks{beforePublish: func(rel string) {
		if err := c.p.root.Remove(rel); err != nil {
			t.Error(err)
		}
	}}
	if err := c.write(); err != nil {
		t.Fatalf("write = %v, want the new bytes published", err)
	}
	if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.next) {
		t.Errorf("path holds %q", b)
	}
	if r := got.all(); len(r) != 0 {
		t.Errorf("reports %q", r)
	}
	checkRecorded(t, c, c.next)
	checkClean(t, c.p, c.rel)
}

// noExchange makes the exchange unavailable: the fallback runs.
func noExchange(string, string) error { return errNoNative }

// replaceCode stands for ReplaceFileW with f, which returns the system's code (0 on success).
func replaceCode(f func(rel, tmp, backup string) uint32) func(replaceNames) (recovery, bool, error) {
	return func(n replaceNames) (recovery, bool, error) {
		code := f(n.rel, n.tmp, n.aside)
		return replaceRecovery(code), true, replaceCodeErr(code)
	}
}

// hooked is the setup of [openWith] and [createIn] that sets the test points h.
func hooked(h *projHooks) func(*Project) { return func(p *Project) { p.hooks = h } }

// TestProjectionFallbackWithoutExchange (§14.8 step 3, model mutant ReplacingFallback): where the
// file system cannot exchange, the two renames without replacement never lose a byte: without an
// edit, with an edit after the recheck (kept), and with a file created at the path between the
// two renames (hers stays, the old file is judged, ErrExternalEdit).
func TestProjectionFallbackWithoutExchange(t *testing.T) {
	t.Run("no-edit", func(t *testing.T) {
		c := textCase(t)
		got := collect(c.p)
		c.p.sys.exchange = noExchange
		if err := c.write(); err != nil {
			t.Fatal(err)
		}
		if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.next) {
			t.Errorf("path holds %q", b)
		}
		if r := got.all(); len(r) != 0 {
			t.Errorf("reports %q", r)
		}
		checkRecorded(t, c, c.next)
		checkClean(t, c.p, c.rel)
	})
	t.Run("edit-after-recheck", func(t *testing.T) {
		c := textCase(t)
		got := collect(c.p)
		c.p.sys.exchange = noExchange
		c.p.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, c.p, rel, hersBytes) }}
		if err := c.write(); err != nil {
			t.Fatal(err)
		}
		kept := SuffixedName(c.rel, keptTag, 1)
		if b := readAt(t, c.p, kept); !bytes.Equal(b, hersBytes) {
			t.Errorf("%s holds %q, want her bytes", kept, b)
		}
		if r := got.all(); len(r) != 1 {
			t.Errorf("reports %q, want one", r)
		}
		checkClean(t, c.p, c.rel)
	})
	t.Run("created-in-the-gap", func(t *testing.T) {
		c := textCase(t)
		c.p.sys.exchange = noExchange
		c.p.sys.rename = func(src, dst string) error {
			err := c.p.renameNative(src, dst)
			if err == nil && src == c.rel {
				writeAt(t, c.p, c.rel, hersBytes) // her save lands between the two renames
			}
			return err
		}
		if err := c.write(); !errors.Is(err, ErrExternalEdit) {
			t.Errorf("write = %v, want ErrExternalEdit", err)
		}
		if b := readAt(t, c.p, c.rel); !bytes.Equal(b, hersBytes) {
			t.Errorf("path holds %q, want her bytes", b)
		}
		checkRecorded(t, c, c.old)
		checkClean(t, c.p, c.rel)
	})
}

// failRename makes the native no-replace rename fail with errs[dst] for the destinations it names,
// and run normally otherwise.
func failRename(p *Project, fail func(src, dst string) error) func(src, dst string) error {
	return func(src, dst string) error {
		if err := fail(src, dst); err != nil {
			return err
		}
		return p.renameNative(src, dst)
	}
}

// TestProjectionFallbackSecondRenameFails (§14.8 step 3, model mutant JudgeOnExistOnly): when the
// new file cannot reach the path, whatever the error, the old file is put back; when that fails
// too, it stays in the swap folder under the mark, never removed, and the error names it.
func TestProjectionFallbackSecondRenameFails(t *testing.T) {
	for _, tt := range []struct {
		name    string
		second  error
		putBack error
	}{
		{"eacces", syscall.EACCES, nil},
		{"eio", syscall.EIO, nil},
		{"putback-fails", syscall.EACCES, syscall.EIO},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c := textCase(t)
			c.p.sys.exchange = noExchange
			c.p.sys.rename = failRename(c.p, func(src, dst string) error {
				switch {
				case dst == c.rel && strings.HasPrefix(src, swapPath) && src == swapName(c.p.swaps[c.rel].Temp):
					return tt.second
				case dst == c.rel && strings.HasPrefix(src, swapPath):
					return tt.putBack
				}
				return nil
			})
			err := c.write()
			if err == nil || errors.Is(err, ErrExternalEdit) {
				t.Fatalf("write = %v, want the rename's error", err)
			}
			if tt.putBack == nil {
				if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.old) {
					t.Errorf("path holds %q, want the old file put back", b)
				}
				checkRecorded(t, c, c.old)
				checkClean(t, c.p, c.rel)
				return
			}
			m, ok := c.p.swaps[c.rel]
			if !ok || !bytes.Contains(rawRecord(t, c.p, c.rel), []byte(m.Aside)) {
				t.Fatalf("the mark is gone (%v) or not on disk: the old file is no longer named", ok)
			}
			if b := readAt(t, c.p, swapName(m.Aside)); !bytes.Equal(b, c.old) {
				t.Errorf("%s holds %q, want the old file", swapName(m.Aside), b)
			}
			if !strings.Contains(err.Error(), m.Aside) {
				t.Errorf("error %q does not name %s", err, m.Aside)
			}
			checkRecorded(t, c, c.old)
		})
	}
}

// TestProjectionNoSafeRenameLeavesFile (§14.8 step 3, choice 15): with no exchange, no native
// no-replace rename and no link, nothing is moved: ErrNoSafeReplace, her file in place, the swap
// folder empty, the record unchanged. Never a check followed by a rename.
func TestProjectionNoSafeRenameLeavesFile(t *testing.T) {
	c := textCase(t)
	before := rawRecord(t, c.p, c.rel)
	c.p.sys.exchange = noExchange
	c.p.sys.rename = func(string, string) error { return errNoNative }
	c.p.sys.link = func(string, string) error { return &os.LinkError{Op: "link", Err: syscall.EPERM} }
	if err := c.write(); !errors.Is(err, ErrNoSafeReplace) {
		t.Errorf("write = %v, want ErrNoSafeReplace", err)
	}
	if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.old) {
		t.Errorf("path holds %q, want the file in place", b)
	}
	if after := rawRecord(t, c.p, c.rel); !bytes.Equal(after, before) {
		t.Errorf("record %s, want %s", after, before)
	}
	checkClean(t, c.p, c.rel)
}

// TestProjectionKeptNamesTaken (§14.8 step 4): with the 99 suffixed names taken, her file is kept
// under the suffixed name with a random label, reported; never a bare error.
func TestProjectionKeptNamesTaken(t *testing.T) {
	c := textCase(t)
	got := collect(c.p)
	for n := 1; n <= maxAsideNames; n++ {
		writeAt(t, c.p, SuffixedName(c.rel, keptTag, n), []byte("taken"))
	}
	c.p.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, c.p, rel, hersBytes) }}
	if err := c.write(); err != nil {
		t.Fatalf("write = %v", err)
	}
	r := got.all()
	if len(r) != 1 {
		t.Fatalf("reports %q, want one", r)
	}
	kept := r[0][1]
	stem := strings.TrimSuffix(c.rel, path.Ext(c.rel))
	if !strings.HasPrefix(kept, stem+" ("+keptTag+" ") || strings.Contains(kept, keptPrefix) {
		t.Errorf("kept at %q, want the suffixed name with a random label", kept)
	}
	if b := readAt(t, c.p, kept); !bytes.Equal(b, hersBytes) {
		t.Errorf("%s holds %q", kept, b)
	}
	checkClean(t, c.p, c.rel)
}

// TestKeptNameFallbackWhenNoneFits (§14.8 step 4, choice 18): when no suffixed name fits (an
// extension of 250 bytes; a folder path of 1010 bytes), her file is kept as « inkwell-kept-<8
// random><ext if it fits> », in the path's folder or, where the name would pass MaxPathLen there,
// in the nearest folder above where it fits: always a valid listed path, a taken one drawn again,
// opted out, reported, never left in the swap folder.
func TestKeptNameFallbackWhenNoneFits(t *testing.T) {
	longExt := "a." + strings.Repeat("x", 250)
	deep := strings.Repeat("d", 252) + "/" + strings.Repeat("e", 252) + "/" + strings.Repeat("f", 252) + "/" + strings.Repeat("g", 251)
	for _, tt := range []struct {
		name, rel string
		labels    []string
		want      string
	}{
		{"long-ext", longExt, []string{"LABEL111", "FREE2222"}, keptPrefix + "FREE2222"},
		// 1010 + 1 + 24 bytes pass MaxPathLen in the path's folder: kept in its parent.
		{"deep-folder", deep + "/a.md", []string{"LABEL111", "FREE2222"}, path.Dir(deep) + "/" + keptPrefix + "FREE2222.md"},
		{"collision", longExt, []string{"TAKEN111", "TAKEN111", "FREE2222"}, keptPrefix + "FREE2222"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if len(path.Dir(tt.rel)) != 1010 && tt.name == "deep-folder" {
				t.Fatalf("folder path of %d bytes", len(path.Dir(tt.rel)))
			}
			p := create(t, newBase(t), "p")
			got := collect(p)
			if err := p.mkdir(path.Dir(tt.rel)); err != nil {
				t.Fatal(err)
			}
			old := []byte("hers v1\n")
			writeAt(t, p, tt.rel, old)
			if tt.name == "collision" {
				writeAt(t, p, keptPrefix+"TAKEN111", []byte("someone else's"))
			}
			labels := slices.Clone(tt.labels)
			p.hooks = &projHooks{
				beforePublish: func(rel string) { writeAt(t, p, rel, hersBytes) },
				random: func() string {
					l := labels[0]
					if len(labels) > 1 {
						labels = labels[1:]
					}
					return l
				},
			}
			if err := p.WriteBack(tt.rel, sha256.Sum256(old), []byte("merged\n")); err != nil {
				t.Fatalf("WriteBack = %v", err)
			}
			want := tt.want
			if err := ValidatePath(want); err != nil || !listedPath(want) {
				t.Errorf("kept name %q: ValidatePath %v, listed %v; want a valid listed path", want, err, listedPath(want))
			}
			if r := got.all(); len(r) != 1 || r[0] != [2]string{tt.rel, want} {
				t.Errorf("reports %q, want (%s, %s)", r, tt.rel, want)
			}
			if b := readAt(t, p, want); !bytes.Equal(b, hersBytes) {
				t.Errorf("%s holds %q, want her bytes", want, b)
			}
			if !p.OptedOut(want) {
				t.Errorf("%s is not opted out", want)
			}
			if tt.name == "collision" {
				if b := readAt(t, p, keptPrefix+"TAKEN111"); string(b) != "someone else's" {
					t.Errorf("the taken name holds %q", b)
				}
			}
			checkClean(t, p, tt.rel)
		})
	}
}

// plantMark leaves, as a crash would, a swap mark on rel naming the swap file temp holding
// tempBytes (and aside holding asideBytes when not nil), with next the hash of the new bytes.
func plantMark(t *testing.T, p *Project, rel string, next []byte, tempBytes, asideBytes []byte) swapMark {
	t.Helper()
	m := swapMark{Temp: strings.Repeat("A", swapNameLen), Aside: strings.Repeat("B", swapNameLen), Next: hashOf(next)}
	p.mu.Lock()
	p.swaps[rel] = m
	err := p.saveMarkLocked(rel)
	p.mu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{m.Temp: tempBytes, m.Aside: asideBytes} {
		if data != nil {
			if err := p.swap.WriteFile(name, data, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	return m
}

// reopen closes p and opens its folder again.
func reopen(t *testing.T, base *os.Root, p *Project) *Project {
	t.Helper()
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := Open(base, p.Dir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	return q
}

// TestSettleKeepsHersWhenPathTaken (§14.8 « Reprise », model mutant SettleRemovesHers): a swap
// file holding her bytes, the path holding other bytes: the settlement at open keeps hers at a
// visible name, opted out, reported, and clears the mark after; nothing is removed.
func TestSettleKeepsHersWhenPathTaken(t *testing.T) {
	c := textCase(t)
	other := []byte("other bytes at the path\n")
	plantMark(t, c.p, c.rel, []byte("never published\n"), hersBytes, nil)
	writeAt(t, c.p, c.rel, other)
	q := reopen(t, c.base, c.p)
	got := collect(q)
	kept := SuffixedName(c.rel, keptTag, 1)
	if b := readAt(t, q, kept); !bytes.Equal(b, hersBytes) {
		t.Errorf("%s holds %q, want her bytes", kept, b)
	}
	if !q.OptedOut(kept) {
		t.Errorf("%s is not opted out", kept)
	}
	if r := got.all(); len(r) != 1 || r[0] != [2]string{c.rel, kept} {
		t.Errorf("reports %q, want (%s, %s)", r, c.rel, kept)
	}
	if b := readAt(t, q, c.rel); !bytes.Equal(b, other) {
		t.Errorf("path holds %q, want the other bytes untouched", b)
	}
	if q.m.Files[c.rel] != hashOf(c.old) {
		t.Errorf("record %s, want the old hash (the path is not Inkwell's new bytes)", q.m.Files[c.rel])
	}
	checkClean(t, q, c.rel)
}

// TestProjectionSettlesMarkBeforeWrite (§14.8 « Reprise »): a mark a failed put-back left is
// settled by the next write of that path, without reopening.
func TestProjectionSettlesMarkBeforeWrite(t *testing.T) {
	c := textCase(t)
	c.p.sys.exchange = noExchange
	c.p.sys.rename = failRename(c.p, func(src, dst string) error {
		if dst == c.rel && strings.HasPrefix(src, swapPath) {
			return syscall.EIO // neither the new file nor the old one reaches the path
		}
		return nil
	})
	if err := c.write(); err == nil {
		t.Fatal("write succeeded, want the failure that leaves a mark")
	}
	m, ok := c.p.swaps[c.rel]
	if !ok {
		t.Fatal("no mark left: the test does not reach its case")
	}
	c.p.sys.exchange, c.p.sys.rename = c.p.exchangeNative, c.p.renameNative
	if err := c.p.WriteProjection(c.rel, []byte("v3\n")); err != nil {
		t.Fatalf("next write = %v", err)
	}
	if b := readAt(t, c.p, c.rel); string(b) != "v3\n" {
		t.Errorf("path holds %q", b)
	}
	if b := readAt(t, c.p, swapName(m.Aside)); b != nil {
		t.Errorf("the old file is left in the swap folder: %q", b)
	}
	checkClean(t, c.p, c.rel)
}

// TestDisplacedReportedOutsideLock (§14.8, choice 4): the settlements of Open reach OnDisplaced
// once WatchWith starts; a write's report is delivered after p.mu is released, so that the sink
// can call back into the project.
func TestDisplacedReportedOutsideLock(t *testing.T) {
	c := textCase(t)
	plantMark(t, c.p, c.rel, []byte("never published\n"), hersBytes, nil)
	writeAt(t, c.p, c.rel, []byte("other\n"))
	q := reopen(t, c.base, c.p)
	if len(q.displaced) != 1 {
		t.Fatalf("queued %q at open, want the settlement's report", q.displaced)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reported := make(chan [2]string, 4)
	done := make(chan error, 1)
	go func() {
		done <- q.WatchWith(ctx, func(string) {}, WatchOptions{OnDisplaced: func(rel, kept string) { reported <- [2]string{rel, kept} }})
	}()
	if r := <-reported; r != [2]string{c.rel, SuffixedName(c.rel, keptTag, 1)} {
		t.Errorf("WatchWith delivered %q", r)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}

	var underLock []bool
	q.setDisplacedSink(func(string, string) {
		free := q.mu.TryLock()
		underLock = append(underLock, !free)
		if free {
			q.mu.Unlock()
			_ = q.Meta() // calls back into the project (under p.mu it would deadlock: the fault is reported instead)
		}
	})
	if err := q.Acknowledge(c.rel); err != nil {
		t.Fatal(err)
	}
	q.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, q, rel, hersBytes) }}
	if err := q.WriteProjection(c.rel, []byte("v9\n")); err != nil {
		t.Fatal(err)
	}
	if len(underLock) != 1 || underLock[0] {
		t.Errorf("reports delivered under p.mu: %v (want one, outside the lock)", underLock)
	}
}
