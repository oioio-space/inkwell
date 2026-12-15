//go:build unix

package project

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// TestProjectLeaseLostBeforeMark (§14.8 « Un seul processus par projet »): the lease file replaced
// while the bytes are prepared (a big blob's Prepare sits between the write's lease check and its
// mark): the write answers ErrLeaseLost before any mark, the path unchanged, the swap folder empty.
func TestProjectLeaseLostBeforeMark(t *testing.T) {
	c := textCase(t)
	dir := c.p.Path()
	c.p.hooks = &projHooks{afterPrepare: func(string) {
		if err := replaceLease(dir); err != nil {
			t.Error(err)
		}
	}}
	if err := c.write(); !errors.Is(err, ErrLeaseLost) {
		t.Errorf("write = %v, want ErrLeaseLost", err)
	}
	if b := readAt(t, c.p, c.rel); !bytes.Equal(b, c.old) {
		t.Errorf("path holds %q, want the old bytes", b)
	}
	checkClean(t, c.p, c.rel)
}

// TestJudgeNeverBlocksOnFIFO (§14.8 step 4): a regular file swapped for a fifo between the judge's
// Lstat and its open: the open does not wait for a writer while p.mu is held; the write fails.
func TestJudgeNeverBlocksOnFIFO(t *testing.T) {
	c := textCase(t)
	fifo := filepath.Join(c.p.Path(), c.rel)
	var once sync.Once
	hook := func(name string) {
		if name != c.rel {
			return
		}
		once.Do(func() {
			if err := os.Remove(fifo); err != nil {
				t.Error(err)
			}
			if err := unix.Mkfifo(fifo, 0o600); err != nil {
				t.Error(err)
			}
		})
	}
	openHook.Store(&hook)
	t.Cleanup(func() { openHook.Store(nil) })
	done := make(chan error, 1)
	go func() { done <- c.write() }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("write over a fifo succeeded")
		}
	case <-time.After(5 * time.Second):
		w, err := os.OpenFile(fifo, os.O_WRONLY, 0) // release the blocked reader
		if err == nil {
			_ = w.Close()
		}
		t.Fatalf("the judge blocked opening a fifo (the write, released, returned %v)", <-done)
	}
	info, err := os.Lstat(fifo)
	if err != nil || info.Mode()&fs.ModeNamedPipe == 0 {
		t.Errorf("the fifo at %s: %v, %v; want it untouched", c.rel, info, err)
	}
}

// TestProjectionFolderSwappedForLinkFails (§14.8 step 3): rel's folder replaced by a symbolic link
// to another folder of the project between the recheck and the exchange: the publication does
// not follow it, so the write fails and no byte reaches the other folder.
func TestProjectionFolderSwappedForLinkFails(t *testing.T) {
	c := blobCase(t)
	img := filepath.Join(c.p.Path(), path.Dir(c.rel))
	c.p.hooks = &projHooks{beforePublish: func(string) {
		if err := os.Rename(img, img+"2"); err != nil {
			t.Error(err)
		}
		if err := os.Symlink(filepath.Base(img)+"2", img); err != nil {
			t.Error(err)
		}
	}}
	if err := c.write(); err == nil {
		t.Error("write through a folder swapped for a link succeeded")
	}
	other := filepath.Join(img+"2", path.Base(c.rel))
	if b, err := os.ReadFile(other); err != nil || !bytes.Equal(b, c.old) {
		t.Errorf("%s: %v, %d bytes; want the old bytes untouched", other, err, len(b))
	}
	checkClean(t, c.p, c.rel)
}
