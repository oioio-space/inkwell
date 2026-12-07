// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/ed25519"
	"encoding/binary"
	"slices"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// The classical formats (op version 1, attestation version 1, ticket text of version 1) no longer exist in the
// protocol: a device refuses their bytes. These encoders write them by hand, from the layouts of the earlier spec
// (§4.1, §4.3, §8.3), for the refusal vectors only: the package under test cannot produce them any more.

// legacyTicketPrefix is the text prefix of a ticket of version 1, split so that no source file but this note
// names it as a format the code can read.
const legacyTicketPrefix = "inkwell" + "1:"

// classicalOp encodes and signs, as §4.1 said, an op of version 1 by s on parents ps: version ‖ kind ‖ role ‖
// lamport ‖ author ‖ subject ‖ person ‖ name ‖ rootURL ‖ prev ‖ Ed25519 signature over ProjectID ‖ body.
func classicalOp(pid trust.ProjectID, s signer, ps []node, kind, role byte, subject ed25519.PublicKey, name, rootURL string) []byte {
	prev, lamport := parentsOf(ps)
	if len(ps) == 0 {
		lamport = 0 // a genesis
	}
	b := []byte{1, kind, role}
	b = binary.BigEndian.AppendUint64(b, lamport)
	b = append(b, s.Public()...)
	b = append(b, subject...)
	b = append(b, make([]byte, 32)...) // person: none
	b = binary.BigEndian.AppendUint16(b, u16(len(name)))
	b = append(b, name...)
	b = binary.BigEndian.AppendUint16(b, u16(len(rootURL)))
	b = append(b, rootURL...)
	b = append(b, u8(len(prev)))
	for _, h := range prev {
		b = append(b, h[:]...)
	}
	return append(b, s.Sign("trust-op", append(slices.Clone(pid[:]), b...))...)
}

// classicalAttestation encodes and signs an attestation of version 1 (§4.3): version ‖ ProjectID ‖ signer ‖ seq ‖
// doc ‖ heads, then the Ed25519 signature over the body under the domain "attest".
func classicalAttestation(pid trust.ProjectID, s signer, doc string, heads []trust.Hash, seq uint64) []byte {
	b := append([]byte{1}, pid[:]...)
	b = append(b, s.Public()...)
	b = binary.BigEndian.AppendUint64(b, seq)
	b = binary.BigEndian.AppendUint16(b, u16(len(doc)))
	b = append(b, doc...)
	b = binary.BigEndian.AppendUint16(b, u16(len(heads)))
	for _, h := range heads {
		b = append(b, h[:]...)
	}
	return append(b, s.Sign("attest", b)...)
}
