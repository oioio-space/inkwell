// SPDX-License-Identifier: MPL-2.0

package invite

import (
	"strings"
	"unicode"
)

// MaxNameRunes is the most code points of a cleaned name (§8.9.1 « Nettoyage d'un nom »).
const MaxNameRunes = 40

// CleanName makes s safe to display as a name, by the normative rule of §8.9.1: only letters (Unicode L*), decimal
// digits (Nd), the space and "-_.[]" are kept; the spaces at both ends go; the first [MaxNameRunes] code points are
// kept, then the spaces at the end go again. The result may be empty. It removes control characters, bidirectional
// marks and isolates and invisible characters, so a name cannot pass for another by what is not seen, nor change the
// layout. It applies to what comes from another machine: the strings of a Hello, the name of an Ask or a Redeem.
func CleanName(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" -_.[]", r) {
			return r
		}
		return -1
	}, s)
	s = strings.Trim(s, " ")
	if r := []rune(s); len(r) > MaxNameRunes {
		s = strings.TrimRight(string(r[:MaxNameRunes]), " ")
	}
	return s
}
