//go:build netsimfault

package app

import "os"

// netsimDropAttest reports whether the netsim fault hook discards the attestation that just arrived (block NI2a,
// docs/plans/2026-12-08-ni2a-attest-repair.md « Netsim criterion »). It reads INKWELL_NETSIM_FAULT_FILE: while the
// file exists, the next attestation is discarded and the file is removed, once. The netsim scenario 6 creates the file
// just before its paste, so the attestation that covers the paste is the one lost: the loss the repair must undo.
// Built only with -tags netsimfault, by the gate of NI2a; never in a release.
func netsimDropAttest() bool {
	path := os.Getenv("INKWELL_NETSIM_FAULT_FILE")
	return path != "" && os.Remove(path) == nil
}
