//go:build linux || darwin

package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"

	"golang.org/x/sys/unix"
)

// renameNative moves src to dst, both relative to the project folder, in one
// system call that fails if dst exists: renameat2 with RENAME_NOREPLACE on
// Linux, renameatx_np with RENAME_EXCL on macOS. The two folders are opened
// through the project root, which keeps them inside it. It returns
// [errNoNative] where the file system cannot do it.
func (p *Project) renameNative(src, dst string) error {
	return noReplaceErr(p.betweenDirs(src, dst, noReplace))
}

// betweenDirs runs call, a system call on two names each relative to a folder descriptor, for src
// and dst (relative to the project folder), with descriptors of their folders opened through the
// project root.
func (p *Project) betweenDirs(src, dst string, call func(sfd int, src string, dfd int, dst string) error) error {
	sd, err := p.openDir(path.Dir(src))
	if err != nil {
		return err
	}
	defer func() { _ = sd.Close() }() // read-only handle
	dd, err := p.openDir(path.Dir(dst))
	if err != nil {
		return err
	}
	defer func() { _ = dd.Close() }()                                       // read-only handle
	return call(int(sd.Fd()), path.Base(src), int(dd.Fd()), path.Base(dst)) // #nosec G115 -- a file descriptor fits an int.
}

// noReplaceErr names the outcome of [noReplace]: [fs.ErrExist] when the destination exists,
// [errNoNative] where the file system cannot do it.
func noReplaceErr(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, unix.EEXIST):
		return fs.ErrExist
	case unsupported(err):
		return errNoNative
	}
	return err
}

// renameChild is [RenameNoReplace] on checked names: renameat2 with RENAME_NOREPLACE on Linux,
// renameatx_np with RENAME_EXCL on macOS, both names relative to the open folder base.
func renameChild(base *os.Root, src, dst string) error {
	d, err := base.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }() // read-only handle
	fd := int(d.Fd())                // #nosec G115 -- a file descriptor fits an int.
	return noReplaceErr(noReplace(fd, src, fd, dst))
}

// openDir opens the folder dir of the project for use as a file descriptor, one component at a
// time with O_NOFOLLOW and O_DIRECTORY: [os.Root] follows a link that stays inside the project, so
// a folder swapped for one since the recheck would send the bytes to another folder. A link on
// the way is [ErrLink]; a missing folder wraps [fs.ErrNotExist].
func (p *Project) openDir(dir string) (*os.File, error) {
	f, err := p.root.Open(".")
	if err != nil || dir == "." {
		return f, err
	}
	for part := range strings.SplitSeq(dir, "/") {
		if part == "" || part == "." || part == ".." {
			_ = f.Close()
			return nil, fmt.Errorf("project: open the folder %q: not a project path", dir)
		}
		fd, err := unix.Openat(int(f.Fd()), part, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0) // #nosec G115 -- a file descriptor fits an int.
		_ = f.Close()                                                                                               // read-only handle
		switch {
		case errors.Is(err, unix.ELOOP):
			return nil, fmt.Errorf("%w: %q", ErrLink, dir)
		case err != nil:
			return nil, &fs.PathError{Op: "openat", Path: dir, Err: err}
		}
		f = os.NewFile(uintptr(fd), part) // #nosec G115 -- a file descriptor is not negative.
	}
	return f, nil
}
