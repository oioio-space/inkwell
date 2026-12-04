package project

import (
	"encoding/json"
	"os"
	"testing"
)

// ED1 round 3 (B1, B5): the trees of testdata/tree.json fix which paths checkTree refuses; the
// webview's checkTree (frontend/src/store/names.ts) is checked against the same file, so a path Go
// would refuse is never materialized and the tests' fake disk refuses what Go refuses.
func TestCheckTreeVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/tree.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Trees []struct {
			Name    string `json:"name"`
			Entries []struct {
				Path string `json:"path"`
				Type string `json:"type"`
			} `json:"entries"`
			Rejected []string `json:"rejected"`
		} `json:"trees"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Trees {
		var entries []TreeEntry
		for _, e := range c.Entries {
			if e.Type == "dir" {
				entries = append(entries, TreeEntry{Path: e.Path, Type: NodeDir})
			} else {
				entries = append(entries, TreeEntry{Path: e.Path, Type: NodeText, URL: "automerge:" + e.Path})
			}
		}
		_, rejected := checkTree(entries)
		got := make([]string, 0, len(rejected))
		for _, r := range rejected {
			got = append(got, r.Path)
			if r.Reason != RejectName {
				t.Errorf("%s: %q refused for reason %d, want RejectName", c.Name, r.Path, r.Reason)
			}
		}
		if len(got) != len(c.Rejected) {
			t.Errorf("%s: rejected %q, want %q", c.Name, got, c.Rejected)
			continue
		}
		for i := range got {
			if got[i] != c.Rejected[i] {
				t.Errorf("%s: rejected %q, want %q", c.Name, got, c.Rejected)
				break
			}
		}
	}
}
