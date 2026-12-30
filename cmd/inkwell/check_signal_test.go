//go:build !windows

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

	"github.com/oioio-space/inkwell/internal/selfcheck"
)

// A termination signal cancels the check, which then runs its own cleanup,
// instead of ending the process on the spot.
func TestCheckIsCancelledByTermination(t *testing.T) {
	for _, sig := range []os.Signal{syscall.SIGTERM, os.Interrupt} {
		check := func(ctx context.Context) selfcheck.Result {
			self, err := os.FindProcess(os.Getpid())
			if err == nil {
				err = self.Signal(sig)
			}
			if err != nil {
				t.Fatal(err)
			}
			<-ctx.Done()
			return selfcheck.Result{Sandbox: "namespace", Failed: selfcheck.StepCompile, Err: ctx.Err()}
		}
		if code, _, stderr := runHeadless(t, check, "--check"); code != exitError || stderr != "context canceled\n" {
			t.Errorf("%v: code %d, stderr %q", sig, code, stderr)
		}
	}
}

var stalledCheck = flag.Bool("inkwell.stalled-check", false, "helper of TestSecondTerminationEndsAStalledCheck")

// The first signal cancels the check; if it does not stop, the next one ends the process.
func TestSecondTerminationEndsAStalledCheck(t *testing.T) {
	if *stalledCheck {
		runHeadless(t, func(ctx context.Context) selfcheck.Result {
			// Swallowed until the handler is gone; a count bounds the helper, not a clock.
			for range 1 << 20 {
				_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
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
