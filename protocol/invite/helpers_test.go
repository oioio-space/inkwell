// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"testing"

	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// signer is a test device: its Ed25519 identity and its ML-DSA-65 key, both from fixed seeds (every list is hybrid).
type signer struct {
	ed ed25519.PrivateKey
	ml *mldsa.PrivateKey
}

func testDevice(testing.TB) signer {
	h := sha256.Sum256([]byte("inkwell/test/invite-device"))
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), h[:])
	if err != nil {
		panic(err)
	}
	return signer{ed: ed25519.NewKeyFromSeed(make([]byte, 32)), ml: ml}
}

func (s signer) Public() ed25519.PublicKey { return s.ed.Public().(ed25519.PublicKey) }
func (s signer) MLDSAPublicKey() []byte    { return s.ml.PublicKey().Bytes() }
func (s signer) SignComposite(domain string, msg []byte) (byte, []byte, error) {
	sg, err := sig.SignComposite(s.ml, s.ed, domain, msg)
	return sig.SigalgComposite, sg, err
}

var _ trust.CompositeSigner = signer{}
