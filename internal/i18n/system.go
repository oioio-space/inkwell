package i18n

import (
	"strings"

	"golang.org/x/text/language"
)

// SystemList returns the languages a POSIX environment asks for, in preference order (rule L-1, after gettext's
// rules): the locale is the first non-empty of LC_ALL, LC_MESSAGES and LANG, and C when all are empty; for C, POSIX
// or C.<charset> the list is empty and LANGUAGE is ignored; otherwise LANGUAGE's colon-separated entries, then the
// locale. Two departures from glibc, declared in the plan's §6: C.<charset> disables LANGUAGE too, and the locale
// follows LANGUAGE's entries. Each entry is a BCP 47 tag; one that does not parse is skipped.
func SystemList(getenv func(string) string) []string {
	locale := getenv("LC_ALL")
	if locale == "" {
		locale = getenv("LC_MESSAGES")
	}
	if locale == "" {
		locale = getenv("LANG")
	}
	if isC(locale) {
		return nil
	}
	var out []string
	for e := range strings.SplitSeq(getenv("LANGUAGE"), ":") {
		if t, ok := posixTag(e); ok {
			out = append(out, t)
		}
	}
	if t, ok := posixTag(locale); ok {
		out = append(out, t)
	}
	return out
}

// hasLocale reports whether the environment names a locale of its own (an explicit choice that wins on every
// system, the plan's §6).
func hasLocale(getenv func(string) string) bool {
	for _, k := range []string{"LC_ALL", "LC_MESSAGES", "LANG", "LANGUAGE"} {
		if getenv(k) != "" {
			return true
		}
	}
	return false
}

func isC(locale string) bool {
	return locale == "" || locale == "C" || locale == "POSIX" || strings.HasPrefix(locale, "C.")
}

// posixTag turns a POSIX locale name ll_CC.charset@modifier into a BCP 47 tag: the charset and the modifier
// dropped, but @latin and @cyrillic, which name a script.
func posixTag(name string) (string, bool) {
	script := ""
	if base, mod, ok := strings.Cut(name, "@"); ok {
		name = base
		switch mod {
		case "latin":
			script = "Latn"
		case "cyrillic":
			script = "Cyrl"
		}
	}
	name, _, _ = strings.Cut(name, ".")
	if name == "" || isC(name) {
		return "", false
	}
	lang, region, _ := strings.Cut(strings.ReplaceAll(name, "-", "_"), "_")
	s := lang
	if script != "" {
		s += "-" + script
	}
	if region != "" {
		s += "-" + region
	}
	t, err := language.Parse(s)
	if err != nil {
		return "", false
	}
	return t.String(), true
}
