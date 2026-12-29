package p2p_test

import (
	"context"
	"errors"
	"testing"

	"github.com/libp2p/go-libp2p/core/network"

	"github.com/oioio-space/inkwell/internal/transport"
	wire "github.com/oioio-space/inkwell/protocol"
)

// remoteResetCode is the code of the reset the remote answered err with, -1 for any other end.
func remoteResetCode(err error) int {
	if se, ok := errors.AsType[*network.StreamError](err); ok && se.Remote {
		return int(se.ErrorCode)
	}
	return -1
}

// TestLobbyStreamBound (spec §16.1, row « flux par pair et par sens », salon 4; protocol.LobbyStreams; §16: « un test
// par ligne vérifie la borne, la borne + 1 et la reprise »): a peer holds LobbyStreams lobby exchanges at once with the
// node, which serves them all; one more is reset by the node's resource manager with StreamResourceLimitExceeded
// (0x1002) before any answer; once the held exchanges ended, the peer holds LobbyStreams at once again, so every place
// came back. Block LOB1: the node held 2 instead of the 4 the specification promises, which sequential exchanges
// tripped on a loaded runner (TestLobbyRoundTrip, run 51327829327). No clock of its own: the handler reports each
// exchange the node serves; a refused exchange ends by itself; the test inherits askLobby's read deadline, within
// which the held exchanges are released.
func TestLobbyStreamBound(t *testing.T) {
	a, b := lobbyPair(t, nil)
	served := make(chan struct{}, 2*wire.LobbyStreams+1)
	release := [2]chan struct{}{make(chan struct{}), make(chan struct{})} // one per round: a closed one holds nothing
	a.HandleLobbyV2(lobbyAnswer(func(ctx context.Context, _ transport.PeerID, req []byte) ([]byte, bool) {
		served <- struct{}{}
		select {
		case <-release[req[0]]: // the request names its round
		case <-ctx.Done():
		}
		return append([]byte("re:"), req...), true
	}))
	if err := connect(t, b, a); err != nil {
		t.Fatal(err)
	}
	type result struct {
		got []byte
		err error
	}
	ask := func(round, i int) chan result {
		c := make(chan result, 1)
		go func() {
			got, err := askLobby(t.Context(), b, a, []byte{byte(round), byte('0' + i)})
			c <- result{got, err}
		}()
		return c
	}
	refused := func(r result) bool {
		return remoteResetCode(r.err) == int(network.StreamResourceLimitExceeded) && len(r.got) == 0
	}
	// hold starts exchanges until LobbyStreams are served at once. In the first round none may end first; while the
	// places of the first round come back, an exchange may still be refused with the code and is asked again (a lost
	// place fails the test: at the read deadline of an exchange held in this round or, all of them lost, at go test's
	// timeout).
	hold := func(round int) []chan result {
		t.Helper()
		var held []chan result
		for len(held) < wire.LobbyStreams {
			c := ask(round, len(held))
			select {
			case <-served:
				held = append(held, c)
			case r := <-c:
				if round > 0 && refused(r) {
					continue
				}
				t.Fatalf("LOB1 bound, round %d: lobby exchange %d of one peer ended before being served (%d bytes, %v); want %d served at once", round, len(held)+1, len(r.got), r.err, wire.LobbyStreams)
			}
		}
		return held
	}
	answered := func(round int, held []chan result) {
		t.Helper()
		close(release[round])
		for i, c := range held {
			if r := <-c; r.err != nil || string(r.got) != "re:"+string([]byte{byte(round), byte('0' + i)}) {
				t.Errorf("LOB1 bound, round %d: held exchange %d = %q, %v; want its request back", round, i, r.got, r.err)
			}
		}
	}
	held := hold(0)
	// One more: reset by the resource manager, with the code, before any answer; never served.
	select {
	case r := <-ask(0, wire.LobbyStreams):
		if !refused(r) {
			t.Errorf("LOB1 bound: lobby exchange %d of one peer = %d bytes, %v (code %#x); want a remote reset with StreamResourceLimitExceeded", wire.LobbyStreams+1, len(r.got), r.err, remoteResetCode(r.err))
		}
	case <-served:
		t.Fatalf("LOB1 bound: the node serves lobby exchange %d of one peer, want at most %d", wire.LobbyStreams+1, wire.LobbyStreams)
	}
	// The places come back: the held exchanges end, and the peer holds LobbyStreams at once again.
	answered(0, held)
	answered(1, hold(1))
}
