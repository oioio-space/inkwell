package sidecar

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// silentLauncher replaces the launcher by one that never writes to the parent.
func silentLauncher(cmd *exec.Cmd) {
	cmd.Args = []string{os.Args[0], "--sidecar-test=sb2-fake:no-report"}
}

// runToEnd runs s and fails the test if the run does not end. It adds no clock
// bound: waitLine's timer is the harness one, and its failure names the test. A
// run it gives up on is ended by the test's context.
func runToEnd(t *testing.T, s Spec) (Output, error) {
	t.Helper()
	var (
		out Output
		err error
		wg  sync.WaitGroup
	)
	t.Cleanup(wg.Wait)
	ended := newLineSink()
	line := "run ended: " + t.Name()
	wg.Go(func() {
		out, err = Run(t.Context(), s)
		_, _ = ended.Write([]byte(line + "\n"))
	})
	waitLine(t, ended, line)
	return out, err
}

// SB2B-5: a silent peer ends each wait of the launch handshake at its own
// deadline, with its own error.
func TestHandshakeDeadline(t *testing.T) {
	t.Run("parent", func(t *testing.T) { // the parent waits for the tier report
		t.Parallel()
		if !requireLaunch(t) {
			return
		}
		s := spec("echo")
		s.tier = tierF
		s.rewriteLauncher = silentLauncher
		out, err := runToEnd(t, s)
		if !errors.Is(err, os.ErrDeadlineExceeded) || !strings.Contains(err.Error(), "no tier report") {
			t.Fatalf("SB2B-5: Run = %+v, %v; want the tier report's deadline", out, err)
		}
	})
	t.Run("launcher", func(t *testing.T) { // the launcher waits for « proceed »
		t.Parallel()
		if !requireLaunch(t) {
			return
		}
		s := spec("echo")
		s.tier = tierF
		s.skipProceed = true
		out, err := runToEnd(t, s)
		if err != nil || out.ExitCode != 125 || len(out.Stdout) != 0 ||
			!strings.Contains(string(out.Stderr), "no « proceed » from the parent") {
			t.Fatalf("SB2B-5: Run = %+v (stderr %q), %v; want the launcher to give up", out, out.Stderr, err)
		}
	})
	t.Run("mount", func(t *testing.T) { // the parent waits for the output mount
		t.Parallel()
		if !requireTier(t, tierN) {
			return
		}
		s := boundedSpec(t, tierN, "0")
		s.rewriteLauncher = silentLauncher
		out, err := runToEnd(t, s)
		if !errors.Is(err, os.ErrDeadlineExceeded) || !strings.Contains(err.Error(), "mount handshake") {
			t.Fatalf("SB2B-5: Run = %+v, %v; want the mount's deadline", out, err)
		}
	})
}
