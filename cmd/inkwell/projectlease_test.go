package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"sync"
	"testing"

	"github.com/oioio-space/inkwell/internal/app"
	"github.com/oioio-space/inkwell/internal/filelock"
	"github.com/oioio-space/inkwell/internal/instance"
	"github.com/oioio-space/inkwell/internal/project"
)

// logLines records the messages of the records logged at level Error.
type logLines struct {
	mu   sync.Mutex
	msgs []string
}

func (l *logLines) Enabled(context.Context, slog.Level) bool { return true }
func (l *logLines) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		l.mu.Lock()
		l.msgs = append(l.msgs, r.Message)
		l.mu.Unlock()
	}
	return nil
}
func (l *logLines) WithAttrs([]slog.Attr) slog.Handler { return l }
func (l *logLines) WithGroup(string) slog.Handler      { return l }

// TestStartupProjectBusyNotRetried (spec §14 point 8, choice 20): a project folder another
// Inkwell holds (ErrProjectBusy), or one whose file system cannot lock (filelock.ErrNoLock), ends
// the launch with its own log line and its own exit code, the two codes distinct from each other
// and from the generic failure's; nothing else is opened and nothing is retried (the person's
// message is OI3's).
func TestStartupProjectBusyNotRetried(t *testing.T) {
	codes := map[string]int{}
	lines := map[string]string{}
	for _, tt := range []struct {
		name string
		err  error
	}{
		{"busy", fmt.Errorf("project: %w", project.ErrProjectBusy)},
		{"nolock", fmt.Errorf("project: lock the lease: %w", filelock.ErrNoLock)},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var steps []string
			d := primaryDeps(t, &steps)
			logs := &logLines{}
			d.log = slog.New(logs)
			opened := 0
			d.openProject = func(instance.Request) (*project.Project, error) {
				opened++
				return nil, tt.err
			}
			d.startNetwork = func(context.Context, *os.Root, *project.Project, bool) (*app.Runtime, error) {
				t.Error("network started after the project was refused")
				return nil, errors.New("stop")
			}
			code := startup(nil, d)
			if opened != 1 {
				t.Errorf("openProject called %d times, want once (never retried)", opened)
			}
			if code == exitOK || code == exitError {
				t.Errorf("exit code %d, want its own", code)
			}
			if len(logs.msgs) != 1 {
				t.Fatalf("logged %q, want one line", logs.msgs)
			}
			codes[tt.name], lines[tt.name] = code, logs.msgs[0]
		})
	}
	if codes["busy"] == codes["nolock"] {
		t.Errorf("busy and nolock exit with the same code %d", codes["busy"])
	}
	if lines["busy"] == lines["nolock"] {
		t.Errorf("busy and nolock log the same line %q", lines["busy"])
	}
	if slices.Contains([]int{exitNoAnswer, exitNoLock}, codes["busy"]) || slices.Contains([]int{exitNoAnswer, exitNoLock}, codes["nolock"]) {
		t.Errorf("codes %v reuse a profile's code", codes)
	}
}
