//go:build linux

package project

import (
	"syscall"
	"testing"
)

// TestProjectionUsesNativeExchange (§14.8 step 3, Linux): the publication is renameat2's
// RENAME_EXCHANGE, never the fallback, and the file kept is the very inode her editor wrote.
func TestProjectionUsesNativeExchange(t *testing.T) {
	c := textCase(t)
	var exchanges, fallbacks int
	var hers uint64
	c.p.hooks = &projHooks{beforePublish: func(rel string) {
		writeAt(t, c.p, rel, hersBytes)
		hers = inode(t, c, rel)
	}}
	c.p.sys.exchange = func(src, dst string) error {
		exchanges++
		return c.p.exchangeNative(src, dst)
	}
	c.p.sys.rename = func(src, dst string) error {
		if src == c.rel {
			fallbacks++
		}
		return c.p.renameNative(src, dst)
	}
	if err := c.write(); err != nil {
		t.Fatal(err)
	}
	if exchanges != 1 || fallbacks != 0 {
		t.Errorf("%d exchanges, %d fallback renames; want one exchange and no fallback", exchanges, fallbacks)
	}
	if got := inode(t, c, SuffixedName(c.rel, keptTag, 1)); got != hers {
		t.Errorf("kept inode %d, want her file's %d", got, hers)
	}
}

func inode(t *testing.T, c projCase, rel string) uint64 {
	t.Helper()
	info, err := c.p.root.Lstat(rel)
	if err != nil {
		t.Fatal(err)
	}
	return info.Sys().(*syscall.Stat_t).Ino
}
