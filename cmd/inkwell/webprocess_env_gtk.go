//go:build linux && !server && !gtk3

package main

import (
	"errors"
	"fmt"

	"github.com/ebitengine/purego"
)

// skipPluginScan keeps the first preview page from waiting for a scan of GStreamer's plugins. To create the document
// of an SVG image, WebKitGTK 2.52 asks GStreamer which media types it can play, on the page's main thread, and
// GStreamer scans every installed plugin if it finds no registry. The page answers nothing meanwhile, not even a close.
// Inkwell plays no media.
//
// The variable goes through the C library, before GTK starts: WebKitGTK hands that environment to its processes. Go
// copied its own at start-up, so the programs it starts, such as a browser opened from a link, keep their plugins;
// os.Setenv would pass the variable on to them. It overwrites a value already set: GStreamer reads only "yes".
func skipPluginScan() error {
	address, err := purego.Dlsym(purego.RTLD_DEFAULT, "setenv")
	if err != nil {
		return fmt.Errorf("resolving setenv: %w", err)
	}
	var setenv func(name, value string, overwrite int32) int32
	purego.RegisterFunc(&setenv, address)
	if setenv("GST_REGISTRY_DISABLE", "yes", 1) != 0 {
		return errors.New("setenv GST_REGISTRY_DISABLE failed")
	}
	return nil
}
