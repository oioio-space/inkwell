// SPDX-License-Identifier: MPL-2.0

package fingerprint_test

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol/fingerprint"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// TestParseEntryVectors (« Saisie des mots », spec §8.9.6; T1): every fingerprint_entry case of fingerprint.json is read
// as the vector says, by id: the four indices of an accepted entry, or the one cause of a refused one.
func TestParseEntryVectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("fingerprint.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			ID      string `json:"id"`
			Decoder string `json:"decoder"`
			Verdict string `json:"verdict"`
			Context struct {
				Entry string `json:"entry"`
			} `json:"context"`
			Expect struct {
				Indices [4]uint16 `json:"indices"`
				Why     string    `json:"why"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range file.Vectors {
		if v.Decoder != "fingerprint_entry" {
			continue
		}
		n++
		t.Run(v.ID, func(t *testing.T) {
			got, err := fingerprint.ParseEntry(v.Context.Entry)
			switch v.Verdict {
			case "accept":
				if err != nil || got != v.Expect.Indices {
					t.Errorf("ParseEntry(%q) = %v, %v; want %v", v.Context.Entry, got, err, v.Expect.Indices)
				}
			case "reject":
				if err == nil || fingerprint.EntryWhy(err) != v.Expect.Why {
					t.Errorf("ParseEntry(%q) = %v, %v; want the refusal %q", v.Context.Entry, got, err, v.Expect.Why)
				}
			default:
				t.Fatalf("verdict %q", v.Verdict)
			}
		})
	}
	if n != 18 {
		t.Errorf("%d fingerprint_entry vectors, want the 18 of the block", n)
	}
}

// TestParseEntryReadsIndices: the words of every index, typed in full, in their four-letter prefix and in upper case,
// are read back as that index (BIP-39: the first four letters tell the entry, so the reading is injective on them).
func TestParseEntryReadsIndices(t *testing.T) {
	for i := range 2048 {
		idx := [4]uint16{uint16(i), uint16((i + 1) % 2048), uint16((i + 700) % 2048), uint16((i + 1500) % 2048)}
		w := fingerprint.Words(idx)
		short := func(s string) string { return s[:min(4, len(s))] }
		for name, entry := range map[string]string{
			"full":   strings.Join(w[:], " "),
			"prefix": strings.Join([]string{short(w[0]), short(w[1]), short(w[2]), short(w[3])}, " "),
			"upper":  strings.ToUpper(strings.Join(w[:], "-")),
		} {
			if got, err := fingerprint.ParseEntry(entry); err != nil || got != idx {
				t.Fatalf("ParseEntry(%s %q) = %v, %v; want %v", name, entry, got, err, idx)
			}
		}
	}
}

// FuzzParseEntry (vectors.md §4): reading never panics; an accepted entry gives four indices under 2048; the words of
// those indices read again give the same indices; four list words separated by spaces are always accepted.
func FuzzParseEntry(f *testing.F) {
	for _, s := range []string{
		"expect maid patient cushion", "EXPECT Maid PATIENT cushion", " expect·maid, patient-cushion\n", "expe maid pati cush",
		"expectation maid patients cushy", "act add zoo abandon", "acti maid patient cushion", "expect maid patient",
		"expect maid patient cushion zoo", "", " · , ", "expx maid patient cushion", "exp maid patient cushion",
		"élève maid patient cushion", "expect ma1d patient cushion", "ｅｘｐｅｃｔ maid patient cushion",
		"EXPECT MAİD PATIENT CUSHION",
	} {
		f.Add(s, uint16(1), uint16(2), uint16(3), uint16(4))
	}
	f.Fuzz(func(t *testing.T, entry string, a, b, c, d uint16) {
		if got, err := fingerprint.ParseEntry(entry); err == nil {
			if slices.ContainsFunc(got[:], func(i uint16) bool { return i >= 2048 }) {
				t.Fatalf("ParseEntry(%q) = %v: an index is past 2047", entry, got)
			}
			w := fingerprint.Words(got)
			if again, err := fingerprint.ParseEntry(strings.Join(w[:], " ")); err != nil || again != got {
				t.Fatalf("the words of %v read again give %v, %v", got, again, err)
			}
		}
		idx := [4]uint16{a % 2048, b % 2048, c % 2048, d % 2048}
		w := fingerprint.Words(idx)
		if got, err := fingerprint.ParseEntry(strings.Join(w[:], " ")); err != nil || got != idx {
			t.Fatalf("four list words %q read as %v, %v; want %v", w, got, err, idx)
		}
	})
}

// TestParseEntryUnicodeEdges (« Saisie des mots », spec §8.9.6): what separates words is judged by Unicode category, what
// a word may hold by ASCII. A superscript digit (U+00B2, category No, not Nd) is neither a letter nor a decimal digit, so
// it separates; the Kelvin sign (U+212A) is a letter that Unicode lowers to an ASCII k, which the ASCII-only lowering
// does not, so it is outside a-z. Neither is in the vectors, which are fixed.
func TestParseEntryUnicodeEdges(t *testing.T) {
	want := [4]uint16{642, 1072, 1288, 435} // expect maid patient cushion
	indexOf := func(word string) uint16 {
		for i := range uint16(2048) {
			if fingerprint.Words([4]uint16{i})[0] == word {
				return i
			}
		}
		t.Fatalf("%q is not in the list", word)
		return 0
	}
	for name, tc := range map[string]struct {
		entry string
		idx   [4]uint16
		err   error
	}{
		"superscript digit separates":     {entry: "expect²maid patient cushion", idx: want},
		"superscript digit after a word":  {entry: "expect² maid patient cushion", idx: want},
		"Kelvin sign is not a-z":          {entry: "Kite maid patient cushion", err: fingerprint.ErrNotAZ},
		"Kelvin sign inside a word":       {entry: "expect maid patient cusKion", err: fingerprint.ErrNotAZ},
		"ASCII k is the word":             {entry: "kite maid patient cushion", idx: [4]uint16{indexOf("kite"), 1072, 1288, 435}},
		"fullwidth digit is a digit (Nd)": {entry: "expect maid pa１ient cushion", err: fingerprint.ErrNotAZ},
		"digit after the fourth letter":   {entry: "expe1 maid patient cushion", err: fingerprint.ErrNotAZ},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := fingerprint.ParseEntry(tc.entry)
			if !errors.Is(err, tc.err) || (err == nil && got != tc.idx) {
				t.Errorf("ParseEntry(%q) = %v, %v; want %v, %v", tc.entry, got, err, tc.idx, tc.err)
			}
		})
	}
}
