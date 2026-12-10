package transport

import (
	"errors"
	"io"
	"time"
)

// LobbyVersion is a version of the lobby protocol, by which a device that is not a member yet is let in: 2 is
// /inkwell/lobby/2.0.0 (spec §8.9), the only one.
type LobbyVersion uint8

// The lobby versions.
const (
	LobbyV2 LobbyVersion = 2
)

// LobbyStream is one lobby stream as the device that joins sees it, once its version is chosen: it writes its
// request and reads the answer, each under the deadline it sets. Ending the exchange (closing or resetting the
// stream) is the transport's.
type LobbyStream interface {
	io.Reader
	io.Writer
	SetReadDeadline(t time.Time) error
	SetWriteDeadline(t time.Time) error
}

// LobbyGate is what a caller of a lobby call asks of the connection before anything is opened on it (spec §8.9.6,
// AV-1): the transport calls it with the ML-DSA-65 key the host proved on the connection it is about to use, nil if that
// connection's proof did not verify, before it opens the stream, whose opening writes the first bytes of the protocol
// negotiation. An error ends the call with that error, wrapped, and nothing reaches the host. The key is that of this
// connection and no other: never looked up again by peer, which could name another connection under the same identity.
// A caller that compares nothing (a Hello) passes nil.
type LobbyGate func(provenKey []byte) error

// LobbyReply is the host's side of a lobby stream, once its request is read: the answer is written in
// pieces, each under the deadline the host sets (spec §8.9.5).
type LobbyReply interface {
	io.Writer
	SetWriteDeadline(t time.Time) error
}

// ErrLobbyVersion says that a host serves none of the lobby versions offered: it runs another version of inkwell
// (spec §8.9.7). It comes at once, from the protocol's negotiation, and is not worth another attempt.
var ErrLobbyVersion = errors.New("transport: the host serves another version of the lobby")
