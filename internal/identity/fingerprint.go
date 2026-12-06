package identity

import (
	"container/list"
	"crypto/ed25519"
	"crypto/sha256"
	_ "embed" // wordlists
	"encoding/binary"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"

	"github.com/oioio-space/inkwell/protocol"
)

//go:embed wordlist/fr.txt
var frRaw string

//go:embed wordlist/en.txt
var enRaw string

const (
	fpWords      = 4
	fpBitsPerIdx = 11
	fpSalt       = "inkwell-fp-v1"
	fpSaltV2     = "inkwell-fp-v2"
	fpTime       = 1
	fpMemoryKiB  = 64 * 1024
	fpThreads    = 1
	fpKeyLen     = 8
	fpCacheMax   = 1024
)

// fpDomainV2 prefixes the digest of a fingerprint v2 (protocol spec §8.9.6).
const fpDomainV2 = "inkwell/fingerprint/v2"

var (
	frWords = sync.OnceValue(func() []string { return splitWords(frRaw) })
	enWords = sync.OnceValue(func() []string { return splitWords(enRaw) })

	// invalidFingerprint is what [Fingerprint] returns for a key that is not
	// exactly ed25519.PublicKeySize bytes. "????" is in no wordlist, so it
	// never matches, and never collides with, a real fingerprint.
	invalidFingerprint = [fpWords]string{"????", "????", "????", "????"}
)

func splitWords(raw string) []string {
	var words []string
	for line := range strings.SplitSeq(raw, "\n") {
		if w := strings.TrimSpace(line); w != "" {
			words = append(words, w)
		}
	}
	return words
}

// wordlist returns the embedded BIP39 list for lang ("fr", otherwise English).
func wordlist(lang string) []string {
	if lang == "fr" {
		return frWords()
	}
	return enWords()
}

// Fingerprint returns the four-word fingerprint of pub in lang ("fr" or "en";
// any other value selects English). The words come from the BIP39 lists and
// encode 44 bits derived with Argon2id (t=1, m=64 MiB), so forging a key with
// a look-alike fingerprint is expensive. The same key yields the same word
// indices in both languages. Results are cached per exact key in a bounded
// LRU, and concurrent calls for the same key share one computation.
//
// A pub that is not exactly ed25519.PublicKeySize bytes is malformed: the
// result is four "????" placeholders, never derived from (or cached for) the
// input, so it cannot be mistaken for or poison a valid key's fingerprint.
func Fingerprint(pub ed25519.PublicKey, lang string) [4]string {
	return defaultFingerprints().fingerprint(pub, lang)
}

func (f *fingerprints) fingerprint(pub ed25519.PublicKey, lang string) [4]string {
	if len(pub) != ed25519.PublicKeySize {
		return invalidFingerprint
	}
	idx := f.get([ed25519.PublicKeySize]byte(pub))
	words := wordlist(lang)
	var out [fpWords]string
	for i, n := range idx {
		out[i] = words[n]
	}
	return out
}

// fpCall is one in-flight computation shared by every caller of the same key.
type fpCall struct {
	done chan struct{}
	idx  [fpWords]uint16
}

// fingerprints is a bounded LRU cache with per-key singleflight. Its mutex
// guards only the bookkeeping, never the Argon2 computation, so distinct keys
// compute in parallel and concurrent callers of one key compute it once.
type fingerprints struct {
	compute  func(ed25519.PublicKey) [fpWords]uint16
	order    *list.List // front = most recently used; values are fpEntry
	items    map[[ed25519.PublicKeySize]byte]*list.Element
	inflight map[[ed25519.PublicKeySize]byte]*fpCall
	mu       sync.Mutex
}

type fpEntry struct {
	key [ed25519.PublicKeySize]byte
	idx [fpWords]uint16
}

// The production caches are initialized once and never replaced by tests. The v2 cache is keyed by the 32-byte digest
// of the identity and its ML-DSA key, as the v1 cache is by the identity.
var (
	defaultFingerprints   = sync.OnceValue(func() *fingerprints { return newFingerprints(computeIndices) })
	defaultFingerprintsV2 = sync.OnceValue(func() *fingerprints { return newFingerprints(computeIndicesV2) })
)

// FingerprintV2 returns the four-word fingerprint v2 of a device in lang (see [Fingerprint] for lang): the words of
// the SHA-256 of the domain of protocol spec §8.9.6, id and key, id being its Ed25519 identity and key its
// ML-DSA-65 public key, so that a key exchanged on the way changes the words. The digest is worded as [Fingerprint]
// words a key, with its own salt: Argon2id (t=1, m=64 MiB), 44 bits, four BIP39 words; every candidate in a search
// for a look-alike costs one Argon2id. An id or a key of the wrong size gives the four "????" placeholders.
func FingerprintV2(id ed25519.PublicKey, key []byte, lang string) [4]string {
	if len(id) != ed25519.PublicKeySize || len(key) != protocol.BoundKeyBytes {
		return invalidFingerprint
	}
	return defaultFingerprintsV2().fingerprint(fingerprintDigestV2(id, key), lang)
}

// fingerprintDigestV2 is the digest that a fingerprint v2 words (§8.9.6).
func fingerprintDigestV2(id ed25519.PublicKey, key []byte) []byte {
	h := sha256.New()
	h.Write([]byte(fpDomainV2))
	h.Write(id)
	h.Write(key)
	return h.Sum(nil)
}

func newFingerprints(compute func(ed25519.PublicKey) [fpWords]uint16) *fingerprints {
	return &fingerprints{
		compute:  compute,
		order:    list.New(),
		items:    map[[ed25519.PublicKeySize]byte]*list.Element{},
		inflight: map[[ed25519.PublicKeySize]byte]*fpCall{},
	}
}

func (f *fingerprints) len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.order.Len()
}

// get returns the indices of key, which must be a full-length public key.
func (f *fingerprints) get(key [ed25519.PublicKeySize]byte) [fpWords]uint16 {
	f.mu.Lock()
	if el, ok := f.items[key]; ok {
		f.order.MoveToFront(el)
		idx := el.Value.(fpEntry).idx
		f.mu.Unlock()
		return idx
	}
	if c, ok := f.inflight[key]; ok {
		f.mu.Unlock()
		<-c.done
		return c.idx
	}
	c := &fpCall{done: make(chan struct{})}
	f.inflight[key] = c
	compute := f.compute
	f.mu.Unlock()

	c.idx = compute(key[:]) // outside the lock: Argon2 takes 64 MiB and tens of ms

	f.mu.Lock()
	delete(f.inflight, key)
	f.items[key] = f.order.PushFront(fpEntry{key: key, idx: c.idx})
	for f.order.Len() > fpCacheMax {
		oldest := f.order.Back()
		delete(f.items, oldest.Value.(fpEntry).key)
		f.order.Remove(oldest)
	}
	f.mu.Unlock()
	close(c.done)
	return c.idx
}

func computeIndices(pub ed25519.PublicKey) [fpWords]uint16 { return indices(pub, fpSalt) }

func computeIndicesV2(digest ed25519.PublicKey) [fpWords]uint16 { return indices(digest, fpSaltV2) }

// indices derives the word indices of in with Argon2id under salt.
func indices(in []byte, salt string) [fpWords]uint16 {
	sum := argon2.IDKey(in, []byte(salt), fpTime, fpMemoryKiB, fpThreads, fpKeyLen)
	// Keep the top 44 bits of the first 8 bytes.
	v := binary.BigEndian.Uint64(sum) >> (64 - fpWords*fpBitsPerIdx)
	var idx [fpWords]uint16
	for i := range idx {
		shift := (fpWords - 1 - i) * fpBitsPerIdx
		idx[i] = uint16(v >> shift & (1<<fpBitsPerIdx - 1))
	}
	return idx
}
