// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/ecdh"
	"crypto/hpke"
	"crypto/mlkem"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"filippo.io/edwards25519"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// inviteVector is a case of invite.json as the v2 crypto runner reads it.
type inviteVector struct {
	ID      string         `json:"id"`
	Decoder string         `json:"decoder"`
	Context map[string]any `json:"context"`
	Input   string         `json:"input_hex"`
	Verdict string         `json:"verdict"`
	Expect  map[string]any `json:"expect"`
}

func readJSON(t *testing.T, path string, v any) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, v); err != nil {
		t.Fatal(err)
	}
}

// TestXWingMatchesDraft11 checks the generator's hand-written X-Wing against the test vectors of
// draft-connolly-cfrg-xwing-kem-11 Appendix C (protocol/testdata/xwing-draft11.json): the public key from the seed
// (also against Go's crypto/hpke), EncapsulateDerand, and Decapsulate.
func TestXWingMatchesDraft11(t *testing.T) {
	var f struct {
		Vectors []struct{ Seed, Pk, Eseed, Ct, Ss string }
	}
	readJSON(t, filepath.Join("..", "..", "testdata", "xwing-draft11.json"), &f)
	if len(f.Vectors) != 3 {
		t.Fatalf("%d X-Wing vectors, want 3", len(f.Vectors))
	}
	for i, v := range f.Vectors {
		seed, pk := unhex(v.Seed), unhex(v.Pk)
		if got := xwingPublic(seed); !bytes.Equal(got, pk) {
			t.Errorf("vector %d: public key differs from draft-11", i)
		}
		sk, err := hpke.MLKEM768X25519().NewPrivateKey(seed)
		if err != nil || !bytes.Equal(sk.PublicKey().Bytes(), pk) {
			t.Errorf("vector %d: crypto/hpke's public key differs from draft-11 (%v)", i, err)
		}
		ss, ct := xwingEncaps(pk, unhex(v.Eseed))
		if !bytes.Equal(ss, unhex(v.Ss)) || !bytes.Equal(ct, unhex(v.Ct)) {
			t.Errorf("vector %d: EncapsulateDerand differs from draft-11", i)
		}
		if got, err := xwingDecaps(seed, unhex(v.Ct)); err != nil || !bytes.Equal(got, unhex(v.Ss)) {
			t.Errorf("vector %d: Decapsulate differs from draft-11 (%v)", i, err)
		}
	}
}

// TestKeyScheduleMatchesRFC9180PSK checks the generator's RFC 9180 key schedule in mode_psk against the CFRG test
// vector (DHKEM(X25519), HKDF-SHA256, AES-256-GCM; protocol/testdata/hpke-rfc9180-psk.json): key, base nonce and the
// first encryption.
func TestKeyScheduleMatchesRFC9180PSK(t *testing.T) {
	var f struct {
		Vector struct {
			Info         string                              `json:"info"`
			Psk          string                              `json:"psk"`
			PskID        string                              `json:"psk_id"`
			SharedSecret string                              `json:"shared_secret"`
			Key          string                              `json:"key"`
			BaseNonce    string                              `json:"base_nonce"`
			Encryption   struct{ Aad, Ct, Nonce, Pt string } `json:"encryption"`
		} `json:"vector"`
	}
	readJSON(t, filepath.Join("..", "..", "testdata", "hpke-rfc9180-psk.json"), &f)
	v := f.Vector
	key, nonce := hpkeKeySchedule(0x0020, modePSK, unhex(v.SharedSecret), unhex(v.Info), unhex(v.Psk), unhex(v.PskID))
	if hx(key) != v.Key || hx(nonce) != v.BaseNonce {
		t.Fatalf("key schedule: key %x nonce %x, want %s %s", key, nonce, v.Key, v.BaseNonce)
	}
	if ct := aesGCM(key).Seal(nil, nonce, unhex(v.Encryption.Pt), unhex(v.Encryption.Aad)); hx(ct) != v.Encryption.Ct {
		t.Fatalf("first encryption: %x, want %s", ct, v.Encryption.Ct)
	}
}

// canonicalX25519 reports whether u, little-endian on all 256 bits, is below p = 2^255 - 19 (spec §8.4.2).
func canonicalX25519(u []byte) bool {
	le := bytes.Clone(u)
	for i, j := 0, len(le)-1; i < j; i, j = i+1, j-1 {
		le[i], le[j] = le[j], le[i]
	}
	p := new(big.Int).Sub(new(big.Int).Lsh(big.NewInt(1), 255), big.NewInt(19))
	return new(big.Int).SetBytes(le).Cmp(p) < 0
}

// TestInviteV2CryptoVectors runs the cryptographic cases of the invitation by code v2 (spec §8.4.8) through code
// written here from the spec, apart from the generator's encoders: the transcript is rebuilt from its formula; a Key
// is accepted only if ML-KEM takes its key (FIPS 203 §7.2), its X25519 part is canonical and an X25519 exchange with
// it is not zero; a Sealed case opens (accept: the padded text is its ticket) or does not (error "sealed") by X-Wing
// decapsulation and the mode_psk schedule under the seed, T and K of its context; a "malformed" Sealed case is out of
// length or opens to a bad padding or a non-ticket.
func TestInviteV2CryptoVectors(t *testing.T) {
	str := func(x any) string { s, _ := x.(string); return s }
	probe, err := ecdh.X25519().NewPrivateKey(bytes.Repeat([]byte{7}, 32))
	if err != nil {
		t.Fatal(err)
	}
	words := pgpWords()
	seen := map[string]int{}
	for _, v := range loadVectors[inviteVector](t, "invite.json") {
		if !strings.HasPrefix(v.Decoder, "invite_v2_") {
			continue
		}
		seen[v.Decoder]++
		in := unhex(v.Input)
		switch v.Decoder {
		case "invite_v2_code":
			ok := len(in) <= 64
			parts := strings.Split(string(in), "-")
			ok = ok && len(parts) == 4 && parts[0] != "" && strings.Trim(parts[0], "0123456789") == ""
			for i := 1; ok && i < 4; i++ {
				found := false
				for _, w := range words {
					found = found || w[i%2] == parts[i] // positions 1 and 3: odd list (index 1); position 2: even list (index 0)
				}
				ok = found
			}
			if ok != (v.Verdict == "accept") {
				t.Errorf("%s: the code is valid against pgp-words.txt: %v, verdict %s", v.ID, ok, v.Verdict)
			}
		case "invite_v2_nameplate":
			// The spec's bound, from its word list alone: 64 less three hyphens less the longest odd, even, odd words.
			bound := 64 - 3
			for i := range 3 {
				longest := 0
				for _, w := range words {
					longest = max(longest, len(w[1-i%2]))
				}
				bound -= longest
			}
			ok := len(in) >= 1 && len(in) <= bound
			for _, c := range in {
				ok = ok && c >= '0' && c <= '9'
			}
			if ok != (v.Verdict == "accept") || ok && v.Expect["nameplate"] != string(in) {
				t.Errorf("%s: the nameplate is 1 to %d ASCII digits: %v, verdict %s, expect %v", v.ID, bound, ok, v.Verdict, v.Expect)
			}
		case "invite_v2_pake":
			if v.ID == "invite-v2-pake-not-a-point" {
				var j struct {
					PakeV1 string `json:"pake_v1"`
				}
				_ = json.Unmarshal(unhex(string(in)), &j)
				if _, err := new(edwards25519.Point).SetBytes(unhex(j.PakeV1)[1:]); err == nil {
					t.Errorf("%s: the element decodes to a point", v.ID)
				}
			}
		case "invite_v2_transcript":
			var b bytes.Buffer
			b.WriteString("inkwell/invite/v2/transcript\x00")
			for _, f := range [][]byte{
				[]byte("inkwell.app/invite/v2"), []byte(str(v.Context["nameplate"])), []byte(str(v.Context["side_host"])),
				[]byte(str(v.Context["side_joiner"])), unhex(str(v.Context["pake_host_hex"])), unhex(str(v.Context["pake_joiner_hex"])),
				unhex(str(v.Context["public_key_hex"])),
			} {
				_ = binary.Write(&b, binary.BigEndian, uint16(len(f)))
				b.Write(f)
			}
			if got := sha256.Sum256(b.Bytes()); hex.EncodeToString(got[:]) != v.Expect["transcript_hex"] {
				t.Errorf("%s: T = %x, want %v", v.ID, got, v.Expect["transcript_hex"])
			}
		case "invite_v2_key":
			ok := len(in) == 1217 && in[0] == 0x01
			if ok {
				_, errM := mlkem.NewEncapsulationKey768(in[1 : 1+mlkem.EncapsulationKeySize768])
				pkX := in[1+mlkem.EncapsulationKeySize768:]
				peer, errX := ecdh.X25519().NewPublicKey(pkX)
				ok = errM == nil && errX == nil && canonicalX25519(pkX)
				if ok {
					_, err := probe.ECDH(peer)
					ok = err == nil
				}
			}
			if ok != (v.Verdict == "accept") {
				t.Errorf("%s: the key is acceptable: %v, verdict %s", v.ID, ok, v.Verdict)
			}
		case "invite_v2_sealed":
			ctx := v.Context
			inBounds := len(in) == 2161 && in[0] == 0x02
			var opened []byte
			err := error(nil)
			if inBounds {
				var ss []byte
				ss, err = xwingDecaps(unhex(str(ctx["seed_hex"])), in[1:1121])
				if err == nil {
					info := append([]byte("inkwell/invite/v2\x00"), unhex(str(ctx["transcript_hex"]))...)
					psk := v2PSK(unhex(str(ctx["k_hex"])))
					key, nonce := hpkeKeySchedule(0x647A, modePSK, ss, info, psk, []byte("inkwell/invite/v2"))
					opened, err = aesGCM(key).Open(nil, nonce, in[1121:], nil)
				}
			}
			text, isTicket := "", false
			if inBounds && err == nil {
				n := bytes.IndexByte(opened, 0)
				if n < 0 {
					n = len(opened)
				}
				text = string(opened[:n])
				_, perr := invite.ParseTextV2(text)
				isTicket = n >= 10 && !bytes.ContainsFunc(opened[n:], func(r rune) bool { return r != 0 }) && perr == nil
			}
			switch {
			case v.Verdict == "accept":
				if !isTicket || text != v.Expect["ticket"] {
					t.Errorf("%s: accepted case does not open to its ticket (err %v)", v.ID, err)
				}
			case v.Expect["error"] == "sealed":
				if !inBounds || err == nil {
					t.Errorf("%s: a \"sealed\" refusal must be in bounds and must not open (in bounds %v, opened %v)", v.ID, inBounds, err == nil)
				}
			case v.Expect["error"] == "malformed":
				if inBounds && (err != nil || isTicket) {
					t.Errorf("%s: a \"malformed\" refusal in bounds must open to a bad padding or a non-ticket", v.ID)
				}
			default:
				t.Errorf("%s: unexpected expectation %v", v.ID, v.Expect)
			}
		}
	}
	for _, d := range []string{"invite_v2_code", "invite_v2_nameplate", "invite_v2_pake", "invite_v2_transcript", "invite_v2_version", "invite_v2_key", "invite_v2_sealed", "invite_v2_end"} {
		if seen[d] == 0 {
			t.Errorf("invite.json has no %s case", d)
		}
	}
}
