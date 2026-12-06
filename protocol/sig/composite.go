// SPDX-License-Identifier: MPL-2.0

package sig

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha512"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/oioio-space/inkwell/protocol"
)

// Signature algorithms of the sigalg registry (spec §3.5, §20.10). Zero is reserved.
const (
	// SigalgEd25519 is Ed25519 alone (§3.3), the implicit algorithm of version 1 and 2 objects; it is never written in
	// a sigalg byte.
	SigalgEd25519 byte = 1
	// SigalgComposite is COMPSIG-MLDSA65-Ed25519-SHA512 of RFC 10073: ML-DSA-65 and Ed25519 over the same message.
	SigalgComposite byte = 2
)

// CompositePublicKeyBytes is the size of a composite public key: the ML-DSA-65 key bound to the device, then its
// Ed25519 identity key (§3.5, RFC 10073 §4.1).
const CompositePublicKeyBytes = protocol.BoundKeyBytes + ed25519.PublicKeySize

const (
	compositePrefix = "CompositeAlgorithmSignatures2025"
	compositeLabel  = "COMPSIG-MLDSA65-Ed25519-SHA512"
	mldsaSigBytes   = protocol.CompositeSignatureBytes - ed25519.SignatureSize
)

// ErrInvalidComposite marks a composite key, domain or signature that the exact verdict of §3.5 rejects.
var ErrInvalidComposite = errors.New("sig: invalid composite signature")

// mldsaOptions passes Label as the ML-DSA context, as RFC 10073 §3.2 requires.
var mldsaOptions = &mldsa.Options{Context: compositeLabel}

// MLDSAPrivateKey is the ML-DSA-65 private key [SignComposite] takes: the packages that sign through this one name it
// here, so that ML-DSA itself stays in this package.
type MLDSAPrivateKey = mldsa.PrivateKey

// CompositePublicKey returns mldsa_pk || ed25519_pk, the composite key of §3.5.
func CompositePublicKey(ml *mldsa.PublicKey, ed ed25519.PublicKey) []byte {
	return append(ml.Bytes(), ed...)
}

// SignComposite signs msg in domain d with sigalg 2 (§3.5): with ctx = "inkwell/" || d || "/v2" and
// M' = Prefix || Label || len(ctx) || ctx || SHA-512(msg), it returns ML-DSA-65.Sign(ml, M', context Label) ||
// Ed25519.Sign(ed, M'). The ML-DSA half is hedged (FIPS 204 §3.4). It fails when ml is not an ML-DSA-65 key or ctx
// exceeds 255 bytes.
func SignComposite(ml *mldsa.PrivateKey, ed ed25519.PrivateKey, domain string, msg []byte) ([]byte, error) {
	ctx, err := domainContext(domain)
	if err != nil {
		return nil, err
	}
	if ml.PublicKey().Parameters() != mldsa.MLDSA65() {
		return nil, fmt.Errorf("%w: ML-DSA key is %s, want ML-DSA-65", ErrInvalidComposite, ml.PublicKey().Parameters())
	}
	mp := compositeMessage(ctx, msg)
	s, err := ml.Sign(nil, mp, mldsaOptions)
	if err != nil {
		return nil, fmt.Errorf("sig: ML-DSA sign: %w", err)
	}
	return append(s, ed25519.Sign(ed, mp)...), nil
}

// VerifyComposite checks s, a sigalg 2 signature of msg by the composite key pub in domain d, with the exact verdict
// of §3.5: (a) s holds [protocol.CompositeSignatureBytes] bytes and pub [CompositePublicKeyBytes]; (b) the Ed25519
// half of pub is valid (§3.2); (c) the ML-DSA half verifies over M' under context Label (FIPS 204); (d) the Ed25519
// half verifies over M' with the exact verdict of §3.3. Both halves must verify; a signature never verifies for
// another domain.
func VerifyComposite(pub []byte, domain string, msg, s []byte) error {
	ctx, err := domainContext(domain)
	if err != nil {
		return err
	}
	return VerifyCompositeContext(pub, ctx, msg, s)
}

// VerifyCompositeContext is Composite-ML-DSA.Verify of RFC 10073 §3.3 for
// COMPSIG-MLDSA65-Ed25519-SHA512 under the raw context ctx (at most 255 bytes),
// with the exact verdict of [VerifyComposite]. Protocol objects use
// [VerifyComposite]; this form checks the RFC's own test vectors.
func VerifyCompositeContext(pub, ctx, msg, s []byte) error {
	if len(ctx) > math.MaxUint8 {
		return fmt.Errorf("%w: context of %d bytes", ErrInvalidComposite, len(ctx))
	}
	if len(pub) != CompositePublicKeyBytes || len(s) != protocol.CompositeSignatureBytes {
		return fmt.Errorf("%w: key of %d bytes, signature of %d", ErrInvalidComposite, len(pub), len(s))
	}
	mlPub, err := mldsa.NewPublicKey(mldsa.MLDSA65(), pub[:protocol.BoundKeyBytes])
	if err != nil {
		return fmt.Errorf("%w: ML-DSA key: %w", ErrInvalidComposite, err)
	}
	mp := compositeMessage(ctx, msg)
	if err := mldsa.Verify(mlPub, mp, s[:mldsaSigBytes], mldsaOptions); err != nil {
		return fmt.Errorf("%w: ML-DSA half: %w", ErrInvalidComposite, err)
	}
	if err := Verify(pub[protocol.BoundKeyBytes:], mp, s[mldsaSigBytes:]); err != nil {
		return fmt.Errorf("%w: Ed25519 half: %w", ErrInvalidComposite, err)
	}
	return nil
}

// domainContext returns ctx = "inkwell/" || d || "/v2", refusing a domain holding '/' or NUL (§20.4) and a context
// longer than 255 bytes (§3.5).
func domainContext(domain string) ([]byte, error) {
	if strings.ContainsAny(domain, "/\x00") {
		return nil, fmt.Errorf("%w: domain %q holds '/' or NUL", ErrInvalidComposite, domain)
	}
	ctx := []byte("inkwell/" + domain + "/v2")
	if len(ctx) > math.MaxUint8 {
		return nil, fmt.Errorf("%w: context of %d bytes", ErrInvalidComposite, len(ctx))
	}
	return ctx, nil
}

// compositeMessage returns M' = Prefix || Label || len(ctx) || ctx || SHA-512(msg); len(ctx) <= 255.
func compositeMessage(ctx, msg []byte) []byte {
	h := sha512.Sum512(msg)
	// #nosec G115 -- len(ctx) <= 255: domainContext and VerifyCompositeContext refuse a longer ctx before calling here.
	return slices.Concat([]byte(compositePrefix+compositeLabel), []byte{byte(len(ctx))}, ctx, h[:])
}
