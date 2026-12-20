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
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/oioio-space/inkwell/protocol/sig"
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
}

func (l *refList) concurrent(a, b refOp) bool {
	return a.hash != b.hash && !l.past[a.hash][b.hash] && !l.past[b.hash][a.hash]
}

// stands is §4.9 rule 3 as these scenarios use it (the creator removes and demotes): o stands in hs unless (a) the last
// role op on its author that o sees (in the order ≺: Lamport clock, author, hash) gives less than admin, or (b) a Remove
// of its author in hs precedes it or is concurrent to it. Every role op of these scenarios stands (only the creator
// changes roles), so (a) reads them all, where Go's fold keeps only the standing ones.
func (l *refList) stands(o refOp, hs map[[32]byte]bool) bool {
	after := func(r, last refOp) bool {
		if r.lamport != last.lamport {
			return r.lamport > last.lamport
		}
		if c := bytes.Compare(r.author, last.author); c != 0 {
			return c > 0
		}
		return bytes.Compare(r.hash[:], last.hash[:]) > 0
	}
	var last refOp
	seen := false
	for h := range l.past[o.hash] {
		if r := l.stored[h]; r.kind <= 4 && bytes.Equal(r.subject, o.author) && (!seen || after(r, last)) {
			last, seen = r, true
		}
	}
	if seen && (last.kind == 4 || (last.kind != 1 && last.role != 3)) {
		return false
	}
	for h := range hs {
		if r := l.stored[h]; r.kind == 4 && bytes.Equal(r.subject, o.author) && (l.past[o.hash][h] || l.concurrent(r, o)) {
			return false
		}
	}
	return true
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

func (l *refList) store(raw []byte) (refOp, bool) {
	o, body, s, err := refDecodeV3(raw)
	if err != nil {
		return o, false // R-0 included: a v1 or v2 op never decodes here
	}
	past := map[[32]byte]bool{}
	var lam uint64
	for _, h := range o.prev {
		if _, ok := l.stored[h]; !ok {
			return o, false
		}
		past[h] = true
		maps.Copy(past, l.past[h])
		lam = max(lam, l.stored[h].lamport)
	}
	if (o.kind == 1) != (len(l.stored) == 0) || (o.kind != 1 && o.lamport != lam+1) {
		return o, false
	}
	var pq []byte
	if o.kind != 1 {
		bound := l.boundIn(past, o.author) // K-1: exactly one key bound to the author in the op's past
		if len(bound) != 1 {
			return o, false
		}
		pq = bound[0]
		admin := false
		for h := range past {
			q := l.stored[h]
			admin = admin || (bytes.Equal(q.subject, o.author) && (q.kind == 1 || ((q.kind == 2 || q.kind == 3) && q.role == 3)))
		}
		if !admin {
			return o, false // §4.1: the author received the admin role in the op's past
		}
	}
	if o.kind == 3 && len(l.boundIn(past, o.subject)) != 1 {
		return o, false // a SetRole needs a standing admission of its subject (no member without a key)
	}
	if o.kind == 2 { // K-2: one key per device
		for _, k := range l.boundIn(past, o.subject) {
			if !bytes.Equal(k, o.key) {
				return o, false
			}
		}
	}
	if refVerifyV3(o, body, s, l.project, pq) != nil {
		return o, false
	}
	l.past[o.hash] = past
	l.stored[o.hash] = o
	return o, true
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
	l := &refList{project: project, stored: map[[32]byte]refOp{}, past: map[[32]byte]map[[32]byte]bool{}}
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

// TestHybridVectors runs every case of vectors/hybrid.json through the reference runner above and requires its
// verdict and expectations: composite signatures (§3.5), ops v3 (§4.11.1-§4.11.3) and the binding rules B-1, B-2,
// D-1, F-1 (§4.11.4).
func TestHybridVectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("hybrid.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []map[string]json.RawMessage `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("hybrid.json has no vector")
	}
	for _, v := range file.Vectors {
		id := field[string](t, v, "id")
		t.Run(id, func(t *testing.T) {
			want := field[string](t, v, "verdict")
			if got := runHybrid(t, v); got != want {
				t.Fatalf("verdict %s, want %s", got, want)
			}
		})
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
