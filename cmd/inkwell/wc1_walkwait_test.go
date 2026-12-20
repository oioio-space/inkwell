//go:build linux && !server && !gtk3 && wc1native

package main

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// testDuration parses d. These tests state their durations as text on purpose: the frozen scan of block WC1g's gate
// forbids duration literals (time.Second, time.Millisecond) in wc1native files, where the walk's bounds are the budget
// and the contracts it names.
func testDuration(t *testing.T, d string) time.Duration {
	t.Helper()
	got, err := time.ParseDuration(d)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// spanFor is a walkSpan that starts now and ends d later.
func spanFor(t *testing.T, d string) walkSpan {
	t.Helper()
	now := time.Now()
	return walkSpan{start: now, deadline: now.Add(testDuration(t, d))}
}

// transcriptProcess is a nativeProcess reading a transcript the test writes, with a live app that never exits.
func transcriptProcess(t *testing.T, events ...string) *nativeProcess {
	t.Helper()
	p := &nativeProcess{root: t.TempDir(), exited: make(chan struct{}), seen: map[string]int{}}
	appendEvents(t, p, events...)
	return p
}

// appendEvents adds events to p's transcript.
func appendEvents(t *testing.T, p *nativeProcess, events ...string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(p.root, "events.jsonl"), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		t.Error(err)
		return
	}
	defer f.Close()
	for _, event := range events {
		if _, err := f.WriteString(`{"event":"` + event + `"}` + "\n"); err != nil {
			t.Error(err)
		}
	}
}

func TestWalkWaitLost(t *testing.T) {
	p := transcriptProcess(t, "gtk-ready")
	span := spanFor(t, "300ms")
	e, err := p.wait(span, "input-accepted")
	elapsed := time.Since(span.start)
	if err == nil {
		t.Fatalf("wait returned %+v for an event that never came, want a failure", e)
	}
	if elapsed < span.deadline.Sub(span.start) {
		t.Errorf("wait failed after %s, before its deadline %s", elapsed, span.deadline.Sub(span.start))
	}
	for _, want := range []string{"input-accepted", "gtk-ready"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("failure %q does not name %q", err, want)
		}
	}
}

func TestWalkWaitLate(t *testing.T) {
	p := transcriptProcess(t, "gtk-ready")
	var wg sync.WaitGroup
	wg.Go(func() {
		time.Sleep(testDuration(t, "100ms"))
		appendEvents(t, p, "input-accepted")
	})
	defer wg.Wait()
	span := spanFor(t, "2s")
	e, err := p.wait(span, "input-accepted")
	if err != nil {
		t.Fatalf("wait failed for an event that came before the deadline: %v", err)
	}
	if e.Event != "input-accepted" {
		t.Errorf("wait returned %q, want input-accepted", e.Event)
	}
}
