package p2p

import (
	"bytes"
	"log/slog"
	"os"
	"strings"
	"testing"
)

// isolateBufferEnv leaves the variable unset for the test and restores it after.
func isolateBufferEnv(t *testing.T) {
	t.Helper()
	t.Setenv(quicBufferWarningEnv, "")
	if err := os.Unsetenv(quicBufferWarningEnv); err != nil {
		t.Fatal(err)
	}
}

func newBufferLog() (*slog.Logger, *bytes.Buffer) {
	var buf bytes.Buffer
	return slog.New(slog.NewTextHandler(&buf, nil)), &buf
}

func fixedProbe(recv, send int, ok bool) func() (int, int, bool) {
	return func() (int, int, bool) { return recv, send, ok }
}

func TestUDPBufferReport(t *testing.T) {
	t.Run("short", func(t *testing.T) {
		isolateBufferEnv(t)
		log, buf := newBufferLog()
		r := &bufferReporter{probe: fixedProbe(416<<10, quicBufferWant, true)}
		r.report(log)
		out := buf.String()
		if got := strings.Count(out, "\n"); got != 1 {
			t.Fatalf("records = %d, want 1: %q", got, out)
		}
		for _, w := range []string{"level=INFO", "UDP buffers below what QUIC asks for", "receive_kib=416", "send_kib=7168", "wanted_kib=7168", "net.core.rmem_max", "net.core.wmem_max"} {
			if !strings.Contains(out, w) {
				t.Errorf("record lacks %q: %q", w, out)
			}
		}
		if strings.Contains(out, "failed") || strings.Contains(out, "fatal") {
			t.Errorf("record holds a failure word: %q", out)
		}
		if v, ok := os.LookupEnv(quicBufferWarningEnv); !ok || v != "true" {
			t.Errorf("%s = %q, %v; want \"true\"", quicBufferWarningEnv, v, ok)
		}
	})
	t.Run("enough", func(t *testing.T) {
		isolateBufferEnv(t)
		log, buf := newBufferLog()
		r := &bufferReporter{probe: fixedProbe(quicBufferWant, quicBufferWant, true)}
		r.report(log)
		if buf.Len() != 0 {
			t.Errorf("logged %q, want nothing", buf.String())
		}
		if _, ok := os.LookupEnv(quicBufferWarningEnv); ok {
			t.Errorf("%s set, want unset", quicBufferWarningEnv)
		}
	})
	t.Run("person-set", func(t *testing.T) {
		isolateBufferEnv(t)
		t.Setenv(quicBufferWarningEnv, "false")
		log, buf := newBufferLog()
		r := &bufferReporter{probe: fixedProbe(1<<10, 1<<10, true)}
		r.report(log)
		if got := os.Getenv(quicBufferWarningEnv); got != "false" {
			t.Errorf("%s = %q, want the person's \"false\"", quicBufferWarningEnv, got)
		}
		if strings.Count(buf.String(), "\n") != 1 {
			t.Errorf("records = %q, want one", buf.String())
		}
	})
	t.Run("once", func(t *testing.T) {
		isolateBufferEnv(t)
		log, buf := newBufferLog()
		calls := 0
		r := &bufferReporter{probe: func() (int, int, bool) { calls++; return 1 << 10, 1 << 10, true }}
		r.report(log)
		r.report(log)
		if calls != 1 {
			t.Errorf("probe calls = %d, want 1", calls)
		}
		if got := strings.Count(buf.String(), "\n"); got != 1 {
			t.Errorf("records = %d, want 1", got)
		}
	})
	t.Run("unmeasurable", func(t *testing.T) {
		isolateBufferEnv(t)
		log, buf := newBufferLog()
		r := &bufferReporter{probe: fixedProbe(0, 0, false)}
		r.report(log)
		if _, ok := os.LookupEnv(quicBufferWarningEnv); buf.Len() != 0 || ok {
			t.Errorf("unmeasurable probe logged %q or set the variable", buf.String())
		}
	})
}
