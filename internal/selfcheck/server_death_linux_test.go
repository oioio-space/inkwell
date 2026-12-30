package selfcheck

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/oioio-space/inkwell/internal/sidecar"
)

// The file's name sorts after selfcheck_test.go: its first real run stays first.

// The server's process dies with a request pending: the request fails at once,
// with the sidecar's stop as its cause, not at the caller's deadline.
func TestReplyFailsAtOnceWhenTheServerDiesWithARequestPending(t *testing.T) {
	runReal(t) // skips where the sandbox is refused
	var log bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&log, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	cache := t.TempDir()
	t.Cleanup(sidecar.Shutdown) // the sandbox holder runs a program of cache

	// No deadline: a request that the server's death does not end blocks until
	// the timeout of « go test », whose dump shows it.
	c, stop := dial(t.Context(), t.TempDir(), cache)
	defer stop()
	if err := c.initialize(); err != nil {
		t.Fatal(err)
	}
	server := descendant(t, "tinymist")
	// Stopped, it cannot answer: the request is pending when it is killed.
	if err := server.Signal(syscall.SIGSTOP); err != nil {
		t.Fatal(err)
	}
	if err := c.write(2, "textDocument/hover", map[string]any{
		"textDocument": map[string]any{"uri": "file:///" + mainFile},
		"position":     map[string]int{"line": 0, "character": 0},
	}); err != nil {
		t.Fatal(err)
	}
	if err := server.Kill(); err != nil {
		t.Fatal(err)
	}
	if _, err := c.reply(2); !errors.Is(err, errUnavailable) {
		t.Fatalf("reply() = %v, want %v", err, errUnavailable)
	}
	stop() // the log is then complete
	if !strings.Contains(log.String(), "language sidecar stopped") {
		t.Errorf("log %q does not say that the sidecar stopped", log.String())
	}
}

// descendant returns the process named name started by this test, at any depth.
func descendant(t *testing.T, name string) *os.Process {
	t.Helper()
	pids, err := sidecar.Children()
	if err != nil {
		t.Fatal(err)
	}
	for ; len(pids) > 0; pids = pids[1:] {
		if comm, _ := os.ReadFile("/proc/" + pids[0] + "/comm"); strings.HasPrefix(string(comm), name) {
			pid, err := strconv.Atoi(pids[0])
			if err != nil {
				t.Fatal(err)
			}
			p, err := os.FindProcess(pid)
			if err != nil {
				t.Fatal(err)
			}
			return p
		}
		lists, _ := filepath.Glob("/proc/" + pids[0] + "/task/*/children") // empty once the process has ended
		for _, list := range lists {
			children, _ := os.ReadFile(list)
			pids = append(pids, strings.Fields(string(children))...)
		}
	}
	t.Fatalf("no %s process under this test", name)
	return nil
}
