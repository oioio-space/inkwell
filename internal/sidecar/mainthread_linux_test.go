package sidecar

import (
	"runtime"
	"testing"

	"golang.org/x/sys/unix"
)

// The test binary's main goroutine owns the main thread m0 for the whole
// process (SC1, docs/plans/2026-11-30-sc1-main-thread.md). Go never destroys
// m0: a goroutine that exits locked to it only parks it, so a test that
// retires threads, or confines the one it runs on, must never land there.
// runtime.LockOSThread from an init keeps main, and so TestMain and m.Run, on
// m0; no test goroutine can then be scheduled on it.
func init() {
	// Held until the process exits; never unlocked.
	runtime.LockOSThread()
}

// TestSC1NoTestGoroutineRunsOnMainThread checks the rule above with the probe
// the old helper used: each probe goroutine locks its thread and compares its
// id with the process id; one that lands elsewhere exits locked, destroying its
// thread, so the pool of idle threads shrinks and, were m0 free, a probe would
// get it within a few attempts (a test file without the init above does, see
// gates/SC1.toml, criterion mutant). With the init, none of 10000 does.
func TestSC1NoTestGoroutineRunsOnMainThread(t *testing.T) {
	pid := unix.Getpid()
	for probe := range 10000 {
		onMain := make(chan bool)
		go func() {
			runtime.LockOSThread() // never unlocked: the thread ends with the goroutine
			onMain <- unix.Gettid() == pid
		}()
		if <-onMain {
			t.Fatalf("probe %d ran on the main thread: the test runner does not hold it", probe)
		}
	}
}
