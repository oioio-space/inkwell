package store

import (
	"bytes"
	"crypto/rand"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"runtime"
)

// WriteOptions tunes [Write].
type WriteOptions struct {
	// Perm is the mode of the created file, before the process umask.
	Perm fs.FileMode
	// NoReplace publishes with link(2), which refuses an existing target
	// atomically: Write then fails with an error wrapping [fs.ErrExist] and
	// leaves the existing file untouched.
	NoReplace bool
	// NoSync skips the file and directory syncs. Only for data that can be
	// rebuilt: after a crash the file may be missing or empty.
	NoSync bool
	// Check, if not nil, runs once src is drained, with the number of bytes
	// written, before the file is synced and published. An error from it
	// removes the temporary file and is returned: nothing is published.
	Check func(size int64) error
}

// Write publishes src as the file name under r so that a crash at any point
// leaves either the previous content (or no file) or the new one, never a mix.
//
// It writes a uniquely named temporary file next to name (O_EXCL), runs
// o.Check, syncs the file, publishes it by rename (by link(2) with
// o.NoReplace), then syncs the directory so the publication itself survives
// power loss. name uses forward slashes and its directory must exist. The
// temporary file is removed on every error; one left by a killed process is
// harmless, and [Open] removes it.
func Write(r *os.Root, name string, src io.Reader, o WriteOptions) error {
	tmp := name + "." + rand.Text() + tmpSuffix
	if err := Prepare(r, tmp, src, o); err != nil {
		return err
	}
	err := publish(r, tmp, name, o)
	if err != nil || o.NoReplace {
		// Failed, or published by link(2): the temporary name is spare. Once
		// name is published, a temporary left behind is harmless and no
		// failure of the write (a caller would retry onto fs.ErrExist), so
		// its removal error is not returned.
		_ = r.Remove(tmp)
	}
	if err == nil && !o.NoSync {
		if err = ActiveSyncer.SyncDir(r, path.Dir(name)); err != nil {
			err = fmt.Errorf("store: sync directory of %s: %w", name, err)
		}
	}
	return err
}

// Prepare writes src into the new file tmp of r (O_EXCL: it fails with an
// error wrapping [fs.ErrExist] if tmp exists), runs o.Check, syncs the file
// (unless o.NoSync) and closes it. It never publishes tmp under another name:
// [Write] does, and so does a caller that publishes by its own rules (the
// projection write of package project). tmp is removed on every error.
func Prepare(r *os.Root, tmp string, src io.Reader, o WriteOptions) error {
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, o.Perm)
	if err != nil {
		return fmt.Errorf("store: create %s: %w", tmp, err)
	}
	if err := fill(f, tmp, src, o); err != nil {
		_ = r.Remove(tmp) // the error that matters is the write's
		return err
	}
	return nil
}

// fill streams src into the temporary file f, checks it, syncs it and closes
// it.
func fill(f *os.File, tmp string, src io.Reader, o WriteOptions) error {
	n, err := io.Copy(f, src)
	if err == nil && o.Check != nil {
		err = o.Check(n)
	}
	if err == nil && !o.NoSync {
		err = ActiveSyncer.SyncFile(f)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("store: write %s: %w", tmp, err)
	}
	return nil
}

// publish makes the temporary file visible as name.
func publish(r *os.Root, tmp, name string, o WriteOptions) error {
	var err error
	if o.NoReplace {
		err = r.Link(tmp, name)
	} else {
		err = r.Rename(tmp, name)
	}
	if err != nil {
		return fmt.Errorf("store: publish %s: %w", name, err)
	}
	return nil
}

// WriteAtomic replaces the file name under r with data; see [Write].
func WriteAtomic(r *os.Root, name string, data []byte, perm fs.FileMode) error {
	return Write(r, name, bytes.NewReader(data), WriteOptions{Perm: perm})
}

// WriteAtomicFrom is [WriteAtomic] for content that is too big to hold in
// memory: it streams src into the temporary file. check, if not nil, runs once
// src is drained and before the file is synced and renamed (see
// [WriteOptions.Check]).
func WriteAtomicFrom(r *os.Root, name string, src io.Reader, perm fs.FileMode, check func() error) error {
	return Write(r, name, src, WriteOptions{Perm: perm, Check: dropSize(check)})
}

// dropSize adapts a check that does not need the size.
func dropSize(check func() error) func(int64) error {
	if check == nil {
		return nil
	}
	return func(int64) error { return check() }
}

// Syncer makes writes durable. The default flushes to disk; tests replace it
// through [ActiveSyncer] to observe the order of the syncs.
type Syncer interface {
	// SyncFile flushes the content of f.
	SyncFile(f *os.File) error
	// SyncDir flushes the directory dir of r.
	SyncDir(r *os.Root, dir string) error
}

type osSyncer struct{}

func (osSyncer) SyncFile(f *os.File) error            { return f.Sync() }
func (osSyncer) SyncDir(r *os.Root, dir string) error { return SyncDir(r, dir) }

// ActiveSyncer is what [Write] syncs through. Only tests replace it, before
// any write starts, and put the previous value back when they end.
var ActiveSyncer Syncer = osSyncer{}

// SyncDir flushes the directory dir of r (use "." for r itself) so that the
// renames and removals made in it are durable. Windows cannot open a directory
// for syncing; NTFS journals metadata, so it is skipped there.
func SyncDir(r *os.Root, dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := r.Open(dir)
	if err != nil {
		return err
	}
	err = d.Sync()
	if cerr := d.Close(); err == nil {
		err = cerr
	}
	return err
}
