package sidecar

import "golang.org/x/sys/unix"

// setrlimitSyscall is the number the tests call setrlimit by.
const setrlimitSyscall = unix.SYS_SETRLIMIT

// sysForkNumbers are x/sys's fork and vfork numbers on this architecture.
func sysForkNumbers() (fork, vfork uint32) { return unix.SYS_FORK, unix.SYS_VFORK }
