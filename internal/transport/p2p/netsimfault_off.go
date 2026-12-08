//go:build !netsimfault

package p2p

// netsimResyncOnFrame reports whether the netsim fault hook restarts the session to the peer whose sync frame was
// just read. Release builds carry no hook: it is always false (see netsimfault_on.go).
func netsimResyncOnFrame() bool { return false }
