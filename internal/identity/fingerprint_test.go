package identity_test

import (
	"bytes"
	"crypto/ed25519"
	"testing"
	"unicode"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/protocol"
)

func fixedKey() ed25519.PublicKey {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

func TestFingerprintV2Golden(t *testing.T) {
	id, key := fixedKey(), bytes.Repeat([]byte{0x5a}, protocol.BoundKeyBytes)
	tests := []struct {
		lang string
		want [4]string
	}{
		// The upstream French list is NFKD-normalised: é is "é".
		{"fr", [4]string{"e\u0301le\u0300ve", "jambe", "musicien", "compact"}},
		{"en", [4]string{"expect", "maid", "patient", "cushion"}},
	}
	for _, tc := range tests {
		t.Run(tc.lang, func(t *testing.T) {
			got := identity.FingerprintV2(id, key, tc.lang)
			if got != tc.want {
				t.Errorf("FingerprintV2(fixed device, %q) = %q, want %q", tc.lang, got, tc.want)
			}
			if again := identity.FingerprintV2(id, key, tc.lang); again != got {
				t.Errorf("FingerprintV2 cached call = %q, want %q", again, got)
			}
		})
	}
}

func TestWordlists2048Unique4Prefix(t *testing.T) {
	for _, lang := range []string{"fr", "en"} {
		t.Run(lang, func(t *testing.T) {
			words := identity.Wordlist(lang)
			if len(words) != 2048 {
				t.Fatalf("Wordlist(%q) has %d words, want 2048", lang, len(words))
			}
			seen := map[string]bool{}
			prefixes := map[string]string{}
			for _, w := range words {
				if w == "" {
					t.Fatalf("Wordlist(%q) contains an empty word", lang)
				}
				if seen[w] {
					t.Errorf("duplicate word %q", w)
				}
				seen[w] = true
				// Upstream lists are NFKD: ignore combining accents.
				var r []rune
				for _, c := range w {
					if !unicode.IsMark(c) {
						r = append(r, c)
					}
				}
				p := string(r[:min(4, len(r))])
				if prev, dup := prefixes[p]; dup {
					t.Errorf("words %q and %q share 4-letter prefix %q", prev, w, p)
				}
				prefixes[p] = w
			}
		})
	}
}
