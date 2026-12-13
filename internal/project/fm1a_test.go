package project

import (
	"crypto/sha256"
	"errors"
	"io/fs"
	"os"
	"sync"
	"testing"
)

// writeUser writes a file of the person's, next to the project's own.
func writeUser(t testing.TB, base *os.Root, rel, body string) {
	t.Helper()
	if err := base.MkdirAll(dirOf("p/"+rel), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := base.WriteFile("p/"+rel, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func dirOf(rel string) string {
	for i := len(rel) - 1; i >= 0; i-- {
		if rel[i] == '/' {
			return rel[:i]
		}
	}
	return "."
}

// claim runs ClaimText for the text body, as the webview reads it.
func claimFile(p *Project, rel, body, doc string, free bool) error {
	return p.ClaimText(rel, sha256.Sum256([]byte(body)), genesisPoint, doc, free)
}

func owns(p *Project, rel string) bool {
	_, err := p.SyncPoint(rel)
	return !errors.Is(err, ErrNotOwned)
}

func pending(p *Project) map[string]PendingClaim {
	out := map[string]PendingClaim{}
	for _, c := range p.PendingClaims() {
		out[c.Path] = c
	}
	return out
}

// FD-4: under p.mu, the free claim refuses a path Go owns, even while a projection writes it
// (a projected file read before its record must not be published again under a second genesis).
func TestClaimTextFreeRefusesOwned(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "n.md", "hers\n")
	if _, err := p.ApplyTree([]TreeEntry{text("proj.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("proj.md", []byte("theirs\n")); err != nil {
		t.Fatal(err)
	}
	if err := claimFile(p, "proj.md", "theirs\n", "d1", true); !errors.Is(err, ErrOwned) {
		t.Fatalf("free claim of a projected file = %v, want ErrOwned", err)
	}
	if err := claimFile(p, "main.typ", "x", "d1", true); !errors.Is(err, ErrOwned) {
		t.Fatalf("free claim of main.typ = %v, want ErrOwned", err)
	}
	if got := pending(p); len(got) != 0 {
		t.Errorf("a refused claim is pending: %v", got)
	}

	// The same path projected and claimed at once: every claim is refused, the writes all land.
	var wg sync.WaitGroup
	refused := make(chan error, 64)
	for i := range 32 {
		wg.Go(func() {
			refused <- claimFile(p, "proj.md", "theirs\n", "d1", true)
		})
		wg.Go(func() {
			_ = p.WriteProjectionAt("proj.md", []byte("theirs\n"), []byte(`["h`+string(rune('a'+i%26))+`"]`))
		})
	}
	wg.Wait()
	close(refused)
	for err := range refused {
		if !errors.Is(err, ErrOwned) {
			t.Errorf("concurrent free claim of an owned file = %v, want ErrOwned", err)
		}
	}
	// Her own file is claimed once, and only once.
	if err := claimFile(p, "n.md", "hers\n", "dn", true); err != nil {
		t.Fatalf("free claim of her file: %v", err)
	}
	if err := claimFile(p, "n.md", "hers\n", "dn", true); !errors.Is(err, ErrOwned) {
		t.Errorf("second free claim = %v, want ErrOwned", err)
	}
}

// FD-4, FD-6: the opt-out is checked under p.mu by every claim, a discovery's and a first edit's.
func TestClaimTextRefusesOptedOut(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "secret.md", "s\n")
	writeUser(t, base, "private/a.md", "a\n")
	writeUser(t, base, ".DS_Store", "x")
	if err := p.SetOptOut("secret.md", false); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("private", true); err != nil {
		t.Fatal(err)
	}
	for _, free := range []bool{true, false} {
		for rel, body := range map[string]string{"secret.md": "s\n", "SECRET.md": "s\n", "private/a.md": "a\n"} {
			if err := claimFile(p, rel, body, "d", free); !errors.Is(err, ErrOptedOut) && !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("claim(%q, free=%t) = %v, want ErrOptedOut", rel, free, err)
			}
		}
	}
	if err := claimFile(p, "secret.md", "s\n", "d", true); !errors.Is(err, ErrOptedOut) {
		t.Errorf("free claim of an opted-out file = %v, want ErrOptedOut", err)
	}
	if owns(p, "secret.md") || owns(p, "private/a.md") || len(pending(p)) != 0 {
		t.Error("an opted-out file was claimed")
	}
	// Lifting the rule lets the same claim through.
	if err := p.LiftOptOut("secret.md", false); err != nil {
		t.Fatal(err)
	}
	if err := claimFile(p, "secret.md", "s\n", "d", true); err != nil {
		t.Errorf("claim after the rule is lifted: %v", err)
	}
}

// FD-4: a claim of a missing file refuses, and a claim that goes through is pending with its
// document, never settled by anything but SettleClaim.
func TestClaimTextPending(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := claimFile(p, "absent.md", "", "d", true); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("free claim of an absent file = %v, want ErrNotExist", err)
	}
	writeUser(t, base, "a.md", "a\n")
	if err := p.ClaimText("a.md", sha256.Sum256([]byte("a\n")), genesisPoint, "", true); err == nil {
		t.Error("a claim without a document identity was accepted")
	}
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	got := pending(p)["a.md"]
	if got.Doc != "doc-a" || got.NodeWritten {
		t.Errorf("pending = %+v, want the claim of doc-a, node not written", got)
	}
	if err := p.MarkNodeWritten("a.md", "other"); !errors.Is(err, ErrNoClaim) {
		t.Errorf("MarkNodeWritten with another document = %v, want ErrNoClaim", err)
	}
	if err := p.MarkNodeWritten("a.md", "doc-a"); err != nil {
		t.Fatal(err)
	}
	if !pending(p)["a.md"].NodeWritten {
		t.Error("the claim is not marked written")
	}
	if err := p.SettleClaim("a.md", "other", SettleAttested); !errors.Is(err, ErrNoClaim) {
		t.Errorf("SettleClaim with another document = %v, want ErrNoClaim", err)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleAttested); err != nil {
		t.Fatal(err)
	}
	if len(pending(p)) != 0 || !owns(p, "a.md") {
		t.Errorf("after settling: pending %v, owned %t; want none, true", pending(p), owns(p, "a.md"))
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleAttested); !errors.Is(err, ErrNoClaim) {
		t.Errorf("settling twice = %v, want ErrNoClaim", err)
	}
}

// FD-4 (review round 1, item 4): claimedDoc is a field of its own. A projection and an acknowledged
// outside edit between the claim and SettleClaim leave it intact, and so does a restart.
func TestClaimedDocSurvivesProjection(t *testing.T) {
	base := newBase(t)
	p, err := Create(base, "p", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjectionAt("a.md", []byte("a\nb\n"), []byte(`["p1"]`)); err != nil {
		t.Fatal(err)
	}
	if err := base.WriteFile("p/a.md", []byte("a\nb\nc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.AcknowledgeAt("a.md", []byte(`["p2"]`)); err != nil {
		t.Fatal(err)
	}
	if err := base.WriteFile("p/a.md", []byte("a\nb\nc\nd\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.Acknowledge("a.md"); err != nil { // forgets the sync point
		t.Fatal(err)
	}
	if got := pending(p)["a.md"]; got.Doc != "doc-a" {
		t.Fatalf("claimedDoc after a projection and acknowledgements = %q, want doc-a", got.Doc)
	}
	if err := p.MarkNodeWritten("a.md", "doc-a"); err != nil {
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
	if got := pending(p)["a.md"]; got.Doc != "doc-a" || !got.NodeWritten {
		t.Fatalf("after a restart: %+v, want doc-a, written", got)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleAttested); err != nil {
		t.Fatal(err)
	}
	if len(pending(p)) != 0 {
		t.Errorf("still pending after settling: %v", pending(p))
	}
}

// FD-4 (review round 2, item 3): a claim that settles with no node, whose node this device never
// wrote, retires the path: the file stays, hers, never deleted.
func TestRetireUnwrittenKeepsFile(t *testing.T) {
	base := newBase(t)
	p, err := Create(base, "p", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	if err := p.MarkNodeWritten("a.md", "doc-a"); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleRetired); err != nil {
		t.Fatal(err)
	}
	if got, err := base.ReadFile("p/a.md"); err != nil || string(got) != "a\n" {
		t.Fatalf("her file after the claim retired = %q, %v; want it kept", got, err)
	}
	if owns(p, "a.md") || len(pending(p)) != 0 {
		t.Errorf("retired path: owned %t, pending %v", owns(p, "a.md"), pending(p))
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p, err = Open(base, "p"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if owns(p, "a.md") {
		t.Error("a retired path is owned again after a restart")
	}
	if err := claimFile(p, "a.md", "a\n", "doc-b", true); !errors.Is(err, ErrRetired) {
		t.Errorf("claim of a retired path after a restart = %v, want ErrRetired", err)
	}

	t.Run("released, this device wrote the node, file unchanged: deleted like a removal", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		writeUser(t, base, "b.md", "b\n")
		if err := claimFile(p, "b.md", "b\n", "doc-b", true); err != nil {
			t.Fatal(err)
		}
		if err := p.MarkNodeWritten("b.md", "doc-b"); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("b.md", "doc-b", SettleReleased); err != nil {
			t.Fatal(err)
		}
		if _, err := base.Stat("p/b.md"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("an unchanged released file is still there: %v", err)
		}
		if owns(p, "b.md") {
			t.Error("a released path is still owned")
		}
	})
	t.Run("released, file changed since: it stays, unowned, a new file", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		writeUser(t, base, "b.md", "b\n")
		if err := claimFile(p, "b.md", "b\n", "doc-b", true); err != nil {
			t.Fatal(err)
		}
		if err := p.MarkNodeWritten("b.md", "doc-b"); err != nil {
			t.Fatal(err)
		}
		if err := base.WriteFile("p/b.md", []byte("b2\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := p.SettleClaim("b.md", "doc-b", SettleReleased); err != nil {
			t.Fatal(err)
		}
		if got, _ := base.ReadFile("p/b.md"); string(got) != "b2\n" {
			t.Errorf("a file she changed = %q, want it kept", got)
		}
		if err := claimFile(p, "b.md", "b2\n", "doc-c", true); err != nil {
			t.Errorf("the changed file is a new file, claimable: %v", err)
		}
	})
}

// FD-4 « retiré, pas libéré »: releasing a claim whose node was never marked written would delete a
// file whose text lives nowhere else; Go retires it instead, so the file stays and is not claimed again.
func TestSettleReleasedUnwrittenRetires(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "b.md", "b\n")
	if err := claimFile(p, "b.md", "b\n", "doc-b", true); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("b.md", "doc-b", SettleReleased); err != nil {
		t.Fatal(err)
	}
	if got, err := base.ReadFile("p/b.md"); err != nil || string(got) != "b\n" {
		t.Errorf("an unwritten claim released: file = %q, %v; want it kept", got, err)
	}
	if owns(p, "b.md") {
		t.Error("the path is still owned")
	}
	if err := claimFile(p, "b.md", "b\n", "doc-c", true); !errors.Is(err, ErrRetired) {
		t.Errorf("claim of the retired path = %v, want ErrRetired", err)
	}
}

// H1: a rename in the tree onto a path the opt-out covers moves nothing and the node is refused.
func TestMoveRenamedRefusesExcluded(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("a.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("a.md", []byte("a\n")); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("private.md", false); err != nil {
		t.Fatal(err)
	}
	mv := text("a.md")
	mv.Path = "private.md"
	res, err := p.ApplyTree([]TreeEntry{mv})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rejected) != 1 || res.Rejected[0].Path != "private.md" || res.Rejected[0].Reason != RejectExcluded {
		t.Errorf("rejected = %v, want private.md as RejectExcluded", res.Rejected)
	}
	if _, err := base.Stat("p/private.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the file was moved onto the covered path: %v", err)
	}
	if got, err := base.ReadFile("p/a.md"); err != nil || string(got) != "a\n" {
		t.Errorf("the source = %q, %v; want it unmoved", got, err)
	}
	if owns(p, "private.md") {
		t.Error("the covered path became owned")
	}
}

// L1: when Go records ownership of a retired path again, the retirement ends; a later removal then
// deletes the record, so a restart does not find a path Go no longer owns.
func TestRetiredEndsWhenOwned(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleRetired); err != nil {
		t.Fatal(err)
	}
	if err := base.Remove("p/a.md"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree([]TreeEntry{text("a.md")}); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree(nil); err != nil {
		t.Fatal(err)
	}
	if owns(p, "a.md") {
		t.Fatal("the removed file is still owned")
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := Open(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	if owns(q, "a.md") {
		t.Error("after a restart, a path Go removed is owned again (a stale retired mark kept its record)")
	}
}

// FD-4: a retired path whose bytes are unchanged is never claimed again, by a discovery or a
// first edit; different bytes make it a new file.
func TestRetiredNotReclaimed(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleRetired); err != nil {
		t.Fatal(err)
	}
	for _, free := range []bool{true, false} {
		if err := claimFile(p, "a.md", "a\n", "doc-b", free); !errors.Is(err, ErrRetired) {
			t.Errorf("claim of a retired path (free=%t) = %v, want ErrRetired", free, err)
		}
	}
	if owns(p, "a.md") || len(pending(p)) != 0 {
		t.Error("a refused claim left a record")
	}
	// Same text in another line ending is other bytes: the hash is the file's bytes.
	if err := base.WriteFile("p/a.md", []byte("a\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := claimFile(p, "a.md", "a\n", "doc-c", true); err != nil {
		t.Errorf("claim after the bytes changed = %v, want a new file", err)
	}
}

// FD-7: « Prendre la leur » on a claimed file waits until its claim settles.
func TestSwapWaitsForClaim(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	// Her document is the tree's node at a.md; the swap moves it to a.aside.md.
	if _, err := p.ApplyTree([]TreeEntry{{Path: "a.md", Type: NodeText, URL: "automerge:hers"}}); err != nil {
		t.Fatal(err)
	}
	swapped := []TreeEntry{{Path: "a (2).md", Type: NodeText, URL: "automerge:hers"}}
	if _, err := p.ApplyTree(swapped); err != nil {
		t.Fatal(err)
	}
	if _, err := base.Stat("p/a (2).md"); err == nil {
		t.Fatal("the swap moved a file whose claim is in flight")
	}
	if got, _ := base.ReadFile("p/a.md"); string(got) != "a\n" {
		t.Fatalf("a.md = %q, want it untouched", got)
	}
	// Back to the old arrangement, as the webview does when Go kept the file where it was.
	if _, err := p.ApplyTree([]TreeEntry{{Path: "a.md", Type: NodeText, URL: "automerge:hers"}}); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.md", "doc-a", SettleAttested); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree(swapped); err != nil {
		t.Fatal(err)
	}
	if _, err := base.Stat("p/a (2).md"); err != nil {
		t.Errorf("the swap did not move the file once the claim settled: %v", err)
	}
	if _, err := base.Stat("p/a.md"); err == nil {
		t.Error("a.md is still where the swap left it")
	}
}

// FD-7: « Prendre la leur » on a file never adopted opts the aside name out in the same operation;
// the rule on the original path moves with the file.
func TestSetAsideOptsOut(t *testing.T) {
	base := newBase(t)
	p, err := Create(base, "p", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "notes.md", "mine\n")
	if err := p.SetOptOut("notes.md", false); err != nil {
		t.Fatal(err)
	}
	outcome, name, err := p.SetAside("notes.md", "moi", sha256.Sum256([]byte("mine\n")))
	if err != nil || outcome != AsideMoved {
		t.Fatalf("SetAside = %v, %q, %v; want moved", outcome, name, err)
	}
	p.mu.Lock()
	aside, orig := p.excluded(name), p.excluded("notes.md")
	p.mu.Unlock()
	if !aside {
		t.Errorf("the aside name %q is not opted out", name)
	}
	if orig {
		t.Error("the rule on the original path still covers it, where the winning node is projected")
	}
	if err := claimFile(p, name, "mine\n", "d", true); !errors.Is(err, ErrOptedOut) {
		t.Errorf("claim of the aside file = %v, want ErrOptedOut", err)
	}
	// It is stored: a restart keeps the aside file private.
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p, err = Open(base, "p"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if !p.OptedOut(name) {
		t.Error("the aside rule did not survive a restart")
	}

	t.Run("a folder rule stays and covers the aside name too", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		writeUser(t, base, "f/n.md", "n\n")
		if err := p.SetOptOut("f", true); err != nil {
			t.Fatal(err)
		}
		_, name, err := p.SetAside("f/n.md", "moi", sha256.Sum256([]byte("n\n")))
		if err != nil {
			t.Fatal(err)
		}
		if !p.OptedOut(name) || !p.OptedOut("f/n.md") {
			t.Errorf("folder rule: aside %t, original %t; want both covered", p.OptedOut(name), p.OptedOut("f/n.md"))
		}
	})
}

// FD-6 « Projection » (review round 1, item 3): the tree never materializes a node at a covered
// path, whether or not her file is there at that moment; a path owned before the rule keeps syncing.
func TestApplyTreeAvoidsOptOut(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if _, err := p.ApplyTree([]TreeEntry{text("shared/kept.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("Private.md", false); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("shared", true); err != nil {
		t.Fatal(err)
	}
	res, err := p.ApplyTree([]TreeEntry{
		text("private.md"), text("private (2).md"), text("shared/kept.md"), text("shared/new.md"), dir("shared"),
	})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]RejectReason{}
	for _, r := range res.Rejected {
		got[r.Path] = r.Reason
		if !errors.Is(r.Err, ErrExcluded) {
			t.Errorf("%q refused with %v, want ErrExcluded", r.Path, r.Err)
		}
	}
	if len(got) != 2 || got["private.md"] != RejectExcluded || got["shared/new.md"] != RejectExcluded {
		t.Fatalf("rejected = %v, want private.md and shared/new.md as RejectExcluded", got)
	}
	if owns(p, "private.md") || owns(p, "shared/new.md") {
		t.Error("a covered path became owned")
	}
	if !owns(p, "private (2).md") || !owns(p, "shared/kept.md") {
		t.Error("the suffixed name or the file shared before the rule was not projected")
	}
	if err := p.WriteProjection("private (2).md", []byte("theirs\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := base.Stat("p/private.md"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a file appeared at the covered path: %v", err)
	}
}

// FD-6 « Aucun nom libre » (review round 2, item 2): a folder rule covers the name and each of its
// suffixes, so nothing is written for the node.
func TestApplyTreeNoFreeName(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	if err := p.SetOptOut("private", true); err != nil {
		t.Fatal(err)
	}
	res, err := p.ApplyTree([]TreeEntry{text("private/a.md"), text("private/a (2).md"), text("private/a (3).md")})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Rejected) != 3 {
		t.Fatalf("rejected %v, want all three names of the folder", rejectedPaths(res))
	}
	for _, r := range res.Rejected {
		if r.Reason != RejectExcluded {
			t.Errorf("%q refused for reason %d, want RejectExcluded", r.Path, r.Reason)
		}
	}
	if _, err := base.Stat("p/private"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("a folder or a file was written under the covered folder: %v", err)
	}
	for _, rel := range []string{"private/a.md", "private/a (2).md", "private/a (3).md"} {
		if owns(p, rel) {
			t.Errorf("%q is owned though nothing may be written there", rel)
		}
	}
}

// FD-4: the flush writes the document's text under ED-7's hash check against the bytes it merged;
// a save made meanwhile makes Go refuse, and the webview reads, merges and writes again.
func TestFlushHashCheckRetries(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.md", "one\r\n")
	read, err := p.ReadProjectText("a.md")
	if err != nil {
		t.Fatal(err)
	}
	// She saves in her editor between the read and the write.
	if err := base.WriteFile("p/a.md", []byte("one\r\ntwo\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBack("a.md", sha256.Sum256([]byte(read.Body)), []byte("one\nmine\n")); !errors.Is(err, ErrExternalEdit) {
		t.Fatalf("WriteBack over a save made meanwhile = %v, want ErrExternalEdit", err)
	}
	if got, _ := base.ReadFile("p/a.md"); string(got) != "one\r\ntwo\r\n" {
		t.Fatalf("a refused flush changed her file: %q", got)
	}
	// Read again, merge, write again: her format (CRLF) is kept.
	read, err = p.ReadProjectText("a.md")
	if err != nil {
		t.Fatal(err)
	}
	if err := p.WriteBack("a.md", sha256.Sum256([]byte(read.Body)), []byte("one\ntwo\nmine\n")); err != nil {
		t.Fatal(err)
	}
	if got, _ := base.ReadFile("p/a.md"); string(got) != "one\r\ntwo\r\nmine\r\n" {
		t.Errorf("a.md = %q, want the merged text in her CRLF", got)
	}
	if owns(p, "a.md") {
		t.Error("a flush made her file owned")
	}

	t.Run("an owned file's recorded bytes and hash are refreshed in the same operation", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		if _, err := p.ApplyTree([]TreeEntry{text("o.md")}); err != nil {
			t.Fatal(err)
		}
		if err := p.WriteProjection("o.md", []byte("v1\n")); err != nil {
			t.Fatal(err)
		}
		if err := base.WriteFile("p/o.md", []byte("v1\nout\n"), 0o600); err != nil { // an outside edit, not acknowledged
			t.Fatal(err)
		}
		if err := p.WriteBack("o.md", sha256.Sum256([]byte("v1\nout\n")), []byte("v1\nout\nmerged\n")); err != nil {
			t.Fatal(err)
		}
		if err := p.WriteProjection("o.md", []byte("v1\nout\nmerged\nnext\n")); err != nil {
			t.Errorf("a projection after the flush = %v, want the record refreshed", err)
		}
	})
	t.Run("an absent file is written only when nothing was read", func(t *testing.T) {
		base := newBase(t)
		p := create(t, base, "p")
		if err := p.WriteBack("new.md", sha256.Sum256([]byte("x")), []byte("x")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("WriteBack to an absent file after a read = %v, want ErrNotExist", err)
		}
		if err := p.WriteBack("new.md", [32]byte{}, []byte("x\n")); err != nil {
			t.Errorf("WriteBack to an absent file with nothing read: %v", err)
		}
	})
}

// FD-6: List marks what Go owns and what is opted out, built-ins included, and still lists them.
func TestListMarks(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.md", "a\n")
	writeUser(t, base, "private/b.md", "b\n")
	writeUser(t, base, "Thumbs.db", "t")
	if _, err := p.ApplyTree([]TreeEntry{text("private/kept.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("private/kept.md", []byte("k\n")); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("private", true); err != nil {
		t.Fatal(err)
	}
	if _, err := p.ApplyTree([]TreeEntry{text("proj.md"), text("private/kept.md")}); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection("proj.md", []byte("p\n")); err != nil {
		t.Fatal(err)
	}
	if err := p.WriteProjection(MainFile, []byte("m\n")); err != nil {
		t.Fatal(err)
	}
	files, err := p.List()
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]File{}
	for _, f := range files {
		got[f.Path] = f
	}
	for path, want := range map[string][2]bool{ // owned, opted out
		"main.typ": {true, false}, "proj.md": {true, false}, "a.md": {false, false},
		"private/b.md": {false, true}, "Thumbs.db": {false, true},
		"private/kept.md": {true, false}, // shared before the rule: the rule does not unshare it
	} {
		f, ok := got[path]
		if !ok {
			t.Errorf("%q is not listed", path)
			continue
		}
		if f.Owned != want[0] || f.OptOut != want[1] {
			t.Errorf("%q: owned %t, optout %t; want %t, %t", path, f.Owned, f.OptOut, want[0], want[1])
		}
	}
}

// FD-4 (review, item 4): a claim retired while Go recorded no bytes for it still keeps a retirement
// that survives a restart: the bytes the file has then are the ones it keeps (a record of a retired
// path with no hash is refused on loading, so the retirement would vanish and the file be claimed
// again, a loop the retirement exists to end).
func TestRetireWithoutRecordedBytesSurvivesRestart(t *testing.T) {
	base := newBase(t)
	p, err := Create(base, "p", "automerge:abc")
	if err != nil {
		t.Fatal(err)
	}
	writeUser(t, base, "a.md", "a\n")
	if err := claimFile(p, "a.md", "a\n", "doc-a", true); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.m.Files["a.md"] = "" // Go recorded no bytes for the claimed path
	p.mu.Unlock()
	if err := p.SettleClaim("a.md", "doc-a", SettleRetired); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	if p, err = Open(base, "p"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if err := claimFile(p, "a.md", "a\n", "doc-b", true); !errors.Is(err, ErrRetired) {
		t.Errorf("claim of a path retired without recorded bytes, after a restart = %v, want ErrRetired", err)
	}
	// With no file there are no bytes to keep: nothing is retired, and no record is left behind.
	writeUser(t, base, "b.md", "b\n")
	if err := claimFile(p, "b.md", "b\n", "doc-c", true); err != nil {
		t.Fatal(err)
	}
	p.mu.Lock()
	p.m.Files["b.md"] = ""
	p.mu.Unlock()
	if err := base.Remove("p/b.md"); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("b.md", "doc-c", SettleRetired); err != nil {
		t.Fatal(err)
	}
	if _, kept := p.retired["b.md"]; kept {
		t.Error("a path with no file and no recorded bytes is retired")
	}
}
