// SPDX-License-Identifier: MPL-2.0

package linkproof

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/internal/testutil"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

type end struct {
	ml *mldsa.PrivateKey
	ed ed25519.PrivateKey
}

func newEnd(t testing.TB, seed byte) end {
	t.Helper()
	s := sha256.Sum256([]byte{'l', 'p', seed})
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), s[:])
	if err != nil {
		t.Fatal(err)
	}
	return end{ml: ml, ed: ed25519.NewKeyFromSeed(s[:])}
}

func (e end) id() ed25519.PublicKey { return e.ed.Public().(ed25519.PublicKey) }

func (e end) key() []byte { return e.ml.PublicKey().Bytes() }

func (e end) prove(t testing.TB, role Role, b Binding) []byte {
	t.Helper()
	p, err := Sign(e.ml, e.ed, role, b)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func exporter(tag string) []byte { h := sha256.Sum256([]byte(tag)); return h[:] }

type lpCase struct {
	ID      string            `json:"id"`
	Input   string            `json:"input_hex"`
	Verdict string            `json:"verdict"`
	Decoder string            `json:"decoder"`
	Context map[string]string `json:"context"`
}

func linkProofCases(t testing.TB) []lpCase {
	t.Helper()
	data, err := vectors.FS.ReadFile("linkproof.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []lpCase `json:"vectors"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var out []lpCase
	for _, v := range f.Vectors {
		if v.Decoder == "link_proof+verify" { // the scope scripts (link_scope) have their own runner
			out = append(out, v)
		}
	}
	return out
}

// caseInputs turns a linkproof.json context into Verify's arguments.
func caseInputs(t testing.TB, c lpCase) (Role, Binding, Expect) {
	t.Helper()
	b := Binding{Exporter: testutil.Unhex(t, c.Context["cb_hex"]), Client: testutil.Unhex(t, c.Context["client_hex"]), Server: testutil.Unhex(t, c.Context["server_hex"])}
	own := Client
	if c.Context["verifier_role"] == "server" {
		own = Server
	}
	var e Expect
	if k, ok := c.Context["expected_key_hex"]; ok {
		e.Key = testutil.Unhex(t, k)
	}
	if k, ok := c.Context["expected_key_sha256"]; ok {
		e.KeySHA256 = testutil.Unhex(t, k)
	}
	return own, b, e
}

// Spec §8.8.1, §8.8.3: every case of linkproof.json gives its verdict.
func TestLinkProofVectors(t *testing.T) {
	cases := linkProofCases(t)
	if len(cases) != 17 {
		t.Fatalf("%d cases in linkproof.json, want 17", len(cases))
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			own, b, e := caseInputs(t, c)
			_, err := Verify(testutil.Unhex(t, c.Input), own, b, e)
			got := "accept"
			if err != nil {
				got = "reject"
			}
			if got != c.Verdict {
				t.Fatalf("verdict %s (%v), want %s", got, err, c.Verdict)
			}
		})
	}
}

// Spec §8.8.3: a proof made by an end verifies at the other end of the same connection, in either role, and Verify
// returns the proven key.
func TestSignVerifyRoundTrip(t *testing.T) {
	c, s := newEnd(t, 1), newEnd(t, 2)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	for _, tc := range []struct {
		by       end
		role, at Role
	}{{c, Client, Server}, {s, Server, Client}} {
		p := tc.by.prove(t, tc.role, b)
		if len(p) != protocol.LinkProofBytes {
			t.Fatalf("proof of %d bytes, want %d", len(p), protocol.LinkProofBytes)
		}
		key, err := Verify(p, tc.at, b, Expect{})
		if err != nil {
			t.Fatalf("role %d: %v", tc.role, err)
		}
		if !bytes.Equal(key, tc.by.key()) {
			t.Errorf("role %d: Verify returned another key", tc.role)
		}
		if _, err := Verify(p, tc.at, b, Expect{Key: tc.by.key()}); err != nil {
			t.Errorf("role %d with its bound key expected: %v", tc.role, err)
		}
	}
}

// Spec §8.8.3 rule 2: a proof made over another exporter (relay, replay) is refused.
func TestVerifyRefusesOtherExporter(t *testing.T) {
	c, s := newEnd(t, 1), newEnd(t, 2)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	other := b
	other.Exporter = exporter("relay")
	if _, err := Verify(s.prove(t, Server, other), Client, b, Expect{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("proof over another exporter: %v, want ErrInvalid", err)
	}
}

// Spec §8.8.3 rule 1: an end's own proof presented back to it is refused.
func TestVerifyRefusesReflection(t *testing.T) {
	c, s := newEnd(t, 1), newEnd(t, 2)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	if _, err := Verify(c.prove(t, Client, b), Client, b, Expect{}); !errors.Is(err, ErrInvalid) {
		t.Errorf("the client's own proof back to it: %v, want ErrInvalid", err)
	}
}

// Spec §8.8.3 rule 2: a proof over the identities of another connection, or in the other order, is refused.
func TestVerifyRefusesOtherIdentities(t *testing.T) {
	c, s, x := newEnd(t, 1), newEnd(t, 2), newEnd(t, 3)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	for name, signed := range map[string]Binding{
		"another client": {Exporter: b.Exporter, Client: x.id(), Server: s.id()},
		"swapped":        {Exporter: b.Exporter, Client: s.id(), Server: c.id()},
	} {
		if _, err := Verify(s.prove(t, Server, signed), Client, b, Expect{}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v, want ErrInvalid", name, err)
		}
	}
}

// Spec §8.8.3 rule 3: with an expected key or a pin, any other key is refused; with none, any key the peer proves is
// accepted.
func TestVerifyRefusesUnexpectedKey(t *testing.T) {
	c, s, x := newEnd(t, 1), newEnd(t, 2), newEnd(t, 3)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	p := s.prove(t, Server, b)
	pin, otherPin := sha256.Sum256(s.key()), sha256.Sum256(x.key())
	for name, tc := range map[string]struct {
		e  Expect
		ok bool
	}{
		"no expectation":   {Expect{}, true},
		"its bound key":    {Expect{Key: s.key()}, true},
		"another key":      {Expect{Key: x.key()}, false},
		"its pin":          {Expect{KeySHA256: pin[:]}, true},
		"another pin":      {Expect{KeySHA256: otherPin[:]}, false},
		"key and bad pin":  {Expect{Key: s.key(), KeySHA256: otherPin[:]}, false},
		"short pin":        {Expect{KeySHA256: pin[:31]}, false},
		"bad key, its pin": {Expect{Key: x.key(), KeySHA256: pin[:]}, false},
	} {
		_, err := Verify(p, Client, b, tc.e)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v, want accepted %v", name, err, tc.ok)
		}
		if err != nil && !errors.Is(err, ErrUnexpectedKey) && !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v is neither ErrUnexpectedKey nor ErrInvalid", name, err)
		}
	}
}

// Spec §8.8.3 rule 1, §8.8.4: every length other than LinkProofBytes, and a version, sigalg or role out of range, is
// refused before the signature is checked.
func TestVerifyExactSize(t *testing.T) {
	c, s := newEnd(t, 1), newEnd(t, 2)
	b := Binding{Exporter: exporter("conn"), Client: c.id(), Server: s.id()}
	p := s.prove(t, Server, b)
	for _, n := range []int{0, 1, 2, 3, protocol.LinkProofBytes - 1, protocol.LinkProofBytes + 1} {
		in := make([]byte, n)
		copy(in, p)
		if _, err := Verify(in, Client, b, Expect{}); !errors.Is(err, ErrInvalid) {
			t.Errorf("%d bytes: %v, want ErrInvalid", n, err)
		}
	}
	for i, v := range map[int][]byte{0: {0, 2, 3, 255}, 1: {0, 1, 3, 255}, 2: {0, 1, 3, 255}} {
		for _, x := range v {
			in := bytes.Clone(p)
			in[i] = x
			if _, err := Verify(in, Client, b, Expect{}); !errors.Is(err, ErrInvalid) {
				t.Errorf("byte %d = %d: %v, want ErrInvalid", i, x, err)
			}
		}
	}
	if _, err := Verify(p, Client, Binding{Exporter: b.Exporter[:31], Client: b.Client, Server: b.Server}, Expect{}); err == nil {
		t.Error("an exporter of 31 bytes is accepted")
	}
	if _, err := Verify(p, Role(3), b, Expect{}); err == nil {
		t.Error("a verifier role out of range is accepted")
	}
}

// Spec §8.8.8: hostile proofs never panic, and an accepted proof verifies again to the same key.
func FuzzVerifyLinkProof(f *testing.F) {
	for _, c := range linkProofCases(f) {
		own, b, e := caseInputs(f, c)
		f.Add(testutil.Unhex(f, c.Input), byte(own), b.Exporter, []byte(b.Client), []byte(b.Server), e.Key, e.KeySHA256)
	}
	f.Fuzz(func(t *testing.T, proof []byte, own byte, cb, client, server, key, pin []byte) {
		b := Binding{Exporter: cb, Client: client, Server: server}
		e := Expect{Key: key, KeySHA256: pin}
		k1, err := Verify(proof, Role(own), b, e)
		if err != nil {
			return
		}
		k2, err := Verify(proof, Role(own), b, e)
		if err != nil || !bytes.Equal(k1, k2) {
			t.Fatalf("an accepted proof does not verify again identically: %v", err)
		}
	})
}

// Spec §8.8.3 rule 3, §8.8.10 (R-E1): the one comparison of a proven key with the expectation, made at the proof and
// at every stream: a bound key, a pin, both, or neither; a missing key is admitted by none of them, the empty
// expectation included (B4).
func TestExpectAdmits(t *testing.T) {
	k, other := newEnd(t, 1).key(), newEnd(t, 2).key()
	pin, otherPin := sha256.Sum256(k), sha256.Sum256(other)
	for _, tc := range []struct {
		name string
		e    Expect
		key  []byte
		want bool
	}{
		{"none, any key", Expect{}, k, true},
		{"none, no key", Expect{}, nil, false},
		{"none, empty key", Expect{}, []byte{}, false},
		{"bound, its key", Expect{Key: k}, k, true},
		{"bound, another key", Expect{Key: k}, other, false},
		{"bound, no key", Expect{Key: k}, nil, false},
		{"pin, its key", Expect{KeySHA256: pin[:]}, k, true},
		{"pin, another key", Expect{KeySHA256: pin[:]}, other, false},
		{"pin, no key", Expect{KeySHA256: pin[:]}, nil, false},
		{"both, matching", Expect{Key: k, KeySHA256: pin[:]}, k, true},
		{"both, pin differs", Expect{Key: k, KeySHA256: otherPin[:]}, k, false},
		{"both, bound differs", Expect{Key: other, KeySHA256: pin[:]}, k, false},
		{"an empty bound key is a bound key that nothing matches", Expect{Key: []byte{}}, k, false},
		{"short pin", Expect{KeySHA256: pin[:31]}, k, false},
	} {
		if got := tc.e.Admits(tc.key); got != tc.want {
			t.Errorf("%s: Admits = %t, want %t", tc.name, got, tc.want)
		}
	}
}

func TestExpectRecord(t *testing.T) {
	key, pin := []byte("key"), []byte("pin")
	for _, c := range []struct {
		name         string
		a, b         Expect
		zero, equal  bool
		removesToB   bool
		bIsZeroAlone bool
	}{
		{"both zero", Expect{}, Expect{}, true, true, false, true},
		{"member only", Expect{Member: true}, Expect{Member: true}, false, true, false, false},
		{"empty key is not a missing key", Expect{Key: []byte{}}, Expect{}, false, false, true, true},
		{"same key", Expect{Key: key}, Expect{Key: bytes.Clone(key)}, false, true, false, false},
		{"other pin", Expect{KeySHA256: pin}, Expect{KeySHA256: []byte("other")}, false, false, false, false},
		{"key goes", Expect{Key: key, Member: true}, Expect{Member: true}, false, false, true, false},
		{"membership ends", Expect{Member: true}, Expect{Key: key}, false, false, true, false},
		{"pin goes alone", Expect{KeySHA256: pin}, Expect{}, false, false, false, true},
		{"key replaced", Expect{Key: key}, Expect{Key: []byte("k2")}, false, false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := c.a.IsZero(); got != c.zero {
				t.Errorf("IsZero() = %v, want %v", got, c.zero)
			}
			if got := c.a.Equal(c.b); got != c.equal {
				t.Errorf("Equal() = %v, want %v", got, c.equal)
			}
			if got := c.a.Removes(c.b); got != c.removesToB {
				t.Errorf("Removes() = %v, want %v", got, c.removesToB)
			}
			if got := c.b.IsZero(); got != c.bIsZeroAlone {
				t.Errorf("IsZero() of the second = %v, want %v", got, c.bIsZeroAlone)
			}
		})
	}
}
