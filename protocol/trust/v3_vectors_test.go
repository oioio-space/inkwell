// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/oioio-space/inkwell/protocol/internal/testutil"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

type hybridCase struct {
	ID      string         `json:"id"`
	Decoder string         `json:"decoder"`
	Input   string         `json:"input_hex"`
	Inputs  []string       `json:"inputs_hex"`
	Verdict string         `json:"verdict"`
	Context map[string]any `json:"context"`
	Expect  map[string]any `json:"expect"`
}

// casesOf returns the cases of file whose decoder is decoder.
func casesOf(t testing.TB, file, decoder string) []hybridCase {
	t.Helper()
	data, err := vectors.FS.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Vectors []hybridCase `json:"vectors"`
	}
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	var out []hybridCase
	for _, v := range f.Vectors {
		if v.Decoder == decoder {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s has no %s case", file, decoder)
	}
	return out
}

func ctxString(c hybridCase, k string) string {
	s, _ := c.Context[k].(string)
	return s
}

// verdictOf maps an error to the verdict of the corpus: accept, ignore (an unassigned sigalg, §3.5) or reject.
func verdictOf(err error) string {
	switch {
	case err == nil:
		return "accept"
	case errors.Is(err, ErrUnknownSigalg):
		return "ignore"
	default:
		return "reject"
	}
}

// Spec §4.11.1-§4.11.2: every trust_op_v3+verify case of hybrid.json gives its verdict, and an accepted op its hash,
// ProjectID, size and Lamport.
func TestOpV3Vectors(t *testing.T) {
	for _, c := range casesOf(t, "hybrid.json", "trust_op_v3+verify") {
		t.Run(c.ID, func(t *testing.T) {
			in := testutil.Unhex(t, c.Input)
			project := ProjectID(testutil.Unhex(t, ctxString(c, "project_hex")))
			o, err := Decode(in)
			if err == nil {
				err = VerifyV3(o, project, testutil.Unhex(t, ctxString(c, "author_key_hex")))
			}
			if got := verdictOf(err); got != c.Verdict {
				t.Fatalf("verdict %s (%v), want %s", got, err, c.Verdict)
			}
			if err != nil {
				return
			}
			got := map[string]string{
				"hash_hex": o.Hash().String(), "project_id_hex": o.Hash().String(),
				"size": fmt.Sprint(len(in)), "lamport": fmt.Sprint(o.Lamport),
			}
			for k, want := range c.Expect {
				if got[k] != fmt.Sprint(want) {
					t.Errorf("expect.%s = %v, computed %s", k, want, got[k])
				}
			}
		})
	}
}

// Spec §4.11.3: every trust_list case of hybrid.json, its ops applied in order to a hybrid list: which are stored,
// and liée(liste stockée, K) for each device named.
func TestListV3Vectors(t *testing.T) {
	// hybrid_seal.json (FM1b-4j4) holds the sealed list, apart for its size.
	for _, c := range append(casesOf(t, "hybrid.json", "trust_list"), casesOf(t, "hybrid_seal.json", "trust_list")...) {
		t.Run(c.ID, func(t *testing.T) {
			l := NewV3(ProjectID(testutil.Unhex(t, ctxString(c, "project_hex"))))
			var exp struct {
				Ops []struct {
					Hash   string `json:"hash_hex"`
					Stored bool   `json:"stored"`
				} `json:"ops"`
				Keys []struct {
					Public string `json:"public_hex"`
					Key    string `json:"key_sha256"`
				} `json:"keys"`
			}
			raw, _ := json.Marshal(c.Expect)
			if err := json.Unmarshal(raw, &exp); err != nil || len(exp.Ops) != len(c.Inputs) {
				t.Fatalf("expectations: %v, %d ops for %d inputs", err, len(exp.Ops), len(c.Inputs))
			}
			for i, in := range c.Inputs {
				stored := false
				if o, err := Decode(testutil.Unhex(t, in)); err == nil {
					_ = l.Apply(o) // a refusal is the verdict under test
					stored = l.Has(o.Hash())
				}
				if stored != exp.Ops[i].Stored {
					t.Errorf("op %d: stored %v, want %v", i, stored, exp.Ops[i].Stored)
				}
			}
			for _, k := range exp.Keys {
				got := "none"
				if b := l.BoundKey(testutil.Unhex(t, k.Public)); b != nil {
					h := sha256.Sum256(b)
					got = hex.EncodeToString(h[:])
				}
				if got != k.Key {
					t.Errorf("BoundKey(%s…) = %s, want %s", k.Public[:8], got, k.Key)
				}
			}
		})
	}
}

// listFromHex stores the v3 ops of the hexadecimal inputs, in order, in a hybrid list of project; each must be stored.
func listFromHex(t *testing.T, project ProjectID, inputs []string) *List {
	t.Helper()
	l := NewV3(project)
	for i, in := range inputs {
		o, err := Decode(testutil.Unhex(t, in))
		if err != nil {
			t.Fatalf("list op %d: %v", i, err)
		}
		if err := l.Apply(o); err != nil {
			t.Fatalf("list op %d: %v", i, err)
		}
	}
	return l
}

// Spec §4.12: every attestation_v2+verify case of attest_v2.json, judged against its list.
func TestAttestationV2Verify(t *testing.T) {
	for _, c := range casesOf(t, "attest_v2.json", "attestation_v2+verify") {
		t.Run(c.ID, func(t *testing.T) {
			project := ProjectID(testutil.Unhex(t, ctxString(c, "project_hex")))
			var inputs []string
			for _, x := range c.Context["list_hex"].([]any) {
				inputs = append(inputs, x.(string))
			}
			l := listFromHex(t, project, inputs)
			a, err := DecodeAttestation(testutil.Unhex(t, c.Input))
			if err == nil {
				err = l.Verify(a)
			}
			if got := verdictOf(err); got != c.Verdict {
				t.Fatalf("verdict %s (%v), want %s", got, err, c.Verdict)
			}
		})
	}
}
