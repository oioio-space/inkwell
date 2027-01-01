// SPDX-License-Identifier: MPL-2.0

package blob

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol/vectors"
)

// fileLimit is the implementation's file bound (100 MiB, `blob.DefaultMaxFile` of internal/blob): the vectors'
// `over_file_limit` expectation is relative to it.
const fileLimit = 100 << 20

// blobnodeVector is one case of blobnode.json.
type blobnodeVector struct {
	ID      string          `json:"id"`
	Decoder string          `json:"decoder"`
	Context json.RawMessage `json:"context"`
	Verdict string          `json:"verdict"`
	Expect  map[string]any  `json:"expect"`
}

func blobnodeVectors(t testing.TB, decoder string) []blobnodeVector {
	t.Helper()
	data, err := vectors.FS.ReadFile("blobnode.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []blobnodeVector `json:"vectors"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	var out []blobnodeVector
	for _, v := range file.Vectors {
		if v.Decoder == decoder {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		t.Fatalf("no %s vector in blobnode.json", decoder)
	}
	return out
}

// Spec BN-1, BN-4, BN-9 (§4.10.2): every `blob_content` case of blobnode.json, verdict, reason and expectations.
func TestContentVectors(t *testing.T) {
	for _, v := range blobnodeVectors(t, "blob_content") {
		t.Run(v.ID, func(t *testing.T) {
			var in struct {
				Kind    string          `json:"kind"`
				Content json.RawMessage `json:"content"`
			}
			if err := json.Unmarshal(v.Context, &in); err != nil {
				t.Fatal(err)
			}
			var text string
			if in.Kind != "scalar" || json.Unmarshal(in.Content, &text) != nil || len(in.Content) == 0 || in.Content[0] != '"' {
				// A text object, an absent key, null or a number: the webview's type check, BN-4.
				if v.Verdict != "reject" || v.Expect["reason"] != ReasonContentType {
					t.Fatalf("a %s content is expected to be refused as %s, vector says %s %v", in.Kind, ReasonContentType, v.Verdict, v.Expect)
				}
				return
			}
			c, err := ParseContent(text)
			if v.Verdict == "reject" {
				ce, ok := errors.AsType[*ContentError](err)
				if !ok {
					t.Fatalf("ParseContent(%q) = %+v, %v, want a refusal %v", text, c, err, v.Expect["reason"])
				}
				if ce.Reason != v.Expect["reason"] {
					t.Errorf("ParseContent(%q) reason = %s, want %v", text, ce.Reason, v.Expect["reason"])
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseContent(%q): %v", text, err)
			}
			if got := hex.EncodeToString(c.Hash[:]); got != v.Expect["hash_hex"] {
				t.Errorf("hash = %s, want %v", got, v.Expect["hash_hex"])
			}
			if float64(c.Size) != v.Expect["size"] {
				t.Errorf("size = %d, want %v", c.Size, v.Expect["size"])
			}
			if c.String() != text {
				t.Errorf("String() = %q, want %q", c.String(), text)
			}
			over, hasOver := v.Expect["over_file_limit"].(bool)
			if hasOver && over != (c.Size > fileLimit) {
				t.Errorf("over the file limit = %t, want %t", c.Size > fileLimit, over)
			}
			fault, hasFault := v.Expect["fault"]
			if hasFault != c.SizeFault() {
				t.Errorf("SizeFault() = %t, vector expects fault %v", c.SizeFault(), fault)
			}
			if hasFault && v.Expect["reason"] != ReasonForgedSize {
				t.Errorf("a fault must carry reason %s, vector says %v", ReasonForgedSize, v.Expect["reason"])
			}
		})
	}
}

// Spec BN-2 (§4.10.2), FO-1: every `blob_node_id` case of blobnode.json; a case without `rank` is at rank 1.
func TestNodeIDVectors(t *testing.T) {
	for _, v := range blobnodeVectors(t, "blob_node_id") {
		t.Run(v.ID, func(t *testing.T) {
			var in struct {
				ProjectIDHex string `json:"project_id_hex"`
				HashHex      string `json:"hash_hex"`
				Size         int64  `json:"size"`
				Path         string `json:"path"`
				Rank         uint32 `json:"rank"`
			}
			in.Rank = 1
			if err := json.Unmarshal(v.Context, &in); err != nil {
				t.Fatal(err)
			}
			var project [32]byte
			var c Content
			c.Size = in.Size
			switch {
			case len(in.ProjectIDHex) != 64 || hex.DecodedLen(len(in.ProjectIDHex)) != 32:
				expectReason(t, v, "#blob-node-id-project")
				return
			case len(in.HashHex) != 64 || in.HashHex != lower(in.HashHex):
				expectReason(t, v, "#blob-node-id-hash")
				return
			}
			if _, err := hex.Decode(project[:], []byte(in.ProjectIDHex)); err != nil {
				t.Fatal(err)
			}
			if _, err := hex.Decode(c.Hash[:], []byte(in.HashHex)); err != nil {
				t.Fatal(err)
			}
			id, err := NodeIDAt(project, c, in.Path, in.Rank)
			if v.Verdict == "reject" {
				ce, ok := errors.AsType[*ContentError](err)
				if !ok || ce.Reason != v.Expect["reason"] {
					t.Fatalf("NodeIDAt(%+v, %q, %d) = %q, %v, want a refusal %v", c, in.Path, in.Rank, id, err, v.Expect["reason"])
				}
				return
			}
			if err != nil || id != v.Expect["node_id"] {
				t.Errorf("NodeIDAt(%+v, %q, %d) = %q, %v, want %v", c, in.Path, in.Rank, id, err, v.Expect["node_id"])
			}
		})
	}
}

// expectReason checks a vector refused before the identifier is computed (the inputs the decoder reads as text).
func expectReason(t *testing.T, v blobnodeVector, reason string) {
	t.Helper()
	if v.Verdict != "reject" || v.Expect["reason"] != reason {
		t.Fatalf("inputs refused as %s, vector says %s %v", reason, v.Verdict, v.Expect)
	}
}

func lower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}
	return string(b)
}

// Spec BN-1: a Content within range prints and parses back to itself.
func TestContentRoundTrip(t *testing.T) {
	for _, size := range []int64{0, 1, 9, 10, 1 << 20, MaxContentSize} {
		c := Content{Hash: HashOf([]byte("x")), Size: size}
		got, err := ParseContent(c.String())
		if err != nil || got != c {
			t.Errorf("ParseContent(%q) = %+v, %v, want %+v", c.String(), got, err, c)
		}
	}
}

// Spec BN-9: the offline size rule holds for the empty file only.
func TestSizeFault(t *testing.T) {
	empty, other := HashOf(nil), HashOf([]byte("a"))
	for _, tc := range []struct {
		c    Content
		want bool
	}{
		{Content{empty, 0}, false},
		{Content{empty, 1}, true},
		{Content{other, 0}, true},
		{Content{other, 1}, false},
	} {
		if got := tc.c.SizeFault(); got != tc.want {
			t.Errorf("SizeFault(%+v) = %t, want %t", tc.c, got, tc.want)
		}
	}
}

// Spec BN-4 (§4.10.2): ParseContent accepts exactly what String prints; whatever it accepts round trips.
func FuzzParseContent(f *testing.F) {
	for _, v := range blobnodeVectors(f, "blob_content") {
		var in struct {
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(v.Context, &in); err != nil {
			f.Fatal(err)
		}
		var s string
		if json.Unmarshal(in.Content, &s) == nil {
			f.Add(s)
		}
	}
	f.Fuzz(func(t *testing.T, s string) {
		c, err := ParseContent(s) // A panic fails the fuzz test automatically.
		if err != nil {
			if _, ok := errors.AsType[*ContentError](err); !ok {
				t.Fatalf("unexpected error: %v", err)
			}
			return
		}
		if c.String() != s {
			t.Fatalf("ParseContent(%q).String() = %q", s, c.String())
		}
		if c.Size < 0 || c.Size > MaxContentSize {
			t.Fatalf("ParseContent(%q) accepted size %d", s, c.Size)
		}
	})
}

// BN-3: a claim identity is `<32 lower-case hex digits>|<content>`; SplitClaimIdentity gives back what
// ClaimIdentity joined, and refuses every other text.
func TestClaimIdentity(t *testing.T) {
	c := Content{Hash: HashOf([]byte("png")), Size: 3}
	node := hex.EncodeToString(make([]byte, NodeIDSize))
	id := ClaimIdentity(node, c)
	gotNode, gotC, ok := SplitClaimIdentity(id)
	if !ok || gotNode != node || gotC != c {
		t.Fatalf("SplitClaimIdentity(%q) = %q, %+v, %t; want %q, %+v, true", id, gotNode, gotC, ok, node, c)
	}
	for _, bad := range []string{
		"",
		node,
		node + "|",
		"|" + c.String(),
		node[:31] + "|" + c.String(),
		"0" + node + "|" + c.String(),
		"zz" + node[2:] + "|" + c.String(),
		"AA" + node[2:] + "|" + c.String(),
		node + "|" + c.String() + "|" + c.String(),
		node + "|" + "blake3:" + hex.EncodeToString(c.Hash[:]) + ":03",
	} {
		if _, _, ok := SplitClaimIdentity(bad); ok {
			t.Errorf("SplitClaimIdentity(%q) accepted", bad)
		}
	}
}

// BN-2: a node identifier is 2×NodeIDSize lower-case hexadecimal digits, each digit at its bounds, and nothing else.
func TestValidNodeID(t *testing.T) {
	base := strings.Repeat("7", 2*NodeIDSize)
	for _, c := range "09af" {
		if id := string(c) + base[1:]; !ValidNodeID(id) {
			t.Errorf("ValidNodeID(%q) = false, want true", id)
		}
	}
	for _, c := range "/:`gAF" {
		if id := base[1:] + string(c); ValidNodeID(id) {
			t.Errorf("ValidNodeID(%q) = true, want false", id)
		}
	}
	for _, id := range []string{"", base[1:], base + "7"} {
		if ValidNodeID(id) {
			t.Errorf("ValidNodeID of %d digits = true, want false", len(id))
		}
	}
}

// Spec BN-2: a size in 0 to MaxContentSize has an identifier, any other size has none.
func TestNodeIDSizeBounds(t *testing.T) {
	var project [32]byte
	for _, tc := range []struct {
		size int64
		ok   bool
	}{{size: -1}, {size: 0, ok: true}, {size: MaxContentSize, ok: true}, {size: MaxContentSize + 1}} {
		_, err := NodeID(project, Content{Size: tc.size}, "a")
		if tc.ok && err != nil {
			t.Errorf("NodeID(size %d) = %v, want success", tc.size, err)
		}
		if !tc.ok && !errors.Is(err, ErrNodeIDSize) {
			t.Errorf("NodeID(size %d) = %v, want ErrNodeIDSize", tc.size, err)
		}
	}
}
