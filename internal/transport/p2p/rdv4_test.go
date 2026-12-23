//go:build rdv4spec

package p2p_test

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/multiformats/go-multihash"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// rdv4Marker is the hostile byte sequence a forged ticket address carries; it must reach no error text
// (plan docs/plans/2026-12-23-rdv4-ticket-address-and-known-reasons.md, spec §8.4.4's rule applied to the
// ticket address, CWE-117).
const rdv4Marker = "RDV4-FORGED-LOG-LINE"

// rdv4ChainTexts returns every text of err's chain.
func rdv4ChainTexts(err error) []string {
	if err == nil {
		return nil
	}
	out := []string{err.Error()}
	switch u := err.(type) { //nolint:errorlint // walking the chain itself.
	case interface{ Unwrap() error }:
		out = append(out, rdv4ChainTexts(u.Unwrap())...)
	case interface{ Unwrap() []error }:
		for _, e := range u.Unwrap() {
			out = append(out, rdv4ChainTexts(e)...)
		}
	}
	return out
}

// rdv4Placeholder is the length placeholder for a value boundAddr refuses.
func rdv4Placeholder(v string) string {
	return "(a value of " + strconv.Itoa(len(v)) + " bytes)"
}

// rdv4IdentityID is the base58 form of an identity-multihash peer id over n bytes: a valid id of any length the
// ticket chooses.
func rdv4IdentityID(t *testing.T, n int) string {
	t.Helper()
	mh, err := multihash.Sum(bytes.Repeat([]byte{7}, n), multihash.IDENTITY, -1)
	if err != nil {
		t.Fatal(err)
	}
	return peer.ID(mh).String()
}

// RDV4-1: Connect with a hostile ticket address fails with an error whose whole chain carries no byte of the
// address — not the marker, not a line break, not a terminal escape — whether the address fails the parse
// (the exact text is pinned: the library's parse error, which repeats the raw input, never replaces errBadAddr)
// or parses and reaches the dial (dns, sni and ip6zone values are free bytes except « / », so a parsable address
// can carry a line break and an escape; its dialed form gets the length placeholder and the cause its class).
func TestRDV4_1ConnectErrorCarriesNoRawAddress(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSimNet(t)
		a := s.node(t, 1, "1.0.0.1", p2p.Options{})
		b := s.node(t, 2, "1.0.0.2", p2p.Options{})
		parse := map[string]string{
			"line break":      "/ip4/1.0.0.9\n" + rdv4Marker + "/tcp/1",
			"terminal escape": "/ip4/1.0.0.9/tcp/1/\x1b[31m" + rdv4Marker,
			"too long":        "/ip4/1.0.0.9/tcp/1/" + strings.Repeat("a", 300) + rdv4Marker,
		}
		// No t.Run anywhere here: a subtest cannot start inside a synctest bubble.
		for name, addr := range parse {
			err := a.Connect(t.Context(), b.Local(), []string{addr})
			want := "p2p: connect: address " + rdv4Placeholder(addr) + ": not a multiaddr that names the peer"
			if err == nil || err.Error() != want {
				t.Errorf("%s: err = %v, want %q", name, err, want)
			}
			rdv4NoHostileByte(t, name, err)
		}
		// A printable malformed address is quoted, escapes included.
		printable := `/ip4/999.9.9.9/tcp/x`
		err := a.Connect(t.Context(), b.Local(), []string{printable})
		want := "p2p: connect: address " + strconv.Quote(printable) + ": not a multiaddr that names the peer"
		if err == nil || err.Error() != want {
			t.Errorf("printable malformed: err = %v, want %q", err, want)
		}
		// An address naming another peer: the foreign id is the ticket's choice, bounded like any other value —
		// a canonical id is quoted, an identity-multihash id (any length) gets the placeholder.
		other := "/ip4/1.0.0.9/udp/1/quic-v1/p2p/" + string(a.Local())
		err = a.Connect(t.Context(), b.Local(), []string{other})
		want = "p2p: connect: address " + strconv.Quote(other) + ": names peer " +
			strconv.Quote(string(a.Local())) + ", not " + string(b.Local())
		if err == nil || err.Error() != want {
			t.Errorf("names another peer: err = %v, want %q", err, want)
		}
		hugeID := rdv4IdentityID(t, 300)
		huge := "/ip4/1.0.0.9/udp/1/quic-v1/p2p/" + hugeID
		err = a.Connect(t.Context(), b.Local(), []string{huge})
		want = "p2p: connect: address " + rdv4Placeholder(huge) + ": names peer " +
			rdv4Placeholder(hugeID) + ", not " + string(b.Local())
		if err == nil || err.Error() != want {
			t.Errorf("huge identity id: err = %v, want %q", err, want)
		}
		for _, text := range rdv4ChainTexts(err) {
			if strings.Contains(text, hugeID) {
				t.Errorf("huge identity id: an error text carries the id's bytes: %q", text)
			}
		}
		// Hostile addresses that parse: an sni value takes any byte but « / », so they reach the dial. No
		// transport dials them, and the error's text names only the length of the dialed (canonical) form and
		// the class. Only the top text is checked: the typed chain keeps the library's error for the program
		// (spec §8.4.4; a log writes the top text alone, and extracting the chain's own text is the recorded
		// residual). One target per case: the peerstore keeps the addresses of an earlier Connect to a peer.
		dial := map[string]struct {
			target *p2p.Node
			addr   string
		}{
			"parsed line break": {
				s.node(t, 3, "1.0.0.3", p2p.Options{}),
				"/ip4/1.0.0.9/udp/1/sni/x\n" + rdv4Marker + "\x1b[31m",
			},
			"parsed too long": {
				s.node(t, 4, "1.0.0.4", p2p.Options{}),
				"/ip4/1.0.0.9/udp/1/sni/" + strings.Repeat("a", 300),
			},
		}
		for name, c := range dial {
			parsed, merr := ma.NewMultiaddr(c.addr)
			if merr != nil {
				t.Fatalf("%s: the hostile address no longer parses: %v", name, merr)
			}
			err := a.Connect(t.Context(), c.target.Local(), []string{c.addr})
			want := "p2p: connect to " + string(c.target.Local()) + ": " +
				rdv4Placeholder(parsed.String()) + " no transport"
			if err == nil || err.Error() != want {
				t.Errorf("%s: err = %v, want %q", name, err, want)
			}
		}
	})
}

// rdv4NoHostileByte fails when any text of err's chain carries the marker, a line break, a carriage return or an
// escape byte.
func rdv4NoHostileByte(t *testing.T, name string, err error) {
	t.Helper()
	for _, text := range rdv4ChainTexts(err) {
		if strings.Contains(text, rdv4Marker) || strings.ContainsAny(text, "\n\r\x1b") {
			t.Errorf("%s: an error text carries the address's bytes: %q", name, text)
		}
	}
}

// RDV4-2: a dial that fails names the canonical address, quoted, and a class from the closed list — the exact text
// is pinned, so neither the dialer's own text (« failed to dial ») nor the cause's can slip in — the typed chain
// stays intact (errors.As still finds the swarm's error through the bound), and a context that is already over is
// told only as its class, errors.Is intact.
func TestRDV4_2DialErrorIsBoundedButChainIntact(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		s := newSimNet(t)
		a := s.node(t, 1, "1.0.0.1", p2p.Options{})
		b := s.node(t, 2, "1.0.0.2", p2p.Options{})
		to := string(b.Local())
		addr := "/ip4/1.0.0.9/udp/8000/quic-v1"
		err := a.Connect(t.Context(), b.Local(), []string{addr + "/p2p/" + to})
		want := "p2p: connect to " + to + ": " + strconv.Quote(addr) + " timeout"
		if err == nil || err.Error() != want {
			t.Errorf("err = %v, want %q", err, want)
		}
		if _, ok := errors.AsType[*swarm.DialError](err); !ok {
			t.Error("the swarm's typed error left the chain")
		}
		// A context over before the dial: the class, nothing of the context's path.
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		err = a.Connect(ctx, b.Local(), []string{addr + "/p2p/" + to})
		if want := "p2p: connect to " + to + ": context canceled"; err == nil || err.Error() != want {
			t.Errorf("canceled: err = %v, want %q", err, want)
		}
		if !errors.Is(err, context.Canceled) {
			t.Error("canceled: the context's error left the chain")
		}
	})
}
