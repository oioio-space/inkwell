package main

import (
	"context"
	"errors"
	"flag"
	"os"
	"os/exec"
	"runtime"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/oioio-space/inkwell/internal/selfcheck"
)

var stalledCheck = flag.Bool("inkwell.stalled-check", false, "helper of TestSecondTerminationEndsAStalledCheck")

// The first signal cancels the check; if it does not stop, the next one ends the process.
func TestSecondTerminationEndsAStalledCheck(t *testing.T) {
	if *stalledCheck {
		runHeadless(t, func(ctx context.Context) selfcheck.Result {
			// Swallowed until the handler is gone; a count bounds the helper, not a clock.
			// Sent to its own thread, a signal is taken before the next is sent: kill(2) leaves others pending, whose
			// handlers nest in the runtime's dieFromSignal until its signal stack overflows (SIGSEGV).
			runtime.LockOSThread()
			for range 1 << 20 {
				_ = unix.Tgkill(unix.Getpid(), unix.Gettid(), unix.SIGTERM)
				runtime.Gosched()
			}
			return selfcheck.Result{}
		}, "--check")
		return
	}
	cmd := exec.CommandContext( // #nosec G204 -- the test binary itself
		t.Context(), os.Args[0], "-test.run=^"+t.Name()+"$", "-inkwell.stalled-check",
	)
	err := cmd.Run()
	exit, ok := errors.AsType[*exec.ExitError](err)
	if !ok || exit.Sys().(syscall.WaitStatus).Signal() != syscall.SIGTERM {
		t.Errorf("the stalled check ended with %v, want a death by SIGTERM", err)
	}
}
