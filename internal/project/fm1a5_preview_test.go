package project

import (
	"slices"
	"testing"
)

// FM1A5-3: the dry run says which folder is ruled and which files would stop being excluded, and changes nothing.
func TestFM1A5LiftPreview(t *testing.T) {
	for _, c := range liftCases(t) {
		t.Run(c.Name, func(t *testing.T) {
			p := liftProject(t, c)
			lines := p.OptOutLines()
			got, err := p.LiftPreview(c.Path, c.Folder)
			if err != nil {
				t.Fatalf("LiftPreview(%q, %t): %v", c.Path, c.Folder, err)
			}
			freed := slices.Sorted(slices.Values(got.Freed))
			if got.Folder != c.Want.Folder || !slices.Equal(freed, c.Want.Freed) {
				t.Errorf("LiftPreview = %+v, want folder %q, freed %q", got, c.Want.Folder, c.Want.Freed)
			}
			if after := p.OptOutLines(); !slices.Equal(after, lines) {
				t.Errorf("the dry run changed the rules: %q, were %q", after, lines)
			}
		})
	}
}

// FM1A5-2, FM1A5-4: the listing names the outermost ruled folder of every file under one, owned ones too, and marks
// the files her own rules alone keep private. The folder is spelled as the path spells it, here in NFD under a rule
// in NFC, so its length is not the rule's.
func TestFM1A5ListingRules(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("Prive/sub/graine.md")}); err != nil {
		t.Fatal(err)
	}
	// Owned and on disk: the listing shows a shared text file once its projection is written.
	if err := p.WriteProjection("Prive/sub/graine.md", []byte("g\n")); err != nil {
		t.Fatal(err)
	}
	const nfd = "e\u0301te\u0301" // « été », decomposed
	for _, rel := range []string{nfd + "/n.md", "Prive/sub/secret.md", "Prive/Thumbs.db", "own.md", "Thumbs.db"} {
		writeUser(t, base, rel, "x\n")
	}
	for _, r := range []struct {
		path   string
		folder bool
	}{{"prive", true}, {"prive/sub", true}, {"own.md", false}, {"\u00e9t\u00e9", true}} {
		if err := p.SetOptOut(r.path, r.folder); err != nil {
			t.Fatal(err)
		}
	}
	files, err := p.List()
	if err != nil {
		t.Fatal(err)
	}
	type mark struct {
		folder   string
		liftable bool
	}
	got := map[string]mark{}
	for _, f := range files {
		got[f.Path] = mark{f.RuleFolder, f.Liftable}
	}
	for rel, want := range map[string]mark{
		"Prive/sub/graine.md": {"Prive", false},
		"Prive/sub/secret.md": {"Prive", true},
		"Prive/Thumbs.db":     {"Prive", false},
		nfd + "/n.md":         {nfd, true},
		"own.md":              {"", true},
		"Thumbs.db":           {"", false},
		MainFile:              {"", false},
	} {
		if got[rel] != want {
			t.Errorf("%s: rule marks = %+v, want %+v", rel, got[rel], want)
		}
	}
}
