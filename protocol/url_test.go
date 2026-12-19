// SPDX-License-Identifier: MPL-2.0

package protocol_test

import (
	"crypto/sha256"
	"encoding/json"
	"math/big"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

type docURLVector struct {
	ID      string `json:"id"`
	Decoder string `json:"decoder"`
	Verdict string `json:"verdict"`
	Context struct {
		Mode string `json:"mode"`
		URL  string `json:"url"`
	} `json:"context"`
	Expect struct {
		DocumentID string `json:"document_id"`
	} `json:"expect"`
}

func docURLVectors(t testing.TB) []docURLVector {
	t.Helper()
	data, err := vectors.FS.ReadFile("docurl.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []docURLVector `json:"vectors"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("docurl.json has no vector")
	}
	return file.Vectors
}

// Spec §9.2.4 DU-1, DU-2: every docurl.json vector through the parser its mode names; an accepted URL names the
// vector's documentId. A strict-accepted URL is also a node URL (DU-2 extends DU-1).
func TestDocumentURLVectors(t *testing.T) {
	for _, v := range docURLVectors(t) {
		t.Run(v.ID, func(t *testing.T) {
			if v.Decoder != "document_url" {
				t.Fatalf("decoder %q", v.Decoder)
			}
			parse := map[string]func(string) (string, bool){"strict": protocol.ParseDocumentURL, "node": protocol.ParseNodeURL}[v.Context.Mode]
			if parse == nil {
				t.Fatalf("mode %q", v.Context.Mode)
			}
			id, ok := parse(v.Context.URL)
			if ok != (v.Verdict == "accept") {
				t.Fatalf("%s(%.60q) ok = %v, want verdict %s", v.Context.Mode, v.Context.URL, ok, v.Verdict)
			}
			if !ok {
				if id != "" {
					t.Fatalf("refused url returned id %q", id)
				}
				return
			}
			if id != v.Expect.DocumentID {
				t.Fatalf("id = %q, want %q", id, v.Expect.DocumentID)
			}
			if v.Context.Mode == "strict" {
				if nid, nok := protocol.ParseNodeURL(v.Context.URL); !nok || nid != id {
					t.Fatalf("ParseNodeURL of a document url = %q, %v", nid, nok)
				}
			}
		})
	}
}

const alphabet = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"

// encode58 is an independent base58 encoder (math/big), so the fuzzer checks the parser against another reading.
func encode58(b []byte) string {
	x := new(big.Int).SetBytes(b)
	var out []byte
	mod, base := new(big.Int), big.NewInt(58)
	for x.Sign() > 0 {
		x.DivMod(x, base, mod)
		out = append(out, alphabet[mod.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, '1')
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return string(out)
}

// decode58 is the inverse of encode58, or false outside the alphabet.
func decode58(s string) ([]byte, bool) {
	x := new(big.Int)
	for i := range len(s) {
		d := strings.IndexByte(alphabet, s[i])
		if d < 0 {
			return nil, false
		}
		x.Mul(x, big.NewInt(58)).Add(x, big.NewInt(int64(d)))
	}
	zeros := len(s) - len(strings.TrimLeft(s, "1"))
	return append(make([]byte, zeros), x.Bytes()...), true
}

// checksummed reports whether s decodes to size bytes and their double-SHA-256 checksum, and re-encodes to s.
func checksummed(s string, size int) bool {
	b, ok := decode58(s)
	if !ok || len(b) != size+4 || encode58(b) != s {
		return false
	}
	first := sha256.Sum256(b[:size])
	second := sha256.Sum256(first[:])
	return string(second[:4]) == string(b[size:])
}

// FuzzDocumentURL: never panics; an accepted URL is ASCII, within its bound, and its id and every head decode, with
// math/big, to 16 (32) bytes with a good checksum and re-encode to themselves (DU-1, DU-2).
func FuzzDocumentURL(f *testing.F) {
	for _, v := range docURLVectors(f) {
		f.Add(v.Context.URL)
	}
	for _, s := range []string{"automerge:2akvofn6bxdksK3uVG6qU6m9fyEP", "automerge:abc", "automerge:3QJmnh", "", "#", "automerge:#|"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		if id, ok := protocol.ParseDocumentURL(s); ok {
			if len(s) < protocol.MinDocumentURLBytes || len(s) > protocol.MaxDocumentURLBytes || s != "automerge:"+id {
				t.Fatalf("accepted %q out of DU-1's shape", s)
			}
			if !checksummed(id, protocol.DocumentIDPayloadBytes) {
				t.Fatalf("accepted %q whose id is not a 16-byte base58check", s)
			}
		} else if id != "" {
			t.Fatalf("refused %q with id %q", s, id)
		}
		id, ok := protocol.ParseNodeURL(s)
		if !ok {
			return
		}
		if len(s) > protocol.MaxNodeURLBytes {
			t.Fatalf("accepted node url of %d bytes", len(s))
		}
		doc, heads, hasHeads := strings.Cut(s, "#")
		if did, dok := protocol.ParseDocumentURL(doc); !dok || did != id {
			t.Fatalf("node url %q: document part not DU-1", s)
		}
		if !hasHeads || heads == "" {
			return
		}
		for h := range strings.SplitSeq(heads, "|") {
			if !checksummed(h, 32) {
				t.Fatalf("node url %q: head %q is not a 32-byte base58check", s, h)
			}
		}
	})
}
