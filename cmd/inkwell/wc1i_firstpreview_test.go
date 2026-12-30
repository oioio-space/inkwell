//go:build linux && !server && !gtk3 && wc1native

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/unix"
)

// gstLine is one line of GStreamer's own log: the pid (inside the web process's sandbox), then the message. Between
// them, the thread is an address in GStreamer 1.24 and a decimal number in 1.28.
var gstLine = regexp.MustCompile(`(?m)^\d+:\d\d:\d\d\.\d+ +(\d+) +(?:0x)?[0-9a-f]+ +[A-Z]+ +GST_\w+ +\S+: ?(.*)$`)

const (
	gstStarting = "Initializing GStreamer Core Library"
	gstStarted  = "initialized GStreamer successfully"
	gstSkipped  = "registry update disabled by environment"
	gstScanning = "Validating plugins from registry cache"
)

// watchGStreamer makes the apps this subtest starts log GStreamer's initialisation and its registry, and clears what
// the machine could have set: the setting under test must come from the app.
func watchGStreamer(t *testing.T) {
	t.Helper()
	for _, name := range []string{
		"GST_REGISTRY_DISABLE", "GST_REGISTRY_UPDATE", "GST_REGISTRY_FORK", "GST_REGISTRY", "GST_REGISTRY_1_0",
		"GST_PLUGIN_PATH", "GST_PLUGIN_PATH_1_0", "GST_PLUGIN_SYSTEM_PATH", "GST_PLUGIN_SYSTEM_PATH_1_0",
		"GST_PLUGIN_SCANNER", "GST_PLUGIN_SCANNER_1_0", "GST_DEBUG_FILE",
	} {
		t.Setenv(name, "") // restores the variable at the end of the subtest
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("GST_DEBUG", "GST_INIT:4,GST_REGISTRY:4")
	t.Setenv("GST_DEBUG_NO_COLOR", "1")
}

// gstLog returns the pids that logged a GStreamer line so far, in order, and the messages.
func (p *nativeProcess) gstLog(t *testing.T) (pids, messages []string) {
	t.Helper()
	log, err := os.ReadFile(p.log)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range gstLine.FindAllSubmatch(log, -1) {
		if pid := string(m[1]); !slices.Contains(pids, pid) {
			pids = append(pids, pid)
		}
		messages = append(messages, string(m[2]))
	}
	return pids, messages
}

// pageOr waits for the page's event, or for a GStreamer line that holds one of lines. The event alone ends the wait on
// an engine that does not start GStreamer; a line ends it where a scan blocks the page, which then sends nothing.
// Between two reads it asks the app for its native state: each answer is a turn of the GTK loop, never a pause.
func (p *nativeProcess) pageOr(t *testing.T, event string, lines ...string) {
	t.Helper()
	for p.seen[event] == 0 {
		_, messages := p.gstLog(t)
		if slices.ContainsFunc(lines, func(line string) bool { return holds(messages, line) }) {
			return
		}
		if walkWindow(t).remaining() <= 0 {
			t.Fatalf("the page never sent %s; GStreamer logged %q", event, messages)
		}
		p.nativeState(t)
	}
}

// registryAlone fails if GStreamer scanned plugins, ran in a second process (gst-plugin-scanner) or wrote the registry
// every GStreamer program shares. It reports whether GStreamer finished its initialisation.
func (p *nativeProcess) registryAlone(t *testing.T, when string) (started bool) {
	t.Helper()
	pids, messages := p.gstLog(t)
	started = holds(messages, gstStarted)
	if holds(messages, gstScanning) || started && !holds(messages, gstSkipped) {
		t.Errorf("%s: GStreamer scanned its plugins: %q", when, messages)
	}
	if len(pids) > 1 {
		t.Errorf("%s: GStreamer ran in processes %v, want at most the web process", when, pids)
	}
	if made, _ := filepath.Glob(filepath.Join(p.root, "cache", "gstreamer-1.0", "*")); len(made) != 0 {
		t.Errorf("%s: the app wrote the registry every GStreamer program shares: %v", when, made)
	}
	return started
}

func holds(messages []string, want string) bool {
	return slices.ContainsFunc(messages, func(m string) bool { return strings.Contains(m, want) })
}

// TestWC1NativeFirstPreview (block WC1i): on a first launch, with an empty cache, showing the first preview page scans
// no GStreamer plugin, so the page is never blocked by a scan while a close waits for it (W-4).
func TestWC1NativeFirstPreview(t *testing.T) {
	proof := proofFile(t)
	// WC1I-1: the witness of the first page is its image's own load event. WebKitGTK 2.52 starts GStreamer for an SVG
	// image, 2.54 does not. The page then asks for a media type, which starts GStreamer on both: that proves the log is
	// read, and that the engine still honours a variable GStreamer does not document.
	t.Run("NoPluginScan", func(t *testing.T) {
		watchGStreamer(t)
		root := nativeFixture(t)
		makeNativeProject(t, root, nativeProjection)
		p := nativeProcessStart(t, root, "save", "", "", proof)
		p.ready(t)
		p.pageOr(t, "preview-shown")
		p.registryAlone(t, "the first preview")
		p.send(t, "media")
		p.until(t, "media")
		if !p.registryAlone(t, "a media question") {
			t.Error("GStreamer logged no initialisation after a media question: its log is not read")
		}
	})
	// WC1I-2: a plugin scanner that never answers cannot hold a close. The signal follows the start of GStreamer, where
	// a scan would block the page, or the first page shown if the engine does not start GStreamer for it. Both can come
	// before page-ready: once a scan starts, the case waits for the page no more.
	t.Run("HungScannerSIGTERM", func(t *testing.T) {
		const text = "Written just before the signal"
		watchGStreamer(t)
		root := nativeFixture(t)
		makeNativeProject(t, root, nativeProjection)
		scanner := filepath.Join(root, "gst-plugin-scanner")
		build := exec.Command("go", "build", "-o", scanner, "./testdata/hungscanner")
		build.Env = append(os.Environ(), "CGO_ENABLED=0")
		if out, err := build.CombinedOutput(); err != nil {
			t.Fatalf("building the hung scanner: %v\n%s", err, out)
		}
		t.Setenv("GST_PLUGIN_SCANNER", scanner)
		p := nativeProcessStart(t, root, "save", "", "", proof)
		p.until(t, "gtk-ready")
		p.pageOr(t, "page-ready", gstScanning)
		p.send(t, "write", text)
		p.pageOr(t, "write", gstScanning)
		p.pageOr(t, "preview-shown", gstStarting)
		if err := p.cmd.Process.Signal(unix.SIGTERM); err != nil {
			t.Fatal(err)
		}
		if e := p.until(t, "close-failed close-permit-consumed"); e.Event == "close-failed" {
			t.Fatalf("SIGTERM during the first preview: the close failed: %s", e.Value)
		}
		p.cleanExit(t)
		if got := nativeProcessStart(t, root, "reopen", "", "", proof).ready(t); got.Text != text {
			t.Fatalf("recovered %q, expected %q", got.Text, text)
		}
	})
}
