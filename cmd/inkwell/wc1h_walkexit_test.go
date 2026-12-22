//go:build linux && !server && !gtk3 && wc1native && wc1hspec

// WC1h's freeze guard: gates/WC1h.toml runs this file with -tags 'wc1native wc1hspec', and the implementation removes
// wc1hspec from the constraint above (criterion guards), so that main's walk stays green until awaitExit exists.

package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// appendRaw adds one transcript line, written as the app's probe writes it, to p's transcript.
func appendRaw(t *testing.T, p *nativeProcess, line string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(p.root, "events.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(line + "\n"); err != nil {
		t.Fatal(err)
	}
}

// appStdin is the app's side of the walk's commands, run inside the walk's write: the n-th native-state probe writes
// probes[n]'s lines to the transcript before the write returns (none past the script), so no case races the wait.
// With broken set, the app's stdin is gone: each write fails as a write to a closed pipe does (EPIPE), and wrote is
// closed at the first one, before the app is reaped.
type appStdin struct {
	t      *testing.T
	p      *nativeProcess
	probes [][]string
	broken bool
	wrote  chan struct{}
	sent   int
}

func (a *appStdin) Write(b []byte) (int, error) {
	if a.broken {
		if a.sent == 0 {
			close(a.wrote)
		}
		a.sent++
		return 0, &os.PathError{Op: "write", Path: "|1", Err: syscall.EPIPE}
	}
	for line := range strings.Lines(string(b)) {
		var cmd walkCommand
		if err := json.Unmarshal([]byte(line), &cmd); err != nil {
			a.t.Error(err)
			continue
		}
		if cmd.Command != "native-state" {
			continue
		}
		if a.sent < len(a.probes) {
			for _, l := range a.probes[a.sent] {
				appendRaw(a.t, a.p, l)
			}
		}
		a.sent++
	}
	return len(b), nil
}

const (
	stateAsked    = `{"event":"native-state-asked"}`
	stateAnswered = `{"event":"native-state","value":13}`
	closeFailed   = `{"event":"close-failed"}`
)

// TestWalkExitReadsEvents proves the walk's wait for the app's exit (plan WC1h § 3, row 2; § 5, step 1): it reads the
// transcript while it waits, so an expiry names the events read with their read times, and a failure the app reports
// ends the wait with that failure, as the walk's other waits do. It also asks the app for its native state when it
// starts and after each close-failed it reads, and an expiry says what became of the last probe, whatever came of the
// earlier ones: answered (its value), « probe unanswered » (the app recorded native-state-asked, then nothing: its
// InvokeSyncWithResult on the GTK main loop never returned), or « probe never asked » (the app's stdin reader never
// reached it). Neither names a cause: they are symptoms, whose possible causes the plan lists (§ 5, H3). H3's own
// sequence is scripted: the first probe answered, a close-failed, then the second probe unanswered or never asked; an
// awaitExit that reports the last value it saw fails it. A probe write that fails (EPIPE: the app's stdin is gone
// before the app is reaped) ends nothing: the wait goes on until the exit or the deadline.
//
// No case races the clock: the events are in the transcript before the wait starts, or written within the probe's
// write. The 300 ms span is the deadline under test where the case expects an expiry (asserted as reached), and
// an expired one where the case expects the transcript to win over the expiry.
func TestWalkExitReadsEvents(t *testing.T) {
	expire := func(t *testing.T, p *nativeProcess) string {
		t.Helper()
		span := spanFor(t, "300ms")
		err := p.awaitExit(span)
		if err == nil {
			t.Fatal("awaitExit returned nil for an app that never exited, want a failure")
		}
		if elapsed := time.Since(span.start); elapsed < span.deadline.Sub(span.start) {
			t.Errorf("awaitExit failed after %s, before its deadline %s", elapsed, span.deadline.Sub(span.start))
		}
		for _, want := range []string{"did not exit", "gtk-ready"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("failure %q does not name %q", err, want)
			}
		}
		return err.Error()
	}
	answered := []string{stateAsked, stateAnswered}
	for _, c := range []struct {
		name       string
		transcript []string
		probes     [][]string
		minProbes  int
		want       string
		unwanted   []string
	}{
		{"an expiry names a probe never asked", []string{"gtk-ready", "close-failed"}, nil, 1,
			"native-state probe never asked", []string{"probe unanswered", "native-state 13"}},
		{"an expiry names a probe asked and unanswered", []string{"gtk-ready", "close-failed"},
			[][]string{{stateAsked}}, 1, "native-state probe unanswered", []string{"never asked", "native-state 13"}},
		{"an expiry reports the app's last native state", []string{"gtk-ready", "close-failed"},
			[][]string{answered, answered}, 1, "native-state 13", []string{"never asked", "unanswered"}},
		{"H3: an answered probe, a close-failed, then a probe unanswered", []string{"gtk-ready"},
			[][]string{append(answered, closeFailed), {stateAsked}}, 2, "native-state probe unanswered",
			[]string{"never asked", "native-state 13"}},
		{"H3: an answered probe, a close-failed, then a probe never asked", []string{"gtk-ready"},
			[][]string{append(answered, closeFailed)}, 2, "native-state probe never asked",
			[]string{"unanswered", "native-state 13"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			p := transcriptProcess(t, c.transcript...)
			stdin := &appStdin{t: t, p: p, probes: c.probes}
			p.input = json.NewEncoder(stdin)
			failure := expire(t, p)
			if !strings.Contains(failure, c.want) || !strings.Contains(failure, "close-failed") {
				t.Errorf("failure %q does not name %q and the close-failed read", failure, c.want)
			}
			for _, u := range c.unwanted {
				if strings.Contains(failure, u) {
					t.Errorf("failure %q names %q", failure, u)
				}
			}
			if stdin.sent < c.minProbes {
				t.Errorf("awaitExit sent %d native-state probes, want at least %d", stdin.sent, c.minProbes)
			}
		})
	}
	t.Run("an exit ends the wait", func(t *testing.T) {
		p := transcriptProcess(t, "gtk-ready")
		p.input = json.NewEncoder(io.Discard)
		close(p.exited)
		if err := p.awaitExit(spanFor(t, "300ms")); err != nil {
			t.Errorf("awaitExit failed for an app that exited: %v", err)
		}
	})
	t.Run("a probe's broken pipe ends nothing: the wait goes on to the exit", func(t *testing.T) {
		p := transcriptProcess(t, "gtk-ready")
		stdin := &appStdin{t: t, p: p, broken: true, wrote: make(chan struct{})}
		p.input = json.NewEncoder(stdin)
		var wg sync.WaitGroup
		wg.Go(func() {
			<-stdin.wrote // the write fails first; the app is reaped after it, as cmd.Wait does
			close(p.exited)
		})
		defer wg.Wait()
		if err := p.awaitExit(spanFor(t, "300ms")); err != nil {
			t.Errorf("awaitExit failed for an app that exited after its probe's write failed (EPIPE): %v", err)
		}
	})
	t.Run("a probe's broken pipe ends nothing: the wait goes on to the deadline", func(t *testing.T) {
		p := transcriptProcess(t, "gtk-ready")
		p.input = json.NewEncoder(&appStdin{t: t, p: p, broken: true, wrote: make(chan struct{})})
		expire(t, p) // the expiry, at the deadline, not the write error at the probe
	})
	t.Run("a failure the app reports ends the wait", func(t *testing.T) {
		p := transcriptProcess(t, "gtk-ready", "page-error")
		p.input = json.NewEncoder(io.Discard)
		now := time.Now()
		// An expired span: the failure already in the transcript outranks the expiry, as in the walk's wait.
		err := p.awaitExit(walkSpan{start: now, deadline: now})
		if err == nil || !strings.Contains(err.Error(), "app reported page-error") {
			t.Fatalf("awaitExit returned %v, want the app's page-error", err)
		}
		if strings.Contains(err.Error(), "did not exit") {
			t.Errorf("awaitExit reported an expiry %q for a failure already in the transcript", err)
		}
	})
}
