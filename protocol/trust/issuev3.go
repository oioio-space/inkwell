// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"crypto/ed25519"
	"fmt"

	"github.com/oioio-space/inkwell/protocol/sig"
)

// CompositeSigner signs on behalf of one device with the composite algorithm of §3.5 (ML-DSA-65 with Ed25519), as a
// hybrid list's ops are signed (§4.11.2). This package holds no private key: the device signs.
type CompositeSigner interface {
	// Public returns the signer's Ed25519 public key.
	Public() ed25519.PublicKey
	// MLDSAPublicKey returns the signer's ML-DSA-65 public key, [transport.BoundKeyBytes] long: the key its genesis
	// carries, and the one bound to it in the lists it belongs to.
	MLDSAPublicKey() []byte
	// SignComposite returns the sigalg byte and the composite signature of msg in domain, under ctx
	// "inkwell/<domain>/v2" (§3.5).
	SignComposite(domain string, msg []byte) (sigalg byte, s []byte, err error)
}

// GenesisV3 creates a hybrid project signed by s, which becomes its first admin (§4.11.1): a version 3 genesis
// carrying s's ML-DSA-65 key, signed over a ProjectID of 32 zeros. A name or rootURL past the limits of [Op] is
// [ErrMalformed], before anything is signed. Apply it to [NewV3] of the returned ProjectID.
func GenesisV3(s CompositeSigner, name, rootURL string) (Op, ProjectID, error) {
	pub := s.Public()
	o := Op{
		Kind: OpGenesis, Author: pub, Subject: pub, Role: RoleAdmin, Name: name, RootURL: rootURL,
		Version: opV3Version, Sigalg: sig.SigalgComposite, Key: bytes.Clone(s.MLDSAPublicKey()),
	}
	if err := o.validateV3Body(sig.ValidatePublicKey); err != nil {
		return Op{}, ProjectID{}, err // refused before it is signed, as by [List.IssueWith]
	}
	if err := o.signV3(s, ProjectID{}); err != nil {
		return Op{}, ProjectID{}, err
	}
	return o, ProjectID(o.Hash()), nil
}

// shape gives op, built from a template, version 3 with sigalg 2 and the template's key on an admission only, then
// validates it, before anything is signed.
func (l *List) shape(op *Op) error {
	op.Version, op.Sigalg, op.CompositeSig = opV3Version, sig.SigalgComposite, nil
	if op.carries() {
		op.Key = bytes.Clone(op.Key)
	} else {
		op.Key = nil
	}
	return op.validateV3Body(sig.ValidatePublicKey)
}

// signV3 signs the version 3 op o with s (§4.11.2): ProjectID || the op without its signature, in domain trust-op; a
// genesis over a ProjectID of 32 zeros.
func (o *Op) signV3(s CompositeSigner, project ProjectID) error {
	if o.Kind == OpGenesis {
		project = ProjectID{}
	}
	alg, cs, err := s.SignComposite(domainOp, append(bytes.Clone(project[:]), encodeBodyV3(*o)...))
	if err != nil {
		return fmt.Errorf("trust: sign a version 3 op: %w", err)
	}
	if alg != sig.SigalgComposite {
		return fmt.Errorf("%w: the signer used sigalg %d", ErrMalformed, alg)
	}
	o.CompositeSig = cs
	return nil
}
