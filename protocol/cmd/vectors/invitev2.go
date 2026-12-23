// SPDX-License-Identifier: MPL-2.0

package main

// The invitation by code, version 2 (spec §8.4, block PQ1e): the messages carried inside magic-wormhole's phases,
// the transcript and the X-Wing sealed ticket. Written from the text of the spec, not from any implementation:
// X-Wing (draft-connolly-cfrg-xwing-kem-11, MLKEM768-X25519 of draft-ietf-hpke-pq-05) and the HPKE key schedule
// (RFC 9180 §5.1, mode_psk) are composed here by hand from crypto/mlkem, crypto/ecdh and crypto/sha3, with fixed
// randomness. Three references check them (invitev2_test.go): the X-Wing vectors of draft-11, the CFRG mode_psk
// vector of RFC 9180, and Go's crypto/hpke, which opens the same encapsulation sealed in mode_base (Go has no PSK
// mode). Status proposed, enforced from step 3: protocol/invite is the reference (protocol/conformance). Scope
// transport: the webview never sees them.

import (
	"bytes"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/hpke"
	"crypto/mlkem"
	"crypto/mlkem/mlkemtest"
	"crypto/sha256"
	"crypto/sha3"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"filippo.io/edwards25519"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

const (
	v2AppID           = "inkwell.app/invite/v2"
	v2InfoLabel       = "inkwell/invite/v2"
	v2TranscriptLabel = "inkwell/invite/v2/transcript"
	v2PSKLabel        = "inkwell/invite/v2/psk"
	v2PSKID           = "inkwell/invite/v2"
	v2KEM             = 0x647A // MLKEM768-X25519 (X-Wing)
	v2KDF             = 0x0001 // HKDF-SHA256
	v2AEAD            = 0x0002 // AES-256-GCM
	v2Padded          = 1024   // the ticket text, padded with zero bytes
	tagKey            = 0x01
	tagSealed         = 0x02
	tagDone           = 0x03
	tagAbort          = 0x04
	xwingLabel        = "\\.//^\\"
	modeBase          = 0x00
	modePSK           = 0x01
)

// fixed returns 32 bytes derived from a name, so that the vectors do not change between runs.
func fixed(name string) []byte {
	h := sha256.Sum256([]byte(name))
	return h[:]
}

func unhex(s string) []byte {
	b, err := hex.DecodeString(s)
	must(err)
	return b
}

func lp(b []byte) []byte { return append(binary.BigEndian.AppendUint16(nil, u16(len(b))), b...) }

// v2Transcript is T of spec §8.4.2, fields in role order.
func v2Transcript(nameplate, sideHost, sideJoiner string, pakeHost, pakeJoiner, pk []byte) []byte {
	b := append([]byte(v2TranscriptLabel), 0)
	for _, f := range [][]byte{[]byte(v2AppID), []byte(nameplate), []byte(sideHost), []byte(sideJoiner), pakeHost, pakeJoiner, pk} {
		b = append(b, lp(f)...)
	}
	h := sha256.Sum256(b)
	return h[:]
}

// v2PSK is the PSK of spec §8.4.2: HKDF-SHA256(IKM = K, empty salt, info = "inkwell/invite/v2/psk", L = 32).
func v2PSK(k []byte) []byte {
	psk, err := hkdf.Key(sha256.New, k, nil, v2PSKLabel, 32)
	must(err)
	return psk
}

// xwingKeys expands an X-Wing seed (draft-11 §5.2): SHAKE256(seed, 96) = ML-KEM d ‖ z (64) ‖ X25519 secret (32).
func xwingKeys(seed []byte) (*mlkem.DecapsulationKey768, *ecdh.PrivateKey, []byte) {
	h := sha3.NewSHAKE256()
	_, _ = h.Write(seed) // a hash's Write never fails
	expanded := make([]byte, 96)
	_, _ = h.Read(expanded)
	dk, err := mlkem.NewDecapsulationKey768(expanded[:64])
	must(err)
	x, err := ecdh.X25519().NewPrivateKey(expanded[64:])
	must(err)
	return dk, x, slices.Concat(dk.EncapsulationKey().Bytes(), x.PublicKey().Bytes())
}

// xwingPublic is the serialized X-Wing public key of seed: pk_M ‖ pk_X.
func xwingPublic(seed []byte) []byte {
	_, _, pk := xwingKeys(seed)
	return pk
}

func xwingCombine(ssM, ssX, ctX, pkX []byte) []byte {
	h := sha3.New256()
	for _, p := range [][]byte{ssM, ssX, ctX, pkX, []byte(xwingLabel)} {
		_, _ = h.Write(p) // a hash's Write never fails
	}
	return h.Sum(nil)
}

// xwingEncaps is X-Wing's EncapsulateDerand (draft-11 §5.4.1): eseed = ML-KEM randomness (32) ‖ X25519 ephemeral (32).
func xwingEncaps(pk, eseed []byte) (ss, enc []byte) {
	pkM, pkX := pk[:mlkem.EncapsulationKeySize768], pk[mlkem.EncapsulationKeySize768:]
	ek, err := mlkem.NewEncapsulationKey768(pkM)
	must(err)
	ssM, ctM, err := mlkemtest.Encapsulate768(ek, eseed[:32])
	must(err)
	e, err := ecdh.X25519().NewPrivateKey(eseed[32:])
	must(err)
	peer, err := ecdh.X25519().NewPublicKey(pkX)
	must(err)
	ssX, err := e.ECDH(peer)
	must(err)
	ctX := e.PublicKey().Bytes()
	return xwingCombine(ssM, ssX, ctX, pkX), slices.Concat(ctM, ctX)
}

// xwingDecaps is X-Wing's Decapsulate (draft-11 §5.5).
func xwingDecaps(seed, enc []byte) ([]byte, error) {
	dk, x, pk := xwingKeys(seed)
	ctM, ctX := enc[:mlkem.CiphertextSize768], enc[mlkem.CiphertextSize768:]
	ssM, err := dk.Decapsulate(ctM)
	if err != nil {
		return nil, err
	}
	peer, err := ecdh.X25519().NewPublicKey(ctX)
	if err != nil {
		return nil, err
	}
	ssX, err := x.ECDH(peer)
	if err != nil {
		return nil, err
	}
	return xwingCombine(ssM, ssX, ctX, pk[mlkem.EncapsulationKeySize768:]), nil
}

// hpkeKeySchedule is RFC 9180 §5.1 KeySchedule<ROLE>() for a suite with HKDF-SHA256 (KDF 0x0001) and AES-256-GCM (AEAD 0x0002): it
// returns the key and the base nonce.
func hpkeKeySchedule(kem uint16, mode byte, ss, info, psk, pskID []byte) (key, nonce []byte) {
	suite := []byte("HPKE")
	suite = binary.BigEndian.AppendUint16(suite, kem)
	suite = binary.BigEndian.AppendUint16(suite, v2KDF)  // HKDF-SHA256, the only KDF used
	suite = binary.BigEndian.AppendUint16(suite, v2AEAD) // AES-256-GCM, the only AEAD used
	extract := func(salt []byte, label string, ikm []byte) []byte {
		prk, err := hkdf.Extract(sha256.New, slices.Concat([]byte("HPKE-v1"), suite, []byte(label), ikm), salt)
		must(err)
		return prk
	}
	expand := func(prk []byte, label string, info []byte, n int) []byte {
		in := slices.Concat(binary.BigEndian.AppendUint16(nil, u16(n)), []byte("HPKE-v1"), suite, []byte(label), info)
		out, err := hkdf.Expand(sha256.New, prk, string(in), n)
		must(err)
		return out
	}
	ctx := slices.Concat([]byte{mode}, extract(nil, "psk_id_hash", pskID), extract(nil, "info_hash", info))
	secret := extract(ss, "secret", psk)
	return expand(secret, "key", ctx, 32), expand(secret, "base_nonce", ctx, 12)
}

func aesGCM(key []byte) cipher.AEAD {
	block, err := aes.NewCipher(key)
	must(err)
	gcm, err := cipher.NewGCM(block)
	must(err)
	return gcm
}

func v2Info(t []byte) []byte { return slices.Concat([]byte(v2InfoLabel), []byte{0}, t) }

// v2Pad is the ticket text followed by zero bytes up to 1024 bytes (spec §8.4.2); a longer text is kept as is.
func v2Pad(text []byte) []byte {
	return append(bytes.Clone(text), make([]byte, max(0, v2Padded-len(text)))...)
}

// v2Seal builds a Sealed message (tag ‖ enc ‖ ct) by hand, in mode_psk with the PSK of k. As a cross-check, the
// same encapsulation sealed in mode_base must open with Go's crypto/hpke.
func v2Seal(seed, pk, t, k, pt []byte, name string) []byte {
	ss, enc := xwingEncaps(pk, slices.Concat(fixed(name+"/m"), fixed(name+"/eph")))
	key, nonce := hpkeKeySchedule(v2KEM, modeBase, ss, v2Info(t), nil, nil)
	sk, err := hpke.MLKEM768X25519().NewPrivateKey(seed)
	must(err)
	got, err := hpke.Open(sk, hpke.HKDFSHA256(), hpke.AES256GCM(), v2Info(t), slices.Concat(enc, aesGCM(key).Seal(nil, nonce, pt, nil)))
	must(err)
	if !bytes.Equal(got, pt) {
		panic("invite v2: crypto/hpke opened another plaintext")
	}
	key, nonce = hpkeKeySchedule(v2KEM, modePSK, ss, v2Info(t), v2PSK(k), []byte(v2PSKID))
	return slices.Concat([]byte{tagSealed}, enc, aesGCM(key).Seal(nil, nonce, pt, nil))
}

func inviteV2Vectors() []vector {
	const desc = "Invitation par code v2 (§8.4) : "
	v := func(id, decoder, why string, ctx map[string]any, in []byte, verdict string, expect map[string]any) vector {
		return vector{
			ID: "invite-v2-" + id, Status: "proposed", Enforce: "step-3", Desc: desc + why, Decoder: decoder, Context: ctx,
			Input: hx(in), Verdict: verdict, Expect: expect, Scope: "transport",
		}
	}
	var out []vector

	// ---- the participants of one exchange ----
	joinerSeed := fixed("joiner-seed")
	other := fixed("other-joiner-seed")
	pk := xwingPublic(joinerSeed)
	pakeHost := append([]byte{0x53}, fixed("pake-host")...) // SPAKE2 messages are opaque to T: 33 bytes each
	pakeJoiner := append([]byte{0x53}, fixed("pake-joiner")...)
	const nameplate, sideHost, sideJoiner = "7", "0a1b2c3d4e", "f9e8d7c6b5"
	tr := v2Transcript(nameplate, sideHost, sideJoiner, pakeHost, pakeJoiner, pk)
	trCtx := func(np, sh, sj string, ph, pj []byte) map[string]any {
		return map[string]any{
			"nameplate": np, "side_host": sh, "side_joiner": sj, "pake_host_hex": hx(ph),
			"pake_joiner_hex": hx(pj), "public_key_hex": hx(pk),
		}
	}
	out = append(out,
		v("transcript", "invite_v2_transcript", "transcription T des rôles hôte et rejoint.",
			trCtx(nameplate, sideHost, sideJoiner, pakeHost, pakeJoiner), nil, "accept",
			map[string]any{"transcript_hex": hx(tr)}),
		v("transcript-roles-swapped", "invite_v2_transcript", "les rôles échangés donnent une autre T : l'ordre suit les rôles, pas l'arrivée.",
			trCtx(nameplate, sideJoiner, sideHost, pakeJoiner, pakeHost), nil, "accept",
			map[string]any{"transcript_hex": hx(v2Transcript(nameplate, sideJoiner, sideHost, pakeJoiner, pakeHost, pk))}))

	// ---- pake (phase "pake", read before any key exists) ----
	body := func(m string) []byte { return []byte(hex.EncodeToString([]byte(m))) } // the mailbox body: hex of the JSON
	pakeJSON := func(m []byte) string { return `{"pake_v1":"` + hx(m) + `"}` }
	pk33 := func(first byte) []byte { return append([]byte{first}, fixed("pake-joiner")[:32]...) }
	pakeCase := func(id, why string, in []byte, verdict string, expect map[string]any) vector {
		return v("pake-"+id, "invite_v2_pake", why, map[string]any{"own_pake_hex": hx(pakeHost)}, in, verdict, expect)
	}
	malformed := map[string]any{"error": "malformed"}
	out = append(out,
		pakeCase("ok", "corps pake : hex(JSON {\"pake_v1\": hex(m)}), m de 33 octets commençant par 0x53, autre que le nôtre.",
			body(pakeJSON(pakeJoiner)), "accept", map[string]any{"pake_hex": hx(pakeJoiner)}),
		pakeCase("unknown-member", "membre inconnu ignoré (§1.4.2).",
			body(`{"pake_v1":"`+hx(pakeJoiner)+`","grease-7a":1}`), "accept", map[string]any{"pake_hex": hx(pakeJoiner)}),
		pakeCase("reflected", "m identique au nôtre (message renvoyé par le serveur) : mal formé.", body(pakeJSON(pakeHost)), "reject", malformed),
		pakeCase("not-symmetric", "m[0] = 0x41 (SPAKE2 asymétrique, côté A) au lieu de 0x53 : mal formé.", body(pakeJSON(pk33(0x41))), "reject", malformed),
		pakeCase("short", "m de 32 octets : mal formé.", body(pakeJSON(pakeJoiner[:32])), "reject", malformed),
		pakeCase("long", "m de 34 octets : mal formé.", body(pakeJSON(append(bytes.Clone(pakeJoiner), 0))), "reject", malformed),
		pakeCase("upper-hex", "corps en hexadécimal majuscule : mal formé.", []byte(strings.ToUpper(string(body(pakeJSON(pakeJoiner))))), "reject", malformed),
		pakeCase("not-hex", "corps qui n'est pas de l'hexadécimal : mal formé.", []byte("pake"), "reject", malformed),
		pakeCase("not-a-point", "m[1:] ne se décode pas en point d'Ed25519 (décompression impossible) : mal formé.",
			body(pakeJSON(append([]byte{0x53}, notAPoint()...))), "reject", malformed),
		pakeCase("not-string", "pake_v1 n'est pas une chaîne : mal formé.", body(`{"pake_v1":53}`), "reject", malformed),
		pakeCase("missing", "objet sans pake_v1 : mal formé.", body(`{}`), "reject", malformed),
		pakeCase("too-long", "corps de 258 caractères (> 256) : mal formé.", body(`{"pake_v1":"`+hx(pakeJoiner)+`","pad":"`+strings.Repeat("x", 129-len(`{"pake_v1":"`+hx(pakeJoiner)+`","pad":""}`))+`"}`), "reject", malformed))

	// ---- the code (typed by the joiner, produced by the host): nameplate and three PGP words ----
	words := pgpWords()
	code := func(np string, idx ...int) string {
		parts := []string{np}
		for i, b := range idx {
			parts = append(parts, words[b][1-i%2]) // position 0, 2: odd list; position 1: even list
		}
		return strings.Join(parts, "-")
	}
	codeCase := func(id, why, in, verdict string, expect map[string]any) vector {
		return v("code-"+id, "invite_v2_code", why, nil, []byte(in), verdict, expect)
	}
	out = append(out,
		codeCase("ok", "numéro et trois mots : impair, pair, impair.", code("7", 0, 1, 2), "accept",
			map[string]any{"nameplate": "7", "word_bytes": []int{0, 1, 2}}),
		codeCase("high", "mots des octets 0xFF.", code("4096", 255, 255, 255), "accept",
			map[string]any{"nameplate": "4096", "word_bytes": []int{255, 255, 255}}),
		codeCase("two-words", "deux mots (la forme de magic-wormhole par défaut) : mal formé.", code("7", 0, 1), "reject", malformed),
		codeCase("four-words", "quatre mots : mal formé.", code("7", 0, 1, 2, 3), "reject", malformed),
		codeCase("parity", "un mot pair en première position : mal formé.", "7-"+words[0][0]+"-"+words[1][0]+"-"+words[2][1], "reject", malformed),
		codeCase("unknown-word", "mot hors de la liste : mal formé.", "7-adroitness-absurd-inkwell", "reject", malformed),
		codeCase("upper", "majuscules : mal formé.", strings.ToUpper(code("7", 0, 1, 2)), "reject", malformed),
		codeCase("no-nameplate", "pas de numéro : mal formé.", code("", 0, 1, 2)[1:], "reject", malformed),
		codeCase("too-long", "plus de 64 caractères : mal formé.", code(strings.Repeat("9", 40), 0, 1, 2), "reject", malformed))

	// ---- the nameplate the rendezvous server allocates, checked by the host before claim (§8.4.1) ----
	nameplateCase := func(id, why, in string) vector {
		return v("nameplate-"+id, "invite_v2_nameplate", why, nil, []byte(in), "reject", malformed)
	}
	nameplateOK := func(id, why, in string) vector {
		return v("nameplate-"+id, "invite_v2_nameplate", why, nil, []byte(in), "accept", map[string]any{"nameplate": in})
	}
	out = append(out,
		nameplateOK("one", "un chiffre, le plus court.", "7"),
		nameplateOK("zeros", "des zéros en tête sont des chiffres (le code les garde).", "007"),
		nameplateOK("longest", "30 chiffres : avec les trois mots les plus longs, le code a exactement 64 caractères.", strings.Repeat("9", 30)),
		nameplateCase("too-long", "31 chiffres : certains mots font un code de 65 caractères : mal formé.", strings.Repeat("9", 31)),
		nameplateCase("empty", "pas de numéro : mal formé.", ""),
		nameplateCase("plus", "un signe n'est pas un chiffre : mal formé.", "+42"),
		nameplateCase("minus", "un tiret ajouterait un mot au code : mal formé.", "-1"),
		nameplateCase("letter", "une lettre : mal formé.", "4a"),
		nameplateCase("space", "aucun blanc n'est retiré : mal formé.", " 7"),
		nameplateCase("newline", "un octet de contrôle (ce qui forgerait une ligne de journal) : mal formé.", "7\n"),
		nameplateCase("hyphen", "le code aurait cinq parties : mal formé.", "7-8"),
		nameplateCase("arabic-indic", "un chiffre Unicode n'est pas un chiffre ASCII : mal formé.", "\u0663"),
		nameplateCase("fullwidth", "de même, pleine chasse : mal formé.", "\uff17"))

	// ---- version (phase "version", V) ----
	ver := func(id, why, json, verdict, err string) vector {
		var e map[string]any
		if err != "" {
			e = map[string]any{"error": err}
		}
		return v("version-"+id, "invite_v2_version", why, nil, []byte(json), verdict, e)
	}
	out = append(out,
		ver("v2", "V de la version 2.", `{"app_versions":{"inkwell-invite":2}}`, "accept", ""),
		ver("v2-unknown-members", "membres inconnus ignorés aux deux niveaux (§1.4.2).",
			`{"abilities":["x"],"app_versions":{"inkwell-invite":2,"grease-7a":true}}`, "accept", ""),
		ver("magic-wormhole", "le client de magic-wormhole (et inkwell v1) envoie des app_versions vides : Update.",
			`{"app_versions":{}}`, "reject", "update"),
		ver("v1", "inkwell-invite 1 : Update.", `{"app_versions":{"inkwell-invite":1}}`, "reject", "update"),
		ver("v3", "inkwell-invite 3 : Update.", `{"app_versions":{"inkwell-invite":3}}`, "reject", "update"),
		ver("string", "la chaîne \"2\" n'est pas le nombre 2 : Update.", `{"app_versions":{"inkwell-invite":"2"}}`, "reject", "update"),
		ver("two-point-zero", "2.0 n'est pas l'entier 2 sous sa forme canonique : Update.", `{"app_versions":{"inkwell-invite":2.0}}`, "reject", "update"),
		ver("two-e-zero", "2e0 n'est pas l'entier 2 sous sa forme canonique : Update.", `{"app_versions":{"inkwell-invite":2e0}}`, "reject", "update"),
		ver("no-app-versions", "objet sans app_versions : Update.", `{}`, "reject", "update"),
		ver("app-versions-not-object", "app_versions n'est pas un objet : mal formé.", `{"app_versions":2}`, "reject", "malformed"),
		ver("not-json", "pas du JSON : mal formé.", `inkwell-invite 2`, "reject", "malformed"),
		ver("array", "un tableau n'est pas un objet : mal formé.", `[{"app_versions":{"inkwell-invite":2}}]`, "reject", "malformed"),
		ver("duplicate", "nom de membre répété : mal formé.", `{"app_versions":{"inkwell-invite":2},"app_versions":{}}`, "reject", "malformed"),
		ver("trailing", "octets après l'objet : mal formé.", `{"app_versions":{"inkwell-invite":2}} {}`, "reject", "malformed"),
		ver("too-long", "1025 octets : mal formé.",
			`{"app_versions":{"inkwell-invite":2},"pad":"`+strings.Repeat("x", 1025-len(`{"app_versions":{"inkwell-invite":2},"pad":""}`))+`"}`,
			"reject", "malformed"),
		ver("at-bound", "1024 octets : accepté.",
			`{"app_versions":{"inkwell-invite":2},"pad":"`+strings.Repeat("x", 1024-len(`{"app_versions":{"inkwell-invite":2},"pad":""}`))+`"}`,
			"accept", ""))

	// ---- Key (phase "0" of the joiner, read by the host) ----
	key := append([]byte{tagKey}, pk...)
	badQ := bytes.Clone(key)
	badQ[1], badQ[2] = 0xFF, 0x0F    // first ML-KEM coefficient 0xFFF ≥ q = 3329 (FIPS 203 §7.2)
	withX := func(u string) []byte { // the key with pk_X replaced by u (32 bytes, little-endian hex)
		b := bytes.Clone(key)
		copy(b[1+mlkem.EncapsulationKeySize768:], unhex(u))
		return b
	}
	const (
		uZero     = "0000000000000000000000000000000000000000000000000000000000000000"
		uOne      = "0100000000000000000000000000000000000000000000000000000000000000"
		uOrder8   = "e0eb7a7c3b41b8ae1656e3faf19fc46ada098deb9c32b1fd866205165f49b800" // a point of order 8
		uP        = "edffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f" // p = 2^255 - 19
		uPPlus9   = "f6ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f" // p + 9, non-canonical 9
		uHighBit9 = "0900000000000000000000000000000000000000000000000000000000000080" // 9 with bit 255 set
	)
	keyBad := func(id, why string, in []byte) vector {
		return v("key-"+id, "invite_v2_key", why, nil, in, "reject", map[string]any{"error": "malformed"})
	}
	out = append(out,
		v("key", "invite_v2_key", "Key : 0x01 ‖ clé X-Wing (1216 octets).", nil, key, "accept", map[string]any{"public_key_hex": hx(pk)}),
		keyBad("empty", "message vide.", nil),
		keyBad("short", "1216 octets au lieu de 1217.", key[:len(key)-1]),
		keyBad("long", "1218 octets au lieu de 1217.", append(bytes.Clone(key), 0)),
		keyBad("tag-sealed", "tag 0x02 à la phase \"0\" de celui qui rejoint.", append([]byte{tagSealed}, pk...)),
		keyBad("abort", "Abort à la phase \"0\" de celui qui rejoint (son Abort va en \"1\").", []byte{tagAbort, 1}),
		keyBad("mlkem-modulus", "coefficient ML-KEM ≥ q : clé refusée par le contrôle de FIPS 203 §7.2.", badQ),
		keyBad("x25519-zero", "pk_X = 0 (ordre petit) : secret X25519 nul, rien n'est scellé.", withX(uZero)),
		keyBad("x25519-one", "pk_X = 1 (ordre petit) : secret X25519 nul, rien n'est scellé.", withX(uOne)),
		keyBad("x25519-order-8", "pk_X d'ordre 8 : secret X25519 nul, rien n'est scellé.", withX(uOrder8)),
		keyBad("x25519-p", "pk_X = p (≥ p, non canonique) : refusé.", withX(uP)),
		keyBad("x25519-p-plus-9", "pk_X = p + 9 (≥ p : le point 9 non canonique) : refusé, même si RFC 7748 le réduirait.", withX(uPPlus9)),
		keyBad("x25519-high-bit", "pk_X = 9 avec le bit 255 mis (≥ p) : refusé, même si RFC 7748 l'effacerait.", withX(uHighBit9)),
		keyBad("v1-offer", "une offre texte de magic-wormhole (JSON) : mal formé.", []byte(`{"offer":{"message":"`+legacyTicketPrefix+`AAAA"}}`)))

	// ---- Sealed (phase "0" of the host, read by the joiner) ----
	var secret [16]byte
	for i := range secret {
		secret[i] = u8(0xA0 + i)
	}
	hostStr, _ := peerID(seed("4ccd089b28ff96da9db6c346ec114e0f5b8a319f35aba624da8cf6ed4fb8a6fb").Public()) // RFC 8032 §7.1 TEST 2
	var project trust.ProjectID
	copy(project[:], fixed("project"))
	tk := invite.TicketV2{
		Expires: time.Unix(1764943200, 0), Host: transport.PeerID(hostStr),
		Addrs:   []string{"/ip4/192.0.2.7/udp/7419/quic-v1/p2p/" + hostStr},
		Project: project, Secret: secret, Role: trust.RoleWriter,
		HostKeySHA256: [32]byte(fixed("host-key-pin")),
	}
	text := tk.Text()
	if _, err := invite.ParseTextV2(text); err != nil {
		panic(err)
	}
	k := fixed("spake2-key") // K, the SPAKE2 key of this exchange
	pad := func(t string) []byte { return v2Pad([]byte(t)) }
	sealed := v2Seal(joinerSeed, pk, tr, k, pad(text), "sealed")
	sCtx := func(sd, t, kk []byte) map[string]any {
		return map[string]any{"seed_hex": hx(sd), "transcript_hex": hx(t), "k_hex": hx(kk)}
	}
	good := sCtx(joinerSeed, tr, k)
	flip := func(i int) []byte { b := bytes.Clone(sealed); b[i] ^= 0x01; return b }
	sealedBad := func(id, why string, ctx map[string]any, in []byte, err string) vector {
		return v("sealed-"+id, "invite_v2_sealed", why, ctx, in, "reject", map[string]any{"error": err})
	}
	otherT := v2Transcript("8", sideHost, sideJoiner, pakeHost, pakeJoiner, pk)
	badPad := pad(text)
	badPad[len(badPad)-1] = 'A'
	out = append(out,
		v("sealed", "invite_v2_sealed", "Sealed : 0x02 ‖ enc (1120) ‖ ct (1024 + 16), 2161 octets ; s'ouvre sous la graine, T et la PSK de K ; le texte du ticket précède le bourrage de zéros.",
			good, sealed, "accept", map[string]any{"ticket": text}),
		sealedBad("mlkem-ct", "un octet de ct_M changé : ne s'ouvre pas.", good, flip(1+7), "sealed"),
		sealedBad("x25519-ct", "un octet de ct_X changé : ne s'ouvre pas.", good, flip(1+mlkem.CiphertextSize768+3), "sealed"),
		sealedBad("aead-ct", "un octet du chiffré AES-GCM changé : ne s'ouvre pas.", good, flip(len(sealed)-20), "sealed"),
		sealedBad("tag", "un octet de l'étiquette AES-GCM changé : ne s'ouvre pas.", good, flip(len(sealed)-1), "sealed"),
		sealedBad("other-transcript", "le scellé d'un autre échange (autre numéro, donc autre T) : ne s'ouvre pas.", sCtx(joinerSeed, otherT, k), sealed, "sealed"),
		sealedBad("other-k", "une autre clé K (donc une autre PSK) : ne s'ouvre pas ; X-Wing seul ne suffit pas.", sCtx(joinerSeed, tr, fixed("other-spake2-key")), sealed, "sealed"),
		sealedBad("other-key", "scellé pour une autre clé X-Wing (la clé échangée) : ne s'ouvre pas sous la graine de celui qui rejoint.",
			good, v2Seal(other, xwingPublic(other), tr, k, pad(text), "other-key"), "sealed"),
		sealedBad("empty", "message vide.", good, nil, "malformed"),
		sealedBad("short", "2160 octets au lieu de 2161 : refusé avant l'ouverture.", good, sealed[:len(sealed)-1], "malformed"),
		sealedBad("long", "2162 octets au lieu de 2161 : refusé avant l'ouverture.", good, append(bytes.Clone(sealed), 0), "malformed"),
		sealedBad("tag-key", "tag 0x01 à la phase \"0\" de l'hôte.", good, slices.Concat([]byte{tagKey}, sealed[1:]), "malformed"),
		sealedBad("not-a-ticket", "s'ouvre, mais le texte n'est pas un ticket (§8.3).", good,
			v2Seal(joinerSeed, pk, tr, k, pad(legacyTicketPrefix+"NOTATICKET"), "not-ticket"), "malformed"),
		sealedBad("bad-padding", "s'ouvre, mais un octet non nul suit le premier zéro du bourrage.", good,
			v2Seal(joinerSeed, pk, tr, k, badPad, "bad-padding"), "malformed"),
		sealedBad("empty-text", "s'ouvre, mais le clair n'est que du bourrage (texte vide).", good,
			v2Seal(joinerSeed, pk, tr, k, pad(""), "empty-text"), "malformed"))

	// ---- end of an exchange: Done, Abort ----
	end := func(id, why, side string, in []byte, verdict string, expect map[string]any) vector {
		return v("end-"+id, "invite_v2_end", why, map[string]any{"side": side}, in, verdict, expect)
	}
	out = append(out,
		end("done", "Done, phase \"1\" lue par l'hôte.", "host", []byte{tagDone}, "accept", map[string]any{"result": "done"}),
		end("abort-update-host", "Abort Update lu par l'hôte.", "host", []byte{tagAbort, 1}, "accept", map[string]any{"result": "update"}),
		end("abort-invalid-host", "Abort Invalid lu par l'hôte.", "host", []byte{tagAbort, 2}, "accept", map[string]any{"result": "invalid"}),
		end("abort-update-joiner", "Abort Update, phase \"0\" de l'hôte, lu par celui qui rejoint.", "joiner", []byte{tagAbort, 1}, "accept", map[string]any{"result": "update"}),
		end("abort-invalid-joiner", "Abort Invalid lu par celui qui rejoint.", "joiner", []byte{tagAbort, 2}, "accept", map[string]any{"result": "invalid"}),
		end("abort-reason-0", "raison 0 : mal formé.", "host", []byte{tagAbort, 0}, "reject", map[string]any{"error": "malformed"}),
		end("abort-reason-3", "raison 3 : mal formé.", "host", []byte{tagAbort, 3}, "reject", map[string]any{"error": "malformed"}),
		end("abort-short", "Abort sans raison : mal formé.", "host", []byte{tagAbort}, "reject", map[string]any{"error": "malformed"}),
		end("done-long", "Done suivi d'un octet : mal formé.", "host", []byte{tagDone, 0}, "reject", map[string]any{"error": "malformed"}),
		end("done-from-host", "Done de l'hôte (celui qui rejoint seul l'envoie) : mal formé.", "joiner", []byte{tagDone}, "reject", map[string]any{"error": "malformed"}),
		end("empty", "message vide : mal formé.", "host", nil, "reject", map[string]any{"error": "malformed"}),
		end("key-at-end", "Key à la phase \"1\" : mal formé.", "host", key, "reject", map[string]any{"error": "malformed"}))
	return out
}

// pgpWords reads protocol/invite/pgp-words.txt: per byte, its even and its odd word.
func pgpWords() [256][2]string {
	raw, err := os.ReadFile(filepath.Join("invite", "pgp-words.txt"))
	if err != nil {
		raw, err = os.ReadFile(filepath.Join("..", "..", "invite", "pgp-words.txt"))
	}
	must(err)
	var w [256][2]string
	for i, line := range strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n") {
		f := strings.Fields(line)
		if len(f) != 3 || f[0] != hex.EncodeToString([]byte{u8(i)}) {
			panic("pgp-words.txt: line " + line)
		}
		w[i] = [2]string{f[1], f[2]}
	}
	return w
}

// notAPoint is the first 32-byte encoding y = 2, 3, … that does not decompress to a point of Ed25519.
func notAPoint() []byte {
	for y := byte(2); ; y++ {
		b := make([]byte, 32)
		b[0] = y
		if _, err := new(edwards25519.Point).SetBytes(b); err != nil {
			return b
		}
	}
}
