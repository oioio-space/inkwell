//go:build !netsimfault

package app

// netsimDropAttest reports whether the netsim fault hook discards the attestation that just arrived. Release
// builds carry no hook: it is always false (see netsimfault_on.go).
func netsimDropAttest() bool { return false }
