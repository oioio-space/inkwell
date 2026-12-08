//go:build netsimfault

package p2p

import (
	"os"
	"strings"
)

// netsimResyncOnFrame reports whether the netsim fault hook restarts the session to the peer whose sync frame was
// just read (block NI2b, docs/plans/2026-12-08-ni2b-inbound-pause.md « Netsim »). It reads INKWELL_NETSIM_FAULT_FILE:
// while the file holds the kind resync-on-frame, it removes the file and reports true, once; a file of another kind
// is left alone, so that the hooks of one build never consume each other's file. The netsim scenario 6 writes the
// kind just before its paste, so Bob restarts Alice's session while her frames arrive. Built only with
// -tags netsimfault, by the gate of NI2bn; never in a release.
func netsimResyncOnFrame() bool {
	path := os.Getenv("INKWELL_NETSIM_FAULT_FILE")
	if path == "" {
		return false
	}
	kind, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(kind)) != "resync-on-frame" {
		return false
	}
	return os.Remove(path) == nil
}
