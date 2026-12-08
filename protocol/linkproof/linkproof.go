// SPDX-License-Identifier: MPL-2.0

// Package linkproof encodes and verifies the hybrid link proof of spec §8.8 (ADR 0049): each end of a TLS 1.3
// connection signs, with the composite ML-DSA-65 + Ed25519 signature of §3.5, its TLS role, the connection's RFC 9266
// tls-exporter channel binding and both TLS identities, so that a relay, a replay, a reflection or another key is
// refused. The package is pure: the transport computes the exporter and carries the bytes.
package linkproof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"slices"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/sig"
)

// Version is the version of the link proof (§8.8.1).
const Version = 1

// ExporterBytes is the length of the RFC 9266 tls-exporter channel binding (the label of RFC 9266 §2, empty
// context).
const ExporterBytes = 32

// domain is the signature domain of the link proof (§20.4).
const domain = "link-proof"

// Errors of Verify. Use [errors.Is] to test them.
var (
	// ErrInvalid marks a proof that is malformed, whose role is not the peer's, or whose signature does not verify for
	// this connection (§8.8.3 rules 1 and 2): a violation, the connection is closed.
	ErrInvalid = errors.New("linkproof: invalid proof")
	// ErrUnexpectedKey marks a proof that verifies under a key other than the one the verifier expects for the peer
	// (§8.8.3 rule 3).
	ErrUnexpectedKey = errors.New("linkproof: the peer proves another key than the one expected")
)

// Role is the TLS role of an end of the connection (§8.8.1).
type Role byte

// The TLS roles.
const (
	// Client is the end that sent the TLS ClientHello.
	Client Role = 1
	// Server is the other end.
	Server Role = 2
)

// Binding is the connection both ends sign: its channel binding and the Ed25519 identities its TLS handshake
// authenticated, client first.
type Binding struct {
	// Exporter is the RFC 9266 tls-exporter value of this connection, ExporterBytes long.
	Exporter []byte
	// Client is the TLS client's Ed25519 identity.
	Client ed25519.PublicKey
	// Server is the TLS server's Ed25519 identity.
	Server ed25519.PublicKey
}

// Expect is what the verifier expects of the key its peer proves (§8.8.3 rule 3): the key bound to the peer in a
// member list, the SHA-256 that an invitation ticket pins, both, or neither (the proof then shows possession only).
type Expect struct {
	// Key is the ML-DSA-65 key bound to the peer; nil when none is expected.
	Key []byte
	// KeySHA256 is the SHA-256 of the key a ticket pins; nil when none is pinned.
	KeySHA256 []byte
	// Member says the peer is a member of the open list: a project stream runs only to a member (§8.8.10). It is not a
	// key: [Expect.Admits] ignores it. The node keeps it in the same record as the keys, so that the member condition
	// and the key comparison of a stream read one state.
	Member bool
}

// Admits reports whether key satisfies every expectation of e (§8.8.3 rule 3): it equals the bound key if one is
// expected, and its SHA-256 equals the pin if one is. With neither, any key the peer proved is admitted. A missing key
// (nil or empty) is admitted by none, the empty expectation included: a connection that proved no key is bound to
// nothing (§8.8.10). It is the one comparison, made at the proof and at every stream (§8.8.10).
func (e Expect) Admits(key []byte) bool {
	if len(key) == 0 {
		return false
	}
	if e.Key != nil && !bytes.Equal(key, e.Key) {
		return false
	}
	if e.KeySHA256 != nil {
		h := sha256.Sum256(key)
		if subtle.ConstantTimeCompare(h[:], e.KeySHA256) != 1 {
			return false
		}
	}
	return true
}

// IsZero reports whether e expects nothing: no bound key, no pin, not a member.
func (e Expect) IsZero() bool { return e.Key == nil && e.KeySHA256 == nil && !e.Member }

// Equal reports whether e and o are the same record: the same keys, the same pin (a missing one is not an empty one),
// the same membership.
func (e Expect) Equal(o Expect) bool {
	return (e.Key == nil) == (o.Key == nil) && bytes.Equal(e.Key, o.Key) &&
		(e.KeySHA256 == nil) == (o.KeySHA256 == nil) && bytes.Equal(e.KeySHA256, o.KeySHA256) &&
		e.Member == o.Member
}

// Removes reports whether replacing e by next withdraws something: a bound key that goes or a membership that ends.
// Such a change closes every connection of the peer, not only those whose key next refuses (§8.8.10, R-E3).
func (e Expect) Removes(next Expect) bool {
	return (e.Key != nil && next.Key == nil) || (e.Member && !next.Member)
}

// message is M of §8.8.1: role || cb || id_client || id_server.
func (b Binding) message(role Role) ([]byte, error) {
	if len(b.Exporter) != ExporterBytes || len(b.Client) != ed25519.PublicKeySize || len(b.Server) != ed25519.PublicKeySize {
		return nil, fmt.Errorf("%w: binding of %d, %d, %d bytes", ErrInvalid, len(b.Exporter), len(b.Client), len(b.Server))
	}
	return slices.Concat([]byte{byte(role)}, b.Exporter, b.Client, b.Server), nil
}

// identity returns the Ed25519 identity of the end of role r.
func (b Binding) identity(r Role) ed25519.PublicKey {
	if r == Client {
		return b.Client
	}
	return b.Server
}

func (r Role) valid() bool { return r == Client || r == Server }

// peer returns the other role.
func (r Role) peer() Role { return Client + Server - r }

// Sign returns the link proof of the end of TLS role role on the connection b (§8.8.1): ml is the end's ML-DSA-65
// key, ed its Ed25519 identity key, which must be b's identity for role.
func Sign(ml *sig.MLDSAPrivateKey, ed ed25519.PrivateKey, role Role, b Binding) ([]byte, error) {
	if !role.valid() {
		return nil, fmt.Errorf("%w: role %d", ErrInvalid, role)
	}
	m, err := b.message(role)
	if err != nil {
		return nil, err
	}
	s, err := sig.SignComposite(ml, ed, domain, m)
	if err != nil {
		return nil, fmt.Errorf("linkproof: sign: %w", err)
	}
	out := make([]byte, 0, protocol.LinkProofBytes)
	out = append(out, Version, sig.SigalgComposite, byte(role))
	out = append(out, ml.PublicKey().Bytes()...)
	return append(out, s...), nil
}

// Verify checks the proof the peer sent on the connection b, seen by the end of TLS role own, as §8.8.3 orders it:
// the size, version, sigalg and the peer's role; the composite signature of role || cb || id_client || id_server
// under key || id_peer; then the key against e. It returns the proven ML-DSA-65 key.
func Verify(proof []byte, own Role, b Binding, e Expect) ([]byte, error) {
	if !own.valid() {
		return nil, fmt.Errorf("%w: verifier role %d", ErrInvalid, own)
	}
	if len(proof) != protocol.LinkProofBytes || proof[0] != Version || proof[1] != sig.SigalgComposite {
		return nil, fmt.Errorf("%w: %d bytes, version %d, sigalg %d", ErrInvalid, len(proof), at(proof, 0), at(proof, 1))
	}
	role := Role(proof[2])
	if role != own.peer() {
		return nil, fmt.Errorf("%w: role %d, the peer's is %d", ErrInvalid, role, own.peer())
	}
	m, err := b.message(role)
	if err != nil {
		return nil, err
	}
	key := proof[3 : 3+protocol.BoundKeyBytes]
	pub := append(bytes.Clone(key), b.identity(role)...)
	if err := sig.VerifyComposite(pub, domain, m, proof[3+protocol.BoundKeyBytes:]); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if !e.Admits(key) {
		return nil, ErrUnexpectedKey
	}
	return bytes.Clone(key), nil
}

// at returns b[i], or 0 when b is shorter.
func at(b []byte, i int) byte {
	if i < len(b) {
		return b[i]
	}
	return 0
}
