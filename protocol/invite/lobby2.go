// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// ErrReset says that the host resets the lobby stream without a reply and changes nothing, neither list, ticket nor
// waiting request (§8.9.2, rule IV-8).
var ErrReset = errors.New("invite: reset without a reply")

// RequestV2 is a request of /inkwell/lobby/2.0.0 (§8.9.1): a [Request] whose Ask and Redeem carry the ML-DSA-65 key
// of the device that joins, under sigalg 2 (§3.5).
type RequestV2 struct {
	// Key is the requester's ML-DSA-65 public key, [transport.BoundKeyBytes] long; Ask and Redeem.
	Key []byte
	Request
}

// Encode returns the wire form of r.
func (r RequestV2) Encode() []byte {
	b := r.Request.Encode()
	if r.Kind == KindAsk || r.Kind == KindRedeem {
		b = append(b, sig.SigalgComposite)
		b = append(b, r.Key...)
	}
	return b
}

// DecodeRequestV2 parses a request of version 2 received from another machine. It is strict: a sigalg other than 2,
// a key of another size, a truncated field, a name that is not UTF-8 or a trailing byte is [ErrMalformed], on which
// the host closes the stream without a reply.
func DecodeRequestV2(b []byte) (RequestV2, error) {
	if len(b) > MaxRequest {
		return RequestV2{}, fmt.Errorf("%w: request too long", ErrMalformed)
	}
	r := &reader{b: b}
	req, err := readRequest(r)
	if err != nil {
		return RequestV2{}, err
	}
	out := RequestV2{Request: req}
	if req.Kind == KindAsk || req.Kind == KindRedeem {
		if a := r.u8(); r.err == nil && a != sig.SigalgComposite {
			return RequestV2{}, fmt.Errorf("%w: sigalg %d", ErrMalformed, a)
		}
		out.Key = bytes.Clone(r.take(transport.BoundKeyBytes))
	}
	if err := r.done(); err != nil {
		return RequestV2{}, err
	}
	return out, nil
}

// Bind is the rule of §8.9.2: it returns the key that the Add admitting the requester carries, which is proven, the
// ML-DSA-65 key proven on the connection that carries the stream (§8.8.3), and never a key read from a message. It
// returns [ErrReset] when the request names another key, or when the requester is a member whose bound key bound
// (liée(stored list, requester), §4.11.3) is not the proven key: a link proven before its admission, or by a relay.
// A Hello binds nothing: Bind returns nil and no error.
func (r RequestV2) Bind(proven []byte, member bool, bound []byte) ([]byte, error) {
	if r.Kind != KindAsk && r.Kind != KindRedeem {
		return nil, nil
	}
	if !bytes.Equal(r.Key, proven) {
		return nil, fmt.Errorf("%w: the request names another key than the link's", ErrReset)
	}
	if member && !bytes.Equal(proven, bound) {
		return nil, fmt.Errorf("%w: a member's link is not proven under its bound key", ErrReset)
	}
	return bytes.Clone(proven), nil
}

// BindIn is [RequestV2.Bind] for the requester, the identity authenticated on the link, against the host's stored
// hybrid list l: a member is a device with a role in l, suspended or not (§8.2.1), its bound key [trust.List.BoundKey].
func (r RequestV2) BindIn(l *trust.List, requester ed25519.PublicKey, proven []byte) ([]byte, error) {
	return r.Bind(proven, l.Role(requester) != 0, l.BoundKey(requester))
}
