//go:build linux && !server && !gtk3

package main

import (
	"errors"
	"log/slog"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

type pinchGTK struct {
	*closeGTK
	controllers func(gtkObject) gtkObject
	setPhase    func(gtkObject, int32)
	zoomType    func() uintptr
	listSize    func(gtkObject) uint32
	listItem    func(gtkObject, uint32) gtkObject
	unref       func(gtkObject)
}

var nativePinchGTK = sync.OnceValues(func() (*pinchGTK, error) {
	base, err := nativeCloseGTK()
	if err != nil {
		return nil, err
	}
	g := &pinchGTK{closeGTK: base}
	return g, bindGTK(gtkLibrary, map[string]any{
		"gtk_widget_observe_controllers":             &g.controllers,
		"gtk_event_controller_set_propagation_phase": &g.setPhase,
		"gtk_gesture_zoom_get_type":                  &g.zoomType,
		"g_list_model_get_n_items":                   &g.listSize,
		"g_list_model_get_item":                      &g.listItem,
		"g_object_unref":                             &g.unref,
	})
})

var errNoPinch = errors.New("the web view has no zoom gesture")

// silencePinch ends the delivery of events to the zoom gesture of the window's web view. Main thread only.
func silencePinch(window gtkObject) error {
	g, err := nativePinchGTK()
	if err != nil {
		return err
	}
	view := g.webview(window)
	if view == nil {
		return errNoPinch
	}
	const none = 0 // GTK_PHASE_NONE
	list := g.controllers(view)
	defer g.unref(list)
	found := false
	for i := range g.listSize(list) {
		c := g.listItem(list, i)
		if g.isA(c, g.zoomType()) != 0 {
			g.setPhase(c, none)
			found = true
		}
		g.unref(c)
	}
	if !found {
		return errNoPinch
	}
	return nil
}

var pinchLogged sync.Once

// refusePinch keeps a touchpad pinch from magnifying the window's page: WebKitGTK does that itself, and no page can
// refuse it. Its gesture is silenced as soon as the page runs, again after a reload, which changes nothing. A hook, not a
// listener: Wails runs it before any listener of the event. Not WindowShow, which on Linux is the end of the page's
// load and may come after the page is already there to be pinched. And once at once: a window's page may have started
// before its hook was there.
func refusePinch(window *application.WebviewWindow) {
	silence := func() {
		application.InvokeAsync(func() {
			native := window.NativeWindow()
			if native == nil {
				return // not made yet, or destroyed
			}
			if err := silencePinch(native); err != nil {
				pinchLogged.Do(func() { slog.Warn("a pinch may magnify the window", "err", err) })
			}
		})
	}
	window.RegisterHook(events.Common.WindowRuntimeReady, func(*application.WindowEvent) { silence() })
	silence()
}
