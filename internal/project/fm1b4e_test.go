package project

import (
	"fmt"
	"testing"
)

// optOutLines are n opt-out rules of the shapes she writes: a file name, an extension, a folder.
func optOutLines(n int) map[string]string {
	lines := make(map[string]string, n)
	for i := range n {
		var l string
		switch i % 3 {
		case 0:
			l = fmt.Sprintf("notes-%d.md", i)
		case 1:
			l = fmt.Sprintf("*.tmp%d", i)
		default:
			l = fmt.Sprintf("drafts-%d/", i)
		}
		lines[foldLine(l)] = l
	}
	return lines
}

// BenchmarkListClassify measures List's work under p.mu (Go 6, Go 7; plan
// docs/plans/2026-12-17-fm1b4e-discovery-cost.md §3): 10 000 listed paths, none owned (each is matched against the
// rules), the built-in rules and 50 of hers.
func BenchmarkListClassify(b *testing.B) {
	p := create(b, newBase(b), "p")
	buildTree(b, p, 10_000)
	var all []listed
	if err := p.listDir(p.root, "", 0, &all); err != nil {
		b.Fatal(err)
	}
	p.mu.Lock()
	p.optout.lines = optOutLines(50)
	p.optout.rebuild()
	p.mu.Unlock()
	b.ReportAllocs()
	for b.Loop() {
		p.mu.Lock()
		out := p.classifyLocked(all)
		p.mu.Unlock()
		if len(out) != 10_000 {
			b.Fatalf("classified %d paths, want 10000", len(out))
		}
	}
}

// BenchmarkOptOutRebuild measures one change of her rules with 200 of them (Go 8): every rule compiled again.
func BenchmarkOptOutRebuild(b *testing.B) {
	s := optOutSet{lines: optOutLines(200)}
	b.ReportAllocs()
	for b.Loop() {
		s.rebuild()
	}
}

// BenchmarkOwnsFolded measures one opt-out's check that Go owns no file of the same folded path (Go 9), with 10 000
// owned paths and no match (the whole set read).
func BenchmarkOwnsFolded(b *testing.B) {
	p := create(b, newBase(b), "p")
	p.mu.Lock()
	for i := range 10_000 {
		p.m.Files[fmt.Sprintf("d%03d/ch%d.typ", i/100, i%100)] = "0"
	}
	p.mu.Unlock()
	b.ReportAllocs()
	for b.Loop() {
		p.mu.Lock()
		owned := p.ownsFolded("elsewhere/Notes.typ")
		p.mu.Unlock()
		if owned {
			b.Fatal("ownsFolded found a file that is not owned")
		}
	}
}
