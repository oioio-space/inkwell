package project

import (
	"slices"
	"testing"
)

// FM1A5-1, FM1A5-3: a rule made for a file whose name is now a folder covers what is in it, so it is lifted with the
// others and, freeing a whole folder, named as the ruled folder the question is about.
func TestFM1A5LiftFileRuleOverFolder(t *testing.T) {
	for _, c := range []struct {
		name, ruled, path string
		folder            bool
	}{
		{"a file below", "notes", "notes/a.md", false},
		{"the folder itself", "notes", "notes", true},
		{"deeper, in another case", "Haut/Notes", "haut/notes/sub/a.md", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			base := newBase(t)
			p := create(t, base, "p")
			if err := p.SetOptOut(c.ruled, false); err != nil {
				t.Fatal(err)
			}
			freed := c.path
			if c.folder {
				freed += "/a.md"
			}
			writeUser(t, base, freed, "x\n")
			want := c.path[:len(c.ruled)]

			files, err := p.List()
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(files, func(f File) bool { return f.Path == freed })
			if i < 0 || files[i].RuleFolder != want || !files[i].Liftable {
				t.Errorf("List = %+v, want %s liftable under the rule of %q", files, freed, want)
			}
			plan, err := p.LiftPreview(c.path, c.folder)
			if err != nil {
				t.Fatal(err)
			}
			if plan.Folder != want || !slices.Equal(plan.Freed, []string{freed}) {
				t.Errorf("LiftPreview(%q, %t) = %+v, want folder %q, freed %q", c.path, c.folder, plan, want, freed)
			}
			if err := p.LiftOptOut(c.path, c.folder); err != nil {
				t.Fatal(err)
			}
			if lines := p.OptOutLines(); len(lines) != 0 || p.OptedOut(freed) {
				t.Errorf("after the lift: rules %q, %s excluded %t", lines, freed, p.OptedOut(freed))
			}
		})
	}
}
