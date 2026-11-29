package main

import (
	"context"
	"strings"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/oioio-space/inkwell/internal/i18n"
)

type closeView struct {
	attempt uint32
	failure closeFrame
	all     bool
}

func watchWailsCloseDialog(ctx context.Context, app *application.App, window *application.WebviewWindow, closer *closeCoordinator) {
	go closer.watchView(ctx, window.ID(), func(view closeView) {
		if view.failure.Kind == "" {
			return
		}
		dialog := app.Dialog.Question().SetTitle(nativeText("native.close.title")).SetMessage(view.message()).AttachToWindow(window)
		dialog.AddButton(retryLabel()).SetAsDefault().OnClick(func() { closer.retry(view.attempt) })
		dialog.AddButton(forceLabel()).OnClick(func() { closer.force(view.attempt) })
		dialog.AddButton(nativeText("native.close.cancel")).SetAsCancel().OnClick(func() { closer.dismiss(view.attempt) })
		dialog.Show()
	})
}

func (c *closeCoordinator) watchView(ctx context.Context, window uint, render func(closeView)) {
	var previous closeView
	for {
		c.mu.Lock()
		changed := c.changed
		var view closeView
		if a := c.current; a != nil && !a.approved && a.cuts[window] != nil {
			view = closeView{attempt: a.id, failure: a.failure, all: a.window == 0}
		}
		c.mu.Unlock()
		if view.attempt != previous.attempt || view.failure.Kind != previous.failure.Kind {
			render(view)
			previous = view
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return
		}
	}
}

// message is the body of the close window, in the process's language (rule L-10); the file names, which may come
// from other people, are isolated like every value of a message.
func (v closeView) message() string {
	lines := []string{nativeText("native.close.unverified")}
	if names := v.failure.Files; len(names) > 0 {
		dir := processLanguage().State().Dir
		isolated := make([]string, len(names))
		for i, n := range names {
			isolated[i] = i18n.Isolate(n, dir)
		}
		lines = []string{nativeText("native.close.filesHeading"), strings.Join(isolated, ", ")}
	}
	if v.failure.Reason == "disk-full" {
		lines = append(lines, nativeText("native.close.diskFull"))
	}
	lines = append(lines, nativeText("native.close.reopen"))
	if v.failure.Reason == "crashed" {
		lines = append(lines, nativeText("native.close.lost"))
	} else {
		lines = append(lines, nativeText("native.close.copy"))
	}
	if v.all {
		lines = append(lines, nativeText("native.close.closesAll"))
	}
	return strings.Join(lines, "\n\n")
}
