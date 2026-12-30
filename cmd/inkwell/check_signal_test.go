//go:build !windows

package main

import (
	"context"
	"os"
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
