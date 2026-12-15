//go:build windows

package project

import (
	"errors"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// ReplaceFileW's flags: an attribute merge or an ACL that cannot be copied is no failure.
const (
	replaceFileIgnoreMergeErrors = 0x2 // REPLACEFILE_IGNORE_MERGE_ERRORS
	replaceFileIgnoreACLErrors   = 0x4 // REPLACEFILE_IGNORE_ACL_ERRORS
)

// procReplaceFileW is ReplaceFileW, which golang.org/x/sys/windows does not bind.
var procReplaceFileW = windows.NewLazySystemDLL("kernel32.dll").NewProc("ReplaceFileW")

// replaceNative publishes n.tmp at n.rel with ReplaceFileW, the replaced file kept under the
// backup name n.aside (never empty: replaceArgs refuses it), and reads its outcome through
// replaceRecovery. Run natively at PL1.
func (p *Project) replaceNative(n replaceNames) (recovery, bool, error) {
	args, err := replaceArgs(absWin(p.root, n.rel), absWin(p.root, n.tmp), absWin(p.root, n.aside))
	if err != nil {
		return recNothingMoved, true, err
	}
	r1, _, e1 := procReplaceFileW.Call(
		uintptr(unsafe.Pointer(&args[0][0])), // #nosec G103 -- the documented call convention of a system DLL.
		uintptr(unsafe.Pointer(&args[1][0])), // #nosec G103
		uintptr(unsafe.Pointer(&args[2][0])), // #nosec G103
		replaceFileIgnoreMergeErrors|replaceFileIgnoreACLErrors, 0, 0)
	if r1 != 0 {
		return replaceRecovery(0), true, nil
	}
	code, ok := errors.AsType[syscall.Errno](e1)
	if !ok {
		return recNothingMoved, true, e1
	}
	return replaceRecovery(uint32(code)), true, replaceCodeErr(uint32(code))
}
