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

// Wordlist exposes the embedded wordlists to the external tests.
var Wordlist = wordlist

// InvalidFingerprint exposes the result returned for malformed keys.
var InvalidFingerprint = invalidFingerprint

// FingerprintCacheMax exposes the cache capacity.
const FingerprintCacheMax = fpCacheMax

// NewTestFingerprints provides an isolated cache with an injected computation.
func NewTestFingerprints(f func(ed25519.PublicKey) [4]uint16) (func(ed25519.PublicKey, string) [4]string, func() int) {
	cache := newFingerprints(f)
	return cache.fingerprint, cache.len
}

// FingerprintV2Words words a 32-byte digest as [FingerprintV2] does, so that a test computes the digest on its own.
func FingerprintV2Words(digest []byte, lang string) [4]string {
	return defaultFingerprintsV2().fingerprint(digest, lang)
}
