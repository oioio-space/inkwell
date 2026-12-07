package identity

import (
	"container/list"
	"crypto/ed25519"
	"sync"

	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

const fpCacheMax = 1024

// invalidFingerprint is what [FingerprintV2] returns for an id or a key of the wrong size. "????" is in no wordlist, so it
// never matches, and never collides with, a real fingerprint.
var invalidFingerprint = [4]string{"????", "????", "????", "????"}

// fpCall is one in-flight computation shared by every caller of the same digest.
type fpCall struct {
	done chan struct{}
	idx  [4]uint16
}

// fingerprints is a bounded LRU cache of word indices by digest, with per-digest singleflight. Its mutex guards only
// the bookkeeping, never the Argon2 computation, so distinct digests compute in parallel and concurrent callers of one
// digest compute it once.
type fingerprints struct {
	compute  func([32]byte) [4]uint16
	order    *list.List // front = most recently used; values are fpEntry
	items    map[[32]byte]*list.Element
	inflight map[[32]byte]*fpCall
	mu       sync.Mutex
}

type fpEntry struct {
	digest [32]byte
	idx    [4]uint16
}

// The production cache is initialized once and never replaced by tests.
var defaultFingerprintsV2 = sync.OnceValue(func() *fingerprints { return newFingerprints(computeIndicesV2) })

// FingerprintV2 returns the four English words of a device (protocol spec §8.9.6, [fingerprint]): id is its Ed25519
// identity and key its ML-DSA-65 public key, so that a key exchanged on the way changes the words. The words are
// English whatever the interface language (decision W105). Results are cached per digest in a bounded LRU, and
// concurrent calls for the same digest share one computation. An id or a key of the wrong size gives the four "????"
// placeholders, never derived from (or cached for) the input.
func FingerprintV2(id ed25519.PublicKey, key []byte) [4]string {
	return defaultFingerprintsV2().words(id, key)
}

func newFingerprints(compute func([32]byte) [4]uint16) *fingerprints {
	return &fingerprints{
		compute:  compute,
		order:    list.New(),
		items:    map[[32]byte]*list.Element{},
		inflight: map[[32]byte]*fpCall{},
	}
}

func (f *fingerprints) len() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.order.Len()
}

// words returns the words of id and key, or the placeholders for a wrong size.
func (f *fingerprints) words(id ed25519.PublicKey, key []byte) [4]string {
	digest, err := fingerprint.Digest(id, key)
	if err != nil {
		return invalidFingerprint
	}
	return fingerprint.Words(f.get(digest))
}

// get returns the indices of digest.
func (f *fingerprints) get(digest [32]byte) [4]uint16 {
	f.mu.Lock()
	if el, ok := f.items[digest]; ok {
		f.order.MoveToFront(el)
		idx := el.Value.(fpEntry).idx
		f.mu.Unlock()
		return idx
	}
	if c, ok := f.inflight[digest]; ok {
		f.mu.Unlock()
		<-c.done
		return c.idx
	}
	c := &fpCall{done: make(chan struct{})}
	f.inflight[digest] = c
	compute := f.compute
	f.mu.Unlock()

	c.idx = compute(digest) // outside the lock: Argon2 takes 64 MiB and tens of ms

	f.mu.Lock()
	delete(f.inflight, digest)
	f.items[digest] = f.order.PushFront(fpEntry{digest: digest, idx: c.idx})
	for f.order.Len() > fpCacheMax {
		oldest := f.order.Back()
		delete(f.items, oldest.Value.(fpEntry).digest)
		f.order.Remove(oldest)
	}
	f.mu.Unlock()
	close(c.done)
	return c.idx
}

func computeIndicesV2(digest [32]byte) [4]uint16 { return fingerprint.Indices(fingerprint.Tag(digest)) }
