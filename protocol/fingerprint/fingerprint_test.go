// SPDX-License-Identifier: MPL-2.0

package fingerprint_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

// The golden case of spec §8.9.6 (vectors fp-golden): identity of the seed 00..1f, key 1952 x 0x5a.
func goldenInput(t *testing.T) (id, key []byte) {
	t.Helper()
	id, err := hex.DecodeString("03a107bff3ce10be1d70dd18e74bc09967e4d6309ba50d5f1ddc8664125531b8")
	if err != nil {
		t.Fatal(err)
	}
	return id, bytes.Repeat([]byte{0x5a}, protocol.BoundKeyBytes)
}

func TestDeriveGolden(t *testing.T) {
	id, key := goldenInput(t)
	digest, err := fingerprint.Digest(id, key)
	if err != nil {
		t.Fatalf("Digest(golden) = %v", err)
	}
	if got, want := hex.EncodeToString(digest[:]), "d9586fc9aec080a2efcad90ffdebee01ce7107cbb809ffa684cf0c787fac2ac1"; got != want {
		t.Errorf("Digest = %s, want %s", got, want)
	}
	tag := fingerprint.Tag(digest)
	if got, want := hex.EncodeToString(tag[:]), "5050c2841b3cd472"; got != want {
		t.Errorf("Tag = %s, want %s", got, want)
	}
	idx := fingerprint.Indices(tag)
	if want := [4]uint16{642, 1072, 1288, 435}; idx != want {
		t.Errorf("Indices = %v, want %v", idx, want)
	}
	if got, want := fingerprint.Words(idx), [4]string{"expect", "maid", "patient", "cushion"}; got != want {
		t.Errorf("Words = %q, want %q", got, want)
	}
}

func TestDigestSizes(t *testing.T) {
	id, key := goldenInput(t)
	for name, c := range map[string]struct{ id, key []byte }{
		"short id": {id[:31], key}, "long id": {append(slices.Clone(id), 0), key},
		"short key": {id, key[:protocol.BoundKeyBytes-1]}, "long key": {id, append(slices.Clone(key), 0)}, "no key": {id, nil},
	} {
		if _, err := fingerprint.Digest(c.id, c.key); err == nil {
			t.Errorf("Digest(%s) = nil error, want ErrSize", name)
		}
	}
}

func TestDigestCoversEveryByte(t *testing.T) {
	id, key := goldenInput(t)
	want := func() [32]byte { d, _ := fingerprint.Digest(id, key); return d }()
	for _, i := range []int{0, 31} {
		id2 := slices.Clone(id)
		id2[i] ^= 1
		if d, _ := fingerprint.Digest(id2, key); d == want {
			t.Errorf("flipping bit of id[%d] leaves the digest unchanged", i)
		}
	}
	for _, i := range []int{0, protocol.BoundKeyBytes - 1} {
		key2 := slices.Clone(key)
		key2[i] ^= 1
		if d, _ := fingerprint.Digest(id, key2); d == want {
			t.Errorf("flipping bit of key[%d] leaves the digest unchanged", i)
		}
	}
}

// list returns the whole English list, read through [fingerprint.Words].
func list() []string {
	out := make([]string, 2048)
	for i := range out {
		out[i] = fingerprint.Words([4]uint16{uint16(i)})[0]
	}
	return out
}

func TestWordlist(t *testing.T) {
	words := list()
	file := strings.Join(words, "\n") + "\n"
	sum := sha256.Sum256([]byte(file))
	if got, want := hex.EncodeToString(sum[:]), "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda"; got != want {
		t.Errorf("SHA-256 of the list = %s, want the BIP-39 English list %s", got, want)
	}
	for i, w := range map[int]string{0: "abandon", 1: "ability", 1024: "length", 2047: "zoo"} {
		if words[i] != w {
			t.Errorf("list[%d] = %q, want %q", i, words[i], w)
		}
	}
	prefixes := map[string]string{}
	for _, w := range words {
		for _, c := range w {
			if c < 'a' || c > 'z' {
				t.Fatalf("word %q is not lowercase ASCII", w)
			}
		}
		p := w[:min(4, len(w))]
		if prev, dup := prefixes[p]; dup {
			t.Errorf("words %q and %q share the 4-letter prefix %q", prev, w, p)
		}
		prefixes[p] = w
	}
}

func TestIndicesWindow(t *testing.T) {
	for _, c := range []struct {
		tag  string
		want [4]uint16
	}{
		{"0000000000000000", [4]uint16{}},
		{"ffffffffffffffff", [4]uint16{2047, 2047, 2047, 2047}},
		{"8000000000000000", [4]uint16{1024, 0, 0, 0}},
		{"0000000000100000", [4]uint16{0, 0, 0, 1}},
		{"00000000000fffff", [4]uint16{}},
	} {
		raw, _ := hex.DecodeString(c.tag)
		if got := fingerprint.Indices([8]byte(raw)); got != c.want {
			t.Errorf("Indices(%s) = %v, want %v", c.tag, got, c.want)
		}
	}
}

func TestDigestIsSHA256OfDomainIDKey(t *testing.T) {
	id, key := goldenInput(t)
	want := sha256.Sum256(slices.Concat([]byte(fingerprint.Domain), id, key))
	if got, _ := fingerprint.Digest(id, key); got != want {
		t.Errorf("Digest = %x, want SHA-256(domain || id || key) = %x", got, want)
	}
}
