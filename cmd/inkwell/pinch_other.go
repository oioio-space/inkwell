//go:build !server && (!linux || gtk3)

package main

import "github.com/wailsapp/wails/v3/pkg/application"

// refusePinch does nothing here: only the pinch of WebKitGTK 6 was examined.
func refusePinch(*application.WebviewWindow) {}
