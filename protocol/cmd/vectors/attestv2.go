// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strings"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// Attestation, version 2 (spec §4.12; block PQ1d2a, ADR 0048). Proposed, enforced from step 3 (protocol/trust decodes
// and verifies it); the encoder below is written from the spec text and the runner of attestv2_test.go decodes and
// judges the cases independently.
const attestV2Version = 2

// attestV2 is the attestation of §4.12: sigalg second, then the fields of version 1, then a composite signature in
// domain attest over everything before it.
type attestV2 struct {
	signer  ed25519.PublicKey
	doc     string
	heads   []trust.Hash
	sig     []byte
	seq     uint64
	project trust.ProjectID
	sigalg  byte
}

func (a attestV2) body() []byte {
	b := []byte{attestV2Version, a.sigalg}
	b = append(b, a.project[:]...)
	b = append(b, a.signer...)
	b = binary.BigEndian.AppendUint64(b, a.seq)
	b = binary.BigEndian.AppendUint16(b, u16(len(a.doc)))
	b = append(b, a.doc...)
	b = binary.BigEndian.AppendUint16(b, u16(len(a.heads)))
	for _, h := range a.heads {
		b = append(b, h[:]...)
	}
	return b
}

func (a attestV2) encode() []byte { return append(a.body(), a.sig...) }

// signed returns a signed by k under its ML-DSA key ml in domain (attest for a valid one), with the given sigalg
// written in the signed bytes.
func (a attestV2) signed(k pqKey, ml pqKey, domain string, sigalg byte) attestV2 {
	a.signer, a.sigalg = k.pub(), sigalg
	a.sig = compositeSign(ml.ml, k.ed, ctxOf(domain), a.body())
	return a
}

func testHashes(tag string, n int) []trust.Hash {
	hs := make([]trust.Hash, n)
	for i := range n {
		hs[i] = sha256.Sum256([]byte(tag + "/" + string(rune('a'+i%26)) + strings.Repeat("x", i/26)))
	}
	slices.SortFunc(hs, func(a, b trust.Hash) int { return bytes.Compare(a[:], b[:]) })
	return hs
}

// attestV2Vectors returns attest_v2.json: one list (a single chain by the creator A: B writer, C reader, D writer then
// suspended, E writer then removed) and attestations judged against it (§4.3 conditions, signature under liée(liste
// stockée, signer), §4.11.3).
func attestV2Vectors(sa, sb signer) (map[string]any, []vector) {
	ka, kb := newPQKey(sa, "A"), newPQKey(sb, "B")
	kc := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-C"))}, "C")
	kd := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-D"))}, "D")
	ke := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-E"))}, "E")
	kq := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-Q"))}, "Q") // the adversary's ML-DSA key
	keys := hybridKeys(map[string]pqKey{"A": ka, "B": kb, "C": kc, "D": kd, "E": ke, "Q": kq})

	gen, pid := genesisV3(ka)
	chain := []node{nodeV3(gen)}
	// Suspend and Remove carry a non-empty frontier, as their emitter must (§4.11.1); no decision log exists here, so
	// seen_listing holds a fixed test hash.
	tip := testHashes("inkwell/test/listing-tip", 1)
	for _, o := range []opV3{
		{kind: 2, role: 2, subject: kb.pub(), name: "Béa", key: kb.mlPub()},
		{kind: 2, role: 1, subject: kc.pub(), name: "Cé", key: kc.mlPub()},
		{kind: 2, role: 2, subject: kd.pub(), name: "Dé", key: kd.mlPub()},
		{kind: 5, subject: kd.pub(), seenListing: tip},
		{kind: 2, role: 2, subject: ke.pub(), name: "Eu", key: ke.mlPub()},
		{kind: 4, subject: ke.pub(), seenListing: tip},
	} {
		chain = append(chain, nodeV3(v3(pid, ka, ka.ml, chain[len(chain)-1:], o)))
	}
	var list []string
	for _, n := range chain {
		list = append(list, hx(n.enc))
	}

	base := attestV2{project: pid, seq: 7, doc: "main", heads: testHashes("inkwell/test/head", 2)}
	av := func(id, desc string, enc []byte, verdict string) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "attestation_v2+verify", Input: hx(enc), Verdict: verdict,
			Context: map[string]any{"project_hex": hx(pid[:]), "list_hex": list},
		}
	}
	byB := base.signed(kb, kb, "attest", sigalgComposite)
	vs := []vector{
		av("attv2-valid-writer", "B, appareil d'écriture, atteste deux têtes : sigalg 2, domaine attest (ctx « inkwell/attest/v2 »), M = tout ce qui précède sig, signée sous liée(liste, B) || B : acceptée.",
			byB.encode(), "accept"),
		av("attv2-valid-admin", "A, le créateur (admin), atteste : acceptée.", base.signed(ka, ka, "attest", sigalgComposite).encode(), "accept"),
		av("attv2-reader", "C, lecteur, atteste : refusée (§4.3 : rôle écriture ou admin).", base.signed(kc, kc, "attest", sigalgComposite).encode(), "reject"),
		av("attv2-suspended", "D, appareil d'écriture suspendu, atteste : refusée (§4.3 : non suspendu).", base.signed(kd, kd, "attest", sigalgComposite).encode(), "reject"),
		av("attv2-removed-signer", "E, retiré, atteste sous sa propre clé : refusée (un retrait debout efface la clé liée, §4.11.3 ; E n'est plus membre).",
			base.signed(ke, ke, "attest", sigalgComposite).encode(), "reject"),
		av("attv2-wrong-key", "Une attestation « de B » signée sous une autre clé ML-DSA (un faussaire d'Ed25519) : refusée (la clé liée à B, §4.12).",
			base.signed(kb, kq, "attest", sigalgComposite).encode(), "reject"),
	}
	v1, err := trust.NewAttestation(signer{kb.ed}, pid, base.doc, base.heads, base.seq)
	must(err)
	vs = append(vs, av("attv2-v1-refused", "La même attestation de B en version 1 (Ed25519 seul) : refusée, une liste hybride n'a que des attestations v2 (§4.12).",
		trust.EncodeAttestation(v1), "reject"))
	vs = append(vs, av("attv2-sigalg-0", "sigalg 0 (réservé) : refusée.", base.signed(kb, kb, "attest", 0).encode(), "reject"))
	s1 := base
	s1.signer, s1.sigalg = kb.pub(), sigalgEd25519
	s1.sig = ed25519.Sign(kb.ed, append([]byte("inkwell/attest/v1\x00"), s1.body()...))
	vs = append(vs, av("attv2-sigalg-1", "sigalg 1 (Ed25519 seul) : refusée ; une version nouvelle n'a pas de chemin classique (§3.5).", s1.encode(), "reject"))
	other := base
	other.project = sha256.Sum256([]byte("inkwell/test/other-project"))
	vs = append(vs, av("attv2-other-project", "B atteste pour un autre projet : refusée (project n'est pas celui de la session, §4.3).",
		other.signed(kb, kb, "attest", sigalgComposite).encode(), "reject"))
	vs = append(vs, av("attv2-domain-trust-op", "Attestation de B signée dans le domaine trust-op : refusée (un domaine ne vérifie jamais pour un autre, §3.5).",
		base.signed(kb, kb, "trust-op", sigalgComposite).encode(), "reject"))
	unsorted := base
	unsorted.heads = []trust.Hash{base.heads[1], base.heads[0]}
	vs = append(vs, av("attv2-heads-unsorted", "Têtes non strictement croissantes : refusée.", unsorted.signed(kb, kb, "attest", sigalgComposite).encode(), "reject"))
	many := base
	many.heads = testHashes("inkwell/test/head", 65)
	vs = append(vs, av("attv2-heads-65", "65 têtes (au plus 64) : refusée.", many.signed(kb, kb, "attest", sigalgComposite).encode(), "reject"))
	vs = append(vs,
		av("attv2-trailing", "Attestation valide suivie d'un octet en trop : refusée (§1.3).", append(byB.encode(), 0), "reject"),
		av("attv2-truncated", "Attestation valide privée de son dernier octet : refusée.", byB.encode()[:len(byB.encode())-1], "reject"))
	big := base
	big.doc = strings.Repeat("d", 6000)
	vs = append(vs, av("attv2-oversize", "Attestation de plus de 8192 octets (doc de 6000 octets) : refusée (§16.1, avant toute autre lecture).",
		big.signed(kb, kb, "attest", sigalgComposite).encode(), "reject"))
	vs = append(vs, av("attv2-sigalg-unknown", "sigalg 9 (non attribué), deuxième octet : ignorée sans sanction après le seul contrôle de la taille (§3.5, §1.4.2).",
		base.signed(kb, kb, "attest", 9).encode(), "ignore"))
	for i := range vs {
		vs[i].Status, vs[i].Enforce = "proposed", hybridEnforce
	}
	return keys, vs
}
