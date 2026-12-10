package invite

import (
	"crypto/sha256"
	"encoding/binary"
	"io"
	"sync"

	p "github.com/oioio-space/inkwell/protocol/invite"
)

// ErrEntryIllegible is what a person's entry is when it is not four words of the list (spec §8.9.6, « Saisie des mots »):
// nothing is connected and nothing is sent.
var ErrEntryIllegible = p.ErrEntryIllegible

// ErrWordsDiffer is what an Ask ends with when the words of the connection's identity and proven key are not those the
// person typed: nothing was written, and the request is not tried again (spec §8.9.6, AV-1; §8.2.3, IV-5).
var ErrWordsDiffer = p.ErrWordsDiffer

// CheckEntry reports whether entry reads as four words of the list: nil, or [ErrEntryIllegible].
var CheckEntry = p.CheckEntry

// verdictSize bounds the verdicts kept: a request is tried at most RetryAttempts times, one person asks one host.
const verdictSize = 8

// verdicts remembers the verdict of the last comparisons, by everything they depend on: Argon2id costs 64 MiB and tens
// of milliseconds a time, and an attempt that follows another, with the same connection identity, key and entry, asks
// the same question. A verdict is a function of its whole input, so a retry on a connection that proves another key
// finds no verdict and compares again (AV-1: every attempt compares).
var verdicts struct {
	order [][sha256.Size]byte // oldest first
	byKey map[[sha256.Size]byte]error
	mu    sync.Mutex
}

// verdictKey digests what [p.AskCheck] reads, each field with its length, so that no two inputs share a key.
func verdictKey(host, provenKey []byte, entry string) [sha256.Size]byte {
	h := sha256.New()
	var n [4]byte
	length := func(size int) {
		binary.BigEndian.PutUint32(n[:], uint32(size)) // #nosec G115 -- a field is at most a few KiB.
		_, _ = h.Write(n[:])
	}
	length(len(host))
	_, _ = h.Write(host)
	length(len(provenKey))
	_, _ = h.Write(provenKey)
	length(len(entry))
	_, _ = io.WriteString(h, entry)
	return [sha256.Size]byte(h.Sum(nil))
}

// askCheck is [p.AskCheck] with the verdicts of the last comparisons remembered. An entry that does not read is judged
// first, before any key is hashed, and never remembered.
func askCheck(host, provenKey []byte, entry string) error {
	if err := p.CheckEntry(entry); err != nil {
		return err
	}
	k := verdictKey(host, provenKey, entry)
	verdicts.mu.Lock()
	err, ok := verdicts.byKey[k]
	verdicts.mu.Unlock()
	if ok {
		return err
	}
	err = p.AskCheck(host, provenKey, entry)
	verdicts.mu.Lock()
	defer verdicts.mu.Unlock()
	if verdicts.byKey == nil {
		verdicts.byKey = make(map[[sha256.Size]byte]error, verdictSize)
	}
	if _, kept := verdicts.byKey[k]; !kept {
		if len(verdicts.order) == verdictSize {
			delete(verdicts.byKey, verdicts.order[0])
			verdicts.order = verdicts.order[1:]
		}
		verdicts.order = append(verdicts.order, k)
		verdicts.byKey[k] = err
	}
	return err
}
