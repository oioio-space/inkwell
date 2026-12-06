// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"maps"
	"slices"
)

// The link proof (spec §8.8; block PQ1f, ADR 0049). Proposed, enforced from step 3 (protocol/linkproof verifies it,
// PQ1f1); the encoder below is written from the spec text and the runner of linkproof_test.go judges the cases
// independently.
const (
	linkProofVersion = 1
	roleClient       = 1
	roleServer       = 2
)

// linkProof is the proof of §8.8.1 by the end k of role role on the connection whose exporter is cb and whose TLS
// identities are client and server, signed with the ML-DSA key of ml.
func linkProof(k, ml pqKey, role byte, cb []byte, client, server ed25519.PublicKey) []byte {
	m := append([]byte{role}, cb...)
	m = append(append(m, client...), server...)
	sig := compositeSign(ml.ml, k.ed, ctxOf("link-proof"), m)
	b := append([]byte{linkProofVersion, sigalgComposite, role}, ml.mlPub()...)
	return append(b, sig...)
}

// linkProofVectors returns linkproof.json: proofs exchanged on a connection between C (TLS client) and S (TLS server),
// judged by the receiving end against its own exporter, the connection's identities and, when it has one, the key it
// expects for the peer (§8.8.3).
func linkProofVectors(sc, ss signer) (map[string]any, []vector) {
	kc, ks := newPQKey(sc, "C"), newPQKey(ss, "S")
	kq := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-Q"))}, "Q") // the adversary's keys
	keys := hybridKeys(map[string]pqKey{"C": kc, "S": ks, "Q": kq})
	cb := seedBytes("inkwell/test/tls-exporter/connection-1")
	cb2 := seedBytes("inkwell/test/tls-exporter/connection-2")
	c, s, q := kc.pub(), ks.pub(), kq.pub()
	ctx := func(verifier string, extra map[string]any) map[string]any {
		m := map[string]any{"cb_hex": hx(cb), "client_hex": hx(c), "server_hex": hx(s), "verifier_role": verifier}
		maps.Copy(m, extra)
		return m
	}
	lv := func(id, desc string, in []byte, context map[string]any, verdict string) vector {
		return vector{ID: id, Desc: desc, Decoder: "link_proof+verify", Input: hx(in), Verdict: verdict, Context: context}
	}
	byC := linkProof(kc, kc, roleClient, cb, c, s)
	byS := linkProof(ks, ks, roleServer, cb, c, s)
	pin := sha256.Sum256(ks.mlPub())
	other := sha256.Sum256(kq.mlPub())
	sigalg1 := slices.Clone(byS)
	sigalg1[1] = 1
	sigalg9 := slices.Clone(byS)
	sigalg9[1] = 9
	version2 := slices.Clone(byS)
	version2[0] = 2
	roleZero := slices.Clone(byS)
	roleZero[2] = 0
	vs := []vector{
		lv("lp-client-valid", "Preuve du client C, vue par le serveur S, sans clé attendue (C est un inconnu) : la signature composite de role || cb || id_client || id_serveur vérifie sous key || id_client.",
			byC, ctx("server", nil), "accept"),
		lv("lp-server-bound", "Preuve du serveur S, vue par le client C, qui attend pour S sa clé liée : acceptée.",
			byS, ctx("client", map[string]any{"expected_key_hex": hx(ks.mlPub())}), "accept"),
		lv("lp-pin", "Preuve de l'hôte S, vue par C qui rejoint et dont le ticket épingle SHA-256 de la clé de S : acceptée.",
			byS, ctx("client", map[string]any{"expected_key_sha256": hx(pin[:])}), "accept"),
		lv("lp-pin-mismatch", "La même preuve devant une épingle d'une autre clé : refusée.",
			byS, ctx("client", map[string]any{"expected_key_sha256": hx(other[:])}), "reject"),
		lv("lp-wrong-key", "Preuve de S sous sa propre clé, devant un receveur qui attend pour S une autre clé liée : refusée.",
			byS, ctx("client", map[string]any{"expected_key_hex": hx(kq.mlPub())}), "reject"),
		lv("lp-relay-other-exporter", "Relais : la preuve que S a faite sur une autre connexion (autre exportateur, mêmes identités présentées) : refusée.",
			linkProof(ks, ks, roleServer, cb2, c, s), ctx("client", nil), "reject"),
		lv("lp-replay-earlier-connection", "Rejeu : une preuve de S d'une connexion antérieure entre les mêmes identités, présentée sur celle-ci : refusée (un exportateur par connexion).",
			linkProof(ks, ks, roleServer, seedBytes("inkwell/test/tls-exporter/earlier"), c, s), ctx("client", nil), "reject"),
		lv("lp-reflected", "Reflet : la preuve de C lui revient comme celle du serveur : refusée (role 1, le client attend 2).",
			byC, ctx("client", nil), "reject"),
		lv("lp-ids-swapped", "Preuve de S signée avec les identités dans l'autre ordre (serveur puis client) : refusée.",
			linkProof(ks, ks, roleServer, cb, s, c), ctx("client", nil), "reject"),
		lv("lp-other-peer", "Preuve de S signée pour une connexion avec un autre client (Q) : refusée.",
			linkProof(ks, ks, roleServer, cb, q, s), ctx("client", nil), "reject"),
		lv("lp-ed25519-of-other", "L'adversaire, au bout de la connexion sous l'identité de S, signe avec sa propre clé Ed25519 (moitié Ed25519 qui n'est pas id_serveur) : refusée.",
			linkProof(kq, kq, roleServer, cb, c, s), ctx("client", nil), "reject"),
		lv("lp-sigalg-1", "sigalg 1 (Ed25519 seul) : refusée.", sigalg1, ctx("client", nil), "reject"),
		lv("lp-sigalg-unknown", "sigalg 9 (non attribué) : une preuve qui ne se vérifie pas ne prouve rien, refusée.", sigalg9, ctx("client", nil), "reject"),
		lv("lp-version-2", "version 2 (inconnue) : refusée.", version2, ctx("client", nil), "reject"),
		lv("lp-role-zero", "role 0 : refusée.", roleZero, ctx("client", nil), "reject"),
		lv("lp-truncated", "Preuve privée de son dernier octet : refusée.", byS[:len(byS)-1], ctx("client", nil), "reject"),
		lv("lp-trailing", "Preuve suivie d'un octet : refusée (5328 octets exactement).", append(slices.Clone(byS), 0), ctx("client", nil), "reject"),
	}
	for i := range vs {
		vs[i].Status, vs[i].Scope, vs[i].Enforce = "proposed", "transport", hybridEnforce // a link-layer object: the webview never sees it (§21)
	}
	return keys, vs
}
