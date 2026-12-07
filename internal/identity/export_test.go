package identity

import (
	"crypto/ed25519"
	"crypto/mldsa"
	"os"
)

// CreateMLDSAKey runs the creation step of the ML-DSA key alone, as a
// creator that lost the race to another one would.
func CreateMLDSAKey(dir *os.Root) (*mldsa.PrivateKey, error) { return create(dir, mldsaKind) }

// SanitizeMachineName exposes sanitizeMachineName to the external tests.
var SanitizeMachineName = sanitizeMachineName

// InvalidFingerprint exposes the result returned for malformed keys.
var InvalidFingerprint = invalidFingerprint

// FingerprintCacheMax exposes the cache capacity.
const FingerprintCacheMax = fpCacheMax

// NewTestFingerprints provides an isolated cache with an injected computation of the indices of a digest.
func NewTestFingerprints(f func(digest [32]byte) [4]uint16) (func(id ed25519.PublicKey, key []byte) [4]string, func() int) {
	cache := newFingerprints(f)
	return cache.words, cache.len
}
