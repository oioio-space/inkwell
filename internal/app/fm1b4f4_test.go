package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// staleRoot is a root Go recorded before FM1b-4f4: "automerge:" and base58 characters, but its checksum is wrong, so
// the webview's parser always refused it (D3).
const staleRoot = "automerge:2akvofn6bxdksK3uVG6qU6m9fyEP"

// Spec §9.2.4 DU-4, D3: validRootURL gives the protocol module's verdict on every strict docurl.json vector, so Go
// and the webview (rootOf) accept the same roots.
func TestValidRootURLMatchesProtocol(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "protocol", "vectors", "docurl.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []struct {
			ID      string `json:"id"`
			Verdict string `json:"verdict"`
			Context struct {
				Mode string `json:"mode"`
				URL  string `json:"url"`
			} `json:"context"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	strict := 0
	for _, v := range file.Vectors {
		if v.Context.Mode != "strict" {
			continue
		}
		strict++
		if got := validRootURL(v.Context.URL); got != (v.Verdict == "accept") {
			t.Errorf("%s: validRootURL(%.60q) = %v, want verdict %s", v.ID, v.Context.URL, got, v.Verdict)
		}
	}
	if strict == 0 {
		t.Fatal("docurl.json has no strict vector")
	}
	if validRootURL(staleRoot) {
		t.Errorf("validRootURL(%q) = true for a bad checksum", staleRoot)
	}
}

// Spec §9.2.4 DU-3: a Welcome whose genesis root_url is not a document URL names no root; the record holds none and
// the inviter's announcement binds.
func TestJoinRefusesAWelcomeRootWithABadChecksum(t *testing.T) {
	c := newJoinCase(t, "Roman", staleRoot)
	if c.h.record.Root != "" {
		t.Errorf("the held join records the root %q of a Welcome with a bad checksum; want none", c.h.record.Root)
	}
	good := newJoinCase(t, "Roman", joinedRoot)
	if good.h.record.Root != joinedRoot {
		t.Errorf("the held join records %q for a DU-1 Welcome root; want %q", good.h.record.Root, joinedRoot)
	}
}

// Spec §9.2.4 DU-3, D3: a record written with a root Go accepted before FM1b-4f4 reads as none, so PendingJoin says
// the page waits for the inviter's announcement and CompleteJoin takes the inviter's DU-1 root.
func TestJoinRecordRootOutsideDU1ReadsAsNone(t *testing.T) {
	c := newCompleteCase(t, "")
	rec, ok := c.proj.PendingJoin()
	if !ok {
		t.Fatal("setup: no join record")
	}
	rec.Root = staleRoot
	if err := c.proj.SetPendingJoin(rec); err != nil {
		t.Fatal(err)
	}
	host := string(c.joined.Host)
	if got := c.rt.Session.PendingJoin(); !got.Waiting || got.Root != "" || got.Inviter != host {
		t.Fatalf("PendingJoin with a stale recorded root = %+v; want waiting, no root, the inviter", got)
	}
	c.store(t, joinedRoot, "snapshot")
	if err := c.rt.Session.CompleteJoin(joinedRoot, host); err != nil || c.proj.Meta().RootURL != joinedRoot {
		t.Errorf("CompleteJoin of the inviter's DU-1 root = %v, root %q; want it recorded", err, c.proj.Meta().RootURL)
	}
}
