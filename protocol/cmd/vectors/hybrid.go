// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"slices"
	"strconv"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// Hybrid signatures and the all-hybrid member list (spec §3.5, §4.11; block PQ1c, ADR 0048, round 3).
// Proposed; the encoders below are written from the spec text and the runner of hybrid_test.go decodes and judges
// them independently. Every case is enforced from step 3: protocol/sig verifies the signatures (block PQ1d1),
// protocol/trust the ops v3 and the lists (block PQ1d2a).
const (
	sigalgEd25519   = 1    // §3.5 registry: Ed25519 alone (implicit in op v1/v2, never written in a v3 object)
	sigalgComposite = 2    // §3.5 registry: COMPSIG-MLDSA65-Ed25519-SHA512 (RFC 10073)
	compositeSize   = 3373 // ML-DSA-65 signature (3309) || Ed25519 signature (64)
	mldsaKeySize    = 1952 // ML-DSA-65 public key
	opV3Version     = 3
	compositePrefix = "CompositeAlgorithmSignatures2025" // RFC 10073 §2.2
	compositeLabel  = "COMPSIG-MLDSA65-Ed25519-SHA512"   // RFC 10073 §6
	// hybridEnforce is the migration step from which runners enforce hybrid.json and attest_v2.json:
	// conformance.CurrentStep when protocol/sig (PQ1d1) and protocol/trust (PQ1d2a) gained their codecs.
	hybridEnforce = "step-3"
)

// pqKey is a test device: its Ed25519 identity and its ML-DSA-65 key, both from fixed seeds.
type pqKey struct {
	ed ed25519.PrivateKey
	ml *mldsa.PrivateKey
}

func (k pqKey) pub() ed25519.PublicKey { return k.ed.Public().(ed25519.PublicKey) }
func (k pqKey) mlPub() []byte          { return k.ml.PublicKey().Bytes() }

// mlSeed derives a test ML-DSA-65 seed: SHA-256("inkwell/test/ml-dsa-65/" || name). Never a real key.
func mlSeed(name string) []byte {
	h := sha256.Sum256([]byte("inkwell/test/ml-dsa-65/" + name))
	return h[:]
}

func newPQKey(ed signer, name string) pqKey {
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), mlSeed(name))
	must(err)
	return pqKey{ed: ed.k, ml: ml}
}

// mPrime is RFC 10073's message representative: Prefix || Label || len(ctx) || ctx || SHA-512(M).
func mPrime(ctx string, msg []byte) []byte {
	ph := sha512.Sum512(msg)
	b := append([]byte(compositePrefix+compositeLabel), u8(len(ctx)))
	b = append(b, ctx...)
	return append(b, ph[:]...)
}

// compositeSign signs msg under ctx (RFC 10073 §3.2), ML-DSA deterministically (FIPS 204 §3.4) so that the corpus
// regenerates byte for byte.
func compositeSign(ml *mldsa.PrivateKey, ed ed25519.PrivateKey, ctx string, msg []byte) []byte {
	mp := mPrime(ctx, msg)
	s, err := ml.SignDeterministic(mp, &mldsa.Options{Context: compositeLabel})
	must(err)
	return append(s, ed25519.Sign(ed, mp)...)
}

// ctxOf is the composite context of a signature domain (§3.5): "inkwell/" || domain || "/v2".
func ctxOf(domain string) string { return "inkwell/" + domain + "/v2" }

func sha(b []byte) string { h := sha256.Sum256(b); return hx(h[:]) }

func flip(b []byte, i int) []byte {
	c := slices.Clone(b)
	c[i] ^= 0x01
	return c
}

// hybridKeys documents the test keys of hybrid.json (§21: Ed25519 keys of RFC 8032 §7.1 or the generator's
// derivation; ML-DSA-65 seeds derived by mlSeed).
func hybridKeys(ks map[string]pqKey) map[string]any {
	out := map[string]any{}
	for name, k := range ks {
		out[name] = map[string]string{
			"ed25519_seed_hex": hx(k.ed.Seed()), "ed25519_public_hex": hx(k.pub()),
			"mldsa65_seed_hex": hx(k.ml.Bytes()), "mldsa65_public_sha256": sha(k.mlPub()),
			"note": "ML-DSA-65 seed = SHA-256(\"inkwell/test/ml-dsa-65/" + name + "\")",
		}
	}
	return out
}

// hybridVectors returns hybrid.json: composite signatures (§3.5), ops v3 (§4.11.1-§4.11.3) and the binding rules
// B-1, B-2, D-1, F-1 (§4.11.4).
func hybridVectors(sa, sb signer, rfc map[string]string) (map[string]any, []vector) {
	sc := signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-C"))}
	ka, kb, kc := newPQKey(sa, "A"), newPQKey(sb, "B"), newPQKey(sc, "C")
	kq := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-Q"))}, "Q") // the adversary's ML-DSA key
	keys := hybridKeys(map[string]pqKey{"A": ka, "B": kb, "C": kc, "Q": kq})
	var vs []vector
	vs = append(vs, compositeVectors(ka, rfc)...)
	vs = append(vs, opV3Vectors(ka, kb, kc)...)
	vs = append(vs, listVectors(ka, kb, kc, kq)...)
	for i := range vs {
		vs[i].Status, vs[i].Enforce = "proposed", hybridEnforce
	}
	return keys, vs
}

func seedBytes(tag string) []byte { h := sha256.Sum256([]byte(tag)); return h[:] }

func compositePub(k pqKey) []byte { return append(k.mlPub(), k.pub()...) }

func compositeVectors(ka pqKey, rfc map[string]string) []vector {
	sv := func(id, desc, pub, ctx string, msg, sig []byte, verdict string) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "composite_signature", Input: hx(sig), Verdict: verdict,
			Context: map[string]any{"public_hex": pub, "ctx_hex": hx([]byte(ctx)), "message_hex": hx(msg)},
		}
	}
	var vs []vector
	vs = append(
		vs,
		vector{
			ID: "composite-rfc10073-e", Desc: "RFC 10073 annexe E, id-MLDSA65-Ed25519-SHA512, signature s sur m avec ctx vide (protocol/testdata/composite-rfc10073.json).",
			Decoder: "composite_signature", Input: rfc["s_hex"], Verdict: "accept",
			Context: map[string]any{"public_hex": rfc["pk_hex"], "ctx_hex": "", "message_hex": rfc["m_hex"]},
		},
		vector{
			ID: "composite-rfc10073-e-ctx", Desc: "RFC 10073 annexe E, sWithContext sur m avec le ctx de l'annexe.",
			Decoder: "composite_signature", Input: rfc["sWithContext_hex"], Verdict: "accept",
			Context: map[string]any{"public_hex": rfc["pk_hex"], "ctx_hex": rfc["ctx_hex"], "message_hex": rfc["m_hex"]},
		},
	)
	msg := []byte("abc")
	pub := hx(compositePub(ka))
	good := compositeSign(ka.ml, ka.ed, ctxOf("trust-op"), msg)
	v := sv("composite-trust-op", "Signature composite de A (sigalg 2), domaine trust-op : ctx = « inkwell/trust-op/v2 », M = « abc ». expect donne M' (RFC 10073 §2.2).",
		pub, ctxOf("trust-op"), msg, good, "accept")
	v.Expect = map[string]any{"m_prime_hex": hx(mPrime(ctxOf("trust-op"), msg))}
	vs = append(
		vs, v,
		sv("composite-other-domain", "La même signature présentée pour le domaine attest (ctx « inkwell/attest/v2 ») : refusée, un domaine ne vérifie jamais pour un autre.",
			pub, ctxOf("attest"), msg, good, "reject"),
		sv("composite-mldsa-flipped", "Un bit de la moitié ML-DSA changé : refusée (les deux moitiés DOIVENT vérifier).", pub, ctxOf("trust-op"), msg, flip(good, 0), "reject"),
		sv("composite-ed25519-flipped", "Un bit de la moitié Ed25519 (octet 3309) changé : refusée.", pub, ctxOf("trust-op"), msg, flip(good, 3309), "reject"),
		sv("composite-short", "Signature de 3372 octets : refusée (longueur fixée par sigalg 2 : 3373).", pub, ctxOf("trust-op"), msg, good[:compositeSize-1], "reject"),
		sv("composite-long", "Signature de 3374 octets : refusée.", pub, ctxOf("trust-op"), msg, append(slices.Clone(good), 0), "reject"),
	)
	// S + L in the Ed25519 half: the exact verdict of §3.3 applies to the component.
	ncs := slices.Clone(good)
	addL(ncs[compositeSize-32:])
	vs = append(vs, sv("composite-ed25519-noncanonical-s", "Moitié Ed25519 avec S remplacé par S + L : refusée (verdict exact du §3.3 pour la composante).",
		pub, ctxOf("trust-op"), msg, ncs, "reject"))
	// The ML-DSA half signed with an empty ML-DSA context instead of the Label (non-separability, RFC 10073 §9.2.3).
	mp := mPrime(ctxOf("trust-op"), msg)
	noLabel, err := ka.ml.SignDeterministic(mp, &mldsa.Options{})
	must(err)
	vs = append(vs, sv("composite-mldsa-without-label", "Moitié ML-DSA signée sur M' avec un contexte ML-DSA vide au lieu du Label : refusée (RFC 10073 §3.3).",
		pub, ctxOf("trust-op"), msg, append(noLabel, good[3309:]...), "reject"))
	// Small-order Ed25519 component with the universal signature R = O, S = 0 (crypto.json#ed25519-small-order-key).
	univ := make([]byte, 64)
	univ[0] = 1
	ident := make([]byte, 32)
	ident[0] = 1
	vs = append(vs, sv("composite-small-order-ed25519", "Clé composite dont la moitié Ed25519 est le point neutre, signature universelle R = O, S = 0 : refusée (§3.2 vaut pour la composante).",
		hx(append(ka.mlPub(), ident...)), ctxOf("trust-op"), msg, append(slices.Clone(good[:3309]), univ...), "reject"))
	// Key with its halves swapped: not an ML-DSA-65 key followed by an Ed25519 key.
	vs = append(vs, sv("composite-key-swapped", "Clé composite dans le mauvais ordre (Ed25519 puis ML-DSA) : refusée (RFC 10073 §4.1 : mldsaPK || tradPK).",
		hx(append(ka.pub(), ka.mlPub()...)), ctxOf("trust-op"), msg, good, "reject"))
	// Stripping: the Ed25519 half verifies over M' (weak non-separability evidence), never as a v1 signature.
	vs = append(
		vs,
		vector{
			ID: "composite-ed25519-half-over-m-prime", Desc: "La moitié Ed25519 seule vérifie sur M' (qui commence par « CompositeAlgorithmSignatures2025 ») : c'est la trace qu'exige RFC 10073 §9.2.3.",
			Decoder: "signature", Input: hx(good[3309:]), Verdict: "accept", Expect: map[string]any{"public_hex": hx(ka.pub()), "signed_bytes_hex": hx(mp)},
		},
		vector{
			ID: "composite-ed25519-half-not-v1", Desc: "La même moitié présentée comme signature v1 (« inkwell/trust-op/v1\\x00 » || M) : refusée ; les octets signés v1 commencent par « inkwell/ », jamais par le préfixe composite (§3.5, réutilisation de la clé Ed25519).",
			Decoder: "signature", Input: hx(good[3309:]), Verdict: "reject", Expect: map[string]any{"public_hex": hx(ka.pub()), "signed_bytes_hex": hx(append([]byte("inkwell/trust-op/v1\x00"), msg...))},
		},
	)
	return vs
}

// addL adds the group order L to the little-endian scalar s (32 bytes), as crypto.json#ed25519-noncanonical-s does.
func addL(s []byte) {
	l := []byte{0xed, 0xd3, 0xf5, 0x5c, 0x1a, 0x63, 0x12, 0x58, 0xd6, 0x9c, 0xf7, 0xa2, 0xde, 0xf9, 0xde, 0x14, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x10}
	carry := 0
	for i := range 32 {
		v := int(s[i]) + int(l[i]) + carry
		s[i] = u8(v & 0xff)
		carry = v >> 8
	}
}

// opV3 is the op of §4.11.1, version 3: sigalg second, the fields of op v2, then the ML-DSA-65 key of the subject
// that an admission (genesis or Add) carries.
type opV3 struct {
	name, rootURL           string
	author, subject         ed25519.PublicKey
	key, sig                []byte
	prev, seen, seenListing []trust.Hash
	lamport                 uint64
	person                  [32]byte
	kind, role, sigalg      byte
}

func appendHashes(b []byte, hs []trust.Hash) []byte {
	b = append(b, u8(len(hs)))
	for _, h := range hs {
		b = append(b, h[:]...)
	}
	return b
}

// body is everything the signature covers after the ProjectID: the op without sig.
func (o opV3) body() []byte {
	b := []byte{opV3Version, o.sigalg, o.kind, o.role}
	b = binary.BigEndian.AppendUint64(b, o.lamport)
	b = append(b, o.author...)
	b = append(b, o.subject...)
	b = append(b, o.person[:]...)
	b = binary.BigEndian.AppendUint16(b, u16(len(o.name)))
	b = append(b, o.name...)
	b = binary.BigEndian.AppendUint16(b, u16(len(o.rootURL)))
	b = append(b, o.rootURL...)
	b = appendHashes(b, o.prev)
	b = appendHashes(b, o.seen)
	b = appendHashes(b, o.seenListing)
	b = binary.BigEndian.AppendUint16(b, u16(len(o.key)))
	return append(b, o.key...)
}

func (o opV3) encode() []byte { return append(o.body(), o.sig...) }

// signV3 sets sigalg 2 and signs ProjectID || body under ctx "inkwell/trust-op/v2" with the composite of the
// author's Ed25519 key and ml; a genesis uses 32 zero bytes.
func (o *opV3) signV3(project trust.ProjectID, ed ed25519.PrivateKey, ml *mldsa.PrivateKey) {
	o.sigalg = sigalgComposite
	o.sig = compositeSign(ml, ed, ctxOf("trust-op"), append(slices.Clone(project[:]), o.body()...))
}

// node is a stored op, for building causal scenarios.
type node struct {
	enc     []byte
	lamport uint64
	hash    trust.Hash
}

func nodeV3(o opV3) node {
	e := o.encode()
	return node{enc: e, lamport: o.lamport, hash: sha256.Sum256(e)}
}

// parentsOf gives the sorted parent hashes and the Lamport clock of an op whose parents are ps (§4.1).
func parentsOf(ps []node) ([]trust.Hash, uint64) {
	var hs []trust.Hash
	var lam uint64
	for _, p := range ps {
		hs = append(hs, p.hash)
		lam = max(lam, p.lamport)
	}
	slices.SortFunc(hs, func(a, b trust.Hash) int { return bytes.Compare(a[:], b[:]) })
	return hs, lam + 1
}

// v3 builds and signs an op v3 by k (its Ed25519 key and the ML-DSA key ml), on parents ps.
func v3(pid trust.ProjectID, k pqKey, ml *mldsa.PrivateKey, ps []node, o opV3) opV3 {
	o.prev, o.lamport = parentsOf(ps)
	o.author = k.pub()
	o.signV3(pid, k.ed, ml)
	return o
}

func hashHex(n node) string { return hx(n.hash[:]) }

func genesisV3(k pqKey) (opV3, trust.ProjectID) {
	g := opV3{kind: 1, role: 3, subject: k.pub(), author: k.pub(), name: "Projet démo", rootURL: "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ", key: k.mlPub()}
	g.signV3(trust.ProjectID{}, k.ed, k.ml)
	return g, trust.ProjectID(sha256.Sum256(g.encode()))
}

func opV3Vectors(ka, kb, kc pqKey) []vector {
	gen, pid := genesisV3(ka)
	g := nodeV3(gen)
	ov := func(id, desc string, enc []byte, project trust.ProjectID, bound []byte, verdict string, expect map[string]any) vector {
		ctx := map[string]any{"project_hex": hx(project[:])}
		if bound != nil {
			ctx["author_key_hex"] = hx(bound)
		}
		return vector{ID: id, Desc: desc, Decoder: "trust_op_v3+verify", Input: hx(enc), Verdict: verdict, Context: ctx, Expect: expect}
	}
	vs := []vector{ov("opv3-genesis", "Genèse v3 de A : elle porte la clé ML-DSA-65 de A (nkey 1952) et elle est signée en sigalg 2 sous (clé portée || A), avec un ProjectID nul ; ProjectID = SHA-256 de l'encodage complet.",
		gen.encode(), trust.ProjectID{}, nil, "accept", map[string]any{"project_id_hex": hx(pid[:]), "size": len(gen.encode())})}
	gnk := opV3{kind: 1, role: 3, subject: ka.pub(), author: ka.pub(), name: "Projet démo", rootURL: "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ"}
	gnk.signV3(trust.ProjectID{}, ka.ed, ka.ml)
	vs = append(vs, ov("opv3-genesis-without-key", "Genèse v3 sans clé portée : refusée (l'admission du créateur porte sa clé).", gnk.encode(), trust.ProjectID{}, nil, "reject", nil))
	add := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 3, subject: kb.pub(), name: "Béa", key: kb.mlPub()})
	vs = append(vs, ov("opv3-add", "A ajoute B comme admin : l'Add porte la clé ML-DSA-65 de B, et il est signé par A sous la clé liée à A (context.author_key_hex).",
		add.encode(), pid, ka.mlPub(), "accept", map[string]any{"hash_hex": hashHex(nodeV3(add)), "lamport": 1, "size": len(add.encode())}))
	vs = append(vs, ov("opv3-add-wrong-author-key", "Le même Add vérifié sous la clé ML-DSA de B : refusé.", add.encode(), pid, kb.mlPub(), "reject", nil))
	noKey := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kc.pub(), name: "Cé"})
	vs = append(vs, ov("opv3-add-without-key", "Add v3 sans la clé du nouvel appareil : refusé (nkey = 1952 pour un Add).", noKey.encode(), pid, ka.mlPub(), "reject", nil))
	keyOnSet := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 3, role: 2, subject: kb.pub(), key: kb.mlPub()})
	vs = append(vs, ov("opv3-key-on-setrole", "SetRole qui porte une clé : refusé (nkey = 0 hors genèse et Add).", keyOnSet.encode(), pid, ka.mlPub(), "reject", nil))
	short := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kc.pub(), name: "Cé", key: kc.mlPub()[:mldsaKeySize-1]})
	vs = append(vs, ov("opv3-add-key-length", "Add dont la clé portée fait 1951 octets : refusé.", short.encode(), pid, ka.mlPub(), "reject", nil))
	rootOnAdd := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kc.pub(), name: "Cé", rootURL: "automerge:x", key: kc.mlPub()})
	vs = append(vs, ov("opv3-root-url-on-add", "Add v3 avec root_url non vide : refusé.", rootOnAdd.encode(), pid, ka.mlPub(), "reject", nil))
	k7 := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 7, subject: ka.pub()})
	vs = append(vs, ov("opv3-kind-7", "kind 7 (non attribué) : refusé.", k7.encode(), pid, ka.mlPub(), "reject", nil))
	s1 := add
	s1.sigalg = sigalgEd25519
	s1.sig = ed25519.Sign(ka.ed, append([]byte("inkwell/trust-op/v1\x00"), append(slices.Clone(pid[:]), s1.body()...)...))
	vs = append(vs, ov("opv3-sigalg-1", "Op v3 en sigalg 1 (Ed25519 seul) : refusée ; une liste n'a pas de chemin classique.", s1.encode(), pid, ka.mlPub(), "reject", nil))
	s0 := add
	s0.sigalg = 0
	vs = append(vs, ov("opv3-sigalg-0", "sigalg 0 (réservé) : refusée.", s0.encode(), pid, ka.mlPub(), "reject", nil))
	s9 := add
	s9.sigalg = 9
	vs = append(vs, ov("opv3-sigalg-unknown", "sigalg 9 (non attribué), deuxième octet : l'op est ignorée sans sanction après le seul contrôle de la taille totale (§1.4.2).", s9.encode(), pid, ka.mlPub(), "ignore", nil))
	vs = append(vs, ov("opv3-trailing", "Op suivie d'un octet en trop : refusée (§1.3).", append(add.encode(), 0), pid, ka.mlPub(), "reject", nil))
	huge := add.encode()
	off := 4 + 8 + 32*3 + 2 + len(add.name) + 2 + 1 + 32*len(add.prev) + 1 + 1 // offset of nkey
	binary.BigEndian.PutUint16(huge[off:], 0xFFFF)
	vs = append(vs, ov("opv3-nkey-huge", "nkey = 65535 : refusé avant toute allocation (au-delà des octets restants).", huge, pid, ka.mlPub(), "reject", nil))
	mixed := add
	edv1 := ed25519.Sign(ka.ed, append([]byte("inkwell/trust-op/v1\x00"), append(slices.Clone(pid[:]), mixed.body()...)...))
	mixed.sig = append(slices.Clone(add.sig[:3309]), edv1...)
	vs = append(vs, ov("opv3-ed25519-half-v1", "Op v3 dont la moitié Ed25519 est une signature v1 des mêmes octets au lieu de M' : refusée.", mixed.encode(), pid, ka.mlPub(), "reject", nil))
	v1g := classicalOp(trust.ProjectID{}, signer{ka.ed}, nil, 1, 3, ka.pub(), "Projet démo", "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ")
	vs = append(vs, ov("op-v1-refused", "Une op de version 1 (ici une genèse v1, liste classique) : refusée avec l'erreur « liste classique : projet à recréer » (§4.11.7).",
		v1g, trust.ProjectID{}, nil, "reject", nil))
	return vs
}

// listStep is one op of a trust_list scenario and whether §4.11.3 stores it.
type listStep struct {
	n       node
	stored  bool
	comment string
}

func listScenario(id, desc string, pid trust.ProjectID, steps []listStep, bound map[string][]byte, names map[string]ed25519.PublicKey) vector {
	var in []string
	var ops, ks []map[string]any
	for _, s := range steps {
		in = append(in, hx(s.n.enc))
		ops = append(ops, map[string]any{"hash_hex": hashHex(s.n), "stored": s.stored, "note": s.comment})
	}
	for _, name := range []string{"A", "B", "C"} {
		if pq, ok := bound[name]; ok {
			b := "none"
			if pq != nil {
				b = sha(pq)
			}
			ks = append(ks, map[string]any{"public_hex": hx(names[name]), "key_sha256": b})
		}
	}
	return vector{
		ID: id, Desc: desc, Decoder: "trust_list", Inputs: in, Verdict: "accept",
		Context: map[string]any{"project_hex": hx(pid[:])}, Expect: map[string]any{"ops": ops, "keys": ks},
	}
}

// listVectors are the list-level cases of §4.11.3 (decoder trust_list): R-0, K-1, K-2.
func listVectors(ka, kb, kc, kq pqKey) []vector {
	gen, pid := genesisV3(ka)
	g := nodeV3(gen)
	names := map[string]ed25519.PublicKey{"A": ka.pub(), "B": kb.pub(), "C": kc.pub()}
	addB := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 3, subject: kb.pub(), name: "Béa", key: kb.mlPub()}))
	var vs []vector

	addC := nodeV3(v3(pid, kb, kb.ml, []node{addB}, opV3{kind: 2, role: 2, subject: kc.pub(), name: "Cé", key: kc.mlPub()}))
	setC := nodeV3(v3(pid, kb, kb.ml, []node{addC}, opV3{kind: 3, role: 1, subject: kc.pub()}))
	forged := nodeV3(v3(pid, kb, kq.ml, []node{addB}, opV3{kind: 4, subject: kc.pub()}))
	phantom := nodeV3(v3(pid, kb, kb.ml, []node{setC}, opV3{kind: 3, role: 2, subject: kq.pub()}))
	vs = append(vs, listScenario("list-hybrid", "K-1 : la genèse lie A à sa clé, l'Add de A lie B à la sienne ; les ops de B signées sous la clé liée à B sont stockées ; une op « de B » signée sous une autre clé ML-DSA (un faussaire d'Ed25519) est refusée ; un SetRole d'une clé jamais admise aussi.",
		pid, []listStep{
			{g, true, "genèse v3 de A"},
			{addB, true, "A ajoute B admin, avec sa clé"},
			{addC, true, "B ajoute C, avec sa clé"},
			{setC, true, "B change le rôle de C"},
			{forged, false, "op de B sous une clé qui n'est pas la sienne"},
			{phantom, false, "SetRole d'une clé jamais admise (aucun membre sans clé)"},
		},
		map[string][]byte{"A": ka.mlPub(), "B": kb.mlPub(), "C": kc.mlPub()}, names))

	readd := nodeV3(v3(pid, ka, ka.ml, []node{addB}, opV3{kind: 2, role: 2, subject: kb.pub(), name: "Béa", key: kq.mlPub()}))
	same := nodeV3(v3(pid, ka, ka.ml, []node{addB}, opV3{kind: 2, role: 2, subject: kb.pub(), name: "Béa" + "!", key: kb.mlPub()}))
	vs = append(vs, listScenario("list-one-key-per-device", "K-2 : un nouvel Add de B qui porte une autre clé que celle déjà liée à B dans son passé est refusé ; avec la même clé, il est stocké (un appareil a une clé ML-DSA, pour toujours).",
		pid, []listStep{
			{g, true, "genèse v3"},
			{addB, true, "A ajoute B, avec sa clé"},
			{readd, false, "A ajoute B de nouveau avec une autre clé"},
			{same, true, "A ajoute B de nouveau avec la même clé"},
		},
		map[string][]byte{"A": ka.mlPub(), "B": kb.mlPub()}, names))

	cOk := nodeV3(v3(pid, ka, ka.ml, []node{addB}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kc.mlPub()}))
	cBad := nodeV3(v3(pid, kb, kb.ml, []node{addB}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kq.mlPub()}))
	byC := nodeV3(v3(pid, kc, kc.ml, []node{cOk}, opV3{kind: 3, role: 1, subject: kb.pub()}))
	both := nodeV3(v3(pid, kc, kc.ml, []node{cOk, cBad}, opV3{kind: 3, role: 2, subject: kb.pub()}))
	vs = append(vs, listScenario("list-conflicting-admissions", "K-1 : deux admissions concurrentes de C portent des clés différentes (une invitation erronée) ; une op de C qui ne voit que la bonne est stockée ; une op de C qui voit les deux est refusée (aucune clé unique).",
		pid, []listStep{
			{g, true, "genèse v3"},
			{addB, true, "A ajoute B admin"},
			{cOk, true, "A ajoute C avec sa clé"},
			{cBad, true, "B ajoute C avec une autre clé, en concurrence"},
			{byC, true, "op de C qui ne voit que l'admission par A"},
			{both, false, "op de C qui voit les deux admissions"},
		},
		map[string][]byte{"A": ka.mlPub(), "B": kb.mlPub(), "C": nil}, names))

	// B1: a removed admin binds nothing: B's Add of C, concurrent to B's removal, does not stand in the past of C's op.
	rmB := nodeV3(v3(pid, ka, ka.ml, []node{addB}, opV3{kind: 4, subject: kb.pub()}))
	bAddsC := nodeV3(v3(pid, kb, kb.ml, []node{addB}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kq.mlPub()}))
	cOp := nodeV3(v3(pid, kc, kq.ml, []node{rmB, bAddsC}, opV3{kind: 3, role: 1, subject: ka.pub()}))
	late := nodeV3(v3(pid, kb, kb.ml, []node{rmB}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kq.mlPub()}))
	vs = append(vs, listScenario("list-removed-admin-binds-nothing", "B1 : A retire B ; l'Add de C par B, concurrent à ce retrait, n'est pas debout dans le passé d'une op qui voit les deux : il ne lie rien, et l'op « de C » sous la clé qu'il portait est refusée ; après son retrait, B n'a plus de clé liée et ne signe plus rien.",
		pid, []listStep{
			{g, true, "genèse v3"},
			{addB, true, "A ajoute B admin"},
			{rmB, true, "A retire B"},
			{bAddsC, true, "B ajoute C (clé d'un tiers), en concurrence avec son retrait"},
			{cOp, false, "op « de C » qui voit le retrait de B et son Add"},
			{late, false, "Add par B après son retrait : B n'a plus de clé liée"},
		},
		map[string][]byte{"A": ka.mlPub(), "B": nil, "C": nil}, names))

	// B2: a standing Remove clears the binding: C comes back under the same PeerID with a new ML-DSA key.
	addC3 := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kc.mlPub()}))
	rmC := nodeV3(v3(pid, ka, ka.ml, []node{addC3}, opV3{kind: 4, subject: kc.pub()}))
	readdC := nodeV3(v3(pid, ka, ka.ml, []node{rmC}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kq.mlPub()}))
	newKey := nodeV3(v3(pid, kc, kq.ml, []node{readdC}, opV3{kind: 3, role: 1, subject: ka.pub()}))
	oldKey := nodeV3(v3(pid, kc, kc.ml, []node{readdC}, opV3{kind: 3, role: 2, subject: ka.pub()}))
	vs = append(vs, listScenario("list-readmitted-new-key", "B2 : A retire C, puis l'ajoute de nouveau, même PeerID, avec une nouvelle clé ML-DSA (le retrait efface la clé liée) ; l'op de C sous la nouvelle clé est stockée, sous l'ancienne refusée.",
		pid, []listStep{
			{g, true, "genèse v3"},
			{addC3, true, "A ajoute C admin, avec sa clé"},
			{rmC, true, "A retire C"},
			{readdC, true, "A ajoute C de nouveau, nouvelle clé"},
			{newKey, true, "op de C sous la nouvelle clé"},
			{oldKey, false, "op de C sous l'ancienne clé"},
		},
		map[string][]byte{"A": ka.mlPub(), "C": kq.mlPub()}, names))

	// D1: B received admin in its past, then A demoted it: B's Add of C is stored (the author was admin in its causal
	// past, §4.11.3) but does not stand in the fold, so it binds nothing to C: C's own op is refused (K-1, no bound key).
	// Q was never admitted: its op is refused because its author never received the admin role in its past.
	setB := nodeV3(v3(pid, ka, ka.ml, []node{addB}, opV3{kind: 3, role: 2, subject: kb.pub()}))
	demAdd := nodeV3(v3(pid, kb, kb.ml, []node{setB}, opV3{kind: 2, role: 3, subject: kc.pub(), name: "Cé", key: kc.mlPub()}))
	cNoKey := nodeV3(v3(pid, kc, kc.ml, []node{demAdd}, opV3{kind: 3, role: 1, subject: ka.pub()}))
	neverAdmin := nodeV3(v3(pid, kq, kq.ml, []node{demAdd}, opV3{kind: 3, role: 1, subject: ka.pub()}))
	vs = append(vs, listScenario("list-demoted-admin", "§4.11.3 : A ajoute B admin, puis le passe rédacteur ; l'Add de C par B, dont le passé contient les deux, est stocké (B a reçu le rôle admin dans son passé) mais ne tient pas dans le pli : C n'a aucune clé liée, et son op est refusée (K-1). Une op de Q, jamais admis, est refusée (auteur sans rôle admin dans son passé).",
		pid, []listStep{
			{g, true, "genèse v3"},
			{addB, true, "A ajoute B admin"},
			{setB, true, "A passe B rédacteur"},
			{demAdd, true, "B (rédacteur) ajoute C admin : stocké, sans effet dans le pli"},
			{cNoKey, false, "op de C sous sa propre clé : aucune clé liée (K-1)"},
			{neverAdmin, false, "op de Q, jamais admis : auteur sans rôle admin dans son passé"},
		},
		map[string][]byte{"A": ka.mlPub(), "B": kb.mlPub(), "C": nil}, names))

	v1enc := classicalOp(pid, signer{ka.ed}, []node{g}, 2, 2, kc.pub(), "Cé", "")
	v1n := node{enc: v1enc, lamport: 1, hash: sha256.Sum256(v1enc)}
	vs = append(vs, listScenario("list-classical-refused", "R-0 : une op de version 1, même bien signée par un admin, est refusée dans une liste hybride.",
		pid, []listStep{{g, true, "genèse v3"}, {v1n, false, "op v1 de A"}}, map[string][]byte{"A": ka.mlPub()}, names))
	return vs
}

// sealOps is the number of distinct ops of the sealed list: the bound of §4.1 (1024) plus the one refused.
const sealOps = 1025

// hybridSealVectors returns hybrid_seal.json: the list sealed at 1024 ops (§4.1, §6.1). Wide, never a chain: A adds 32
// devices on the genesis, then every other op is a SetRole of A on one of two devices, on the two Adds, so that the
// causal past of an op stays small. An exact duplicate before the 1024th distinct op does not count; the 1024th is
// stored, the 1025th refused.
func hybridSealVectors(sa signer) (map[string]any, []vector) {
	ka := newPQKey(sa, "A")
	gen, pid := genesisV3(ka)
	g := nodeV3(gen)
	const devices = 32
	adds := make([]node, devices)
	subjects := make([]ed25519.PublicKey, devices)
	for i := range adds {
		name := "D" + strconv.Itoa(i+1)
		kd := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-" + name))}, name)
		subjects[i] = kd.pub()
		adds[i] = nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kd.pub(), name: name, key: kd.mlPub()}))
	}
	distinct := append([]node{g}, adds...)
fill:
	for i := range devices {
		for j := i + 1; j < devices; j++ {
			for _, subj := range []int{i, j} {
				for role := byte(1); role <= 3; role++ {
					if len(distinct) == sealOps {
						break fill
					}
					distinct = append(distinct, nodeV3(v3(pid, ka, ka.ml, []node{adds[i], adds[j]}, opV3{kind: 3, role: role, subject: subjects[subj]})))
				}
			}
		}
	}
	// The duplicate comes before the 1024th distinct op, after the first SetRoles.
	const dupAt, dupOf = 100, 50
	steps := make([]listStep, 0, sealOps+1)
	for i, n := range distinct {
		if i == dupAt {
			steps = append(steps, listStep{distinct[dupOf], true, "copie exacte d'une op déjà détenue : sans effet, hors du compte ; stored : true, car elle est détenue dans la liste après cette entrée"})
		}
		note := "SetRole de A"
		switch {
		case i == 0:
			note = "genèse v3"
		case i <= devices:
			note = "A ajoute D" + strconv.Itoa(i) + " sur la genèse"
		}
		steps = append(steps, listStep{n, i < sealOps-1, note})
	}
	steps[len(steps)-2].comment = "la 1024e op distincte : stockée, la liste est scellée"
	steps[len(steps)-1].comment = "la 1025e op distincte : refusée, la liste est scellée"
	v := listScenario("list-sealed", "§4.1, §6.1 : une liste de 1024 ops est scellée. La genèse, 32 Adds sur la genèse, puis des SetRole de A sur deux appareils (passé de trois ops au plus : large, jamais une chaîne) ; une copie exacte d'une op déjà détenue, avant la 1024e op distincte, n'est ni stockée de nouveau ni comptée (un lecteur qui la compte scelle une op trop tôt) ; la 1024e op distincte est stockée, la 1025e refusée. Dans expect.ops, stored signifie détenue dans la liste après cette entrée : vrai pour une op nouvellement stockée comme pour la copie d'une op déjà détenue.",
		pid, steps, map[string][]byte{"A": ka.mlPub()}, map[string]ed25519.PublicKey{"A": ka.pub()})
	v.Status, v.Enforce = "proposed", hybridEnforce
	return hybridKeys(map[string]pqKey{"A": ka}), []vector{v}
}
