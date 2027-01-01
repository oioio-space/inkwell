// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/ed25519"
	"slices"

	"github.com/oioio-space/inkwell/protocol/trust"
)

// queryList builds one list of trustquery.json: its ops, all signed, and the questions with the answers of spec §4.2
// (SV-3 to SV-6), written by hand from the rules, never read from the code.
type queryList struct {
	pid     trust.ProjectID
	ops     []string
	queries []map[string]any
}

// op signs o by k on parents ps and adds it to the list.
func (q *queryList) op(k pqKey, o opV3, ps ...node) node {
	n := nodeV3(v3(q.pid, k, k.ml, ps, o))
	q.ops = append(q.ops, hx(n.enc))
	return n
}

// frontierHex gives the hashes of ns in ascending order, as in Prev and Seen.
func frontierHex(ns []node) []string {
	hs, _ := parentsOf(ns)
	return hashesHex(hs)
}

func hashesHex(hs []trust.Hash) []string {
	out := []string{}
	for _, h := range hs {
		out = append(out, hx(h[:]))
	}
	return out
}

func (q *queryList) admin(key ed25519.PublicKey, at, ever bool, f ...node) {
	for ask, want := range map[string]bool{"admin_at": at, "ever_admin": ever} {
		q.queries = append(q.queries, map[string]any{
			"ask": ask, "key_hex": hx(key), "frontier_hex": frontierHex(f), "answer": want,
		})
	}
	// A map has no order: the corpus must be the same bytes at each run.
	slices.SortFunc(q.queries[len(q.queries)-2:], func(a, b map[string]any) int {
		return bytes.Compare([]byte(a["ask"].(string)), []byte(b["ask"].(string)))
	})
}

func (q *queryList) past(n node, want bool, f ...node) {
	q.queries = append(q.queries, map[string]any{
		"ask": "in_past", "op_hex": hashHex(n), "frontier_hex": frontierHex(f), "answer": want,
	})
}

// cut is a cut of an answer: its op and the decisions its author had seen.
type cut struct {
	n    node
	seen []trust.Hash
}

func (q *queryList) cuts(key ed25519.PublicKey, f []node, cs ...cut) {
	out := []map[string]any{}
	for _, c := range cs {
		out = append(out, map[string]any{"hash_hex": hashHex(c.n), "seen_hex": hashesHex(c.seen)})
	}
	q.queries = append(q.queries, map[string]any{
		"ask": "cuts_on", "key_hex": hx(key), "frontier_hex": frontierHex(f), "cuts": out,
	})
}

func (q *queryList) vector(id, desc string) vector {
	return vector{
		ID: id, Status: "proposed", Desc: desc, Decoder: "trust_query", Inputs: q.ops, Verdict: "accept",
		Context: map[string]any{"project_hex": hx(q.pid[:])}, Expect: map[string]any{"queries": q.queries},
	}
}

// trustQueryVectors are the cases of the questions a journal of decisions asks the member list (spec §4.2, block
// FM1c-4a). In each list A is the founder, and B then C are admins.
func trustQueryVectors(sa, sb signer) (map[string]any, []vector) {
	ka, kb := newPQKey(sa, "A"), newPQKey(sb, "B")
	kc := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-C"))}, "C")
	kd := newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-D"))}, "D")
	a, b, c, d := ka.pub(), kb.pub(), kc.pub(), kd.pub()
	gen, pid := genesisV3(ka)
	g := nodeV3(gen)
	const add, setRole, remove, suspend, resume = 2, 3, 4, 5, 6
	start := func() (q *queryList, base node) {
		q = &queryList{pid: pid, ops: []string{hx(g.enc)}}
		addB := q.op(ka, opV3{kind: add, role: 3, subject: b, name: "Béa", key: kb.mlPub()}, g)
		return q, q.op(ka, opV3{kind: add, role: 3, subject: c, name: "Cé", key: kc.mlPub()}, addB)
	}
	seen := func(tags ...string) []trust.Hash {
		var hs []trust.Hash
		for _, t := range tags {
			hs = append(hs, trust.Hash(seedBytes("inkwell-test-decision-"+t)))
		}
		slices.SortFunc(hs, func(a, b trust.Hash) int { return bytes.Compare(a[:], b[:]) })
		return hs
	}
	var vs []vector

	q, base := start()
	s1 := seen("1", "2")
	out := q.op(ka, opV3{kind: remove, subject: c, seen: s1}, base)
	unknown := node{hash: trust.Hash(seedBytes("inkwell-test-unknown-op"))}
	q.admin(c, true, true, base)
	q.admin(c, false, true, out)
	q.admin(c, false, false, g)
	q.admin(c, false, false)
	q.admin(c, false, false, base, unknown)
	q.admin(d, false, false, out)
	q.past(base, true, out)
	q.past(out, true, out)
	q.past(out, false, base)
	q.past(base, false)
	q.past(base, false, base, unknown)
	q.past(unknown, false, out)
	q.cuts(c, nil, cut{out, s1})
	q.cuts(c, []node{base}, cut{out, s1})
	q.cuts(c, []node{out})
	q.cuts(c, []node{out, unknown}, cut{out, s1})
	q.cuts(a, nil)
	q.cuts(d, nil)
	vs = append(vs, q.vector("query-removed-admin",
		"A exclut C, admin, en ayant vu deux décisions : C est admin à la frontière d'avant, pas après ; il l'a "+
			"été un jour aux deux ; l'exclusion est la seule coupe de C, avec ses décisions vues ; une frontière vide "+
			"ou qui nomme une op inconnue répond non partout, et n'a vu aucune coupe."))

	q, base = start()
	down := q.op(ka, opV3{kind: setRole, role: 2, subject: c}, base)
	up := q.op(ka, opV3{kind: setRole, role: 3, subject: c, seen: s1}, down)
	q.admin(c, false, true, down)
	q.admin(c, true, true, up)
	q.cuts(c, nil, cut{down, nil})
	vs = append(vs, q.vector("query-demoted-then-promoted",
		"A rétrograde C puis le promeut de nouveau : C est admin à la frontière de la promotion ; la "+
			"rétrogradation reste sa seule coupe, sans décision vue ; la promotion n'en est pas une."))

	q, base = start()
	s := q.op(ka, opV3{kind: suspend, subject: c, seen: s1[:1]}, base)
	r := q.op(ka, opV3{kind: resume, subject: c, seen: s1}, s)
	q.admin(c, false, true, s)
	q.admin(c, true, true, r)
	q.cuts(c, nil, cut{s, s1[:1]})
	vs = append(vs, q.vector("query-suspended-then-resumed",
		"A suspend C puis lève la suspension : C est admin à la frontière de la reprise ; la suspension levée "+
			"reste une coupe (S3(b)), la reprise n'en est pas une."))

	q, base = start()
	down = q.op(ka, opV3{kind: setRole, role: 2, subject: c, seen: s1[:1]}, base)
	out = q.op(kb, opV3{kind: remove, subject: c, seen: s1[1:]}, base)
	q.admin(c, false, true, down, out)
	q.admin(c, true, true, down)
	q.admin(c, false, true, out)
	two := []cut{{down, s1[:1]}, {out, s1[1:]}}
	slices.SortFunc(two, func(x, y cut) int { return bytes.Compare(x.n.hash[:], y.n.hash[:]) })
	q.cuts(c, nil, two...)
	vs = append(vs, q.vector("query-two-concurrent-cuts",
		"A rétrograde C pendant que B l'exclut : les deux coupes comptent, chacune avec ses décisions vues, en "+
			"ordre ≺ (même horloge : par hachage) ; la règle 4 ne garde que l'exclusion, donc C est encore admin pour "+
			"qui ne voit que la rétrogradation."))

	q, base = start()
	cutB := q.op(ka, opV3{kind: remove, subject: b, seen: s1}, base)
	void := q.op(kb, opV3{kind: remove, subject: c}, base)
	puppet := q.op(kb, opV3{kind: add, role: 3, subject: d, name: "Dé", key: kd.mlPub()}, base)
	q.admin(d, false, true, puppet)
	q.admin(c, true, true, void)
	q.past(void, true, void)
	q.cuts(b, nil, cut{cutB, s1})
	q.cuts(c, nil)
	q.cuts(d, nil)
	vs = append(vs, q.vector("query-voided-ops",
		"A exclut B, qui sans l'avoir vu exclut C et admet D admin : les deux ops de B sont annulées, mais "+
			"stockées ; l'exclusion de C n'est pas une coupe ; D n'est jamais admin, bien qu'aucune coupe ne le nomme "+
			"; EverAdmin, qui ne dépend pas des autres ops, répond oui."))

	q, base = start()
	left := q.op(kc, opV3{kind: remove, subject: c, seen: s1}, base)
	addD := q.op(ka, opV3{kind: add, role: 3, subject: d, name: "Dé", key: kd.mlPub()}, base)
	q.op(kd, opV3{kind: remove, subject: c, seen: s1[:1]}, addD, left)
	q.op(kc, opV3{kind: remove, subject: a}, base)
	q.admin(c, false, true, left)
	q.cuts(c, nil, cut{left, s1})
	q.cuts(a, nil)
	vs = append(vs, q.vector("query-departure-and-juniors",
		"C quitte le projet : son départ est une coupe ; D, plus récent, l'exclut ensuite : l'op tient (exception "+
			"de la règle 2) mais n'est pas une coupe de C ; C avait exclu A, son aîné : sans effet, A n'a aucune "+
			"coupe."))

	q, base = start()
	down = q.op(kb, opV3{kind: setRole, role: 2, subject: c, seen: s1[:1]}, base)
	left = q.op(kc, opV3{kind: remove, subject: c, seen: s1}, down)
	cutB = q.op(ka, opV3{kind: remove, subject: b}, base)
	q.admin(c, true, true, down)
	q.admin(c, false, true, left)
	q.cuts(c, nil, cut{left, s1})
	q.cuts(c, []node{down}, cut{left, s1})
	q.cuts(b, nil, cut{cutB, nil})
	vs = append(vs, q.vector("query-departure-after-a-voided-demotion",
		"B rétrograde C, qui quitte ensuite le projet ; A exclut B sans avoir vu la rétrogradation, qui est donc "+
			"annulée : le départ de C, signé quand C n'était plus admin aux yeux de ses ancêtres, n'est pas une "+
			"« sortie » du §4.9, mais c'est une coupe de C, la seule (SV-6)."))

	q, base = start()
	s = q.op(ka, opV3{kind: suspend, subject: c, seen: s1[:1]}, base)
	out = q.op(ka, opV3{kind: remove, subject: c, seen: s1}, s)
	again := q.op(ka, opV3{kind: add, role: 3, subject: c, name: "Cé", key: kc.mlPub()}, out)
	q.admin(c, false, true, s)
	q.admin(c, false, true, out)
	q.admin(c, true, true, again)
	q.cuts(c, nil, cut{s, s1[:1]}, cut{out, s1})
	q.cuts(c, []node{s}, cut{out, s1})
	vs = append(vs, q.vector("query-added-again-while-suspended",
		"A suspend C, l'exclut puis l'admet de nouveau : C est admin à la frontière de la nouvelle admission, car "+
			"la suspension n'a pas vu l'exclusion (S2) ; à la frontière de la suspension, C est suspendu : "+
			"l'exclusion, que cette frontière n'a pas vue, n'y lève rien ; les deux coupes comptent."))

	q, base = start()
	s = q.op(ka, opV3{kind: suspend, subject: c, seen: s1[:1]}, base)
	r = q.op(ka, opV3{kind: resume, subject: c}, s)
	s2 := q.op(kb, opV3{kind: suspend, subject: c, seen: s1}, s)
	q.admin(c, true, true, r)
	q.admin(c, false, true, s2)
	q.admin(c, false, true, r, s2)
	q.cuts(c, nil, cut{s, s1[:1]}, cut{s2, s1})
	q.cuts(c, []node{r}, cut{s2, s1})
	vs = append(vs, q.vector("query-resumed-while-suspended-again",
		"A lève la suspension de C pendant que B le suspend de nouveau : qui a vu les deux trouve C suspendu, car la "+
			"reprise n'a pas vu la seconde suspension (S2) ; à la frontière de la reprise seule, C est admin ; les deux "+
			"suspensions sont des coupes."))

	q, base = start()
	self := q.op(kc, opV3{kind: setRole, role: 3, subject: c, name: "Céline"}, base)
	down = q.op(ka, opV3{kind: setRole, role: 2, subject: c, seen: s1}, self)
	q.admin(c, true, true, self)
	q.admin(c, false, true, down)
	q.cuts(c, nil, cut{down, s1})
	vs = append(vs, q.vector("query-renamed-itself-then-demoted",
		"C, admin, change son propre nom ; A, qui l'a vu, le rétrograde : à la frontière de la rétrogradation, C n'est "+
			"plus admin, car la dernière op vue compte, qu'elle soit de C ou d'un autre ; le renommage, qui garde le "+
			"rôle admin, n'est pas une coupe."))

	return hybridKeys(map[string]pqKey{"A": ka, "B": kb, "C": kc, "D": kd}), vs
}
