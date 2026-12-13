package project

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
)

// FD-6: « Ne pas synchroniser » is Go's, per device: a rule survives a restart, and lifting it
// survives one too.
func TestOptOutPersists(t *testing.T) {
	base := newBase(t)
	p, err := Create(base, "p", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("Private/secret.txt", false); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("drafts", true); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("gone.md", false); err != nil {
		t.Fatal(err)
	}
	if err := p.LiftOptOut("gone.md", false); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	p, err = Open(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	for rel, want := range map[string]bool{
		"Private/secret.txt": true, "private/SECRET.txt": true, "drafts/a/b.md": true,
		"gone.md": false, "private/other.txt": false, "draftsX/a.md": false,
	} {
		if got := p.OptedOut(rel); got != want {
			t.Errorf("OptedOut(%q) after a restart = %t, want %t", rel, got, want)
		}
	}
}

// IG-5: a file already shared cannot be opted out; a folder rule over shared files keeps them
// syncing, and what is not shared yet is covered.
func TestOptOutRefusesSharedFile(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("shared/a.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("shared/a.md", false); !errors.Is(err, ErrShared) {
		t.Errorf("SetOptOut of an owned file = %v, want ErrShared", err)
	}
	if p.OptedOut("shared/a.md") {
		t.Error("a refused opt-out left a rule behind")
	}
	if err := p.SetOptOut("shared", true); err != nil {
		t.Errorf("SetOptOut of a folder holding a shared file: %v", err)
	}
	if err := p.SetOptOut("../x", false); !errors.Is(err, ErrInvalidName) {
		t.Errorf("SetOptOut of a hostile path = %v, want ErrInvalidName", err)
	}
	if err := p.SetOptOut(".hidden/x", false); err == nil {
		t.Error("SetOptOut of a path the list never shows was accepted")
	}
}

// FD-6 « Matching »: a path meets a rule after separators become / and both sides are folded
// (CollisionKey), which go-git's case-sensitive matcher does not do alone.
func TestExcludedFolds(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	for _, r := range []struct {
		path   string
		folder bool
	}{{"Private/Straße.txt", false}, {"Café", true}} {
		if err := p.SetOptOut(r.path, r.folder); err != nil {
			t.Fatal(err)
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for path, want := range map[string]bool{
		"Private/Straße.txt":    true,
		"private/STRASSE.txt":   true, // full case folding
		`Private\Straße.txt`:    true, // a native separator
		"PRIVATE/straße.TXT":    true,
		"Café/menu.md":         true, // the decomposed spelling macOS writes
		"CAFÉ/a/b/c.md":         true,
		"Cafés/menu.md":         false,
		"private/Straße.txt.md": false,
		"x/private/Straße.txt":  false, // anchored
	} {
		if got := p.excluded(path); got != want {
			t.Errorf("excluded(%q) = %t, want %t", path, got, want)
		}
	}
}

// IG-4: the built-in exclusions need no rule.
func TestExcludedBuiltins(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	p.mu.Lock()
	defer p.mu.Unlock()
	for path, want := range map[string]bool{
		".DS_Store": true, "sub/.ds_store": true, "THUMBS.DB": true, "a/desktop.ini": true, "notes.md~": true,
		"a/b.swp": true, ".git/config": true, ".jj/x": true, "notes.md": false, "swp": false, "a.swpx": false,
	} {
		if got := p.excluded(path); got != want {
			t.Errorf("excluded(%q) = %t, want %t", path, got, want)
		}
	}
}

// optout.json is the vector file of the rule store: rules to set, then what each path does.
func TestOptOutVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/optout.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cases []struct {
			Name  string `json:"name"`
			Rules []struct {
				Path   string `json:"path"`
				Folder bool   `json:"folder"`
			} `json:"rules"`
			Lines []string        `json:"lines"`
			Paths map[string]bool `json:"paths"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("no vectors")
	}
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			base := newBase(t)
			p := create(t, base, "p")
			for _, r := range c.Rules {
				if err := p.SetOptOut(r.Path, r.Folder); err != nil {
					t.Fatalf("SetOptOut(%q, %t): %v", r.Path, r.Folder, err)
				}
			}
			if len(c.Lines) > 0 {
				if got := p.OptOutLines(); !equalStrings(got, c.Lines) {
					t.Errorf("stored lines = %q, want %q", got, c.Lines)
				}
			}
			p.mu.Lock()
			defer p.mu.Unlock()
			for path, want := range c.Paths {
				if got := p.excluded(path); got != want {
					t.Errorf("excluded(%q) = %t, want %t", path, got, want)
				}
			}
		})
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
