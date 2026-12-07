// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"slices"

	transport "github.com/oioio-space/inkwell/protocol"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// The attestation of version 2 (spec §4.12): sigalg second, the fields of version 1, then a composite signature in
// domain attest over everything before it, verified under the key bound to its signer in the stored list.
const (
	// MaxAttestationV2Size is the largest encoding of a version 2 attestation, in bytes (§16.1).
	MaxAttestationV2Size = transport.MaxAttestationV2Bytes

	attestV2Version = 2
)

// bodyV2 is the attestation of version 2 without its signature: what the signature covers (§4.12).
func (a Attestation) bodyV2() []byte {
	b := []byte{attestV2Version, a.Sigalg}
	b = append(b, a.Project[:]...)
	b = appendKey(b, a.Signer)
	b = binary.BigEndian.AppendUint64(b, a.Seq)
	b = appendStr16(b, a.Doc, MaxDoc)
	heads := a.Heads[:min(len(a.Heads), MaxHeads)]
	b = binary.BigEndian.AppendUint16(b, uint16(len(heads))) // #nosec G115 -- bounded by MaxHeads.
	for _, h := range heads {
		b = append(b, h[:]...)
	}
	return b
}

func (a Attestation) validateV2() error {
	if a.Version != attestV2Version || a.Sigalg != sig.SigalgComposite || len(a.CompositeSig) != transport.CompositeSignatureBytes {
		return fmt.Errorf("%w: version %d, sigalg %d", ErrMalformed, a.Version, a.Sigalg)
	}
	return a.validate()
}

// decodeAttestationV2 parses a version 2 attestation (§4.12): the total size first, then the version and the sigalg
// (0 or 1: malformed; unassigned: [ErrUnknownSigalg]), then the fields, each announced length bounded by the bytes
// left before any allocation, nothing extra.
func decodeAttestationV2(b []byte) (Attestation, error) {
	if len(b) > MaxAttestationV2Size {
		return Attestation{}, fmt.Errorf("%w: too large", ErrMalformed)
	}
	if len(b) < 2 || b[0] != attestV2Version {
		return Attestation{}, fmt.Errorf("%w: not an attestation of version 2", ErrMalformed)
	}
	switch {
	case b[1] == 0 || b[1] == sig.SigalgEd25519:
		return Attestation{}, fmt.Errorf("%w: sigalg %d in a version 2 attestation", ErrMalformed, b[1])
	case b[1] != sig.SigalgComposite:
		return Attestation{}, fmt.Errorf("%w: sigalg %d", ErrUnknownSigalg, b[1])
	}
	r := &reader{b: b[2:]}
	a := Attestation{Version: attestV2Version, Sigalg: b[1]}
	a.Project = ProjectID(r.hash())
	a.Signer = bytes.Clone(r.take(keyLen))
	a.Seq = r.u64()
	a.Doc = r.str(MaxDoc)
	n := r.u16()
	if r.err == nil && (n > MaxHeads || n*len(Hash{}) > len(r.b)) {
		return Attestation{}, fmt.Errorf("%w: %d heads announced", ErrMalformed, n)
	}
	a.Heads = r.hashes(n)
	a.CompositeSig = bytes.Clone(r.take(transport.CompositeSignatureBytes))
	if r.err != nil {
		return Attestation{}, r.err
	}
	if len(r.b) != 0 {
		return Attestation{}, fmt.Errorf("%w: trailing bytes", ErrMalformed)
	}
	if err := a.validateV2(); err != nil {
		return Attestation{}, err
	}
	return a, nil
}

// verifyV2 checks the composite signature of a under bound || signer, bound being liée(liste stockée, signer)
// (§4.12); the caller holds l.mu.
func (l *List) verifyV2(a Attestation) error {
	if err := a.validateV2(); err != nil {
		return err
	}
	bound := single(l.boundNow(a.Signer))
	if bound == nil {
		return ErrUnbound
	}
	if sig.VerifyComposite(append(bytes.Clone(bound), a.Signer...), domainAttest, a.bodyV2(), a.CompositeSig) != nil {
		return ErrBadSignature
	}
	return nil
}

// NewAttestationV2 signs the heads of doc as the writer s, in version 2 (§4.12): sigalg 2 and a composite signature in
// domain attest over the body, as a hybrid list verifies it. The heads are sorted and deduplicated as in
// [NewAttestation]; the fields are validated before anything is signed.
func NewAttestationV2(s CompositeSigner, project ProjectID, doc string, heads []Hash, seq uint64) (Attestation, error) {
	hs := slices.Clone(heads)
	slices.SortFunc(hs, cmpHash)
	hs = slices.Compact(hs)
	a := Attestation{
		Project: project, Doc: doc, Heads: hs, Signer: bytes.Clone(s.Public()), Seq: seq,
		Version: attestV2Version, Sigalg: sig.SigalgComposite,
	}
	if err := a.validate(); err != nil {
		return Attestation{}, err
	}
	alg, cs, err := s.SignComposite(domainAttest, a.bodyV2())
	if err != nil {
		return Attestation{}, fmt.Errorf("trust: sign a version 2 attestation: %w", err)
	}
	if alg != sig.SigalgComposite {
		return Attestation{}, fmt.Errorf("%w: the signer used sigalg %d", ErrMalformed, alg)
	}
	a.CompositeSig = cs
	return a, nil
}
