//go:build !linux || server || gtk3

package main

// skipPluginScan does nothing: this build has no WebKitGTK 6.0 window to spare a plugin scan.
func skipPluginScan() error { return nil }
