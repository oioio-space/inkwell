package transport

import (
	"errors"
	"io"
	"time"
)

// LobbyVersion is a version of the lobby protocol, by which a device that is not a member yet is let in: 1 is
// /inkwell/lobby/1.0.0 (spec §8.2), 2 is /inkwell/lobby/2.0.0, the lobby of hybrid lists (spec §8.9).
type LobbyVersion uint8

// The lobby versions.
const (
	LobbyV1 LobbyVersion = 1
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

// LobbyReply is the host's side of a lobby stream of version 2, once its request is read: the answer is written in
// pieces, each under the deadline the host sets (spec §8.9.5).
type LobbyReply interface {
	io.Writer
	SetWriteDeadline(t time.Time) error
}

// ErrLobbyVersion says that a host serves none of the lobby versions offered: it runs another version of inkwell
// (spec §8.9.7). It comes at once, from the protocol's negotiation, and is not worth another attempt.
var ErrLobbyVersion = errors.New("transport: the host serves another version of the lobby")
