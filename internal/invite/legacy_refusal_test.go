package invite_test

import (
	"context"
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
)

// PQ1d2c2b « classical removed » (docs/plans/2026-12-07-pq1d2c-switch.md), row L4/L5: the joiner talks to lobby 2.0.0
// only. A host that serves no 2.0.0 is an old host: ErrHostNeedsUpdate, once, with nothing offered on 1.0.0.

// legibleEntry is four words of the list that nobody's screen shows: an entry that reads, for the tests that never reach
// the comparison.
const legibleEntry = "abandon ability able about"

// spy records what a joiner offers. Its host serves no version at all, as an old one does.
type spy struct{ offered [][]transport.LobbyVersion }

func (s *spy) CallLobby(_ context.Context, _ transport.PeerID, versions []transport.LobbyVersion, _ transport.LobbyGate, _ func(transport.LobbyVersion, transport.LobbyStream) error) error {
	s.offered = append(s.offered, versions)
	return transport.ErrLobbyVersion
}

func spyJoiner(t testing.TB, s *spy) invite.Joiner {
	t.Helper()
	dev := testDevice(t)
	return invite.Joiner{Caller: s, KeyOf: keyOf, Name: "n", Self: dev.Public(), Key: dev.MLDSAPublicKey()}
}

// With no ticket (Hello, Ask) the joiner offers 2.0.0 and nothing else, so a host that serves only 1.0.0 is never
// reached, and the error is the update one, never a transport failure (which the joiner retries).
func TestJoinerOffersLobbyV2Only(t *testing.T) {
	for name, call := range map[string]func(invite.Joiner) error{
		"hello": func(j invite.Joiner) error { _, err := j.Hello(t.Context(), testHost); return err },
		// An Ask names its host by a peer that holds a key: it compares the host's words with the entry.
		"ask": func(j invite.Joiner) error {
			_, err := j.Ask(t.Context(), peerOf(testDevice(t)), legibleEntry)
			return err
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := &spy{}
			err := call(spyJoiner(t, s))
			if len(s.offered) != 1 || len(s.offered[0]) != 1 || s.offered[0][0] != transport.LobbyV2 {
				t.Errorf("offered %v, want one request offering 2.0.0 only", s.offered)
			}
			if !errors.Is(err, invite.ErrHostNeedsUpdate) || errors.Is(err, invite.ErrNoAnswer) {
				t.Errorf("err = %v, want ErrHostNeedsUpdate and not ErrNoAnswer", err)
			}
		})
	}
}
