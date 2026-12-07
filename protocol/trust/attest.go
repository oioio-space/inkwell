// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"crypto/ed25519"
	"fmt"
	"unicode/utf8"

	transport "github.com/oioio-space/inkwell/protocol"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// Limits of the canonical attestation encoding.
const (
	// MaxDoc bounds Attestation.Doc, in bytes.
	MaxDoc = 256
	// MaxHeads bounds the number of heads of an attestation.
	MaxHeads = transport.MaxHeads
)

// Attestation is a writer's signed statement of the heads of one document: a
// peer accepts a change only if the heads attested by current writers cover it.
type Attestation struct {
	// Doc names the document.
	Doc string
	// Heads are the change hashes, strictly ascending.
	Heads []Hash
	// Signer is the writer's key.
	Signer ed25519.PublicKey
	// Seq increases with each attestation of the same (Doc, Signer); receivers
	// keep the highest.
	Seq uint64
	// Project is the project the attestation belongs to.
	Project ProjectID
	// CompositeSig is the composite signature of a version 2 attestation (§4.12).
	CompositeSig []byte
	// Version is 2, the only version of an attestation (§4.12).
	Version uint8
	// Sigalg is the signature algorithm of a version 2 attestation, written second: 2 (§3.5).
	Sigalg uint8
}

func (a Attestation) validate() error {
	if sig.ValidatePublicKey(a.Signer) != nil || a.Doc == "" || len(a.Doc) > MaxDoc || !utf8.ValidString(a.Doc) || len(a.Heads) > MaxHeads {
		return fmt.Errorf("%w: attestation fields", ErrMalformed)
	}
	if !strictlyAscending(a.Heads) {
		return fmt.Errorf("%w: heads not strictly ascending", ErrMalformed)
	}
	return nil
}

// EncodeAttestation returns the canonical encoding of a.
func EncodeAttestation(a Attestation) []byte { return append(a.bodyV2(), a.CompositeSig...) }

// DecodeAttestation parses the canonical encoding of an attestation, version 2 (§4.12), the only one: any other
// version, classical included, is [ErrMalformed] and nothing else is read. It is strict; an attestation with an
// unassigned sigalg is [ErrUnknownSigalg]. The signature is not checked; [List.Verify] does.
func DecodeAttestation(b []byte) (Attestation, error) {
	if len(b) > MaxAttestationV2Size {
		return Attestation{}, fmt.Errorf("%w: too large", ErrMalformed)
	}
	if len(b) == 0 || b[0] != attestV2Version {
		return Attestation{}, versionError("attestation", b, attestV2Version)
	}
	return decodeAttestationV2(b)
}

// Verify checks that a belongs to this project, is correctly signed, and that
// its signer is currently a writer or an admin ([ErrNotWriter] otherwise) and
// not suspended ([ErrSuspended]). The signature is composite, under the key
// bound to the signer (§4.12; [ErrUnbound] without a bound key).
//
// A consumer that gates document writes on Verify MUST also check
// [List.Sealed] and, when it is true, tell the user "liste de membres
// saturée — créez un nouveau projet": a sealed list is frozen and may be
// stale with respect to other replicas, and Verify does not report it.
func (l *List) Verify(a Attestation) error {
	if a.Project != l.id {
		return ErrWrongProject
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.verifyV2(a); err != nil { // the bound key is read from the stored list.
		return err
	}
	v := l.current()
	i, ok := v.memberAt[string(a.Signer)]
	switch {
	case !ok || v.members[i].Role < RoleWriter:
		return ErrNotWriter
	case v.members[i].Suspended:
		return ErrSuspended
	}
	return nil
}
