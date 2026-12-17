package project

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"testing"
)

// claimOrderCase is a case of testdata/claimorder.json (block FM1b-4f2): a setup and the refusal expected.
type claimOrderCase struct {
	Name  string `json:"name"`
	Path  string `json:"path"`
	Want  string `json:"want"`
	State struct {
		Rule, Record, Free, ClaimOther, File, SumMatches, RetiredSame bool
	} `json:"state"`
}

// claimRefusal names the refusal of a claim as the vectors do.
func claimRefusal(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, ErrOptedOut):
		return "optedOut"
	case errors.Is(err, ErrOwned):
		return "owned"
	case errors.Is(err, ErrClaimInFlight):
		return "inFlight"
	case errors.Is(err, fs.ErrNotExist):
		return "absent"
	case errors.Is(err, ErrExternalEdit):
		return "external"
	case errors.Is(err, ErrRetired):
		return "retired"
	}
	return "unexpected: " + err.Error()
}

// TestClaimOrderVectors: ClaimText refuses in the order the vector file states, the file the webview's fake disk
// reads too (FM1b4f2-V1), so the fake cannot drift from Go (FD-4, FD-6, block FM1b-4f2).
func TestClaimOrderVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/claimorder.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Cases []claimOrderCase `json:"cases"`
	}
	if err := json.Unmarshal(raw, &vectors); err != nil {
		t.Fatal(err)
	}
	if len(vectors.Cases) == 0 {
		t.Fatal("no vector case")
	}
	const body = "a\n"
	for _, c := range vectors.Cases {
		t.Run(c.Name, func(t *testing.T) {
			s := c.State
			base := newBase(t)
			p := create(t, base, "p")
			writeUser(t, base, c.Path, body)
			if s.RetiredSame {
				if err := claimFile(p, c.Path, body, "retired", true); err != nil {
					t.Fatal(err)
				}
				if err := p.SettleClaim(c.Path, "retired", SettleRetired); err != nil {
					t.Fatal(err)
				}
			}
			if s.Record {
				if err := claimFile(p, c.Path, body, "other", true); err != nil {
					t.Fatal(err)
				}
				if !s.ClaimOther {
					if err := p.SettleClaim(c.Path, "other", SettleAttested); err != nil {
						t.Fatal(err)
					}
				}
			}
			if s.Rule {
				if err := p.SetOptOut(dirOf(c.Path), true); err != nil {
					t.Fatal(err)
				}
			}
			if !s.File {
				if err := base.Remove("p/" + c.Path); err != nil {
					t.Fatal(err)
				}
			}
			read := body
			if !s.SumMatches {
				read = "read before an edit\n"
			}
			if got := claimRefusal(claimFile(p, c.Path, read, "mine", s.Free)); got != c.Want {
				t.Errorf("claim = %s, want %s", got, c.Want)
			}
		})
	}
}
