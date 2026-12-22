package sidecar

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// cloneThreads is how many threads the glibc fixture creates under the filter.
const cloneThreads = 4

// TestCloneThreeFallback is S-6 (docs/plans/2026-11-14-sb2-sandbox-tiers.md),
// observed as revised by CT1 (docs/plans/2026-12-22-ct1-clone-contract-observation.md):
// every thread count is read while the threads are known to exist, never sampled.
func TestCloneThreeFallback(t *testing.T) {
	// CT1-1: a raw call from a confined child distinguishes ENOSYS from EPERM
	// even on a libc that has cached the older clone entry point.
	t.Run("raw", func(t *testing.T) {
		if !requireLaunchFor(t, "S-6 clone3") {
			return
		}
		s := spec("sb2-clone3")
		s.tier = tierF
		raw, err := Run(t.Context(), s)
		if err != nil || raw.ExitCode != 0 || string(raw.Stdout) != "clone3: ENOSYS\n" {
			t.Fatalf("S-6 clone3: raw result %+v %v", raw, err)
		}
	})
	// CT1-2: glibc (2.34 or later tries clone3 first) falls back to clone under
	// tinymist's exact filter. The fixture holds its threads on a barrier while
	// it counts them, so the count is exact and owes nothing to scheduling.
	t.Run("glibc", func(t *testing.T) {
		if !requireLaunchFor(t, "S-6 clone3") {
			return
		}
		version := cloneGlibcVersion(t)
		var major, minor int
		if _, err := fmt.Sscanf(version, "glibc %d.%d", &major, &minor); err != nil {
			t.Fatalf("S-6 clone3: glibc version %q: %v", version, err)
		}
		if major < 2 || major == 2 && minor < 34 {
			t.Fatalf("S-6 clone3: %s never calls clone3 (glibc 2.34 or later does): the fallback is not exercised", version)
		}
		prog, ok := lookupProgram(Tinymist)
		if !ok {
			t.Fatal("S-6 clone3: no tinymist descriptor")
		}
		s := Spec{
			Path: probeFixture(t.Context(), t, "threads"), Args: []string{strconv.Itoa(cloneThreads)},
			Dir: t.TempDir(), Env: []string{}, ReadPaths: []string{},
		}
		if err := validateLaunch(t.Context(), &s); err != nil {
			t.Fatalf("S-6 clone3: glibc fixture: %v", err)
		}
		out, err := run(t.Context(), s, launchPlan{prog: prog, tier: tierF}, newDirectoryMount)
		want := fmt.Sprintf("threads=%d\n", cloneThreads+1)
		if err != nil || out.ExitCode != 0 || string(out.Stdout) != want {
			t.Fatalf("S-6 clone3: glibc fixture %+v %v, want stdout %q", out, err, want)
		}
		t.Logf("S-6 clone3: %s; %d threads held under the filter", version, cloneThreads+1)
	})
	// CT1-3: the real glibc sidecar, counted while held at its initialize
	// answer: its reader and writer threads exist until stdin ends.
	t.Run(Tinymist, func(t *testing.T) {
		if !requireLaunchFor(t, "S-6 clone3") {
			return
		}
		requireEmbedded(t)
		binary, err := (&Store{Dir: sharedCache}).Resolve(Tinymist)
		if err != nil {
			t.Fatalf("S-6 clone3: resolve: %v", err)
		}
		dir := t.TempDir()
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		var cmd *exec.Cmd
		pid := make(chan int, 1)
		sandboxed := Spec{Path: binary, Dir: dir, Args: []string{"lsp"}, tier: tierF, ReadPaths: []string{}}
		sandboxed.rewriteLauncher = func(c *exec.Cmd) { cmd = c }
		sandboxed.afterReport = func() { pid <- cmd.Process.Pid }
		var held cloneHeld
		got := cloneLSPInitialize(ctx, t, binary, dir, &sandboxed, func() {
			select {
			case p := <-pid:
				held = observeHeld(p)
			default:
				t.Fatal("S-6 clone3: tinymist answered before its verified report")
			}
		})
		baseline := cloneLSPInitialize(ctx, t, binary, dir, nil, nil)
		equal := bytes.Equal(got, baseline)
		if held.exe != binary || held.threads <= 1 || held.libc == "" || !equal {
			t.Fatalf("S-6 clone3: tinymist held at its initialize answer: exe=%q threads=%d libc=%q results equal=%t",
				held.exe, held.threads, held.libc, equal)
		}
		t.Logf("S-6 clone3: %s; loaded libc: %s; threads=%d", cloneGlibcVersion(t), held.libc, held.threads)
	})
	// CT1-4: typst is static musl, whose threads never call clone3; under the
	// filter it still produces the unconfined result.
	t.Run(Typst, func(t *testing.T) {
		if !requireLaunchFor(t, "S-6 clone3") {
			return
		}
		requireEmbedded(t)
		binary, err := (&Store{Dir: sharedCache}).Resolve(Typst)
		if err != nil {
			t.Fatalf("S-6 clone3: resolve: %v", err)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "main.typ"), bytes.Repeat([]byte("Hello world.\n\n"), 3000), 0o600); err != nil {
			t.Fatalf("S-6 clone3: input: %v", err)
		}
		watch := t.TempDir()
		pdf := filepath.Join(watch, "out.pdf")
		args := []string{"compile", "--creation-timestamp", "0", "main.typ", pdf}
		sandboxed := Spec{
			Path: binary, Dir: dir, Args: args, tier: tierF, ReadPaths: []string{},
			WatchDir: watch, WriteFiles: []string{"out.pdf"}, MaxDirBytes: 32 << 20,
		}
		out, err := Run(t.Context(), sandboxed)
		if err != nil || out.ExitCode != 0 {
			t.Fatalf("S-6 clone3: compile: %+v %v", out, err)
		}
		got, err := os.ReadFile(pdf) // #nosec G304 -- the test's own output.
		if err != nil {
			t.Fatalf("S-6 clone3: PDF: %v", err)
		}
		plain := exec.CommandContext(t.Context(), binary, args...)
		plain.Dir = dir
		plain.Env = []string{}
		if data, err := plain.CombinedOutput(); err != nil {
			t.Fatalf("S-6 clone3: unrestricted compile: %s %v", data, err)
		}
		baseline, err := os.ReadFile(pdf) // #nosec G304 -- the test's own output.
		if err != nil {
			t.Fatalf("S-6 clone3: baseline PDF: %v", err)
		}
		if !bytes.Equal(got, baseline) {
			t.Fatal("S-6 clone3: typst results differ under the filter")
		}
	})
}

// cloneHeld is what /proc shows of a process held alive by the test.
type cloneHeld struct {
	exe     string
	threads int
	libc    string
}

// observeHeld reads /proc/<pid> once, synchronously: the caller guarantees the
// process and the threads it counts are alive for the whole read.
func observeHeld(pid int) cloneHeld {
	var h cloneHeld
	h.exe, _ = os.Readlink(fmt.Sprintf("/proc/%d/exe", pid))
	status, _ := os.ReadFile(fmt.Sprintf("/proc/%d/status", pid))
	for line := range strings.SplitSeq(string(status), "\n") {
		if v, ok := strings.CutPrefix(line, "Threads:"); ok {
			h.threads, _ = strconv.Atoi(strings.TrimSpace(v))
		}
	}
	maps, _ := os.ReadFile(fmt.Sprintf("/proc/%d/maps", pid))
	for line := range strings.SplitSeq(string(maps), "\n") {
		if strings.Contains(line, "libc.so") {
			h.libc = line
		}
	}
	return h
}

// cloneGlibcVersion is the host's glibc version, as `glibc X.Y`.
func cloneGlibcVersion(t *testing.T) string {
	t.Helper()
	path := probeFixture(t.Context(), t, "glibc-version")
	data, err := os.ReadFile(path) // #nosec G304 -- a test fixture built with getconf.
	if err != nil {
		t.Fatalf("S-6 clone3: glibc version: %v", err)
	}
	return strings.TrimSpace(string(data))
}

// cloneLSPInitialize compares actual capabilities. hold, when set, runs once
// the initialize answer is validated and before anything else is written: the
// server is alive and its input still open, so whatever hold observes exists.
func cloneLSPInitialize(ctx context.Context, t *testing.T, binary, dir string, specification *Spec, hold func()) []byte {
	t.Helper()
	in, out, done := startLSP(ctx, binary, dir, specification)
	defer func() { _ = in.Close() }()
	defer func() { _ = out.Close() }()
	writeFrame := func(body string) {
		t.Helper()
		if err := writeLSP(ctx, in, []byte(body)); err != nil {
			t.Fatalf("S-6 clone3: LSP write: %v", err)
		}
	}
	writeFrame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"processId":null,"rootUri":null,"capabilities":{}}}`)
	r := bufio.NewReader(out)
	result := make(chan []byte, 1)
	go func() {
		for {
			b, err := readLSP(r)
			if err != nil {
				result <- nil
				return
			}
			if bytes.Contains(b, []byte(`"id":1`)) {
				result <- b
				return
			}
		}
	}()
	var response []byte
	select {
	case response = <-result:
	case <-ctx.Done():
		t.Fatal("S-6 clone3: initialize deadline")
	}
	if !bytes.Contains(response, []byte(`"capabilities"`)) {
		t.Fatalf("S-6 clone3: bad initialize %q", response)
	}
	if hold != nil {
		hold()
	}
	// Consume the shutdown response while preserving backpressure on neither
	// stream; exit is queued after shutdown on the same ordered input.
	drained := make(chan struct{})
	go func() { _, _ = io.Copy(io.Discard, r); close(drained) }()
	writeFrame(`{"jsonrpc":"2.0","method":"initialized","params":{}}`)
	writeFrame(`{"jsonrpc":"2.0","id":99,"method":"shutdown","params":null}`)
	writeFrame(`{"jsonrpc":"2.0","method":"exit","params":null}`)
	_ = in.Close()
	select {
	case e := <-done:
		if e != nil {
			t.Fatalf("S-6 clone3: LSP exit: %v", e)
		}
	case <-ctx.Done():
		t.Fatal("S-6 clone3: LSP exit deadline")
	}
	select {
	case <-drained:
	case <-ctx.Done():
		t.Fatal("S-6 clone3: output drain deadline")
	}
	var value any
	if err := json.Unmarshal(response, &value); err != nil {
		t.Fatalf("S-6 clone3: initialize JSON: %v", err)
	}
	if response, ok := value.(map[string]any); ok {
		sortLSPCommands(response["result"])
	}
	canonical, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("S-6 clone3: canonical JSON: %v", err)
	}
	return canonical
}

// cloneThreeHelper makes the raw call, in a child: libc would translate
// clone3 into the old clone call and hide the filter's answer.
func cloneThreeHelper() int {
	var args [11]uint64
	_, _, errno := unix.Syscall(unix.SYS_CLONE3, uintptr(unsafe.Pointer(&args[0])), uintptr(len(args)*8), 0)
	fmt.Println("clone3:", unix.ErrnoName(errno))
	if errno != unix.ENOSYS {
		return 3
	}
	return 0
}

// Only command ordering is unspecified; preserve every capability and command.
func sortLSPCommands(result any) {
	r, _ := result.(map[string]any)
	capabilities, _ := r["capabilities"].(map[string]any)
	provider, _ := capabilities["executeCommandProvider"].(map[string]any)
	commands, _ := provider["commands"].([]any)
	slices.SortFunc(commands, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
}
