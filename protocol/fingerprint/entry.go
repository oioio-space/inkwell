// SPDX-License-Identifier: MPL-2.0

package fingerprint

import (
	"errors"
	"strings"
	"sync"
	"unicode"
)

// The refusals of [ParseEntry], one cause each (spec §8.9.8, decoder fingerprint_entry: why `not-a-z`, `not-a-word`,
// `count`).
var (
	// ErrNotAZ says that a word keeps a digit or a letter outside a-z once its ASCII capitals are lowered.
	ErrNotAZ = errors.New("fingerprint: a word holds a digit or a letter outside a-z")
	// ErrNotAWord says that a word designates no entry of the list.
	ErrNotAWord = errors.New("fingerprint: a word is not one of the list")
	// ErrEntryCount says that the entry is not exactly four words.
	ErrEntryCount = errors.New("fingerprint: an entry is exactly four words")
)

// EntryWhy is the `why` of a fingerprint_entry vector (spec §8.9.8) for the error [ParseEntry] returned: `not-a-z`,
// `not-a-word` or `count`, and `other` for any other error (a conformant decoder never returns one).
func EntryWhy(err error) string {
	switch {
	case errors.Is(err, ErrNotAZ):
		return "not-a-z"
	case errors.Is(err, ErrNotAWord):
		return "not-a-word"
	case errors.Is(err, ErrEntryCount):
		return "count"
	}
	return "other"
}

// entryKey is what a word of the list is recognised by: its first four letters, or the whole word when it is shorter.
func entryKey(w string) string { return w[:min(4, len(w))] }

// entryIndex maps each entry's key to its index. BIP-39 guarantees that the first four letters tell an entry, so the
// keys are distinct; a list that broke it would be refused at first use rather than read ambiguously.
var entryIndex = sync.OnceValue(func() map[string]uint16 {
	list := wordlist()
	m := make(map[string]uint16, len(list))
	for i, w := range list {
		k := entryKey(w)
		if _, dup := m[k]; dup {
			panic("fingerprint: two entries of the list share the key " + k)
		}
		m[k] = uint16(i) // #nosec G115 -- the list has 2048 entries.
	}
	return m
})

// ParseEntry reads what a person typed from the screen of the device they join (spec §8.9.6, « Saisie des mots »): it
// splits s at every code point that is neither a letter (Unicode L*) nor a decimal digit (Nd), lowers the ASCII capitals
// of each word, and finds its entry of the English list by its first four letters (the whole word when it is shorter).
// Letters past the fourth are not looked at. A word that keeps a digit or a character outside a-z is [ErrNotAZ], one
// that designates no entry [ErrNotAWord], the first such word from the left deciding; another number of words than
// four is [ErrEntryCount]. It returns the four indices, in order.
func ParseEntry(s string) ([4]uint16, error) {
	var idx []uint16
	for w := range strings.FieldsFuncSeq(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		w = lowerASCII(w)
		if strings.ContainsFunc(w, func(r rune) bool { return r < 'a' || r > 'z' }) {
			return [4]uint16{}, ErrNotAZ
		}
		i, ok := entryIndex()[entryKey(w)] // a key is four letters or a whole short word: a short word matches only itself
		if !ok {
			return [4]uint16{}, ErrNotAWord
		}
		idx = append(idx, i)
	}
	if len(idx) != words {
		return [4]uint16{}, ErrEntryCount
	}
	return [4]uint16(idx), nil
}

// lowerASCII lowers A-Z only: no locale, no Unicode folding (U+0130 stays a letter outside a-z).
func lowerASCII(s string) string {
	return strings.Map(func(r rune) rune {
		if 'A' <= r && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}
