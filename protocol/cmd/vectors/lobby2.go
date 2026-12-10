// SPDX-License-Identifier: MPL-2.0

package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"maps"
	"slices"
	"strings"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// The hybrid lobby (spec §8.3 ticket v2, §8.9 /inkwell/lobby/2.0.0; block PQ1d2b). Proposed, enforced from step 3:
// protocol/invite is the reference (block PQ1d2b1); the encoders below are written from the spec text and the runner of
// lobby2_test.go judges every case independently.

// l2Ticket is the ticket of §8.3, version 2: hostKey is the SHA-256 pin of the host's ML-DSA-65 key.
type l2Ticket struct {
	host                      string
	addrs                     []string
	person                    *[32]byte
	project, hostKey          [32]byte
	secret                    [16]byte
	expires                   uint64
	version, flagsExtra, role byte
}

func (t l2Ticket) raw() []byte {
	flags := t.flagsExtra
	if t.person != nil {
		flags |= 1
	}
	b := []byte{t.version, flags, t.role}
	b = append(b, t.project[:]...)
	if t.person != nil {
		b = append(b, t.person[:]...)
	}
	b = append(b, t.secret[:]...)
	b = binary.BigEndian.AppendUint64(b, t.expires)
	b = append(append(b, u8(len(t.host))), t.host...)
	b = append(b, t.hostKey[:]...)
	b = append(b, u8(len(t.addrs)))
	for _, a := range t.addrs {
		b = append(append(b, u8(len(a))), a...)
	}
	return b
}

func l2Text(prefix string, raw []byte) string {
	return prefix + base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw)
}

// l2Request is a request of §8.9.1: kind 1 Hello, 2 Ask, 3 Redeem; sigalg and key for Ask and Redeem.
func l2Request(kind byte, project [32]byte, secret [16]byte, name string, sigalg byte, key []byte) []byte {
	b := []byte{kind}
	if kind == 3 {
		b = append(b, project[:]...)
		b = append(b, secret[:]...)
	}
	if kind == 2 || kind == 3 {
		b = append(append(b, u8(len(name))), name...)
		b = append(append(b, sigalg), key...)
	}
	return b
}

// l2Welcome is a Welcome stream of §8.9.1: kind 2, n u16, total u32, then n × (len u16 ; op).
func l2Welcome(ops ...[]byte) []byte {
	var total int
	for _, o := range ops {
		total += len(o)
	}
	return l2WelcomeWith(len(ops), total, ops...)
}

func l2WelcomeWith(n, total int, ops ...[]byte) []byte {
	b := binary.BigEndian.AppendUint16([]byte{2}, u16(n))
	b = binary.BigEndian.AppendUint32(b, u32(uint64(total))) // #nosec G115 -- total is a vector's byte count, ≥ 0.
	for _, o := range ops {
		b = binary.BigEndian.AppendUint16(b, u16(len(o)))
		b = append(b, o...)
	}
	return b
}

// lobby2Vectors returns lobby2.json: ticket v2 (§8.3), the request's key bound to the link (§8.9.2), the Welcome stream
// verified object by object (§8.9.3), its delays and IV-8's byte budget (§8.9.5).
func lobby2Vectors(sa, sb signer) (map[string]any, []vector) {
	ka, kb := newPQKey(sa, "A"), newPQKey(sb, "B")
	kj := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-J"))}, "J") // the device that joins
	kq := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-Q"))}, "Q") // the adversary
	keys := hybridKeys(map[string]pqKey{"A": ka, "B": kb, "J": kj, "Q": kq})
	var vs []vector
	vs = append(vs, l2TicketVectors(ka)...)
	vs = append(vs, l2RequestVectors(ka, kj, kq)...)
	vs = append(vs, l2ReplyVectors()...)
	vs = append(vs, l2WelcomeVectors(ka, kb, kj, kq)...)
	vs = append(vs, l2AskCheckVectors()...)
	vs = append(vs, l2TimingVectors()...)
	vs = append(vs, l2BudgetVectors()...)
	for i := range vs {
		vs[i].Status, vs[i].Scope, vs[i].Enforce = "proposed", "transport", "step-3" // the lobby is served by the libp2p layer (§21)
	}
	return keys, vs
}

func l2TicketVectors(ka pqKey) []vector {
	host, _ := peerID(ka.pub())
	var secret [16]byte
	for i := range secret {
		secret[i] = u8(i + 1)
	}
	base := l2Ticket{
		version: 2, role: 2, project: [32]byte(seedBytes("inkwell/test/project")), secret: secret, expires: 1730420100,
		host: host, hostKey: sha256.Sum256(ka.mlPub()), addrs: []string{"/ip4/192.0.2.7/udp/7419/quic-v1", "/ip6/2001:db8::7/tcp/7419"},
	}
	person := [32]byte(seedBytes("inkwell/test/person"))
	tv := func(id, desc, text, verdict string, t *l2Ticket) vector {
		v := vector{ID: id, Desc: desc, Decoder: "ticket_v2", Verdict: verdict, Context: map[string]any{"text": text}}
		if t != nil {
			v.Expect = map[string]any{
				"project_hex": hx(t.project[:]), "host": t.host, "host_key_sha256": hx(t.hostKey[:]), "role": int(t.role),
				"naddr": len(t.addrs), "person": t.person != nil,
			}
		}
		return v
	}
	valid := l2Text("inkwell2:", base.raw())
	withPerson := base
	withPerson.person = &person
	zeroPin := base
	zeroPin.hostKey = [32]byte{}
	v1 := base
	v1.version = 1
	flag := base
	flag.flagsExtra = 2
	noisy := strings.ToLower(valid[:20]) + " \n" + valid[20:40] + "\t" + strings.ToLower(valid[40:])
	long := base
	long.addrs = nil
	for range 16 {
		long.addrs = append(long.addrs, "/dns4/"+strings.Repeat("a", 40)+".example/udp/7419/quic-v1")
	}
	// A v1 ticket (§8.3, version 1: no pin) under its own prefix.
	v1raw := slices.Concat([]byte{1, 0, base.role}, base.project[:], base.secret[:], binary.BigEndian.AppendUint64(nil, base.expires),
		[]byte{u8(len(host))}, []byte(host), []byte{0})
	pinCut := base.raw()
	pinCut = pinCut[:len(pinCut)-1]
	return []vector{
		tv("t2-valid", "Ticket v2 : \"inkwell2:\" + base32 de (version 2, drapeaux, rôle, projet, secret, expiration, hôte, SHA-256 de la clé ML-DSA-65 de l'hôte, adresses).",
			valid, "accept", &base),
		tv("t2-person", "Ticket v2 pour un appareil de plus d'une personne (bit 0, person présent).", l2Text("inkwell2:", withPerson.raw()), "accept", &withPerson),
		tv("t2-copied", "Le même texte recopié : casse changée, espaces, tabulation et retour à la ligne ignorés.", noisy, "accept", &base),
		tv("t2-zero-pin", "Épingle de 32 octets nuls : refusé.", l2Text("inkwell2:", zeroPin.raw()), "reject", nil),
		tv("t2-version-1-in-v2", "\"inkwell2:\" mais l'octet de version vaut 1 : refusé.", l2Text("inkwell2:", v1.raw()), "reject", nil),
		tv("t2-v1-text", "Un ticket v1 (préfixe de la version 1, sans épingle) : refusé par un appareil aux listes hybrides, sans repli.", l2Text(legacyTicketPrefix, v1raw), "reject", nil),
		tv("t2-unknown-flag", "Bit de drapeau 1 levé : refusé.", l2Text("inkwell2:", flag.raw()), "reject", nil),
		tv("t2-truncated", "Ticket privé de son dernier octet (la dernière adresse est tronquée) : refusé.", l2Text("inkwell2:", pinCut), "reject", nil),
		tv("t2-trailing", "Un octet après la dernière adresse : refusé.", l2Text("inkwell2:", append(base.raw(), 0)), "reject", nil),
		tv("t2-too-long", "Texte de plus de 1024 octets (seize adresses longues) : refusé.", l2Text("inkwell2:", long.raw()), "reject", nil),
	}
}

func l2RequestVectors(ka, kj, kq pqKey) []vector {
	project := [32]byte(seedBytes("inkwell/test/project"))
	var secret [16]byte
	for i := range secret {
		secret[i] = u8(i + 1)
	}
	rv := func(id, desc string, in []byte, proven, bound []byte, result string, expect map[string]any) vector {
		ctx := map[string]any{"proven_key_hex": hx(proven)}
		if bound != nil {
			ctx["bound_key_hex"] = hx(bound)
		}
		e := map[string]any{"result": result}
		maps.Copy(e, expect)
		verdict := "reject"
		if result == "serve" {
			verdict = "accept"
		}
		return vector{ID: id, Desc: desc, Decoder: "lobby_request_v2+bind", Input: hx(in), Verdict: verdict, Context: ctx, Expect: e}
	}
	redeem := l2Request(3, project, secret, "Jo", 2, kj.mlPub())
	ask := l2Request(2, project, secret, "Jo", 2, kj.mlPub())
	serve := func(kind string) map[string]any { return map[string]any{"kind": kind, "key_sha256": sha(kj.mlPub())} }
	return []vector{
		rv("rq-redeem", "Redeem d'un inconnu : sa clé est celle que le lien a prouvée ; l'Add portera cette clé.", redeem, kj.mlPub(), nil, "serve", serve("redeem")),
		rv("rq-ask", "Ask d'un inconnu, même règle.", ask, kj.mlPub(), nil, "serve", serve("ask")),
		rv("rq-hello", "Hello : ni clé ni liaison.", []byte{1}, kj.mlPub(), nil, "serve", map[string]any{"kind": "hello"}),
		rv("rq-key-mismatch", "Le lien a prouvé la clé d'un relais (Q), la requête nomme celle de J : réinitialisé, rien ne change (§8.9.2, 1).", redeem, kq.mlPub(), nil, "reset", nil),
		rv("rq-key-of-other", "Un demandeur qui a prouvé la clé de J nomme celle de A, publique, qu'il ne détient pas : réinitialisé.", l2Request(3, project, secret, "Jo", 2, ka.mlPub()), kj.mlPub(), nil, "reset", nil),
		rv("rq-member-bound", "Membre dont le lien est prouvé sous sa clé liée : servi (IV-2).", redeem, kj.mlPub(), kj.mlPub(), "serve", serve("redeem")),
		rv("rq-member-unbound-link", "Membre lié à la clé de J, mais le lien (prouvé avant son admission, ou par un relais) porte la clé Q et la requête aussi : réinitialisé (§8.9.2, 2).",
			l2Request(3, project, secret, "Jo", 2, kq.mlPub()), kq.mlPub(), kj.mlPub(), "reset", nil),
		rv("rq-sigalg-1", "sigalg 1 (Ed25519 seul) : mal formée.", l2Request(3, project, secret, "Jo", 1, kj.mlPub()), kj.mlPub(), nil, "malformed", nil),
		rv("rq-sigalg-unknown", "sigalg 9 (non attribué) : mal formée, une clé qu'on ne sait pas lier ne s'inscrit pas.", l2Request(3, project, secret, "Jo", 9, kj.mlPub()), kj.mlPub(), nil, "malformed", nil),
		rv("rq-key-short", "Clé de 1951 octets : mal formée.", redeem[:len(redeem)-1], kj.mlPub(), nil, "malformed", nil),
		rv("rq-trailing", "Un octet après la clé : mal formée.", append(slices.Clone(redeem), 0), kj.mlPub(), nil, "malformed", nil),
		rv("rq-kind-4", "kind 4 : mal formée.", []byte{4}, kj.mlPub(), nil, "malformed", nil),
		rv("rq-name-not-utf8", "Nom qui n'est pas de l'UTF-8 : mal formée.", l2Request(2, project, secret, "\xff\xfe", 2, kj.mlPub()), kj.mlPub(), nil, "malformed", nil),
		rv("rq-too-long", "Requête de 4097 octets : mal formée avant toute lecture des champs.", append(slices.Clone(ask), make([]byte, 4097-len(ask))...), kj.mlPub(), nil, "malformed", nil),
	}
}

func l2WelcomeVectors(ka, kb, kj, kq pqKey) []vector {
	gen, pid := genesisV3(ka)
	g := nodeV3(gen)
	addJ := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kj.pub(), name: "Jo", key: kj.mlPub()}))
	addB := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 3, subject: kb.pub(), name: "Béa", key: kb.mlPub()}))
	jByB := nodeV3(v3(pid, kb, kb.ml, []node{addB}, opV3{kind: 2, role: 2, subject: kj.pub(), name: "Jo", key: kj.mlPub()}))
	jUnderQ := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kj.pub(), name: "Jo", key: kq.mlPub()}))
	forged := nodeV3(v3(pid, ka, kq.ml, []node{g}, opV3{kind: 2, role: 3, subject: kq.pub(), name: "Q", key: kq.mlPub()}))
	rmJ := nodeV3(v3(pid, ka, ka.ml, []node{addJ}, opV3{kind: 4, subject: kj.pub()}))
	otherGen := opV3{kind: 1, role: 3, subject: ka.pub(), author: ka.pub(), name: "Autre projet", rootURL: "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ", key: ka.mlPub()}
	otherGen.signV3(trust.ProjectID{}, ka.ed, ka.ml)
	g2 := nodeV3(otherGen)
	unknown := v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kj.pub(), name: "Jo", key: kj.mlPub()})
	unknown.sigalg = 9
	v1op := classicalOp(pid, signer{ka.ed}, []node{g}, 2, 2, kj.pub(), "Jo", "")
	// host names, for an Ask (empty project), the identity of the connection and the key it proved (§8.9.3 step 8, PQ1d2c6).
	ctxFor := func(project []byte, host, hostKey []byte) map[string]any {
		c := map[string]any{"project_hex": hx(project), "own_public_hex": hx(kj.pub()), "own_key_hex": hx(kj.mlPub())}
		if len(project) == 0 {
			c["host_hex"], c["host_key_hex"] = hx(host), hx(hostKey)
		}
		return c
	}
	ctx := func(project []byte) map[string]any { return ctxFor(project, ka.pub(), ka.mlPub()) }
	addBw := nodeV3(v3(pid, ka, ka.ml, []node{g}, opV3{kind: 2, role: 2, subject: kb.pub(), name: "Béa", key: kb.mlPub()}))
	jByAAfterB := nodeV3(v3(pid, ka, ka.ml, []node{addBw}, opV3{kind: 2, role: 2, subject: kj.pub(), name: "Jo", key: kj.mlPub()}))
	askStop := func(id, desc string, in []byte, host, hostKey []byte) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "lobby_welcome_v2", Input: hx(in), Verdict: "reject", Context: ctxFor(nil, host, hostKey),
			Expect: map[string]any{"result": "stop", "at": "end", "step": 8},
		}
	}
	joined := func(id, desc string, in []byte, project []byte, n int) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "lobby_welcome_v2", Input: hx(in), Verdict: "accept", Context: ctx(project),
			Expect: map[string]any{"result": "joined", "ops": n, "project_id_hex": hx(pid[:])},
		}
	}
	stop := func(id, desc string, in []byte, at any, step int) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "lobby_welcome_v2", Input: hx(in), Verdict: "reject", Context: ctx(pid[:]),
			Expect: map[string]any{"result": "stop", "at": at, "step": step},
		}
	}
	full := l2Welcome(g.enc, addJ.enc)
	bigLen := binary.BigEndian.AppendUint16(binary.BigEndian.AppendUint32(binary.BigEndian.AppendUint16([]byte{2}, 1), 16385), 16385)
	return []vector{
		joined("wl-joined", "Welcome de la liste genèse de A, Add de J par A (clé de J) : chaque op vérifiée à la lecture, la propre clé de J liée, J rejoint.", full, pid[:], 2),
		joined("wl-ask", "Le même pour un Ask : pas de ticket, le projet est l'empreinte de la genèse.", full, nil, 2),
		joined("wl-via-second-admin", "A ajoute B admin, B ajoute J : J rejoint.", l2Welcome(g.enc, addB.enc, jByB.enc), pid[:], 3),
		stop("wl-header-n-zero", "En-tête n = 0 : arrêt sur l'en-tête (étape 1).", l2WelcomeWith(0, 0), "header", 1),
		stop("wl-header-total-over", "En-tête total = 16 777 217 : arrêt sur l'en-tête, avant de lire un objet.", l2WelcomeWith(1, 16777217), "header", 1),
		stop("wl-header-total-below-n", "n = 2 et total = 1 (chaque objet fait au moins 1 octet) : arrêt sur l'en-tête.", l2WelcomeWith(2, 1, g.enc, addJ.enc), "header", 1),
		stop("wl-len-zero", "Premier objet de longueur 0 : arrêt sur l'objet 0 (étape 2).", l2WelcomeWith(1, 1, []byte{}), 0, 2),
		stop("wl-len-over-object", "Longueur annoncée 16 385 (au-delà de 16 384) : arrêt sur l'objet 0 avant de le lire.", bigLen, 0, 2),
		stop("wl-len-over-total", "Une longueur qui dépasse ce qui reste du total annoncé : arrêt sur l'objet 1 avant de le lire.",
			l2WelcomeWith(2, len(g.enc)+10, g.enc, addJ.enc), 1, 2),
		stop("wl-truncated", "Le flux finit au milieu de l'objet 1 : arrêt sur l'objet 1.", full[:len(full)-100], 1, 2),
		stop("wl-v1-op", "Une op v1 dans le flux : arrêt sur elle (étape 3), jamais ignorée.", l2Welcome(g.enc, v1op), 1, 3),
		stop("wl-sigalg-unknown", "Une op v3 de sigalg 9 : arrêt sur elle (étape 3) ; sur le SET elle serait ignorée, ici elle arrête l'arrivée.", l2Welcome(g.enc, unknown.encode()), 1, 3),
		stop("wl-other-project", "La genèse d'un autre projet que celui du ticket : arrêt sur l'objet 0 (étape 4).", l2Welcome(g2.enc), 0, 4),
		stop("wl-not-genesis-first", "Le premier objet n'est pas une genèse : arrêt sur l'objet 0 (étape 4).", l2Welcome(addJ.enc, g.enc), 0, 4),
		stop("wl-refused-op", "Une op « de A » signée sous la clé ML-DSA de Q, au milieu : arrêt sur elle (étape 5), l'Add de J qui suit n'est pas lu.", l2Welcome(g.enc, forged.enc, addJ.enc), 1, 5),
		stop("wl-parent-later", "L'Add de J par B avant l'Add de B (ordre causal rompu) : arrêt sur lui (étape 5).", l2Welcome(g.enc, jByB.enc, addB.enc), 1, 5),
		stop("wl-duplicate", "La même op deux fois : arrêt sur la seconde (étape 5).", l2Welcome(g.enc, addJ.enc, addJ.enc), 2, 5),
		stop("wl-second-genesis", "Une seconde genèse : arrêt sur elle (étape 5).", l2Welcome(g.enc, addJ.enc, g2.enc), 2, 5),
		stop("wl-total-mismatch", "Total annoncé plus grand que la somme des longueurs : arrêt à la fin (étape 6).", l2WelcomeWith(2, len(g.enc)+len(addJ.enc)+1, g.enc, addJ.enc), "end", 6),
		stop("wl-trailing", "Un octet après le dernier objet : arrêt à la fin (étape 6).", append(slices.Clone(full), 0), "end", 6),
		stop("wl-own-key-other", "L'Add de J porte la clé de Q (un relais l'a substituée) : arrêt à la fin (étape 7), rien n'est gardé.", l2Welcome(g.enc, jUnderQ.enc), "end", 7),
		stop("wl-not-admitted", "La liste n'admet pas J : arrêt à la fin (étape 7).", l2Welcome(g.enc, addB.enc), "end", 7),
		stop("wl-removed", "J admis puis retiré : sa clé liée n'existe plus, rôle nul : arrêt à la fin (étape 7).", l2Welcome(g.enc, addJ.enc, rmJ.enc), "end", 7),
		// Step 8, an Ask only (§8.9.3, block PQ1d2c6): the host of the connection, whose words the person verified, is an admin
		// of the received list bound to the key it proved.
		{
			ID: "wv-ask-host-bound", Desc: "Ask : l'hôte H est admin de la liste reçue, liée à la clé KH qu'il a prouvée : J rejoint.",
			Decoder: "lobby_welcome_v2", Input: hx(full), Verdict: "accept", Context: ctxFor(nil, ka.pub(), ka.mlPub()),
			Expect: map[string]any{"result": "joined", "ops": 2, "project_id_hex": hx(pid[:])},
		},
		askStop("wv-ask-host-other-key", "Ask : la liste lie H à KH, mais la connexion a prouvé une autre clé KQ (celle dont les mots ont été saisis) : arrêt à la fin (étape 8), rien n'est gardé.",
			full, ka.pub(), kq.mlPub()),
		askStop("wv-ask-host-not-admin", "Ask : H n'est qu'écrivain dans la liste reçue (A est admin et a ajouté J) : arrêt à la fin (étape 8).",
			l2Welcome(g.enc, addBw.enc, jByAAfterB.enc), kb.pub(), kb.mlPub()),
		askStop("wv-ask-host-absent", "Ask : H n'est pas membre de la liste reçue : arrêt à la fin (étape 8).",
			full, kb.pub(), kb.mlPub()),
	}
}

// l2AskCheckVectors are the decisions of the joiner's comparison before it writes an Ask (decoder lobby_ask_check,
// §8.9.6 AV-1, AV-2, block PQ1d2c6): the identity of the connection and the key it proved, with what the person typed.
// The identities and keys are those of fingerprint.json's fp-golden (H, words « expect maid patient cushion »),
// fp-key-last-byte (H's identity, another key) and fp-id-other (another identity, H's key).
func l2AskCheckVectors() []vector {
	seq := make([]byte, 32)
	for i := range seq {
		seq[i] = byte(i)
	}
	h := ed25519.NewKeyFromSeed(seq).Public().(ed25519.PublicKey)
	other := ed25519.NewKeyFromSeed(slices.Repeat([]byte{9}, 32)).Public().(ed25519.PublicKey)
	key := slices.Repeat([]byte{0x5a}, 1952)
	forger := slices.Clone(key)
	forger[1951] = 0x5b
	const hostWords = "expect maid patient cushion"
	av := func(id, desc string, host, k []byte, entry string, expect map[string]any) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "lobby_ask_check", Verdict: "accept", Expect: expect,
			Context: map[string]any{"host_hex": hx(host), "proven_key_hex": hx(k), "entry": entry},
		}
	}
	send := map[string]any{"result": "send"}
	stop := func(why string) map[string]any { return map[string]any{"result": "stop", "why": why} }
	return []vector{
		av("ac-match", "Les mots de l'identité et de la clé de la connexion : l'Ask s'écrit.", h, key, hostWords, send),
		av("ac-match-prefix", "Quatre premières lettres et majuscules : la même saisie, l'Ask s'écrit.", h, key, "EXPE maid pati cush", send),
		av("ac-forger", "Un hôte à l'identité de H qui prouve une autre clé (un adversaire quantique) : ses mots diffèrent, rien n'est écrit.", h, forger, hostWords, stop("words-differ")),
		av("ac-lookalike", "Un appareil d'une autre identité qui prouve la clé de H : ses mots diffèrent, rien n'est écrit.", other, key, hostWords, stop("words-differ")),
		av("ac-one-word", "Le dernier mot saisi diffère : rien n'est écrit.", h, key, "expect maid patient cute", stop("words-differ")),
		av("ac-order", "Les bons mots dans un autre ordre : rien n'est écrit.", h, key, "maid expect patient cushion", stop("words-differ")),
		av("ac-own-words", "La personne a saisi les mots de son propre appareil : rien n'est écrit.", h, key, "describe animal together latin", stop("words-differ")),
		av("ac-illegible", "Trois mots : la saisie ne se lit pas, avant toute clé.", h, key, "expect maid patient", stop("entry-illegible")),
		av("ac-key-size", "Une clé de 1951 octets : pas de mots pour elle, la comparaison n'est jamais satisfaite.", h, key[:1951], hostWords, stop("words-differ")),
	}
}

// l2TimingVectors: a body is cut once idle_ms >= 30 000, or elapsed_ms >= 30 000 + ceil(1000 × total / 2048) (§8.9.5).
// l2Hello is a Hello of §8.9.1: kind 1, then machine, title and name, each a length byte and the bytes. A string over 255
// bytes is not representable: the callers keep each at most 255 bytes.
func l2Hello(machine, title string, name ...string) []byte {
	b := []byte{1}
	for _, s := range append([]string{machine, title}, name...) {
		b = append(append(b, u8(len(s))), s...)
	}
	return b
}

// l2ReplyVectors are the one-object replies of §8.9.1 (decoder lobby_reply_v2, block PQ1d2c4c): a Hello of three strings,
// the name cleaned as the joiner shows it, and a Refused with a reason of the registry §20.7 (1 to 4 and 6; 0 and 5 are
// refused, as is every unassigned value). The input is in context.input_hex: the reply is one unframed object.
func l2ReplyVectors() []vector {
	const machine, title = "fedora.home", "Rapport"
	long := func(n int, s string) string { return strings.Repeat(s, n) }
	name255, shown40 := long(127, "é")+"a", long(40, "é")
	m255, m40 := long(255, "m"), long(40, "m")
	maxHello := l2Hello(m255, m255, m255)
	rv := func(id, desc string, in []byte, expect map[string]any) vector {
		v := vector{ID: id, Desc: desc, Decoder: "lobby_reply_v2", Verdict: "reject", Context: map[string]any{"input_hex": hx(in)}}
		if expect != nil {
			v.Verdict, v.Expect = "accept", expect
		}
		return v
	}
	hello := func(name, shown string) map[string]any {
		return map[string]any{"kind": "hello", "machine": machine, "title": title, "name": name, "shown": shown}
	}
	refused := func(reason int) map[string]any { return map[string]any{"kind": "refused", "reason": reason} }
	vs := []vector{
		rv("rp-hello-name", "Hello with the sharer's name: shown « Marc ».", l2Hello(machine, title, "Marc"), hello("Marc", "Marc")),
		rv("rp-hello-empty-name", "Hello with an empty name (none chosen): shown the machine.", l2Hello(machine, title, ""), hello("", machine)),
		rv("rp-hello-name-255", "Name of 255 bytes (127 × é + a): accepted; shown its first 40 code points.",
			l2Hello(machine, title, name255), hello(name255, shown40)),
		rv("rp-hello-max", "Hello of 769 bytes: three strings of 255 bytes, the largest Hello.", maxHello,
			map[string]any{"kind": "hello", "machine": m255, "title": m255, "name": m255, "shown": m40}),
		rv("rp-hello-name-cleaned", "Name with a right-to-left override, a bell and spaces: accepted on the wire, shown « Marc ».",
			l2Hello(machine, title, "  \u202eMarc\x07  "), hello("  \u202eMarc\x07  ", "Marc")),
		rv("rp-hello-name-invisible", "Name of zero-width spaces only: cleaned empty, shown the machine.",
			l2Hello(machine, title, "\u200b\u200b"), hello("\u200b\u200b", machine)),
		rv("rp-hello-over-long", "770 bytes: the largest Hello and one byte more: malformed.", append(slices.Clone(maxHello), 0), nil),
		rv("rp-hello-name-overrun", "Name length 255, 254 bytes follow: truncated, malformed.",
			append(l2Hello(machine, title)[:1+1+len(machine)+1+len(title)], append([]byte{255}, long(254, "a")...)...), nil),
		rv("rp-hello-no-name", "The earlier draft's Hello (machine, title), no name field: truncated, malformed (not supported).",
			l2Hello(machine, title), nil),
		rv("rp-hello-name-not-utf8", "Name that is not UTF-8: malformed.", l2Hello(machine, title, "\xff\xfe"), nil),
		rv("rp-hello-trailing", "One byte after the name: malformed.", append(l2Hello(machine, title, "Marc"), 0), nil),
	}
	// The Refused replies: a reason of the registry is accepted, any other byte or shape is malformed.
	for _, c := range []struct {
		id, desc string
		wire     []byte
		reason   int // the reason of a well-formed reply; -1 for a malformed one
	}{
		{"rp-refused-invalid", "Refused, reason 1.", []byte{3, 1}, 1},
		{"rp-refused-declined", "Refused, reason 2.", []byte{3, 2}, 2},
		{"rp-refused-busy", "Refused, reason 3.", []byte{3, 3}, 3},
		{"rp-refused-failed", "Refused, reason 4.", []byte{3, 4}, 4},
		{"rp-refused-no-answer", "Refused, reason 6.", []byte{3, 6}, 6},
		{"rp-refused-reason-0", "Refused, reason 0: 0 is not assigned, malformed.", []byte{3, 0}, -1},
		{"rp-refused-reason-5", "Refused, reason 5: 5 is reserved (ex-TooLarge), malformed.", []byte{3, 5}, -1},
		{"rp-refused-reason-7", "Refused, reason 7: 7 is not assigned, malformed.", []byte{3, 7}, -1},
		{"rp-refused-reason-255", "Refused, reason 255: 255 is not assigned, malformed.", []byte{3, 255}, -1},
		{"rp-refused-trailing", "Refused 6 and one byte more: malformed.", []byte{3, 6, 0}, -1},
		{"rp-refused-short", "Refused without its reason: malformed.", []byte{3}, -1},
	} {
		var expect map[string]any
		if c.reason >= 0 {
			expect = refused(c.reason)
		}
		vs = append(vs, rv(c.id, c.desc, c.wire, expect))
	}
	return append(vs,
		rv("rp-kind-4", "kind 4: malformed.", []byte{4}, nil),
		rv("rp-empty", "Empty reply: malformed.", []byte{}, nil))
}

func l2TimingVectors() []vector {
	tv := func(id, desc string, total, elapsed, idle int, cut bool) vector {
		return vector{
			ID: id, Desc: desc, Decoder: "lobby_welcome_timing", Verdict: "accept",
			Context: map[string]any{"total": total, "elapsed_ms": elapsed, "idle_ms": idle}, Expect: map[string]any{"cut": cut},
		}
	}
	return []vector{
		tv("wt-idle-under", "29 999 ms sans objet entier : pas de coupure.", 1048576, 29999, 29999, false),
		tv("wt-idle-at", "30 000 ms sans objet entier : coupé (D_obj).", 1048576, 30000, 30000, true),
		tv("wt-total-under", "Corps de 2048 octets, 30 999 ms après l'en-tête, objets réguliers : pas de coupure.", 2048, 30999, 1000, false),
		tv("wt-total-at", "Le même à 31 000 ms : coupé (D_obj + total / F).", 2048, 31000, 1000, true),
		tv("wt-round-up", "Corps d'1 octet : la borne est 30 001 ms (arrondi au-dessus) ; 30 000 ms passent.", 1, 30000, 0, false),
		tv("wt-round-up-at", "Corps d'1 octet à 30 001 ms : coupé.", 1, 30001, 0, true),
		tv("wt-worst-under", "16 Mio, 8 221 999 ms après l'en-tête : pas de coupure (borne 30 000 + 8 192 000 ms).", 16777216, 8221999, 2000, false),
		tv("wt-worst-at", "16 Mio à 8 222 000 ms : coupé.", 16777216, 8222000, 2000, true),
	}
}

// l2BudgetVectors: IV-8, version 2 (§8.9.5): a bucket of 16 777 216 bytes per member device, full at the start, refilled
// at 131 072 bytes per second; a member's Welcome reserves its total at the decision, the unwritten bytes come back when
// its stream ends; an admission's Welcome is not charged.
func l2BudgetVectors() []vector {
	const b, mib = 16777216, 1048576
	req := func(at, total int, admission bool, want string) event {
		return event{"op": "request", "at_ms": at, "total": total, "admission": admission, "expect": want}
	}
	end := func(at, written int) event { return event{"op": "end", "at_ms": at, "written": written} }
	bv := func(id, desc string, evs ...event) vector {
		return vector{ID: id, Desc: desc, Decoder: "lobby_welcome_budget", Verdict: "accept", Events: evs}
	}
	return []vector{
		bv("wb-first-full", "Seau plein au départ : un Welcome entier de 16 Mio est servi ; un octet de plus aussitôt : réinitialisé.",
			req(0, b, false, "serve"), end(0, b), req(0, 1, false, "reset")),
		bv("wb-refill", "Après un Welcome entier, 1 s rend 131 072 octets ; 125 ms de plus en rendent 16 384.",
			req(0, b, false, "serve"), end(0, b), req(1000, 131072, false, "serve"), req(1000, 1, false, "reset"), req(1125, 16384, false, "serve"), req(1125, 1, false, "reset")),
		bv("wb-refund", "Un Welcome entier coupé après 1 Mio écrit : le reste est rendu ; un second de 15 Mio passe aussitôt, puis plus rien.",
			req(0, b, false, "serve"), end(0, mib), req(0, b-mib, false, "serve"), req(0, 1, false, "reset")),
		bv("wb-admission-free", "Le Welcome d'une admission n'est pas compté : le seau reste plein pour la reprise d'un membre.",
			req(0, b, true, "serve"), end(0, b), req(0, b, false, "serve"), req(0, 1, false, "reset")),
		bv("wb-cap", "Une heure d'inactivité ne remplit pas au-delà de 16 Mio.",
			req(0, 1000, false, "serve"), end(0, 1000), req(3600000, b, false, "serve"), req(3600000, 1, false, "reset")),
		bv("wb-sustained", "Welcomes de 8 Mio toutes les 2 s : deux passent, le troisième est réinitialisé (la règle d'un Welcome par 2 s l'aurait servi).",
			req(0, 8*mib, false, "serve"), end(0, 8*mib), req(2000, 8*mib, false, "serve"), end(2000, 8*mib), req(4000, 8*mib, false, "reset")),
	}
}
