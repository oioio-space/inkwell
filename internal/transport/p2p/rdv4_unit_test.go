//go:build rdv4unit

package p2p

import (
	"context"
	"crypto/rand"
	"errors"
	"net"
	"strconv"
	"strings"
	"testing"

	"github.com/libp2p/go-libp2p/core/crypto"
	"github.com/libp2p/go-libp2p/core/peer"
	"github.com/libp2p/go-libp2p/p2p/net/swarm"
	ma "github.com/multiformats/go-multiaddr"
	"github.com/oioio-space/inkwell/internal/transport"
)

// RDV4-3: boundAddr admits only printable ASCII without a blank, 1 to 255 bytes, always quoted; anything else
// becomes a placeholder that names only the length (plan docs/plans/2026-12-23-rdv4-ticket-address-and-known-reasons.md).
func TestRDV4_3BoundAddr(t *testing.T) {
	everyPrintable := ""
	for b := byte('!'); b <= '~'; b++ {
		if b != '"' && b != '\\' { // their quoted forms are pinned by « quote stays byte »
			everyPrintable += string(b)
		}
	}
	for name, c := range map[string]struct{ in, want string }{
		"canonical":        {"/ip4/1.0.0.9/udp/8000/quic-v1", `"/ip4/1.0.0.9/udp/8000/quic-v1"`},
		"every printable":  {everyPrintable, `"` + everyPrintable + `"`},
		"255 bytes":        {strings.Repeat("a", 255), `"` + strings.Repeat("a", 255) + `"`},
		"blank":            {"/ip4/1.0.0.9 /tcp/1", "(a value of 19 bytes)"},
		"line break":       {"/ip4\n/tcp", "(a value of 9 bytes)"},
		"carriage return":  {"/ip4\r/tcp", "(a value of 9 bytes)"},
		"terminal escape":  {"\x1b[31m", "(a value of 5 bytes)"},
		"delete byte":      {"/ip4\x7f", "(a value of 5 bytes)"},
		"high byte":        {"/ip4/caf\xc3\xa9", "(a value of 10 bytes)"},
		"empty":            {"", "(a value of 0 bytes)"},
		"256 bytes":        {strings.Repeat("a", 256), "(a value of 256 bytes)"},
		"quote stays byte": {`/dns4/"x"/tcp/1`, `"/dns4/\"x\"/tcp/1"`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := boundAddr(c.in); got != c.want {
				t.Errorf("boundAddr(%q) = %q, want %q", c.in, got, c.want)
			}
		})
	}
}

// rdv4TimeoutErr is a net.Error whose Timeout is true; its text carries a marker that must never be told.
type rdv4TimeoutErr struct{}

func (rdv4TimeoutErr) Error() string   { return "RDV4-CAUSE-MARKER timeout text" }
func (rdv4TimeoutErr) Timeout() bool   { return true }
func (rdv4TimeoutErr) Temporary() bool { return false }

// RDV4-6: boundDial walks a swarm.DialError — each dialed address through boundAddr, each cause through its class,
// the skipped count as a number of its own — and falls back to the top cause's class when no per-address error was
// recorded or the cause is not a DialError at all.
func TestRDV4_6BoundDial(t *testing.T) {
	hostile := ma.StringCast("/ip4/1.0.0.9/udp/1/sni/x\nRDV4-FORGED")
	clean := ma.StringCast("/ip4/1.0.0.9/udp/8000/quic-v1")
	for name, c := range map[string]struct {
		cause error
		want  string
	}{
		"addresses, classes and the skipped count": {
			&swarm.DialError{DialErrors: []swarm.TransportError{
				{Address: hostile, Cause: swarm.ErrNoTransport},
				{Address: clean, Cause: rdv4TimeoutErr{}},
			}, Skipped: 2},
			"(a value of " + strconv.Itoa(len(hostile.String())) + " bytes) no transport, " +
				`"/ip4/1.0.0.9/udp/8000/quic-v1" timeout, and 2 more`,
		},
		"no per-address error": {
			&swarm.DialError{Cause: context.Canceled},
			"context canceled",
		},
		"not a dial error": {
			errors.New("RDV4-CAUSE-MARKER free text"),
			"failed",
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := boundDial{c.cause}.Error()
			if got != c.want {
				t.Errorf("boundDial = %q, want %q", got, c.want)
			}
			if !errors.Is(boundDial{c.cause}, c.cause) {
				t.Error("the typed chain left the bound")
			}
		})
	}
}

// RDV4-7: dialClass tells a dial cause only as a class from the closed list, taken from the error's type; a foreign
// error is « failed », never its own text.
func TestRDV4_7DialClass(t *testing.T) {
	var netErr net.Error = rdv4TimeoutErr{}
	for name, c := range map[string]struct {
		err  error
		want string
	}{
		"canceled":     {context.Canceled, "context canceled"},
		"deadline":     {context.DeadlineExceeded, "context deadline exceeded"},
		"net timeout":  {netErr, "timeout"},
		"no transport": {swarm.ErrNoTransport, "no transport"},
		"foreign":      {errors.New("RDV4-CAUSE-MARKER free text"), "failed"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := dialClass(c.err); got != c.want {
				t.Errorf("dialClass = %q, want %q", got, c.want)
			}
		})
	}
}

// RDV4-8: a string that is not a canonical peer id — parseID requires the decoded id's own form — is bounded like
// any other ticket value before it is quoted in Connect's error.
func TestRDV4_8PeerIDIsBounded(t *testing.T) {
	// A non-canonical but decodable form of a real id: peer.Decode accepts the CID encodings, whose canonical
	// String() differs, so printing the raw input would print the ticket's choice of encoding.
	_, pub, err := crypto.GenerateEd25519Key(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id, err := peer.IDFromPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	nonCanonical := peer.ToCid(id).String()
	if got, err := peer.Decode(nonCanonical); err != nil || got != id {
		t.Fatalf("peer.Decode(%q) = %v, %v; want the id back", nonCanonical, got, err)
	}
	var n Node
	for name, c := range map[string]struct{ id, want string }{
		"hostile bytes": {
			"\x00\x01r\x00\x0c\nFORGED LINE",
			"p2p: connect: (a value of 17 bytes) is not a peer id",
		},
		"non-canonical": {
			nonCanonical,
			"p2p: connect: " + `"` + nonCanonical + `"` + " is not a peer id",
		},
	} {
		t.Run(name, func(t *testing.T) {
			err := n.Connect(t.Context(), transport.PeerID(c.id), nil)
			if err == nil || err.Error() != c.want {
				t.Errorf("Connect(%q) = %v, want %q", c.id, err, c.want)
			}
		})
	}
}
