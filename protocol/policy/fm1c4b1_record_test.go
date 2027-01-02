//go:build fm1c4b1spec

// SPDX-License-Identifier: MPL-2.0

package policy_test

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"runtime"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/internal/testutil"
	"github.com/oioio-space/inkwell/protocol/policy"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// The sizes of §4.4, written from its table and not read from the package.
const (
	sigLen  = 3373
	headLen = 1 + 1 + 1 + 8 + 32 + 1 + 1
	at      = headLen + 3*32 // the body of a sample: two parents, one member op.
)

// TestFM1c4b1PinnedBytes: one signed record of each form, written by an encoder that never calls this package
// (docs/plans/drafts/fm1c4b), has these bytes, these fields and this hash, and the journal of its project stores it.
// The shared vectors of FM1c-4b3 hold the same records, so no later step can find another form.
func TestFM1c4b1PinnedBytes(t *testing.T) {
	raw, err := os.ReadFile("testdata/records.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins struct {
		Project string   `json:"project_hex"`
		List    []string `json:"list_hex"`
		Records []struct {
			Name    string   `json:"name"`
			Record  string   `json:"record_hex"`
			Hash    string   `json:"hash_hex"`
			Author  string   `json:"author_hex"`
			Gesture string   `json:"gesture_hex"`
			Opaque  string   `json:"opaque_hex"`
			Prev    []string `json:"prev_hex"`
			Members []string `json:"members_hex"`
			Items   []struct {
				Node string `json:"node_hex"`
				Req  string `json:"req_hex"`
			} `json:"items"`
			Lamport uint64 `json:"lamport"`
			Total   uint32 `json:"total"`
			Kind    uint8  `json:"kind"`
		} `json:"records"`
	}
	if err := json.Unmarshal(raw, &pins); err != nil {
		t.Fatal(err)
	}
	list := trust.NewV3(trust.ProjectID(testutil.Unhex(t, pins.Project)))
	for _, x := range pins.List {
		op, err := trust.Decode(testutil.Unhex(t, x))
		if err != nil {
			t.Fatal(err)
		}
		if err := list.Apply(op); err != nil {
			t.Fatal(err)
		}
	}
	journal := policy.New(list)
	hashesOf := func(xs []string) (out []policy.Hash) {
		for _, x := range xs {
			out = append(out, policy.Hash(testutil.Unhex(t, x)))
		}
		return out
	}
	names := map[policy.Kind]int{}
	for _, p := range pins.Records {
		b := testutil.Unhex(t, p.Record)
		want := policy.Record{
			Author: testutil.Unhex(t, p.Author), Prev: hashesOf(p.Prev), Members: hashesOf(p.Members),
			Opaque: testutil.Unhex(t, p.Opaque), Sig: b[len(b)-sigLen:], Lamport: p.Lamport,
			Total: p.Total, Kind: policy.Kind(p.Kind),
		}
		if g := testutil.Unhex(t, p.Gesture); len(g) > 0 {
			want.Gesture = policy.Gesture{Author: policy.Author(g[:32]), ID: policy.GestureID(g[32:])}
		}
		for _, it := range p.Items {
			i := policy.Item{Node: policy.NodeID(testutil.Unhex(t, it.Node))}
			if it.Req != "" {
				i.Request = policy.RequestID(testutil.Unhex(t, it.Req))
			}
			want.Items = append(want.Items, i)
		}
		got, err := policy.Decode(b)
		if err != nil {
			t.Fatalf("%s: Decode() = %v", p.Name, err)
		}
		if d := cmp.Diff(want, got, cmpopts.EquateEmpty()); d != "" {
			t.Errorf("%s (-pinned +decoded):\n%s", p.Name, d)
		}
		if !bytes.Equal(policy.Encode(want), b) {
			t.Errorf("%s: Encode() gives other bytes", p.Name)
		}
		if h := got.Hash(); hex.EncodeToString(h[:]) != p.Hash {
			t.Errorf("%s: Hash() = %x, want %s", p.Name, h, p.Hash)
		}
		if _, err := journal.Apply(got); err != nil {
			t.Errorf("%s: Apply() = %v", p.Name, err)
		}
		names[got.Kind]++
	}
	if d := cmp.Diff(map[policy.Kind]int{policy.Trash: 1, policy.Keep: 2, policy.Restore: 1, 200: 1}, names); d != "" {
		t.Errorf("records by kind (-want +got):\n%s", d)
	}
}

// samples is one record of each kind, its signature made of ones: the codec does not verify it.
func samples() map[string]policy.Record {
	a := newSigner("alice").Public()
	base := policy.Record{
		Author: a, Lamport: 9, Prev: []policy.Hash{{1}, {2}}, Members: []policy.Hash{{3}},
		Sig: bytes.Repeat([]byte{1}, sigLen),
	}
	with := func(f func(*policy.Record)) policy.Record { r := base; f(&r); return r }
	own := policy.Gesture{Author: policy.Author(a), ID: gest(1)}
	return map[string]policy.Record{
		"trash": with(func(r *policy.Record) {
			r.Kind, r.Gesture, r.Total = policy.Trash, own, 300
			r.Items = []policy.Item{
				{Node: node(1)},
				{Node: node(2), Request: req(1)},
				{Node: node(3)},
				{Node: node(4), Request: req(1)},
			}
		}),
		"keep": with(func(r *policy.Record) {
			r.Kind, r.Gesture, r.Total, r.Items, r.Prev = policy.Keep, own, 1, items(1), nil
		}),
		"restore": with(func(r *policy.Record) { r.Kind, r.Gesture = policy.Restore, own }),
		"later":   with(func(r *policy.Record) { r.Kind, r.Opaque = 4, []byte{0} }),
		"bare":    with(func(r *policy.Record) { r.Kind = 255 }), // a later kind may say nothing more.
	}
}

func TestFM1c4b1RoundTrip(t *testing.T) {
	for name, r := range samples() {
		got, err := policy.Decode(policy.Encode(r))
		if err != nil {
			t.Fatalf("Decode(%s) = %v", name, err)
		}
		if d := cmp.Diff(r, got, cmpopts.EquateEmpty()); d != "" {
			t.Errorf("%s (-want +got):\n%s", name, d)
		}
	}
	b := policy.Encode(samples()["later"])
	r, err := policy.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	want := r.Hash()
	clear(b)
	if r.Hash() != want {
		t.Error("the record shares the bytes it was decoded from")
	}
}

// TestFM1c4b1DecodeRefuses changes one thing of a good record: each result is another form, or no form, of a record
// (PD-1, PD-2).
func TestFM1c4b1DecodeRefuses(t *testing.T) {
	type edit = func(b []byte) []byte
	put := func(i int, v ...byte) edit { return func(b []byte) []byte { copy(b[i:], v); return b } }
	cut := func(i, n int) edit { return func(b []byte) []byte { return slices.Delete(b, i, i+n) } }
	malformed, later := policy.ErrMalformed, policy.ErrUnknownVersion
	plain := at + 16 + 4 + 2 // the first node without a request; two of them, then the count of the others.
	asked := plain + 2*16 + 2
	zero := make([]byte, 32)
	// another one after the member op of the sample, which is 3.
	member := func(v byte) edit {
		return func(b []byte) []byte { b[at-33] = 2; return slices.Insert(b, at, append([]byte{v}, zero[:31]...)...) }
	}
	noNode := func(b []byte) []byte { i := headLen + 32 + 16 + 4; b[i+1] = 0; return slices.Delete(b, i+2, i+18) }
	for name, c := range map[string]struct {
		of   string
		edit edit
		want error
	}{
		"empty":                 {"trash", func([]byte) []byte { return nil }, malformed},
		"one byte":              {"trash", func([]byte) []byte { return []byte{1} }, malformed},
		"one byte, later":       {"trash", func([]byte) []byte { return []byte{2} }, malformed},
		"version 0":             {"trash", put(0, 0), malformed},
		"version 2":             {"trash", put(0, 2), later},
		"version 2, two bytes":  {"trash", func([]byte) []byte { return []byte{2, 2} }, later},
		"sigalg 0":              {"trash", put(1, 0), malformed},
		"sigalg 1":              {"trash", put(1, 1), malformed},
		"sigalg 3":              {"trash", put(1, 3), later},
		"kind 0":                {"trash", put(2, 0), malformed},
		"lamport 0":             {"trash", put(3, zero[:8]...), malformed},
		"author of small order": {"trash", put(11, zero...), malformed},
		"prev not ascending":    {"trash", put(headLen-1, 2), malformed},
		"prev twice":            {"trash", put(headLen-1+32, 1), malformed},
		"65 parents":            {"trash", put(headLen-2, 65), malformed},
		"no member op": {
			"trash", func(b []byte) []byte { b[at-33] = 0; return slices.Delete(b, at-32, at) },
			malformed,
		},
		"members not ascending":   {"trash", member(2), malformed},
		"member op twice":         {"trash", member(3), malformed},
		"gesture 0":               {"trash", put(at, zero[:16]...), malformed},
		"total under the nodes":   {"trash", put(at+16, 0, 0, 0, 3), malformed},
		"nodes not ascending":     {"trash", put(plain, 9), malformed},
		"node twice":              {"trash", put(plain, 3), malformed},
		"asked not ascending":     {"trash", put(asked, 9), malformed},
		"node in both lists":      {"trash", put(asked, 1), malformed},
		"request 0":               {"trash", put(asked+16, zero[:16]...), malformed},
		"last request 0":          {"trash", put(asked+48, zero[:16]...), malformed},
		"more nodes than bytes":   {"trash", put(plain-2, 255, 255), malformed},
		"fewer nodes than bytes":  {"trash", put(plain-2, 0, 1), malformed},
		"a byte missing":          {"trash", cut(asked, 1), malformed},
		"a byte more":             {"trash", func(b []byte) []byte { return append(b, 0) }, malformed},
		"no node":                 {"keep", noNode, malformed},
		"restore of gesture 0":    {"restore", put(at+32, zero[:16]...), malformed},
		"restore of no author":    {"restore", put(at, zero...), malformed},
		"restore a byte more":     {"restore", func(b []byte) []byte { return slices.Insert(b, at, 0) }, malformed},
		"restore a byte less":     {"restore", cut(at, 1), malformed},
		"truncated to its head":   {"trash", func(b []byte) []byte { return b[:headLen+sigLen-1] }, malformed},
		"a head without its tail": {"trash", func(b []byte) []byte { return b[:headLen+sigLen] }, malformed},
	} {
		got, err := policy.Decode(c.edit(policy.Encode(samples()[c.of])))
		if !errors.Is(err, c.want) {
			t.Errorf("%s: Decode() = %+v, %v, want %v", name, got, err, c.want)
		}
	}
	if errors.Is(policy.ErrUnknownVersion, policy.ErrMalformed) {
		t.Error("a later version would be sanctioned")
	}
}

// TestFM1c4b1InvalidKeys: neither the author nor the author of the gesture restored is a key that §3.2 refuses. Nothing
// looks at the second one later (PD-7): a device that let it in would store what the others refuse.
func TestFM1c4b1InvalidKeys(t *testing.T) {
	for name, x := range map[string]string{
		"off the curve": "0200000000000000000000000000000000000000000000000000000000000000",
		"of order 8":    "c7176a703d4dd84fba3c0b760d10670f2a2053fa2c39ccc64ec7fd7792ac037a",
		"y >= p":        "eeffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff7f",
		"neutral":       "0100000000000000000000000000000000000000000000000000000000000000",
	} {
		for what, i := range map[string]int{"author": 11, "restored author": at} {
			b := policy.Encode(samples()["restore"])
			copy(b[i:], testutil.Unhex(t, x))
			if _, err := policy.Decode(b); !errors.Is(err, policy.ErrMalformed) {
				t.Errorf("%s %s: Decode() = %v, want malformed", what, name, err)
			}
		}
	}
}

// TestFM1c4b1CountsBeforeAllocating: a few bytes that announce 65,535 nodes cost no more than any refusal, in a small
// record or in one of almost 8,192 bytes (PD-1).
func TestFM1c4b1CountsBeforeAllocating(t *testing.T) {
	small, big := samples()["trash"], samples()["trash"]
	big.Items = nil
	for i := range 140 {
		big.Items = append(big.Items, policy.Item{Node: node(byte(i)), Request: req(1)})
	}
	for name, c := range map[string]struct {
		r  policy.Record
		at int
	}{
		"plain": {small, at + 16 + 4}, "asked": {small, at + 16 + 4 + 2 + 2*16}, "asked, big": {big, at + 16 + 4 + 2},
	} {
		lying := policy.Encode(c.r)
		binary.BigEndian.PutUint16(lying[c.at:], 0xFFFF)
		const runs = 20
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		for range runs {
			if _, err := policy.Decode(lying); !errors.Is(err, policy.ErrMalformed) {
				t.Fatalf("%s: Decode() = %v, want malformed", name, err)
			}
		}
		runtime.ReadMemStats(&after)
		if per := (after.TotalAlloc - before.TotalAlloc) / runs; per > 64<<10 { // 65,535 items take 2 MiB.
			t.Errorf("%s: %d bytes allocated", name, per)
		}
	}
}

// TestFM1c4b1SizeEdge: 8192 bytes decode, and hold 292 nodes with one parent and one member op, 40 with 64 and 64, 146
// and 20 with their requests; one more does not.
func TestFM1c4b1SizeEdge(t *testing.T) {
	if protocol.MaxDecisionBytes != 8192 {
		t.Fatalf("MaxDecisionBytes = %d", protocol.MaxDecisionBytes)
	}
	many := func(n int) []policy.Hash {
		out := make([]policy.Hash, n)
		for i := range out {
			out[i] = policy.Hash{byte(i + 1)}
		}
		return out
	}
	for _, c := range []struct {
		heads, nodes int
		request      bool
	}{{1, 292, false}, {64, 40, false}, {1, 146, true}, {64, 20, true}} {
		r := samples()["trash"]
		r.Prev, r.Members, r.Items, r.Total = many(c.heads), many(c.heads), nil, 1000
		add := func() {
			it := policy.Item{Node: policy.NodeID{byte(len(r.Items) >> 8), byte(len(r.Items)), 1}}
			if c.request {
				it.Request = req(1)
			}
			r.Items = append(r.Items, it)
		}
		for range c.nodes {
			add()
		}
		if _, err := policy.Decode(policy.Encode(r)); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
		add()
		if _, err := policy.Decode(policy.Encode(r)); !errors.Is(err, policy.ErrMalformed) {
			t.Errorf("%+v and one more: %v, want malformed", c, err)
		}
	}
	r := samples()["later"]
	r.Opaque = make([]byte, 8192-at-sigLen)
	if got, err := policy.Decode(policy.Encode(r)); err != nil || len(got.Opaque) != len(r.Opaque) {
		t.Errorf("8192 bytes: %v", err)
	}
	r.Opaque = append(r.Opaque, 0)
	if _, err := policy.Decode(policy.Encode(r)); !errors.Is(err, policy.ErrMalformed) {
		t.Errorf("8193 bytes: %v, want malformed", err)
	}
}

// FuzzFM1c4b1Decode: what decodes encodes back to the same bytes, so a record has one form.
func FuzzFM1c4b1Decode(f *testing.F) {
	for _, r := range samples() {
		b := policy.Encode(r)
		f.Add(b)
		f.Add(b[:len(b)-1])
		huge := append(bytes.Clone(b), 0, 0)
		binary.BigEndian.PutUint16(huge[at+16+4:], 0xFFFF)
		f.Add(huge)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		r, err := policy.Decode(b)
		if err != nil {
			if errors.Is(err, policy.ErrMalformed) == errors.Is(err, policy.ErrUnknownVersion) {
				t.Errorf("Decode() = %v, which must be malformed or of a later version", err)
			}
			return
		}
		if !bytes.Equal(policy.Encode(r), b) {
			t.Errorf("a second form of a record decodes: %x", b)
		}
	})
}
