// Command hungscanner stands in for gst-plugin-scanner (block WC1i): it reads what GStreamer asks and never answers,
// so that a web process that starts a plugin scan stays blocked, whatever the machine's speed. It is built static:
// WebKitGTK's sandbox binds this one file, not a shell or libraries of the person's folder.
package main

import (
	"io"
	"os"
)

func main() {
	_, _ = io.Copy(io.Discard, os.Stdin) // ends when the asker goes away
}
