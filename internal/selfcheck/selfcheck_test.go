package selfcheck

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/sidecar"
	"github.com/oioio-space/inkwell/internal/typst"
)

func TestRunReportsTierAndVerdict(t *testing.T) {
	modes := []struct {
		mode string
		err  error
		word string
	}{
		{typst.ModeNamespace, nil, "namespace"},
		{typst.ModeReduced, nil, "reduced"},
		{typst.ModeRefused, sidecar.ErrSandboxRefused, "refused"},
		{typst.ModePending, sidecar.ErrProbeInconclusive, "pending"},
		{"", errors.New("disk full"), "unavailable"},
	}
	cause := errors.New("cause")
	for _, m := range modes {
		for _, failing := range []Step{"", StepCompile, StepCompletion} {
			var ran []Step
			step := func(s Step) func(context.Context) error {
				return func(context.Context) error {
					ran = append(ran, s)
					if s == failing {
						return cause
					}
					return nil
				}
			}
			got := run(t.Context(), steps{
				sandbox:    func() (string, error) { return m.mode, m.err },
				compile:    step(StepCompile),
				completion: step(StepCompletion),
			})
			wantStep, wantErr := failing, error(nil)
			if failing != "" {
				wantErr = cause
			}
			if m.err != nil { // nothing runs without a sandbox
				wantStep, wantErr = StepSandbox, m.err
				if len(ran) != 0 {
					t.Errorf("%s: ran %v without a sandbox", m.word, ran)
				}
			}
			want := "sandbox: " + m.word + "\ncheck: ok\n"
			if wantStep != "" {
				want = "sandbox: " + m.word + "\ncheck: failed: " + string(wantStep) + "\n"
			}
			if got.String() != want || got.OK() != (wantStep == "") || !errors.Is(got.Err, wantErr) || (wantErr == nil) != (got.Err == nil) {
				t.Errorf("%s failing %q: %q, OK %v, Err %v; want %q, %v", m.word, failing, got.String(), got.OK(), got.Err, want, wantErr)
			}
		}
	}
}

// runReal runs the real self-check, where this machine can confine the sidecars.
// The refusal is read from the result: a probe of its own would fill the
// per-process sandbox facts and hide the one of the check.
func runReal(t *testing.T) Result {
	t.Helper()
	got := Run(t.Context())
	// Environment: the sandbox is refused on this machine (arm64 until SB2a2, or no isolation at all).
	if errors.Is(got.Err, sidecar.ErrSandboxRefused) {
		t.Skipf("refusal: preview.fail.sandbox: %v", got.Err)
	}
	return got
}

// First of the real runs: the sandbox facts are cached per process.
func TestRunLeavesTheUserCacheUntouched(t *testing.T) {
	cache, tmp := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("TMPDIR", tmp)
	if got := runReal(t); !got.OK() {
		t.Fatalf("Run() = %q, %v", got, got.Err)
	}
	for _, dir := range []string{cache, tmp} {
		assertEmpty(t, dir)
	}
}

func TestRunRealSidecars(t *testing.T) {
	got := runReal(t)
	if !got.OK() || got.Err != nil || (got.Sandbox != typst.ModeNamespace && got.Sandbox != typst.ModeReduced) {
		t.Fatalf("Run() = %q, %v (did you run `mise run sidecar:fetch`?)", got, got.Err)
	}
}

// An interrupted check, its context cancelled, fails and still removes its folder.
func TestRunCancelledRemovesItsFolder(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("TMPDIR", tmp)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if got := Run(ctx); got.OK() {
		t.Errorf("Run() = %q with a cancelled context", got)
	}
	assertEmpty(t, tmp)
}

func assertEmpty(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 0 {
		t.Errorf("%s holds %v after the check (%v)", dir, entries, err)
	}
}

// The language service gives up before reading anything: the cache is a file.
func TestCompleteFailsAtOnceWhenTheServerEndsEarly(t *testing.T) {
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	err := complete(t.Context(), t.TempDir(), file)
	if !errors.Is(err, errUnavailable) {
		t.Errorf("complete() = %v, want %v", err, errUnavailable)
	}
}

func TestConnWriteAndReplyFailOnceTheServerEnded(t *testing.T) {
	ended := make(chan struct{})
	close(ended)
	c := &conn{ctx: t.Context(), in: make(chan []byte), out: make(chan []byte), ended: ended}
	if err := c.write(1, "initialize", nil); !errors.Is(err, errUnavailable) {
		t.Errorf("write() = %v, want %v", err, errUnavailable)
	}
	if _, err := c.reply(1); !errors.Is(err, errUnavailable) {
		t.Errorf("reply() = %v, want %v", err, errUnavailable)
	}
}

func TestReply(t *testing.T) {
	for _, tt := range []struct {
		name, want string
		messages   []string
	}{
		{"result after a notification", "", []string{`{"method":"window/logMessage"}`, `{"id":1,"result":[]}`}},
		{"error reply", "refused the request", []string{`{"id":1,"error":{"code":-32603}}`}},
		{"unavailable", "unavailable", []string{`{"method":"inkwell/unavailable"}`}},
		{"not JSON", "invalid character", []string{`nope`}},
	} {
		c := &conn{ctx: t.Context(), out: make(chan []byte, len(tt.messages))}
		for _, m := range tt.messages {
			c.out <- []byte(m)
		}
		_, err := c.reply(1)
		if (err == nil) != (tt.want == "") || (err != nil && !strings.Contains(err.Error(), tt.want)) {
			t.Errorf("%s: reply() error %v, want %q", tt.name, err, tt.want)
		}
	}
}

func TestHasItems(t *testing.T) {
	for _, tt := range []struct {
		result string
		ok     bool
	}{
		{`[{"label":"a"}]`, true},
		{`{"items":[{"label":"a"}]}`, true},
		{`null`, false},
		{`[]`, false},
		{`{"items":[]}`, false},
		{`{"items":null}`, false},
		{`7`, false},
	} {
		if err := hasItems(json.RawMessage(tt.result)); (err == nil) != tt.ok {
			t.Errorf("hasItems(%s) = %v, want ok %v", tt.result, err, tt.ok)
		}
	}
}
