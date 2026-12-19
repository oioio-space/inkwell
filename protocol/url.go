// SPDX-License-Identifier: MPL-2.0

package protocol

import (
	"bytes"
	"crypto/sha256"
	"strings"
)

// documentURLPrefix starts every document URL (§9.2.4 DU-1).
const documentURLPrefix = "automerge:"

const (
	// checksumBytes is the size of a base58check checksum.
	checksumBytes = 4
	// headBytes is the size of a change hash named by a node URL's heads (§9.2.4 DU-2).
	headBytes = 32
	// maxHeadChars bounds one encoded head: the base58 of 36 bytes has at most 50 digits.
	maxHeadChars = 50
)

// base58Index maps an ASCII byte to its digit in the Bitcoin alphabet, or 0xff outside it.
var base58Index = func() (t [256]byte) {
	for i := range t {
		t[i] = 0xff
	}
	for i, c := range "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz" {
		t[c] = byte(i)
	}
	return t
}()

// ParseDocumentURL returns the documentId of s when s is a DU-1 document URL (spec §9.2.4): "automerge:" then the
// base58check of exactly [DocumentIDPayloadBytes] bytes, [MinDocumentURLBytes] to [MaxDocumentURLBytes] bytes in
// all. The length is tested before any decoding, so the work is bounded whatever s is.
func ParseDocumentURL(s string) (id string, ok bool) {
	if len(s) < MinDocumentURLBytes || len(s) > MaxDocumentURLBytes {
		return "", false
	}
	id, ok = strings.CutPrefix(s, documentURLPrefix)
	if !ok || !base58Check(id, DocumentIDPayloadBytes) {
		return "", false
	}
	return id, true
}

// ParseNodeURL returns the documentId of s when s is a DU-2 node URL (spec §9.2.4): a document URL, optionally
// followed by "#" and zero or more "|"-separated heads, each the base58check of a 32-byte change hash, at most
// [MaxNodeURLBytes] bytes in all. Its heads are checked, then ignored: they name a version, never another document.
func ParseNodeURL(s string) (id string, ok bool) {
	if len(s) > MaxNodeURLBytes {
		return "", false
	}
	doc, heads, hasHeads := strings.Cut(s, "#")
	if id, ok = ParseDocumentURL(doc); !ok || !hasHeads || heads == "" {
		return id, ok
	}
	for head := range strings.SplitSeq(heads, "|") {
		if len(head) > maxHeadChars || !base58Check(head, headBytes) {
			return "", false
		}
	}
	return id, true
}

// base58Check reports whether s is the base58 encoding of size bytes followed by the first four bytes of their
// double SHA-256. Callers bound len(s), so the decode is at most a few hundred byte operations.
func base58Check(s string, size int) bool {
	var buf [headBytes + checksumBytes]byte
	raw, ok := decodeBase58(s, buf[:size+checksumBytes])
	if !ok || len(raw) != size+checksumBytes {
		return false
	}
	first := sha256.Sum256(raw[:size])
	second := sha256.Sum256(first[:])
	return bytes.Equal(second[:checksumBytes], raw[size:])
}

// decodeBase58 decodes s (Bitcoin alphabet, each leading '1' a zero byte) into the end of buf and returns the
// decoded bytes; ok is false when s is empty, holds a byte outside the alphabet, or decodes to more than len(buf)
// bytes.
func decodeBase58(s string, buf []byte) (out []byte, ok bool) {
	if s == "" {
		return nil, false
	}
	clear(buf)
	zeros := 0
	for zeros < len(s) && s[zeros] == '1' {
		zeros++
	}
	for i := zeros; i < len(s); i++ {
		carry := uint(base58Index[s[i]])
		if carry == 0xff {
			return nil, false
		}
		for j := len(buf) - 1; j >= 0; j-- {
			carry += 58 * uint(buf[j])
			buf[j] = byte(carry) // #nosec G115 -- keeps the low byte on purpose; the rest carries on.
			carry >>= 8
		}
		if carry != 0 {
			return nil, false
		}
	}
	significant := len(buf)
	for significant > 0 && buf[len(buf)-significant] == 0 {
		significant--
	}
	if zeros+significant > len(buf) {
		return nil, false
	}
	return buf[len(buf)-significant-zeros:], true
}
