package project

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"slices"
	"testing"
)

// liftCase is one of the `lift` vectors of testdata/optout.json (FM1a5), also read by the webview's fake disk.
type liftCase struct {
	Name  string `json:"name"`
	Rules []struct {
		Path   string `json:"path"`
		Folder bool   `json:"folder"`
	} `json:"rules"`
	Tree   []string `json:"tree"`
	Path   string   `json:"path"`
	Folder bool     `json:"folder"`
	Want   struct {
		Folder string   `json:"folder"`
		Freed  []string `json:"freed"`
		Left   []string `json:"left"`
	} `json:"want"`
}

func liftCases(t *testing.T) []liftCase {
	t.Helper()
	raw, err := os.ReadFile("testdata/optout.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Lift []liftCase `json:"lift"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Lift) == 0 {
		t.Fatal("no lift vectors")
	}
	return v.Lift
}

// liftProject is a project holding the files and the rules of c.
func liftProject(t *testing.T, c liftCase) *Project {
	t.Helper()
	base := newBase(t)
	p := create(t, base, "p")
	for _, rel := range c.Tree {
		writeUser(t, base, rel, "x\n")
	}
	for _, r := range c.Rules {
		if err := p.SetOptOut(r.Path, r.Folder); err != nil {
			t.Fatalf("SetOptOut(%q, %t): %v", r.Path, r.Folder, err)
		}
	}
	return p
}

// FM1A5-1: « Resynchroniser » lifts every rule of this device that covers the path, and no other.
func TestFM1A5LiftVectors(t *testing.T) {
	for _, c := range liftCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			p := liftProject(t, c)
			var before []string
			for _, rel := range c.Tree {
				if p.OptedOut(rel) {
					before = append(before, rel)
				}
			}
			if err := p.LiftOptOut(c.Path, c.Folder); err != nil {
				t.Fatalf("LiftOptOut(%q, %t): %v", c.Path, c.Folder, err)
			}
			if got := p.OptOutLines(); !slices.Equal(got, c.Want.Left) {
				t.Errorf("lines left = %q, want %q", got, c.Want.Left)
			}
			freed := slices.DeleteFunc(before, p.OptedOut)
			slices.Sort(freed)
			if !slices.Equal(freed, c.Want.Freed) {
				t.Errorf("freed = %q, want %q", freed, c.Want.Freed)
			}
		})
	}
}

// FM1A5-6: a store that fails stops the lift with its error; the rules not removed still apply. The record of the
// outer rule, removed last, is the one that fails: the inner rule is gone, the outer one still holds.
func TestFM1A5LiftStoreFailure(t *testing.T) {
	p := create(t, newBase(t), "p")
	for _, folder := range []string{"priv", "priv/sub"} {
		if err := p.SetOptOut(folder, true); err != nil {
			t.Fatal(err)
		}
	}
	breakRecord(t, p, "/priv/")
	if err := p.LiftOptOut("priv/sub/n.md", false); err == nil {
		t.Error("LiftOptOut over a failing store = nil, want its error")
	}
	if got, want := p.OptOutLines(), []string{"/priv/"}; !slices.Equal(got, want) {
		t.Errorf("lines after the failure = %q, want %q", got, want)
	}
	if !p.OptedOut("priv/sub/n.md") {
		t.Error("the file is shared although the outer rule could not be removed")
	}
}

// breakRecord puts a folder that is not empty in place of the record of the rule line, so that removing it fails.
func breakRecord(t *testing.T, p *Project, line string) {
	t.Helper()
	fsys := p.optoutRoot.FS()
	var record string
	err := fs.WalkDir(fsys, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(fsys, name)
		if bytes.Contains(data, []byte(`"`+line+`"`)) {
			record = name
		}
		return err
	})
	if err != nil || record == "" {
		t.Fatalf("record of %q: %q, %v", line, record, err)
	}
	if err := p.optoutRoot.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := p.optoutRoot.MkdirAll(record+"/full", 0o700); err != nil {
		t.Fatal(err)
	}
}
