// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	transport "github.com/oioio-space/inkwell/protocol"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// The member op of version 3 (spec §4.11): hybrid only, its sigalg read second, the subject's ML-DSA-65 key carried
// by the op that admits it (genesis, Add), and a composite signature (§3.5) under the key bound to its author.
const (
	// MaxOpV3Size is the largest encoding of a version 3 op, in bytes (§16.1).
	MaxOpV3Size = transport.MaxOpV3Bytes
	// MaxSeen bounds each of Op.Seen and Op.SeenListing.
	MaxSeen = transport.MaxParents

	opV3Version = 3
)

// Errors of the version 3 objects. Use [errors.Is] to test them.
var (
	// ErrUnknownSigalg marks a version 3 op or version 2 attestation whose sigalg is not assigned: it is ignored
	// without sanction (§3.5, §1.4.2), never read further nor verified under another algorithm. It does not wrap
	// [ErrMalformed].
	ErrUnknownSigalg = errors.New("trust: unknown signature algorithm, ignored")
	// ErrClassical marks a classical object (op v1 or v2, attestation v1) presented to a hybrid list, or a hybrid one
	// to a classical list: lists never mix (§4.11.3 R-0). For an op it wraps [ErrMalformed] (a violation on the
	// wire, §4.11.5); an attestation v1 is refused without sanction.
	ErrClassical = errors.New("trust: classical and hybrid objects never mix")
	// ErrUnbound marks a version 3 op or attestation whose author has no single bound key in the relevant past
	// (K-1), or a SetRole of a device without one (§4.11.3).
	ErrUnbound = errors.New("trust: no single key bound to the author")
	// ErrKeyConflict marks an Add that carries another key than the one bound to its subject (K-2).
	ErrKeyConflict = errors.New("trust: the device already has another bound key")
)

// hybrid reports whether o is a version 3 op.
func (o Op) hybrid() bool { return o.Version == opV3Version }

// carries reports whether the op admits its subject, and so carries its ML-DSA key: a genesis or an Add.
func (o Op) carries() bool { return o.Kind == OpGenesis || o.Kind == OpAdd }

// validateV3 checks a version 3 op against §4.11.1: the rules of version 1 for its kind, then its frontiers, the key
// it carries and the length of its signature.
func (o Op) validateV3() error { return o.validateV3Keys(sig.ValidatePublicKey) }

// validateV3Keys is validateV3 with the check of the Ed25519 keys given, as [Op.validate].
func (o Op) validateV3Keys(keyOK func([]byte) error) error {
	if err := o.validateV3Body(keyOK); err != nil {
		return err
	}
	if len(o.CompositeSig) != transport.CompositeSignatureBytes {
		return fmt.Errorf("%w: signature of %d bytes", ErrMalformed, len(o.CompositeSig))
	}
	return nil
}

// validateV3Body is validateV3Keys without the signature: what an issuer checks before it signs.
func (o Op) validateV3Body(keyOK func([]byte) error) error {
	if o.Version != opV3Version || o.Sigalg != sig.SigalgComposite {
		return fmt.Errorf("%w: version %d, sigalg %d", ErrMalformed, o.Version, o.Sigalg)
	}
	if err := o.validate(keyOK); err != nil {
		return err
	}
	for _, hs := range [][]Hash{o.Seen, o.SeenListing} {
		if len(hs) > MaxSeen || !strictlyAscending(hs) {
			return fmt.Errorf("%w: frontier", ErrMalformed)
		}
	}
	if o.Kind == OpGenesis && len(o.Seen)+len(o.SeenListing) != 0 {
		return fmt.Errorf("%w: genesis frontier", ErrMalformed)
	}
	want := 0
	if o.carries() {
		want = transport.BoundKeyBytes
	}
	if len(o.Key) != want {
		return fmt.Errorf("%w: carried key of %d bytes, want %d", ErrMalformed, len(o.Key), want)
	}
	return nil
}

// encodeBodyV3 is the op of version 3 without its signature (§4.11.1).
func encodeBodyV3(o Op) []byte {
	b := make([]byte, 0, 512+len(o.Key))
	b = append(b, opV3Version, o.Sigalg, byte(o.Kind), byte(o.Role))
	b = binary.BigEndian.AppendUint64(b, o.Lamport)
	b = appendKey(b, o.Author)
	b = appendKey(b, o.Subject)
	b = append(b, o.Person[:]...)
	b = appendStr16(b, o.Name, MaxName)
	b = appendStr16(b, o.RootURL, MaxRootURL)
	for _, hs := range [][]Hash{o.Prev, o.Seen, o.SeenListing} {
		hs = hs[:min(len(hs), MaxPrev)]
		b = append(b, byte(len(hs))) // #nosec G115 -- bounded by MaxPrev = MaxSeen = 64.
		for _, h := range hs {
			b = append(b, h[:]...)
		}
	}
	key := o.Key[:min(len(o.Key), transport.BoundKeyBytes)]
	b = binary.BigEndian.AppendUint16(b, uint16(len(key))) // #nosec G115 -- bounded by BoundKeyBytes.
	return append(b, key...)
}

func appendStr16(b []byte, s string, limit int) []byte {
	s = s[:min(len(s), limit)]
	b = binary.BigEndian.AppendUint16(b, uint16(len(s))) // #nosec G115 -- bounded by limit, at most MaxRootURL.
	return append(b, s...)
}

// hashesV3 reads a u8 count then that many hashes, refusing a count beyond limit or beyond the bytes left before
// allocating anything (§4.11.1, §1.3).
func (r *reader) hashesV3(limit int) []Hash {
	n := int(r.u8())
	if r.err == nil && (n > limit || n*len(Hash{}) > len(r.b)) {
		r.err = fmt.Errorf("%w: %d hashes announced", ErrMalformed, n)
	}
	return r.hashes(n)
}

// decodeV3 parses a version 3 op (§4.11.1): the total size, then the version and the sigalg (0 or 1: malformed;
// unassigned: [ErrUnknownSigalg], nothing else read), then the fields in order, each announced length bounded by the
// bytes left before any allocation, nothing extra.
func decodeV3(b []byte) (Op, error) {
	if len(b) > MaxOpV3Size {
		return Op{}, fmt.Errorf("%w: too large", ErrMalformed)
	}
	if len(b) < 2 || b[0] != opV3Version {
		return Op{}, fmt.Errorf("%w: not an op of version 3", ErrMalformed)
	}
	switch {
	case b[1] == 0 || b[1] == sig.SigalgEd25519:
		return Op{}, fmt.Errorf("%w: sigalg %d in a version 3 op", ErrMalformed, b[1])
	case b[1] != sig.SigalgComposite:
		return Op{}, fmt.Errorf("%w: sigalg %d", ErrUnknownSigalg, b[1])
	}
	r := &reader{b: b[2:]}
	o := Op{Version: opV3Version, Sigalg: b[1]}
	o.Kind, o.Role = OpKind(r.u8()), Role(r.u8())
	o.Lamport = r.u64()
	o.Author = bytes.Clone(r.take(keyLen))
	o.Subject = bytes.Clone(r.take(keyLen))
	o.Person = r.hash()
	o.Name = r.str(MaxName)
	o.RootURL = r.str(MaxRootURL)
	o.Prev = r.hashesV3(MaxPrev)
	o.Seen = r.hashesV3(MaxSeen)
	o.SeenListing = r.hashesV3(MaxSeen)
	if k := r.take(r.u16()); len(k) > 0 {
		o.Key = bytes.Clone(k)
	}
	o.CompositeSig = bytes.Clone(r.take(transport.CompositeSignatureBytes))
	if r.err != nil {
		return Op{}, r.err
	}
	if len(r.b) != 0 {
		return Op{}, fmt.Errorf("%w: trailing bytes", ErrMalformed)
	}
	if err := o.validateV3(); err != nil {
		return Op{}, err
	}
	return o, nil
}

// VerifyV3 checks the composite signature of the version 3 op o (§4.11.2): ProjectID || the op without its signature,
// in domain trust-op, under bound || author, bound being the ML-DSA-65 key bound to the author; a genesis is checked
// with a ProjectID of 32 zeros under its own carried key, and bound is ignored. It does not decide which key is bound:
// [List.Apply] does (K-1).
func VerifyV3(o Op, project ProjectID, bound []byte) error {
	if err := o.validateV3(); err != nil {
		return err
	}
	return verifyV3(o, project, bound)
}

// verifyV3 is [VerifyV3] for an op already validated.
func verifyV3(o Op, project ProjectID, bound []byte) error {
	if o.Kind == OpGenesis {
		project, bound = ProjectID{}, o.Key
	}
	if len(bound) != transport.BoundKeyBytes {
		return ErrUnbound
	}
	pub := append(bytes.Clone(bound), o.Author...)
	if sig.VerifyComposite(pub, domainOp, append(bytes.Clone(project[:]), encodeBodyV3(o)...), o.CompositeSig) != nil {
		return ErrBadSignature
	}
	return nil
}
