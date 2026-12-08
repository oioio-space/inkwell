//go:build netsimfault

package app

import (
	"os"
	"strings"
)

// netsimDropAttest reports whether the netsim fault hook discards the attestation that just arrived (block NI2a,
// docs/plans/2026-12-08-ni2a-attest-repair.md « Netsim criterion »). It reads INKWELL_NETSIM_FAULT_FILE: while the
// file holds the kind drop-first-attest, the next attestation is discarded and the file is removed, once; a file of
// another kind (NI2b's resync-on-frame) is left alone. The netsim scenario 6 creates the file
// just before its paste, so the attestation that covers the paste is the one lost: the loss the repair must undo.
// Built only with -tags netsimfault, by the gate of NI2a; never in a release.
func netsimDropAttest() bool {
	path := os.Getenv("INKWELL_NETSIM_FAULT_FILE")
	if path == "" {
		return false
	}
	kind, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(kind)) != "drop-first-attest" {
		return false
	}
	return os.Remove(path) == nil
}
