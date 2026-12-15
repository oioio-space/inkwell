package project

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"syscall"
	"unicode/utf16"
)

// Windows has no atomic exchange: a projection write publishes there with ReplaceFileW, the
// displaced file kept under a backup name in the swap folder (spec §14 point 8). ReplaceFileW is
// not atomic, but each documented outcome says where the replaced file is, so it is never lost.
// The table, the executor and the argument builder are pure and live in this file, without a build
// tag, so they are tested on Linux; exchange_windows.go only makes the call.

// recovery is what an outcome of ReplaceFileW asks of Inkwell.
type recovery int

const (
	// recDone: published; the replaced file is at the backup name, to be judged.
	recDone recovery = iota
	// recNothingMoved: the replaced and the replacement files kept their names: the temporary is
	// removed and the error returned.
	recNothingMoved
	// recPutBack: 1177, the replaced file is at the backup name and the replacement still at its
	// own: the backup is put back at the path without replacement, or judged if the path is taken.
	recPutBack
	// recAbsent: 2 or 3, the path was not found: absent, the temporary is published without
	// replacement (deleted since the recheck, BN-10); present, nothing moved.
	recAbsent
	// recFallback: the volume cannot do it (1, ERROR_INVALID_FUNCTION; 50, ERROR_NOT_SUPPORTED):
	// the two renames without replacement.
	recFallback
)

// The codes of ReplaceFileW's documentation, and those it shares with every call.
const (
	codeInvalidFunction   = 1    // ERROR_INVALID_FUNCTION
	codeFileNotFound      = 2    // ERROR_FILE_NOT_FOUND
	codePathNotFound      = 3    // ERROR_PATH_NOT_FOUND
	codeNotSupported      = 50   // ERROR_NOT_SUPPORTED
	codeUnableToRemove    = 1175 // ERROR_UNABLE_TO_REMOVE_REPLACED: both files keep their names
	codeUnableToMove      = 1176 // ERROR_UNABLE_TO_MOVE_REPLACEMENT: with a backup name, both keep their names
	codeUnableToMoveTwice = 1177 // ERROR_UNABLE_TO_MOVE_REPLACEMENT_2: the replaced file is at the backup name
)

// replaceRecovery reads an outcome of ReplaceFileW (0 is success). Any code the documentation
// does not list leaves both files under their names (« If any other error is returned … the
// replaced and replacement files will retain their original file names »), so nothing moved:
// 32 (a sharing violation), 5 (access denied), 1175 and 1176 (the backup name is always given).
func replaceRecovery(code uint32) recovery {
	switch code {
	case 0:
		return recDone
	case codeUnableToMoveTwice:
		return recPutBack
	case codeFileNotFound, codePathNotFound:
		return recAbsent
	case codeInvalidFunction, codeNotSupported:
		return recFallback
	}
	return recNothingMoved
}

// replaceCodeErr is the error of a ReplaceFileW code, nil for success.
func replaceCodeErr(code uint32) error {
	if code == 0 {
		return nil
	}
	return fmt.Errorf("project: ReplaceFileW: %w", syscall.Errno(code))
}

// replaceNames are the names of one publication, relative to the project folder: the path, the
// temporary holding the new bytes, and the backup (aside) name the replaced file takes.
type replaceNames struct {
	rel, tmp, aside string
}

// swapOps are the file operations the executor of an outcome needs.
type swapOps interface {
	// renameNoReplace moves src to dst, failing with fs.ErrExist if dst exists.
	renameNoReplace(src, dst string) error
	// remove deletes a swap file.
	remove(name string) error
	// judge disposes of a displaced swap file: removed if it is Inkwell's, else kept at a visible
	// name and reported; on an error it stays where it is.
	judge(name string) error
	// lstat reports whether name exists, without following a link.
	lstat(name string) (bool, error)
}

// recoverReplace carries out what r asks, for the names n; cause is the system's error. It
// returns the swap name of the displaced file to judge ("" when nothing was displaced), or an
// error; [errNoNative] asks for the fallback. It never removes a file it has not judged: the
// backup (n.aside) is only put back, judged, or left under the mark.
func recoverReplace(r recovery, ops swapOps, n replaceNames, cause error) (string, error) {
	switch r {
	case recDone:
		return n.aside, nil
	case recFallback:
		return "", errNoNative
	case recPutBack:
		err := ops.renameNoReplace(n.aside, n.rel)
		switch {
		case err == nil:
			return "", errors.Join(fmt.Errorf("project: publish %s, the old file put back: %w", n.rel, cause), ops.remove(n.tmp))
		case errors.Is(err, fs.ErrExist): // taken meanwhile: the old file is judged
			return "", errors.Join(fmt.Errorf("%w: %q", ErrExternalEdit, n.rel), ops.judge(n.aside), ops.remove(n.tmp))
		}
		return "", fmt.Errorf("project: publish %s: %w; the replaced file stays at %s: %w", n.rel, cause, n.aside, err)
	case recAbsent:
		exists, err := ops.lstat(n.rel)
		switch {
		case err != nil:
			return "", errors.Join(fmt.Errorf("project: publish %s: %w", n.rel, cause), err, ops.remove(n.tmp))
		case exists:
			return "", errors.Join(fmt.Errorf("project: publish %s: %w", n.rel, cause), ops.remove(n.tmp))
		}
		err = ops.renameNoReplace(n.tmp, n.rel)
		switch {
		case err == nil:
			return "", nil
		case errors.Is(err, fs.ErrExist):
			return "", errors.Join(fmt.Errorf("%w: %q", ErrExternalEdit, n.rel), ops.remove(n.tmp))
		}
		return "", errors.Join(fmt.Errorf("project: publish %s: %w", n.rel, err), ops.remove(n.tmp))
	}
	return "", errors.Join(fmt.Errorf("project: publish %s: %w", n.rel, cause), ops.remove(n.tmp))
}

// errNoBackup refuses a call of ReplaceFileW without a backup name: with none, 1176 means « the
// replaced file no longer exists ».
var errNoBackup = errors.New("project: ReplaceFileW needs a backup name")

// replaceArgs encodes the three names of a ReplaceFileW call (the replaced file, the replacement,
// the backup) as NUL-terminated UTF-16, and refuses an empty backup name or a name holding NUL.
func replaceArgs(replaced, replacement, backup string) ([3][]uint16, error) {
	var out [3][]uint16
	if backup == "" {
		return out, errNoBackup
	}
	for i, s := range []string{replaced, replacement, backup} {
		if strings.IndexByte(s, 0) >= 0 {
			return out, fmt.Errorf("project: ReplaceFileW: a name holds NUL: %w", fs.ErrInvalid)
		}
		out[i] = append(utf16.Encode([]rune(s)), 0)
	}
	return out, nil
}
