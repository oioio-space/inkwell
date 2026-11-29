// Package i18n is the interface language on the Go side (docs/plans/2026-11-29-i18n1b-language.md): the catalogs
// the webview also reads, the negotiation of the language against the system's list, its fallback chain, the
// person's choice, the texts Go shows without a webview (native.* keys) and the codes of the errors the webview
// writes. The webview never negotiates: it takes this package's answer from the page (rule L-2).
package i18n

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"golang.org/x/text/language"
)

// Source is the catalog every other is checked against: a catalog is offered only when its keys are exactly the
// source's (rule L-4).
const Source = "fr"

// Default is the answer when nothing in the system's list matches, and the chain's last but one (rule L-2, L-3).
const Default = "en"

// Catalogs are the interface's catalogs found in a file system, and the languages they offer.
type Catalogs struct {
	messages map[string]map[string]string // by tag, only the offered catalogs
	offered  []language.Tag               // in tag order; offered[i].String() is a key of messages
	matcher  language.Matcher
}

// Load reads every *.json file of fsys (the catalogs, flat JSON of MF2 strings, named by their BCP 47 tag) and
// keeps the complete ones: those whose keys are exactly the source's. Adding a catalog needs no code (rule L-4).
func Load(fsys fs.FS) (*Catalogs, error) {
	names, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	all := map[string]map[string]string{}
	for _, name := range names {
		b, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		var m map[string]string
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, fmt.Errorf("i18n: catalog %s: %w", name, err)
		}
		all[strings.TrimSuffix(path.Base(name), ".json")] = m
	}
	source, ok := all[Source]
	if !ok {
		return nil, errors.New("i18n: no source catalog " + Source + ".json")
	}
	c := &Catalogs{messages: map[string]map[string]string{}}
	for tag, m := range all {
		t, err := language.Parse(tag)
		if err != nil || t.String() != tag || !sameKeys(m, source) {
			continue // not a catalog of a language, or incomplete: not offered
		}
		c.messages[tag] = m
		c.offered = append(c.offered, t)
	}
	slices.SortFunc(c.offered, func(a, b language.Tag) int { return strings.Compare(a.String(), b.String()) })
	if _, ok := c.messages[Default]; !ok {
		return nil, errors.New("i18n: no complete " + Default + ".json")
	}
	c.matcher = language.NewMatcher(c.offered)
	return c, nil
}

func sameKeys(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

// Offered returns the tags of the complete catalogs, in tag order.
func (c *Catalogs) Offered() []string {
	out := make([]string, len(c.offered))
	for i, t := range c.offered {
		out[i] = t.String()
	}
	return out
}

// Has reports whether tag is an offered catalog.
func (c *Catalogs) Has(tag string) bool {
	_, ok := c.messages[tag]
	return ok
}

// Negotiate returns the offered tag for prefs, the system's or the request's list in preference order (rule L-2):
// each tag in turn is matched, and the first match at confidence High or Exact wins; the answer is the offered
// catalog's own tag (the matcher's returned tag carries the region as -u-rg-…). No match gives [Default].
func (c *Catalogs) Negotiate(prefs []string) string {
	for _, p := range prefs {
		t, err := language.Parse(p)
		if err != nil {
			continue
		}
		if _, i, conf := c.matcher.Match(t); conf >= language.High {
			return c.offered[i].String()
		}
	}
	return Default
}

// Chain returns the catalogs a key is looked up in for the answer tag (rule L-3): tag, its CLDR parents, then
// [Default], then [Source], each once and only when offered.
func (c *Catalogs) Chain(tag string) []string {
	var out []string
	add := func(s string) {
		if c.Has(s) && !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	if t, err := language.Parse(tag); err == nil {
		for ; t != language.Und; t = t.Parent() {
			add(t.String())
		}
	}
	add(Default)
	add(Source)
	return out
}

// Message returns the source text of key along chain, and whether one holds it.
func (c *Catalogs) Message(chain []string, key string) (string, bool) {
	for _, tag := range chain {
		if m, ok := c.messages[tag][key]; ok {
			return m, true
		}
	}
	return "", false
}

// rightToLeft are CLDR's right-to-left scripts (ISO 15924 codes).
var rightToLeft = strings.Fields("Adlm Arab Aran Armi Avst Chrs Cprt Elym Hatr Hebr Hung Khar Lydi Mand Mani Mend Merc " +
	"Mero Narb Nbat Nkoo Orkh Ougr Palm Phli Phlp Phnx Prti Rohg Samr Sarb Sogd Sogo Syrc Thaa Yezi")

// Dir returns "rtl" when the likely script of tag is right-to-left, else "ltr" (rule L-6).
func Dir(tag string) string {
	t, err := language.Parse(tag)
	if err != nil {
		return "ltr"
	}
	if s, _ := t.Script(); slices.Contains(rightToLeft, s.String()) {
		return "rtl"
	}
	return "ltr"
}
