// SPDX-License-Identifier: MPL-2.0

package sig

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha512"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/internal/testutil"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

type hybridVector struct {
	ID      string            `json:"id"`
	Decoder string            `json:"decoder"`
	Input   string            `json:"input_hex"`
	Verdict string            `json:"verdict"`
	Context map[string]string `json:"context"`
	Expect  map[string]string `json:"expect"`
}

// signatureVectors returns the composite_signature and signature cases of hybrid.json (spec §3.5).
func signatureVectors(t testing.TB) []hybridVector {
	t.Helper()
	data, err := vectors.FS.ReadFile("hybrid.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []json.RawMessage `json:"vectors"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var out []hybridVector
	for _, raw := range file.Vectors {
		var head struct {
			Decoder string `json:"decoder"`
		}
		if err := json.Unmarshal(raw, &head); err != nil {
			t.Fatal(err)
		}
		if head.Decoder != "composite_signature" && head.Decoder != "signature" {
			continue
		}
		var v hybridVector
		if err := json.Unmarshal(raw, &v); err != nil {
			t.Fatal(err)
		}
		out = append(out, v)
	}
	return out
}

// domainOf returns d when ctx is "inkwell/" || d || "/v2".
func domainOf(ctx []byte) (string, bool) {
	rest, ok := strings.CutPrefix(string(ctx), "inkwell/")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(rest, "/v2")
}

type testKeys struct {
	ml  *mldsa.PrivateKey
	ed  ed25519.PrivateKey
	pub []byte
}

func newTestKeys(t testing.TB) testKeys {
	t.Helper()
	ml, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	edPub, ed, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	return testKeys{ml: ml, ed: ed, pub: CompositePublicKey(ml.PublicKey(), edPub)}
}

func (k testKeys) sign(t testing.TB, domain string, msg []byte) []byte {
	t.Helper()
	s, err := SignComposite(k.ml, k.ed, domain, msg)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// mPrime is M' of spec §3.5, written here from the text: Prefix || Label || len(ctx) || ctx || SHA-512(M).
func mPrime(ctx, msg []byte) []byte {
	h := sha512.Sum512(msg)
	out := append([]byte("CompositeAlgorithmSignatures2025COMPSIG-MLDSA65-Ed25519-SHA512"), byte(len(ctx)))
	return append(append(out, ctx...), h[:]...)
}

func flip(b []byte, i int) []byte {
	c := bytes.Clone(b)
	c[i] ^= 1
	return c
}

// Spec §3.5 (verdict exact, a-d; domain separation; the Ed25519 half never a v1 signature): every composite_signature
// and signature case of hybrid.json gives its verdict.
func TestCompositeVectors(t *testing.T) {
	cases := signatureVectors(t)
	if len(cases) != 14 {
		t.Fatalf("%d signature cases in hybrid.json, want 14", len(cases))
	}
	for _, v := range cases {
		t.Run(v.ID, func(t *testing.T) {
			s := testutil.Unhex(t, v.Input)
			var err error
			switch v.Decoder {
			case "signature":
				err = Verify(testutil.Unhex(t, v.Expect["public_hex"]), testutil.Unhex(t, v.Expect["signed_bytes_hex"]), s)
			default:
				pub, ctx, msg := testutil.Unhex(t, v.Context["public_hex"]), testutil.Unhex(t, v.Context["ctx_hex"]), testutil.Unhex(t, v.Context["message_hex"])
				if want, ok := v.Expect["m_prime_hex"]; ok {
					if got := compositeMessage(ctx, msg); !bytes.Equal(got, testutil.Unhex(t, want)) {
						t.Errorf("M' = %x, want %s", got, want)
					}
				}
				err = VerifyCompositeContext(pub, ctx, msg, s)
				if d, ok := domainOf(ctx); ok {
					if derr := VerifyComposite(pub, d, msg, s); (derr == nil) != (err == nil) {
						t.Errorf("VerifyComposite(domain %q) = %v, raw ctx verdict %v", d, derr, err)
					}
				}
			}
			if got := verdict(err); got != v.Verdict {
				t.Errorf("verdict %s (%v), want %s", got, err, v.Verdict)
			}
		})
	}
}

func verdict(err error) string {
	if err == nil {
		return "accept"
	}
	return "reject"
}

// Spec §3.5: both cases of RFC 10073 Appendix E (id-MLDSA65-Ed25519-SHA512) verify under their raw ctx, and a ctx
// changed by one byte fails.
func TestCompositeMatchesRFC10073AppendixE(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "testdata", "composite-rfc10073.json"))
	if err != nil {
		t.Fatal(err)
	}
	var v map[string]string
	if err := json.Unmarshal(data, &v); err != nil {
		t.Fatal(err)
	}
	pk, m, ctx := testutil.Unhex(t, v["pk_hex"]), testutil.Unhex(t, v["m_hex"]), testutil.Unhex(t, v["ctx_hex"])
	if err := VerifyCompositeContext(pk, nil, m, testutil.Unhex(t, v["s_hex"])); err != nil {
		t.Errorf("s (empty ctx): %v", err)
	}
	withCtx := testutil.Unhex(t, v["sWithContext_hex"])
	if err := VerifyCompositeContext(pk, ctx, m, withCtx); err != nil {
		t.Errorf("sWithContext: %v", err)
	}
	if VerifyCompositeContext(pk, flip(ctx, 0), m, withCtx) == nil {
		t.Error("sWithContext verifies under a ctx changed by one byte")
	}
}

// Spec §3.5 (signer): a signature made in domain d verifies in d only, and its ML-DSA half verifies under
// crypto/mldsa with context Label.
func TestSignCompositeRoundTrip(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("abc")
	s := k.sign(t, "trust-op", msg)
	if len(s) != protocol.CompositeSignatureBytes {
		t.Fatalf("signature of %d bytes, want %d", len(s), protocol.CompositeSignatureBytes)
	}
	if err := VerifyComposite(k.pub, "trust-op", msg, s); err != nil {
		t.Errorf("VerifyComposite in its domain: %v", err)
	}
	if VerifyComposite(k.pub, "attest", msg, s) == nil {
		t.Error("a trust-op signature verifies in domain attest")
	}
	if VerifyComposite(k.pub, "trust-op", []byte("abd"), s) == nil {
		t.Error("the signature verifies for another message")
	}
	mp := mPrime([]byte("inkwell/trust-op/v2"), msg)
	err := mldsa.Verify(k.ml.PublicKey(), mp, s[:mldsa.MLDSA65SignatureSize], &mldsa.Options{Context: "COMPSIG-MLDSA65-Ed25519-SHA512"})
	if err != nil {
		t.Errorf("ML-DSA half under context Label: %v", err)
	}
}

// Spec §3.5 (signer, RFC 10073 §3.2): the Ed25519 half signs M' = Prefix || Label || len(ctx) || ctx || SHA-512(M)
// with ctx = "inkwell/" || d || "/v2", under §3.3's exact verdict.
func TestSignCompositeBuildsMPrime(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("a message")
	s := k.sign(t, "attest", msg)
	edPub := k.ed.Public().(ed25519.PublicKey)
	if err := Verify(edPub, mPrime([]byte("inkwell/attest/v2"), msg), s[mldsa.MLDSA65SignatureSize:]); err != nil {
		t.Errorf("Ed25519 half over M': %v", err)
	}
	if !bytes.Equal(k.pub[:mldsa.MLDSA65PublicKeySize], k.ml.PublicKey().Bytes()) || !bytes.Equal(k.pub[mldsa.MLDSA65PublicKeySize:], edPub) {
		t.Error("composite public key is not mldsa_pk || ed25519_pk")
	}
}

// Spec §3.5 (a): a signature of other than 3373 bytes, or a key of other than 1984 bytes, is refused.
func TestVerifyCompositeRefusesWrongLengths(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("abc")
	s := k.sign(t, "trust-op", msg)
	for name, tc := range map[string]struct{ pub, s []byte }{
		"empty signature":    {k.pub, nil},
		"signature 3372":     {k.pub, s[:len(s)-1]},
		"signature 3374":     {k.pub, append(bytes.Clone(s), 0)},
		"key 1983":           {k.pub[:len(k.pub)-1], s},
		"key 1985":           {append(bytes.Clone(k.pub), 0), s},
		"ML-DSA key alone":   {k.pub[:mldsa.MLDSA65PublicKeySize], s},
		"ML-DSA signature":   {k.pub, s[:mldsa.MLDSA65SignatureSize]},
		"key 1985 at front":  {append([]byte{0}, k.pub...), s},
		"signature at front": {k.pub, append([]byte{0}, s...)},
	} {
		if VerifyComposite(tc.pub, "trust-op", msg, tc.s) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Spec §3.5 (b), §3.2: a composite key whose Ed25519 half is of small order or non-canonical is refused, even with the
// universal signature R = O, S = 0 that the cofactorless equation accepts for the neutral point.
func TestVerifyCompositeRefusesInvalidEd25519Half(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("abc")
	ctx := []byte("inkwell/trust-op/v2")
	mlSig, err := k.ml.SignDeterministic(compositeMessage(ctx, msg), &mldsa.Options{Context: "COMPSIG-MLDSA65-Ed25519-SHA512"})
	if err != nil {
		t.Fatal(err)
	}
	identity := append([]byte{1}, make([]byte, 31)...)
	universal := append(bytes.Clone(identity), make([]byte, 32)...) // R = O, S = 0
	if !ed25519.Verify(identity, compositeMessage(ctx, msg), universal) {
		t.Fatal("fixture: crypto/ed25519 does not accept the universal signature for the neutral point")
	}
	nonCanonical := bytes.Repeat([]byte{0xff}, 32) // p + 1 little-endian: the neutral point, non-canonical
	nonCanonical[0], nonCanonical[31] = 0xee, 0x7f
	for name, ed := range map[string][]byte{"neutral point": identity, "non-canonical": nonCanonical} {
		pub := append(k.ml.PublicKey().Bytes(), ed...)
		if VerifyComposite(pub, "trust-op", msg, append(bytes.Clone(mlSig), universal...)) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// Spec §3.5: both halves MUST verify; a half flipped, or taken from another key's signature of the same message, fails.
func TestVerifyCompositeNeedsBothHalves(t *testing.T) {
	a, b := newTestKeys(t), newTestKeys(t)
	msg := []byte("abc")
	sa, sb := a.sign(t, "trust-op", msg), b.sign(t, "trust-op", msg)
	n := mldsa.MLDSA65SignatureSize
	for name, s := range map[string][]byte{
		"ML-DSA half flipped":        flip(sa, 10),
		"Ed25519 half flipped":       flip(sa, n+10),
		"ML-DSA half of another key": append(bytes.Clone(sb[:n]), sa[n:]...),
		"Ed25519 half of another":    append(bytes.Clone(sa[:n]), sb[n:]...),
	} {
		if VerifyComposite(a.pub, "trust-op", msg, s) == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if VerifyComposite(a.pub, "trust-op", msg, sa) != nil {
		t.Error("the unmodified signature is refused")
	}
}

// Spec §3.5: ctx = "inkwell/" || d || "/v2" holds at most 255 bytes; a longer domain is refused when signing and when
// verifying, the longest allowed one works.
func TestCompositeRefusesLongDomain(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("abc")
	longest := strings.Repeat("d", 255-len("inkwell/")-len("/v2"))
	s := k.sign(t, longest, msg)
	if err := VerifyComposite(k.pub, longest, msg, s); err != nil {
		t.Errorf("a %d-byte ctx: %v", 255, err)
	}
	tooLong := longest + "d"
	if _, err := SignComposite(k.ml, k.ed, tooLong, msg); err == nil {
		t.Error("SignComposite accepted a 256-byte ctx")
	}
	if VerifyComposite(k.pub, tooLong, msg, s) == nil {
		t.Error("VerifyComposite accepted a 256-byte ctx")
	}
	if VerifyCompositeContext(k.pub, []byte("inkwell/"+tooLong+"/v2"), msg, s) == nil {
		t.Error("VerifyCompositeContext accepted a 256-byte ctx")
	}
}

// Spec §20.4: a domain holds neither '/' nor NUL; signing and verifying refuse one that does.
func TestCompositeRefusesDomainWithSlashOrNUL(t *testing.T) {
	k := newTestKeys(t)
	msg := []byte("abc")
	s := k.sign(t, "trust-op", msg)
	for _, d := range []string{"trust-op/x", "trust\x00op"} {
		if _, err := SignComposite(k.ml, k.ed, d, msg); err == nil {
			t.Errorf("SignComposite accepted domain %q", d)
		}
		if VerifyComposite(k.pub, d, msg, s) == nil {
			t.Errorf("VerifyComposite accepted domain %q", d)
		}
	}
}

// Spec §3.5, §21: hostile composite keys, domains and signatures from peers never panic.
func FuzzVerifyComposite(f *testing.F) {
	for _, v := range signatureVectors(f) {
		if v.Decoder != "composite_signature" {
			continue
		}
		d, ok := domainOf(testutil.Unhex(f, v.Context["ctx_hex"]))
		if !ok {
			d = "trust-op"
		}
		f.Add(testutil.Unhex(f, v.Context["public_hex"]), d, testutil.Unhex(f, v.Context["message_hex"]), testutil.Unhex(f, v.Input))
	}
	f.Fuzz(func(t *testing.T, pub []byte, domain string, msg, s []byte) {
		_ = VerifyComposite(pub, domain, msg, s)
	})
}
