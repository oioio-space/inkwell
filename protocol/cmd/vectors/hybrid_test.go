// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/mldsa"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/trust"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// This file is the reference runner of vectors/hybrid.json (spec §3.5, §4.11; block PQ1c, ADR 0048, round 3). It decodes and
// judges every case with code written from the spec text, independently of the encoders of hybrid.go, so that a
// vector and the text cannot drift apart unnoticed. The production codecs come with PQ1d1 (protocol/sig) and PQ1d2
// (protocol/trust).

const compositeRFCSHA256 = "9f7dac80f3a190ea5f09b39d3e980384d891bed1cc857cbf7f212e7e28ea684c"

var (
	errRefused = errors.New("refused")
	errIgnored = errors.New("ignored")
)

// refVerifyComposite is §3.5's verdict for sigalg 2: Composite-ML-DSA.Verify of RFC 10073 §3.3 for
// COMPSIG-MLDSA65-Ed25519-SHA512, with the exact Ed25519 verdict of §3.2-§3.3 for the traditional half.
func refVerifyComposite(pub, ctx, msg, s []byte) error {
	if len(ctx) > 255 || len(pub) != 1952+32 || len(s) != 3309+64 {
		return errRefused
	}
	mpk, err := mldsa.NewPublicKey(mldsa.MLDSA65(), pub[:1952])
	if err != nil {
		return errRefused
	}
	ph := sha512.Sum512(msg)
	mp := append([]byte("CompositeAlgorithmSignatures2025COMPSIG-MLDSA65-Ed25519-SHA512"), byte(len(ctx)))
	mp = append(append(mp, ctx...), ph[:]...)
	if mldsa.Verify(mpk, mp, s[:3309], &mldsa.Options{Context: "COMPSIG-MLDSA65-Ed25519-SHA512"}) != nil {
		return errRefused
	}
	if sig.Verify(pub[1952:], mp, s[3309:]) != nil {
		return errRefused
	}
	return nil
}

// refOp is an op v3 as the rules of §4.11.3 see it.
type refOp struct {
	author, subject []byte
	key             []byte // the subject's ML-DSA key, carried by a genesis or an Add
	prev            [][32]byte
	lamport         uint64
	kind, role      byte
	hash            [32]byte
}

// refReader is a strict cursor over a byte string (§1.3): any read past the end fails, nothing is allocated before
// the length is known to fit.
type refReader struct {
	b    []byte
	fail bool
}

func (r *refReader) take(n int) []byte {
	if r.fail || n > len(r.b) {
		r.fail = true
		return nil
	}
	out := r.b[:n]
	r.b = r.b[n:]
	return out
}

func (r *refReader) u8() byte {
	if x := r.take(1); x != nil {
		return x[0]
	}
	return 0
}

func (r *refReader) u16() int {
	if x := r.take(2); x != nil {
		return int(binary.BigEndian.Uint16(x))
	}
	return 0
}

func (r *refReader) str(limit int) (string, bool) {
	n := r.u16()
	if n > limit {
		r.fail = true
		return "", false
	}
	s := r.take(n)
	return string(s), utf8.Valid(s)
}

func (r *refReader) hashes() ([][32]byte, bool) {
	n := int(r.u8())
	if n > 64 {
		r.fail = true
		return nil, false
	}
	var hs [][32]byte
	for range n {
		x := r.take(32)
		if r.fail {
			return nil, false
		}
		h := [32]byte(x)
		if len(hs) > 0 && bytes.Compare(hs[len(hs)-1][:], h[:]) >= 0 {
			return nil, false
		}
		hs = append(hs, h)
	}
	return hs, true
}

// refDecodeV3 is §4.11.1's strict decoder: the op, the signed body (everything before sig) and the signature;
// errIgnored for an unassigned sigalg (§1.4.2), errRefused for anything else malformed, a v1 or v2 op included (R-0).
func refDecodeV3(b []byte) (refOp, []byte, []byte, error) {
	var o refOp
	if len(b) > 16384 || len(b) < 2 || b[0] != 3 {
		return o, nil, nil, errRefused
	}
	switch {
	case b[1] == 0 || b[1] == 1:
		return o, nil, nil, errRefused
	case b[1] != 2:
		return o, nil, nil, errIgnored
	}
	r := &refReader{b: b[2:]}
	o.kind, o.role = r.u8(), r.u8()
	if x := r.take(8); x != nil {
		o.lamport = binary.BigEndian.Uint64(x)
	}
	o.author, o.subject = r.take(32), r.take(32)
	person := r.take(32)
	name, okName := r.str(128)
	root, okRoot := r.str(512)
	prev, okPrev := r.hashes()
	seen, okSeen := r.hashes()
	seenL, okSeenL := r.hashes()
	o.key = r.take(r.u16())
	s := r.take(3373)
	if r.fail || len(r.b) != 0 || !okName || !okRoot || !okPrev || !okSeen || !okSeenL {
		return o, nil, nil, errRefused
	}
	o.prev = prev
	if sig.ValidatePublicKey(o.author) != nil || sig.ValidatePublicKey(o.subject) != nil {
		return o, nil, nil, errRefused
	}
	zero := bytes.Equal(person, make([]byte, 32))
	same := bytes.Equal(o.author, o.subject)
	carries := o.kind == 1 || o.kind == 2
	ok := false
	switch o.kind {
	case 1: // Genesis
		ok = same && o.role == 3 && zero && len(prev) == 0 && o.lamport == 0 && len(seen)+len(seenL) == 0
	case 2: // Add
		ok = o.role >= 1 && o.role <= 3
	case 3: // SetRole
		ok = o.role >= 1 && o.role <= 3 && zero
	case 4: // Remove
		ok = o.role == 0 && zero && name == ""
	case 5, 6: // Suspend, Resume
		ok = !same && o.role == 0 && zero && name == ""
	}
	if o.kind != 1 {
		ok = ok && root == "" && len(prev) >= 1 && o.lamport >= 1
	}
	if !ok || (carries && len(o.key) != 1952) || (!carries && len(o.key) != 0) {
		return o, nil, nil, errRefused
	}
	o.hash = sha256.Sum256(b)
	return o, b[:len(b)-3373], s, nil
}

// refVerifyV3 checks the composite signature of o under pq || author; a genesis under its own key, project zero.
func refVerifyV3(o refOp, body, s []byte, project [32]byte, pq []byte) error {
	if o.kind == 1 {
		project, pq = [32]byte{}, o.key
	}
	if pq == nil {
		return errRefused
	}
	return refVerifyComposite(append(slices.Clone(pq), o.author...), []byte("inkwell/trust-op/v2"), append(project[:], body...), s)
}

// refList is the reference of §4.11.3: storage of ops (§4.1, R-0, K-1, K-2), and the key bound to each device.
type refList struct {
	project [32]byte
	stored  map[[32]byte]refOp
	past    map[[32]byte]map[[32]byte]bool
	// visiting holds the ops whose stands is being evaluated: meeting one again is a cycle of role ops, which only a
	// vector outside §4.11.8's scope can build (two keys acting on each other).
	visiting map[[32]byte]bool
	// fault reports such a vector (t.Fatal in the runners); nil panics with the same message.
	fault func(msg string)
}

// newRefList is an empty list of project whose out-of-scope vectors fail t.
func newRefList(t testing.TB, project [32]byte) *refList {
	return &refList{
		project: project, stored: map[[32]byte]refOp{}, past: map[[32]byte]map[[32]byte]bool{},
		fault: func(msg string) { t.Helper(); t.Fatal(msg) },
	}
}

// outOfScope reports a vector the reference does not model, instead of judging it.
func (l *refList) outOfScope(msg string) {
	if l.fault == nil {
		panic(msg)
	}
	l.fault(msg)
}

func (l *refList) concurrent(a, b refOp) bool {
	return a.hash != b.hash && !l.past[a.hash][b.hash] && !l.past[b.hash][a.hash]
}

// after is the order ≺ of §4.9: Lamport clock, then author, then hash.
func after(r, last refOp) bool {
	if r.lamport != last.lamport {
		return r.lamport > last.lamport
	}
	if c := bytes.Compare(r.author, last.author); c != 0 {
		return c > 0
	}
	return bytes.Compare(r.hash[:], last.hash[:]) > 0
}

// stands is §4.9 rule 3 as §4.11.8's scenarios use it (only the creator removes; every role op on another key comes from
// a senior key; no cut by another key other than a Remove is concurrent to an op of its subject; no self-cut is
// concurrent to an op of its author nor leaves the list without another admin, so exits are not modelled): o stands in
// hs unless (a) the ≺-last of the role ops on its author that o sees and that stand and survive rule 4 in hs gives
// less than admin, or (b) a standing Remove of its author by another key in hs is concurrent to it. A Remove that o
// sees is judged by (a), as fold.go's decide does. A cycle of role ops, outside that scope, is reported (visiting).
func (l *refList) stands(o refOp, hs map[[32]byte]bool) bool {
	if l.visiting[o.hash] {
		l.outOfScope("vector outside §4.11.8's scope: role ops cycle")
		return false
	}
	if l.visiting == nil {
		l.visiting = map[[32]byte]bool{}
	}
	l.visiting[o.hash] = true
	defer delete(l.visiting, o.hash)
	var last refOp
	seen := false
	for h := range l.past[o.hash] {
		if r := l.stored[h]; r.kind <= 4 && bytes.Equal(r.subject, o.author) && l.stands(r, hs) && l.survives(r, hs) && (!seen || after(r, last)) {
			last, seen = r, true
		}
	}
	if seen && (last.kind == 4 || (last.kind != 1 && last.role != 3)) {
		return false
	}
	for h := range hs {
		if r := l.stored[h]; r.kind == 4 && bytes.Equal(r.subject, o.author) && !bytes.Equal(r.author, o.author) && l.concurrent(r, o) && l.stands(r, hs) {
			return false
		}
	}
	return true
}

// survives is §4.9 rule 4 in hs: a role op on another key is discarded when a standing role op on the same subject by
// another key, concurrent to it, gives a strictly lower level; a key's ops on itself survive and discard nothing.
// Rule 2's exception cuts (a junior's, on a senior) do not arise in §4.11.8's scenarios, and refList has no rank.
func (l *refList) survives(r refOp, hs map[[32]byte]bool) bool {
	for h := range hs {
		if q := l.stored[h]; q.kind <= 4 && bytes.Equal(q.subject, r.subject) && !bytes.Equal(r.author, r.subject) && !bytes.Equal(q.author, q.subject) && refLevel(q) < refLevel(r) && l.concurrent(q, r) && l.stands(q, hs) {
			return false
		}
	}
	return true
}

// refLevel orders the effects of a role op (§4.9): Remove < reader < writer < admin.
func refLevel(o refOp) byte {
	if o.kind == 4 {
		return 0
	}
	return o.role
}

// boundIn is boundKey (§4.11.3): the distinct ML-DSA keys that the standing admissions of k in hs carry, without
// those that a standing Remove of k in hs follows.
func (l *refList) boundIn(hs map[[32]byte]bool, k []byte) [][]byte {
	var keys [][]byte
	for h := range hs {
		q := l.stored[h]
		if (q.kind != 1 && q.kind != 2) || !bytes.Equal(q.subject, k) || !l.stands(q, hs) {
			continue
		}
		cleared := false
		for h2 := range hs {
			r := l.stored[h2]
			cleared = cleared || (r.kind == 4 && bytes.Equal(r.subject, k) && l.stands(r, hs) && l.past[h2][h])
		}
		if !cleared && !slices.ContainsFunc(keys, func(x []byte) bool { return bytes.Equal(x, q.key) }) {
			keys = append(keys, q.key)
		}
	}
	slices.SortFunc(keys, bytes.Compare)
	return keys
}

// store applies raw and reports whether the list holds it afterwards.
func (l *refList) store(raw []byte) (refOp, bool) {
	o, status := l.apply(raw)
	return o, status == "stored" || status == "held"
}

// refMaxListOps is the seal of §4.1 and §6.1: a list holds at most 1024 distinct ops.
const refMaxListOps = 1024

// apply is §6.1's verdict on one op: "held" for an op already held, even on a sealed list; "sealed" for a new op on a
// full list; "stored" once admitted; otherwise "refused" (the list is unchanged).
func (l *refList) apply(raw []byte) (refOp, string) {
	o, body, s, err := refDecodeV3(raw)
	if err != nil {
		return o, "refused" // R-0 included: a v1 or v2 op never decodes here
	}
	if prev, ok := l.stored[o.hash]; ok {
		return prev, "held"
	}
	if len(l.stored) >= refMaxListOps {
		return o, "sealed"
	}
	past := map[[32]byte]bool{}
	var lam uint64
	for _, h := range o.prev {
		if _, ok := l.stored[h]; !ok {
			return o, "refused"
		}
		past[h] = true
		maps.Copy(past, l.past[h])
		lam = max(lam, l.stored[h].lamport)
	}
	if (o.kind == 1) != (len(l.stored) == 0) || (o.kind != 1 && o.lamport != lam+1) {
		return o, "refused"
	}
	var pq []byte
	if o.kind != 1 {
		bound := l.boundIn(past, o.author) // K-1: exactly one key bound to the author in the op's past
		if len(bound) != 1 {
			return o, "refused"
		}
		pq = bound[0]
		admin := false
		for h := range past {
			q := l.stored[h]
			admin = admin || (bytes.Equal(q.subject, o.author) && (q.kind == 1 || ((q.kind == 2 || q.kind == 3) && q.role == 3)))
		}
		if !admin {
			return o, "refused" // §4.1: the author received the admin role in the op's past
		}
	}
	if o.kind == 3 && len(l.boundIn(past, o.subject)) != 1 {
		return o, "refused" // a SetRole needs a standing admission of its subject (no member without a key)
	}
	if o.kind == 2 { // K-2: one key per device
		for _, k := range l.boundIn(past, o.subject) {
			if !bytes.Equal(k, o.key) {
				return o, "refused"
			}
		}
	}
	if refVerifyV3(o, body, s, l.project, pq) != nil {
		return o, "refused"
	}
	l.past[o.hash] = past
	l.stored[o.hash] = o
	return o, "stored"
}

func runHybrid(t *testing.T, v map[string]json.RawMessage) string {
	t.Helper()
	var ctx map[string]string
	if v["context"] != nil {
		ctx = field[map[string]string](t, v, "context")
	}
	exp := map[string]any{}
	if v["expect"] != nil {
		exp = field[map[string]any](t, v, "expect")
	}
	switch dec := field[string](t, v, "decoder"); dec {
	case "composite_signature":
		return verdictOf(refVerifyComposite(hexb(t, ctx["public_hex"]), hexb(t, ctx["ctx_hex"]), hexb(t, ctx["message_hex"]), hexb(t, field[string](t, v, "input_hex"))))
	case "signature":
		return verdictOf(sig.Verify(hexb(t, exp["public_hex"].(string)), hexb(t, exp["signed_bytes_hex"].(string)), hexb(t, field[string](t, v, "input_hex"))))
	case "trust_op_v3+verify":
		in := hexb(t, field[string](t, v, "input_hex"))
		o, body, s, err := refDecodeV3(in)
		if err == nil {
			var pq []byte
			if k, ok := ctx["author_key_hex"]; ok {
				pq = hexb(t, k)
			}
			err = refVerifyV3(o, body, s, [32]byte(hexb(t, ctx["project_hex"])), pq)
		}
		if err == nil {
			got := map[string]any{
				"hash_hex": hex.EncodeToString(o.hash[:]), "project_id_hex": hex.EncodeToString(o.hash[:]),
				"size": float64(len(in)), "lamport": float64(o.lamport),
			}
			for k, want := range exp {
				if fmt.Sprint(got[k]) != fmt.Sprint(want) {
					t.Errorf("expect.%s = %v, computed %v", k, want, got[k])
				}
			}
		}
		return verdictOf(err)
	case "trust_list":
		checkList(t, v, [32]byte(hexb(t, ctx["project_hex"])))
		return "accept"
	default:
		t.Fatalf("unknown decoder %q", dec)
	}
	return ""
}

func checkList(t *testing.T, v map[string]json.RawMessage, project [32]byte) {
	t.Helper()
	inputs := field[[]string](t, v, "inputs_hex")
	exp := field[struct {
		Ops []struct {
			Hash   string `json:"hash_hex"`
			Stored bool   `json:"stored"`
		} `json:"ops"`
		Keys []struct {
			Public string `json:"public_hex"`
			Key    string `json:"key_sha256"`
		} `json:"keys"`
	}](t, v, "expect")
	if len(exp.Ops) != len(inputs) {
		t.Fatalf("%d inputs, %d expected ops", len(inputs), len(exp.Ops))
	}
	l := newRefList(t, project)
	for i, in := range inputs {
		o, stored := l.store(hexb(t, in))
		if h := hex.EncodeToString(o.hash[:]); stored && h != exp.Ops[i].Hash {
			t.Errorf("op %d: hash %s, expected %s", i, h, exp.Ops[i].Hash)
		}
		if stored != exp.Ops[i].Stored {
			t.Errorf("op %d: stored %v, expected %v", i, stored, exp.Ops[i].Stored)
		}
	}
	all := map[[32]byte]bool{}
	for h := range l.stored {
		all[h] = true
	}
	for _, k := range exp.Keys {
		got := "none"
		if keys := l.boundIn(all, hexb(t, k.Public)); len(keys) == 1 {
			h := sha256.Sum256(keys[0])
			got = hex.EncodeToString(h[:])
		}
		if got != k.Key {
			t.Errorf("key %s…: bound %s, expected %s", k.Public[:8], got, k.Key)
		}
	}
}

func hexb(t *testing.T, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func field[T any](t *testing.T, raw map[string]json.RawMessage, name string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal(raw[name], &v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return v
}

// TestCompositeMatchesRFC10073 checks the reference composite verifier against RFC 10073 Appendix E
// (id-MLDSA65-Ed25519-SHA512, protocol/testdata/composite-rfc10073.json, pinned): both signatures verify, the public
// key derives from the private key, a signature made here from that key verifies, and a ctx changed by one byte
// fails.
func TestCompositeMatchesRFC10073(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "composite-rfc10073.json")
	var v map[string]string
	readJSON(t, path, &v)
	if got := shaFile(t, path); got != compositeRFCSHA256 {
		t.Fatalf("SHA-256(%s) = %s, want %s", path, got, compositeRFCSHA256)
	}
	pk, sk, m, ctx := hexb(t, v["pk_hex"]), hexb(t, v["sk_hex"]), hexb(t, v["m_hex"]), hexb(t, v["ctx_hex"])
	if err := refVerifyComposite(pk, nil, m, hexb(t, v["s_hex"])); err != nil {
		t.Fatal("s does not verify")
	}
	if err := refVerifyComposite(pk, ctx, m, hexb(t, v["sWithContext_hex"])); err != nil {
		t.Fatal("sWithContext does not verify")
	}
	if refVerifyComposite(pk, flip(ctx, 0), m, hexb(t, v["sWithContext_hex"])) == nil {
		t.Fatal("sWithContext verifies under another ctx")
	}
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), sk[:32])
	if err != nil {
		t.Fatal(err)
	}
	ed := ed25519.NewKeyFromSeed(sk[32:])
	if !bytes.Equal(append(ml.PublicKey().Bytes(), ed.Public().(ed25519.PublicKey)...), pk) {
		t.Fatal("pk does not derive from sk (mldsaSeed || Ed25519 seed)")
	}
	if err := refVerifyComposite(pk, ctx, m, compositeSign(ml, ed, string(ctx), m)); err != nil {
		t.Fatal("a signature made by the generator's compositeSign does not verify")
	}
}

func shaFile(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// loadVectors reads the vectors of one file of vectors.FS into T, the shape one runner needs of them; a file that is
// missing, malformed or without any vector fails the test with a message naming it. It is the only reader of the
// corpus in this package's tests (block CV1).
func loadVectors[T any](t testing.TB, name string) []T {
	t.Helper()
	return readVectors[T](t, vectors.FS, name)
}

// readVectors is loadVectors over any file system, so that its failures are tested on files of their own.
func readVectors[T any](t testing.TB, fsys fs.FS, name string) []T {
	t.Helper()
	raw, err := fs.ReadFile(fsys, name)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	var file struct {
		Vectors []T `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if len(file.Vectors) == 0 {
		t.Fatalf("%s has no vector", name)
	}
	return file.Vectors
}

// rawVectors is the loose shape: each vector as its fields, read with field.
func rawVectors(t testing.TB, name string) []map[string]json.RawMessage {
	t.Helper()
	return loadVectors[map[string]json.RawMessage](t, name)
}

// TestHybridVectors runs every case of vectors/hybrid.json and vectors/hybrid_seal.json through the reference runner
// above and requires its verdict and expectations: composite signatures (§3.5), ops v3 (§4.11.1-§4.11.3), the binding
// rules B-1, B-2, D-1, F-1 (§4.11.4) and the sealed list (§4.1, §6.1).
func TestHybridVectors(t *testing.T) {
	for _, name := range []string{"hybrid.json", "hybrid_seal.json"} {
		for _, v := range rawVectors(t, name) {
			id := field[string](t, v, "id")
			t.Run(id, func(t *testing.T) {
				want := field[string](t, v, "verdict")
				if got := runHybrid(t, v); got != want {
					t.Fatalf("verdict %s, want %s", got, want)
				}
			})
		}
	}
}

func verdictOf(err error) string {
	switch {
	case err == nil:
		return "accept"
	case errors.Is(err, errIgnored):
		return "ignore"
	}
	return "reject"
}

// refWorld builds signed ops v3 for the unit tests of refList: A is the creator, every other key is named.
type refWorld struct {
	t    *testing.T
	pid  trust.ProjectID
	l    *refList
	keys map[string]pqKey
	g    node
}

func refKey(name string) pqKey {
	return newPQKey(signer{ed25519.NewKeyFromSeed(seedBytes("inkwell-test-ref-" + name))}, name)
}

func newRefWorld(t *testing.T) *refWorld {
	t.Helper()
	ka := refKey("A")
	gen, pid := genesisV3(ka)
	w := &refWorld{t: t, pid: pid, l: newRefList(t, pid), keys: map[string]pqKey{"A": ka}}
	w.g = nodeV3(gen)
	if _, status := w.l.apply(w.g.enc); status != "stored" {
		t.Fatalf("genesis: %s", status)
	}
	return w
}

func (w *refWorld) key(name string) pqKey {
	if _, ok := w.keys[name]; !ok {
		w.keys[name] = refKey(name)
	}
	return w.keys[name]
}

// op signs o by `by` on parents ps and requires refList to store it.
func (w *refWorld) op(by string, o opV3, ps ...node) (node, refOp) {
	w.t.Helper()
	k := w.key(by)
	n := nodeV3(v3(w.pid, k, k.ml, ps, o))
	r, status := w.l.apply(n.enc)
	if status != "stored" {
		w.t.Fatalf("op by %s (kind %d on %x…): %s", by, o.kind, o.subject[:4], status)
	}
	return n, r
}

func (w *refWorld) add(by, subject string, role byte, ps ...node) (node, refOp) {
	k := w.key(subject)
	return w.op(by, opV3{kind: 2, role: role, subject: k.pub(), key: k.mlPub()}, ps...)
}

func (w *refWorld) setRole(by, subject string, role byte, ps ...node) (node, refOp) {
	return w.op(by, opV3{kind: 3, role: role, subject: w.key(subject).pub()}, ps...)
}

func (w *refWorld) remove(by, subject string, ps ...node) (node, refOp) {
	return w.op(by, opV3{kind: 4, subject: w.key(subject).pub()}, ps...)
}

func (w *refWorld) all() map[[32]byte]bool {
	hs := map[[32]byte]bool{}
	for h := range w.l.stored {
		hs[h] = true
	}
	return hs
}

// sealedInputs gives the inputs of hybrid_seal.json#list-sealed and its project.
func sealedInputs(t *testing.T) ([][]byte, [32]byte) {
	t.Helper()
	file := rawVectors(t, "hybrid_seal.json")
	if len(file) != 1 {
		t.Fatalf("hybrid_seal.json has %d vectors, want 1", len(file))
	}
	v := file[0]
	var in [][]byte
	for _, s := range field[[]string](t, v, "inputs_hex") {
		in = append(in, hexb(t, s))
	}
	return in, [32]byte(hexb(t, field[map[string]string](t, v, "context")["project_hex"]))
}

// TestRefListSealRules checks the reference's §4.1 seal and §6.1 verdict order on list-sealed (1026 inputs: 1025
// distinct ops and a copy at index 100), as FM1b4j4-S2 and FM1b4j4-S3 do for the TypeScript reference.
func TestRefListSealRules(t *testing.T) {
	const seal = 1024 // §4.1, read from the spec, not from refMaxListOps under test
	in, project := sealedInputs(t)
	if len(in) != seal+2 {
		t.Fatalf("list-sealed has %d inputs, want %d", len(in), seal+2)
	}
	newList := func() *refList {
		return newRefList(t, project)
	}
	t.Run("S2-held-on-sealed", func(t *testing.T) {
		l := newList()
		for i, b := range in[:len(in)-1] {
			want := "stored"
			if i == 100 {
				want = "held" // the copy
			}
			if _, status := l.apply(b); status != want {
				t.Fatalf("op %d: %s, want %s", i, status, want)
			}
		}
		if len(l.stored) != seal {
			t.Fatalf("%d ops stored, want a sealed list of %d", len(l.stored), seal)
		}
		for i, b := range in[:len(in)-1] {
			if _, status := l.apply(b); status != "held" {
				t.Fatalf("op %d applied again to the sealed list: %s, want held (§6.1: held before sealed)", i, status)
			}
		}
		if _, status := l.apply(in[len(in)-1]); status != "sealed" {
			t.Fatalf("the 1025th distinct op: %s, want sealed", status)
		}
	})
	t.Run("S3-one-fewer-stores-1024", func(t *testing.T) {
		l := newList()
		drop := len(in) - 2 // a SetRole: no op has it as parent
		for i, b := range in {
			if i == drop {
				continue
			}
			want := "stored"
			if i == 100 {
				want = "held"
			}
			if _, status := l.apply(b); status != want {
				t.Fatalf("op %d with op %d dropped: %s, want %s", i, drop, status, want)
			}
		}
		if len(l.stored) != seal {
			t.Fatalf("%d ops stored, want %d", len(l.stored), seal)
		}
	})
}

// TestRefListStandsFiltersNonStanding checks §4.9 rule 3(a) as refList.stands reads it: the role ops on the author
// that o sees count only if they stand in the folded set and survive rule 4 there. A is the creator; in each case
// every role op on another key is by a senior key and no cut by another key other than a Remove is concurrent to an
// op of its subject (§4.11.8's scope).
func TestRefListStandsFiltersNonStanding(t *testing.T) {
	const reader, writer, admin = 1, 2, 3
	t.Run("demoted-admin", func(t *testing.T) {
		w := newRefWorld(t)
		addB, _ := w.add("A", "B", admin, w.g)
		addC, _ := w.add("A", "C", writer, addB) // B is senior to C: rule 2 admits B's ops on C
		dem, _ := w.setRole("A", "B", writer, addC)
		grant, rg := w.setRole("B", "C", admin, dem) // stored (B was admin in its past) but B is a writer here
		_, o := w.add("C", "E", reader, grant)
		hs := w.all()
		if w.l.stands(rg, hs) {
			t.Fatal("the demoted B's grant of C stands")
		}
		if w.l.stands(o, hs) {
			t.Fatal("C's op stands: rule (a) counted the demoted B's grant, which does not stand")
		}
	})
	t.Run("hs-not-past", func(t *testing.T) {
		w := newRefWorld(t)
		addC, _ := w.add("A", "C", admin, w.g)
		addB, _ := w.add("A", "B", admin, addC) // C is senior to B: rule 2 admits C's op on B, only 3(b) decides
		r, _ := w.setRole("C", "B", reader, addB)
		w.remove("A", "C", addB) // concurrent to r
		_, o := w.add("B", "E", reader, r)
		if !w.l.stands(o, w.all()) {
			t.Fatal("B's op does not stand: rule (a) judged C's op in o's past, where it stands, not in the folded set")
		}
	})
	t.Run("readmitted-admin", func(t *testing.T) {
		w := newRefWorld(t)
		addB1, _ := w.add("A", "B", admin, w.g)
		rem, _ := w.remove("A", "B", addB1)
		addB2, _ := w.add("A", "B", admin, rem) // the Remove cleared B's key: re-admitted, same key
		addC, rc := w.add("B", "C", admin, addB2)
		_, o := w.add("C", "E", reader, addC) // stored only if B's Add of C stands, so C has a bound key
		hs := w.all()
		if !w.l.stands(rc, hs) || !w.l.stands(o, hs) {
			t.Fatal("the re-admitted B's Add of C does not stand: a Remove that the op sees is judged by rule (a), not 3(b)")
		}
	})
	// bump returns an op by A on `of` from ps, so that an op on it comes ≺-after any op on ps alone.
	bump := func(w *refWorld, of string, ps ...node) node {
		n, _ := w.setRole("A", of, admin, ps...)
		return n
	}
	t.Run("rule4-demotion-beats-grant", func(t *testing.T) {
		w := newRefWorld(t)
		addC, _ := w.add("A", "C", admin, w.g)
		addD, _ := w.add("A", "D", admin, addC)
		addY, _ := w.add("A", "Y", admin, addD)
		dem, rd := w.setRole("D", "Y", writer, addY)
		grant, rg := w.setRole("C", "Y", admin, bump(w, "C", addY)) // concurrent to dem
		if !after(rg, rd) || !w.l.concurrent(rg, rd) {
			t.Fatal("the grant must be concurrent to the demotion and ≺-after it")
		}
		_, o := w.add("Y", "E", reader, dem, grant)
		if w.l.stands(o, w.all()) {
			t.Fatal("Y's op stands: the concurrent demotion by another key must discard the grant (rule 4)")
		}
	})
	t.Run("rule4-same-level-keeps-both", func(t *testing.T) {
		w := newRefWorld(t)
		addC, _ := w.add("A", "C", admin, w.g)
		addD, _ := w.add("A", "D", admin, addC)
		addY, _ := w.add("A", "Y", writer, addD)
		g1, r1 := w.setRole("C", "Y", admin, addY)
		g2, r2 := w.setRole("D", "Y", admin, addY)
		if !w.l.concurrent(r1, r2) {
			t.Fatal("the two grants must be concurrent")
		}
		_, o := w.add("Y", "E", reader, g1, g2)
		if !w.l.stands(o, w.all()) {
			t.Fatal("Y's op does not stand: a concurrent op of the same level must not discard (rule 4: lower only)")
		}
	})
	t.Run("rule4-self-discards-nothing", func(t *testing.T) {
		w := newRefWorld(t)
		addC, _ := w.add("A", "C", admin, w.g)
		addY, _ := w.add("A", "Y", admin, addC)
		self, rs := w.setRole("Y", "Y", writer, addY) // Y demotes itself; A stays admin
		grant, rg := w.setRole("C", "Y", admin, bump(w, "C", addY))
		if !after(rg, rs) || !w.l.concurrent(rg, rs) {
			t.Fatal("the grant must be concurrent to Y's own demotion and ≺-after it")
		}
		_, o := w.add("Y", "E", reader, self, grant)
		if !w.l.stands(o, w.all()) {
			t.Fatal("Y's op does not stand: Y's op on itself must discard nothing (rule 4)")
		}
	})
}

// TestRefListCycleOutOfScope checks that a set of role ops outside §4.11.8's scope, where two keys act on each other,
// makes the runner fail with an explicit message instead of recursing until the stack overflows: B and C are admins,
// C sets B writer concurrently to A's second Add of B, B sets C reader concurrently to A's second Add of C, and each
// sees the other's re-admission.
func TestRefListCycleOutOfScope(t *testing.T) {
	const reader, writer, admin = 1, 2, 3
	w := newRefWorld(t)
	var faults []string
	w.l.fault = func(msg string) { faults = append(faults, msg) }
	addB, _ := w.add("A", "B", admin, w.g)
	addC, _ := w.add("A", "C", admin, addB)
	reB, _ := w.add("A", "B", admin, addC)
	reC, _ := w.add("A", "C", admin, addC) // concurrent to reB
	_, q := w.setRole("C", "B", writer, reC)
	w.setRole("B", "C", reader, reB)
	if len(faults) != 0 {
		t.Fatalf("storing the ops already reported %q", faults)
	}
	w.l.stands(q, w.all())
	if len(faults) == 0 || faults[0] != "vector outside §4.11.8's scope: role ops cycle" {
		t.Fatalf("stands on a cycle of role ops reported %q, want the out-of-scope message", faults)
	}
}
