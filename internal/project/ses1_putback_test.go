//go:build ses1rule

package project

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// SES1 (a), rule AP-1 of the design spec §4.18: a file that a cut write left under its swap name is put back at its
// path before the next write, and that is told even when this write then changes nothing. It fails if the put-back of
// settleSwapLocked is not noted.
func TestSES1PutBackIsTold(t *testing.T) {
	c := textCase(t)
	m := swapMark{Temp: strings.Repeat("A", swapNameLen), Aside: strings.Repeat("B", swapNameLen), Next: hashOf(c.next)}
	dir := c.p.Path()
	if err := os.Rename(filepath.Join(dir, c.rel), filepath.Join(dir, filepath.FromSlash(swapName(m.Aside)))); err != nil {
		t.Fatal(err)
	}
	c.p.mu.Lock()
	c.p.swaps[c.rel] = m
	c.p.mu.Unlock()
	var told []string
	c.p.SetOnWrite(func(rel string) { told = append(told, rel) })
	if err := c.p.WriteProjection(c.rel, c.old); err != nil {
		t.Fatal(err)
	}
	if got := readAt(t, c.p, c.rel); string(got) != string(c.old) {
		t.Fatalf("%s holds %q after the settlement, want %q", c.rel, got, c.old)
	}
	if !slices.Equal(told, []string{c.rel}) {
		t.Errorf("SES1-a the file put back: told %q, want %s once", told, c.rel)
	}
}

// Her file displaced by a write goes from the swap folder to a visible name: both visible paths are told, the swap
// folder's never.
func TestSES1SwapFolderIsNotTold(t *testing.T) {
	c := textCase(t)
	c.p.hooks = &projHooks{beforePublish: func(rel string) { writeAt(t, c.p, rel, []byte("hers\n")) }}
	var told []string
	c.p.SetOnWrite(func(rel string) { told = append(told, rel) })
	err := c.write()
	kept := slices.DeleteFunc(slices.Clone(told), func(rel string) bool { return rel == c.rel })
	if len(kept) != 1 || strings.HasPrefix(kept[0], ".") {
		t.Fatalf("SES1-a told %q (write: %v), want %s and the one visible name of her file", told, err, c.rel)
	}
	if got := readAt(t, c.p, kept[0]); string(got) != "hers\n" {
		t.Errorf("%s holds %q, want her bytes", kept[0], got)
	}
}
