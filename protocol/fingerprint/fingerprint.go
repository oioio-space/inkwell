// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"crypto/sha256"
	_ "embed" // the BIP-39 English list
	"encoding/binary"
	"errors"
	"strings"
	"sync"

	"golang.org/x/crypto/argon2"

	"github.com/oioio-space/inkwell/protocol"
)

const (
	// Domain prefixes the digest (spec §8.9.6).
	Domain = "inkwell/fingerprint/v2"
	// Salt is the Argon2id salt: a domain label, not a secret (the input is a 256-bit digest, not a password).
	Salt = "inkwell-fp-v2"
	// IdentityBytes is the size of the Ed25519 identity a digest covers.
	IdentityBytes = 32

	tagBytes     = 8
	words        = 4
	bitsPerIndex = 11
	// argon2 parameters of spec §8.9.6: t = 1 pass, m = 64 MiB, p = 1 lane (RFC 9106).
	argonTime    = 1
	argonMemory  = 64 * 1024
	argonThreads = 1
)

// ErrSize is returned for an identity or a key of the wrong size.
var ErrSize = errors.New("fingerprint: wrong identity or key size")

//go:embed wordlist/en.txt
var wordlistRaw string

var wordlist = sync.OnceValue(func() []string {
	var list []string
	for line := range strings.SplitSeq(wordlistRaw, "\n") {
		if w := strings.TrimSpace(line); w != "" {
			list = append(list, w)
		}
	}
	return list
})

// Digest returns SHA-256(Domain || id || key) for the Ed25519 identity id (32 bytes) and the ML-DSA-65 key key
// (protocol.BoundKeyBytes): the key proven on the link for a host, the key held for a joiner. Any other size is
// [ErrSize].
func Digest(id, key []byte) ([32]byte, error) {
	if len(id) != IdentityBytes || len(key) != protocol.BoundKeyBytes {
		return [32]byte{}, ErrSize
	}
	h := sha256.New()
	h.Write([]byte(Domain))
	h.Write(id)
	h.Write(key)
	return [32]byte(h.Sum(nil)), nil
}

// Tag returns the 8-byte Argon2id tag of digest under [Salt].
func Tag(digest [32]byte) [8]byte {
	return [8]byte(argon2.IDKey(digest[:], []byte(Salt), argonTime, argonMemory, argonThreads, tagBytes))
}

// Indices returns the four 11-bit word indices of tag: its top 44 bits read big-endian, the first word from the
// most significant bits.
func Indices(tag [8]byte) [4]uint16 {
	v := binary.BigEndian.Uint64(tag[:]) >> (64 - words*bitsPerIndex)
	var idx [words]uint16
	for k := range idx {
		idx[k] = uint16(v >> (bitsPerIndex * (words - 1 - k)) & (1<<bitsPerIndex - 1))
	}
	return idx
}

// Words returns the English words at idx: entries of the BIP-39 English list (2048 lowercase ASCII words, SHA-256 pinned
// by spec §8.9.6). An index above 2047 cannot come from [Indices].
func Words(idx [4]uint16) [4]string {
	list := wordlist()
	var out [words]string
	for k, i := range idx {
		out[k] = list[i]
	}
	return out
}
