package sidecar

// setrlimitSyscall: arm64 has setrlimit (164); the allow-list refuses it; SB2a2
// attacks it on a real machine (A-2). Until then the tests call no number.
const setrlimitSyscall = noSyscall

// sysForkNumbers: arm64 has no fork or vfork system call.
func sysForkNumbers() (fork, vfork uint32) { return noSyscall, noSyscall }
