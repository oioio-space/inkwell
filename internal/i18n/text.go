package i18n

import (
	"errors"
	"fmt"
	"strings"
)

const (
	fsi = '\u2068' // first strong isolate
	pdi = '\u2069' // pop directional isolate
)

// part is a piece of a simple pattern: literal text, or the variable name when isVar.
type part struct {
	text  string
	isVar bool
}

// parseSimple parses an MF2 simple pattern made of text and {$name} placeholders only (rule L-10: native.* keys
// have no declaration, function, literal or markup). Escapes are MF2's: \\, \{ and \}.
func parseSimple(pattern string) ([]part, error) {
	if strings.HasPrefix(pattern, ".") {
		return nil, errors.New("a declaration or a .match is not a simple pattern")
	}
	var parts []part
	var text strings.Builder
	for i := 0; i < len(pattern); i++ {
		switch c := pattern[i]; c {
		case '\\':
			if i+1 == len(pattern) || !strings.ContainsRune(`\{}|`, rune(pattern[i+1])) {
				return nil, fmt.Errorf("bad escape at %d", i)
			}
			i++
			text.WriteByte(pattern[i])
		case '}':
			return nil, fmt.Errorf("unmatched } at %d", i)
		case '{':
			end := strings.IndexByte(pattern[i:], '}')
			if end < 0 {
				return nil, fmt.Errorf("unclosed { at %d", i)
			}
			name := strings.TrimSpace(pattern[i+1 : i+end])
			if !strings.HasPrefix(name, "$") || !isName(name[1:]) {
				return nil, fmt.Errorf("{%s} is not a variable: only {$name} is allowed", name)
			}
			if text.Len() > 0 {
				parts = append(parts, part{text: text.String()})
				text.Reset()
			}
			parts = append(parts, part{text: name[1:], isVar: true})
			i += end
		default:
			text.WriteByte(c)
		}
	}
	if text.Len() > 0 {
		parts = append(parts, part{text: text.String()})
	}
	return parts, nil
}

func isName(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		letter := r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z'
		if !letter && r != '_' && r != '-' && r != '.' && (i == 0 || r < '0' || r > '9') {
			return false
		}
	}
	return true
}

// format fills parts with args, each value isolated by [Isolate] for an interface of direction dir.
func format(parts []part, args map[string]string, dir string) (string, error) {
	var b strings.Builder
	for _, p := range parts {
		if !p.isVar {
			b.WriteString(p.text)
			continue
		}
		v, ok := args[p.text]
		if !ok {
			return "", fmt.Errorf("missing argument $%s", p.text)
		}
		b.WriteString(Isolate(v, dir))
	}
	return b.String(), nil
}

// Isolate is rule I-7 of I18N1-a for Go's texts: the value's embeddings and overrides, unmatched PDIs and unclosed
// isolate initiators are removed (UAX #9 BD9); then it is wrapped in FSI…PDI when the interface is right-to-left,
// the value holds a right-to-left code point, or a balanced isolate of its own; else it is inserted as is.
func Isolate(value, dir string) string {
	runes := []rune(strings.Map(func(r rune) rune {
		if r >= '\u202A' && r <= '\u202E' {
			return -1
		}
		return r
	}, value))
	var open []int
	drop := map[int]bool{}
	paired := false
	for i, r := range runes {
		switch {
		case r >= '\u2066' && r <= '\u2068':
			open = append(open, i)
		case r == pdi:
			if len(open) == 0 {
				drop[i] = true
			} else {
				open = open[:len(open)-1]
				paired = true
			}
		}
	}
	for _, i := range open {
		drop[i] = true
	}
	var b strings.Builder
	rtl := false
	for i, r := range runes {
		if drop[i] {
			continue
		}
		rtl = rtl || rightToLeftRune(r)
		b.WriteRune(r)
	}
	text := b.String()
	if dir != "rtl" && !paired && !rtl {
		return text
	}
	return string(fsi) + text + string(pdi)
}

// rightToLeftRune reports a code point where Unicode's default Bidi_Class is R, AL or AN, or the right-to-left mark
// (the ranges of I18N1-a's format.ts).
func rightToLeftRune(r rune) bool {
	return r >= 0x0590 && r <= 0x08FF || r == 0x200F || r >= 0xFB1D && r <= 0xFDFF || r >= 0xFE70 && r <= 0xFEFF ||
		r >= 0x10800 && r <= 0x10FFF || r >= 0x1E800 && r <= 0x1EFFF
}
