//go:build linux && !server && !gtk3 && wc1native

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"testing"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	zoomChildMode = "ses1-zoom"
	zoomChildRoot = "SES1_ZOOM_CHILD"
	phaseNone     = int32(0) // GTK_PHASE_NONE: « Events are not delivered » (gtkenums.h)
)

// zoomRow is what the child reports of one window once its page runs: the propagation phase of each GtkGestureZoom of
// its web view.
type zoomRow struct {
	Window string
	Phases []int32
	Err    string
}

func init() { childModes[zoomChildMode] = func() int { return runZoomChild(os.Getenv(zoomChildRoot)) } }

// zoomPhases reads the phases on GTK's thread.
func zoomPhases(window *application.WebviewWindow) ([]int32, error) {
	g, err := nativeWitnessGTK()
	if err != nil {
		return nil, err
	}
	var controllers func(gtkObject) gtkObject
	var phase func(gtkObject) int32
	var zoomType func() uintptr
	if err := bindGTK(gtkLibrary, map[string]any{
		"gtk_widget_observe_controllers":             &controllers,
		"gtk_event_controller_get_propagation_phase": &phase,
		"gtk_gesture_zoom_get_type":                  &zoomType,
	}); err != nil {
		return nil, err
	}
	view := g.webview(window.NativeWindow())
	if view == nil {
		return nil, fmt.Errorf("the window holds no web view")
	}
	list := controllers(view)
	defer g.unref(list)
	var phases []int32
	for i := range g.listSize(list) {
		c := g.listItem(list, i)
		if g.isA(c, zoomType()) != 0 {
			phases = append(phases, phase(c))
		}
		g.unref(c)
	}
	return phases, nil
}

// runZoomChild is the real application on the project of root: it reports its main window, then the public one, and
// runs until its parent kills it.
func runZoomChild(root string) int {
	var out sync.Mutex
	report := func(name string, window *application.WebviewWindow) {
		row := zoomRow{Window: name}
		application.InvokeSync(func() {
			phases, err := zoomPhases(window)
			row.Phases = phases
			if err != nil {
				row.Err = err.Error()
			}
		})
		out.Lock()
		defer out.Unlock()
		_ = json.NewEncoder(os.Stdout).Encode(row)
	}
	// A person can pinch once the page is there: its runtime's first message is when the gesture must be silent.
	onPage := func(window *application.WebviewWindow, do func()) {
		var once sync.Once
		window.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { once.Do(func() { go do() }) })
	}
	d := liveDeps(func(wails *application.App, window *application.WebviewWindow) {
		host := &wailsWindows{app: wails}
		onPage(window, func() {
			report("main", window)
			if err := host.OpenPublic(); err != nil {
				fmt.Fprintln(os.Stderr, err)
				return
			}
			host.mu.Lock()
			public := host.public
			host.mu.Unlock()
			onPage(public, func() { report("public", public) })
		})
	})
	return startup([]string{filepath.Join(root, "docs", "Project", "main.typ")}, d)
}

// SES1 (d): WebKitGTK magnifies the whole page on a touchpad pinch, and no page can refuse it. Inkwell silences that
// gesture in both its windows. No gesture found is a failure: a WebKit that renamed it would magnify again unseen.
func TestWC1NativeZoomGesture(t *testing.T) {
	root := nativeFixture(t)
	makeNativeProject(t, root, nativeProjection)
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), path)
	cmd.Env = append(os.Environ(), childEnv+"="+zoomChildMode, zoomChildRoot+"="+root, "INKWELL_RENDEZVOUS=off")
	for key, suffix := range map[string]string{
		"INKWELL_DOCS": "docs", "INKWELL_HOME": "profile", "XDG_CACHE_HOME": "cache",
		"XDG_DATA_HOME": "data", "XDG_CONFIG_HOME": "config",
	} {
		dir := filepath.Join(root, suffix)
		if err := requireFixtureDir(dir, root); err != nil {
			t.Fatal(err)
		}
		cmd.Env = append(cmd.Env, key+"="+dir)
	}
	log, err := os.Create(filepath.Join(root, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd.Stderr = log
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Kill() // only the child this test started
		_ = cmd.Wait()
	}()
	rows := json.NewDecoder(stdout)
	for _, name := range []string{"main", "public"} {
		var row zoomRow
		if err := rows.Decode(&row); err != nil {
			text, _ := os.ReadFile(log.Name())
			t.Fatalf("SES1-d: the app reported no %s window: %v\n%s", name, err, text[max(0, len(text)-4000):])
		}
		switch {
		case row.Window != name || row.Err != "":
			t.Fatalf("SES1-d: %+v, want the %s window", row, name)
		case len(row.Phases) == 0:
			t.Errorf("SES1-d: the %s window's web view has no GtkGestureZoom to silence", name)
		case slices.ContainsFunc(row.Phases, func(p int32) bool { return p != phaseNone }):
			t.Errorf("SES1-d: the %s window magnifies on a pinch: GtkGestureZoom phases %v, want %d",
				name, row.Phases, phaseNone)
		}
	}
}
