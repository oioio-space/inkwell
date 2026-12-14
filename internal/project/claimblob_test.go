package project

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// blobClaim returns the hex SHA-256 of data and the identity a claim of the file rel with those bytes has
// (`<node id>|<content>`, BN-2, BN-3), for a project of the all-zero id.
func blobClaim(t testing.TB, rel string, data []byte) (sum, identity string) {
	t.Helper()
	c := blob.Content{Hash: blob.HashOf(data), Size: int64(len(data))}
	id, err := blob.NodeID([32]byte{}, c, rel)
	if err != nil {
		t.Fatal(err)
	}
	return hashOf(data), blob.ClaimIdentity(id, c)
}

// claimBlobFile claims rel, holding data, as the app does after storing it.
func claimBlobFile(t testing.TB, p *Project, rel string, data []byte) error {
	t.Helper()
	sum, id := blobClaim(t, rel, data)
	return p.ClaimBlob(rel, sum, id, nil)
}

// FD-4, BN-3: the free claim of a blob refuses a path Go owns, whether it came by a claim settled or by main.typ.
func TestClaimBlobFreeRefusesOwned(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "png")
	sum, id := blobClaim(t, "a.png", []byte("png"))
	if err := p.ClaimBlob("a.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.png", id, SettleAttested); err != nil {
		t.Fatal(err)
	}
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrOwned) {
		t.Errorf("ClaimBlob of an owned path = %v, want ErrOwned", err)
	}
	if err := p.ClaimBlob("main.typ", sum, id, nil); !errors.Is(err, ErrOwned) {
		t.Errorf("ClaimBlob of main.typ = %v, want ErrOwned", err)
	}
	if got := pending(p); len(got) != 0 {
		t.Errorf("a refused claim is pending: %v", got)
	}
}

// FD-4, FD-6: an opted-out path is never claimed, whatever the case of the name.
func TestClaimBlobRefusesOptedOut(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "secret.png", "s")
	writeUser(t, base, "private/a.png", "a")
	if err := p.SetOptOut("secret.png", false); err != nil {
		t.Fatal(err)
	}
	if err := p.SetOptOut("private", true); err != nil {
		t.Fatal(err)
	}
	for rel, body := range map[string]string{"secret.png": "s", "private/a.png": "a"} {
		sum, id := blobClaim(t, rel, []byte(body))
		if err := p.ClaimBlob(rel, sum, id, nil); !errors.Is(err, ErrOptedOut) {
			t.Errorf("ClaimBlob(%q) = %v, want ErrOptedOut", rel, err)
		}
	}
	if owns(p, "secret.png") || owns(p, "private/a.png") || len(pending(p)) != 0 {
		t.Error("an opted-out file was claimed")
	}
	if err := p.LiftOptOut("secret.png", false); err != nil {
		t.Fatal(err)
	}
	sum, id := blobClaim(t, "secret.png", []byte("s"))
	if err := p.ClaimBlob("secret.png", sum, id, nil); err != nil {
		t.Errorf("ClaimBlob after the rule is lifted: %v", err)
	}
}

// FD-4: a retired path whose bytes are unchanged is not claimed again; other bytes make it a new file.
func TestClaimBlobRefusesRetired(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "one")
	sum, id := blobClaim(t, "a.png", []byte("one"))
	if err := p.ClaimBlob("a.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.SettleClaim("a.png", id, SettleRetired); err != nil {
		t.Fatal(err)
	}
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrRetired) {
		t.Errorf("ClaimBlob of a retired path, bytes unchanged = %v, want ErrRetired", err)
	}
	if owns(p, "a.png") || len(pending(p)) != 0 {
		t.Error("a refused claim left a record")
	}
	writeUser(t, base, "a.png", "two")
	sum2, id2 := blobClaim(t, "a.png", []byte("two"))
	if err := p.ClaimBlob("a.png", sum2, id2, nil); err != nil {
		t.Errorf("ClaimBlob after the bytes changed = %v, want a new file", err)
	}
	if pending(p)["a.png"].Doc != id2 {
		t.Errorf("pending = %+v, want the new identity", pending(p)["a.png"])
	}
}

// FD-4: bytes other than the ones the caller read are not claimed.
func TestClaimBlobRefusesChangedFile(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "now")
	sum, id := blobClaim(t, "a.png", []byte("read"))
	if err := p.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("ClaimBlob of a changed file = %v, want ErrExternalEdit", err)
	}
	if owns(p, "a.png") || p.claimed["a.png"] || len(pending(p)) != 0 {
		t.Error("a refused claim left a record")
	}
}

// FD-4: the stat the caller took when it opened the file decides whether the claim reads it again. A file whose size
// or modification time moved since is hashed under the lock and refused as changed; one that is as it was is not
// read again, so the bytes the caller read are the ones claimed.
func TestClaimBlobStatOfTheRead(t *testing.T) {
	const read = "read"
	later := time.Now().Add(time.Hour)
	for _, tc := range []struct {
		name   string
		change func(t *testing.T, base *os.Root)
		want   error // nil: claimed without a second read
	}{
		{"unchanged", func(*testing.T, *os.Root) {}, nil},
		{"other size", func(t *testing.T, base *os.Root) {
			if err := base.WriteFile("p/a.png", []byte(read+"+"), 0o600); err != nil {
				t.Fatal(err)
			}
		}, ErrExternalEdit},
		{"other time, same size", func(t *testing.T, base *os.Root) {
			if err := base.WriteFile("p/a.png", []byte("READ"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := base.Chtimes("p/a.png", later, later); err != nil {
				t.Fatal(err)
			}
		}, ErrExternalEdit},
	} {
		t.Run(tc.name, func(t *testing.T) {
			base := newBase(t)
			p := create(t, base, "p")
			writeUser(t, base, "a.png", read)
			info, err := base.Stat("p/a.png") // what the caller saw as it opened the file
			if err != nil {
				t.Fatal(err)
			}
			sum, id := blobClaim(t, "a.png", []byte(read))
			info = StatAt(info, info.ModTime().Add(time.Hour)) // the stat was taken far past the racy margin
			tc.change(t, base)
			if err := p.ClaimBlob("a.png", sum, id, info); !errors.Is(err, tc.want) {
				t.Errorf("ClaimBlob after %s = %v, want %v", tc.name, err, tc.want)
			}
			if tc.want != nil && (owns(p, "a.png") || len(pending(p)) != 0) {
				t.Error("a refused claim left a record")
			}
		})
	}
	t.Run("no second read", func(t *testing.T) { // a sum that is not the file's passes when the stat is the same
		base := newBase(t)
		p := create(t, base, "p")
		writeUser(t, base, "a.png", read)
		info, err := base.Stat("p/a.png")
		if err != nil {
			t.Fatal(err)
		}
		sum, id := blobClaim(t, "a.png", []byte("zzzz"))
		info = StatAt(info, info.ModTime().Add(time.Hour)) // the stat was taken far past the racy margin
		if err := p.ClaimBlob("a.png", sum, id, info); err != nil {
			t.Errorf("ClaimBlob with the stat of the read = %v, want a claim with no second read", err)
		}
	})
}

// stubInfo is a stat with no change time (Sys is nil), as on Windows.
type stubInfo struct {
	fs.FileInfo
	mod time.Time
}

func (s stubInfo) ModTime() time.Time { return s.mod }
func (s stubInfo) Sys() any           { return nil }

// FD-4, fail closed: with no change time on the platform, the same stat is never trusted, however old.
func TestReadStatTrustedUnknownChangeTime(t *testing.T) {
	base := newBase(t)
	create(t, base, "p")
	writeUser(t, base, "a.png", "read")
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	stub := stubInfo{FileInfo: info, mod: info.ModTime()}
	if readStatTrusted(stub, stub, info.ModTime().Add(time.Hour)) {
		t.Error("an unknown change time was trusted")
	}
}

// FD-4: a file read within the racy margin is hashed under the lock, so a write in the same tick is caught.
func TestClaimBlobHashesARacyRead(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "read")
	info, err := base.Stat("p/a.png")
	if err != nil {
		t.Fatal(err)
	}
	sum, id := blobClaim(t, "a.png", []byte("zzzz")) // not the file's bytes, the same stat
	p.now = func() time.Time { return info.ModTime().Add(racyMargin - time.Nanosecond) }
	if err := p.ClaimBlob("a.png", sum, id, info); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("ClaimBlob of a read within the racy margin = %v, want ErrExternalEdit (hashed again)", err)
	}
}

// FD-4: an absent file is refused as absent, which the bridge answers NotFound.
func TestClaimBlobRefusesAbsentFile(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	sum, id := blobClaim(t, "gone.png", []byte("x"))
	if err := p.ClaimBlob("gone.png", sum, id, nil); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ClaimBlob of an absent file = %v, want fs.ErrNotExist", err)
	}
	if len(pending(p)) != 0 {
		t.Error("a refused claim is pending")
	}
}

// FD-4, BN-3: the claim is pending with its identity, across a restart, until SettleClaim ends it; the mark and the
// settlement go by the identity.
func TestClaimBlobPendingUntilSettled(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "img/a.png", "png")
	sum, id := blobClaim(t, "img/a.png", []byte("png"))
	if err := p.ClaimBlob("img/a.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if got := pending(p)["img/a.png"]; got.Doc != id || got.NodeWritten {
		t.Fatalf("pending = %+v, want the identity, node not written", got)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := Open(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	if got := pending(q)["img/a.png"]; got.Doc != id || got.NodeWritten {
		t.Fatalf("after a restart, pending = %+v, want the identity", got)
	}
	if err := q.MarkNodeWritten("img/a.png", "other|"+id); !errors.Is(err, ErrNoClaim) {
		t.Errorf("MarkNodeWritten with another identity = %v, want ErrNoClaim", err)
	}
	if err := q.MarkNodeWritten("img/a.png", id); err != nil {
		t.Fatal(err)
	}
	if !pending(q)["img/a.png"].NodeWritten {
		t.Error("the claim is not marked written")
	}
	if err := q.SettleClaim("img/a.png", id, SettleAttested); err != nil {
		t.Fatal(err)
	}
	if len(pending(q)) != 0 || !owns(q, "img/a.png") || !q.claimed["img/a.png"] {
		t.Errorf("after settling: pending %v, owned %t, claimed %t; want none, true, true", pending(q), owns(q, "img/a.png"), q.claimed["img/a.png"])
	}
}

// FD-4: after a crash, the claim of the same identity is accepted again although Go now owns the path; another
// identity is in flight; other bytes under the same identity are refused.
func TestClaimBlobResumesSameIdentity(t *testing.T) {
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "png")
	sum, id := blobClaim(t, "a.png", []byte("png"))
	if err := p.ClaimBlob("a.png", sum, id, nil); err != nil {
		t.Fatal(err)
	}
	if err := p.Close(); err != nil {
		t.Fatal(err)
	}
	q, err := Open(base, "p")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.Close() })
	if err := q.ClaimBlob("a.png", sum, id, nil); err != nil {
		t.Errorf("ClaimBlob of the pending identity after a restart = %v, want a resumption", err)
	}
	if pending(q)["a.png"].Doc != id {
		t.Errorf("pending = %+v, want the same identity", pending(q)["a.png"])
	}
	_, other := blobClaim(t, "a.png", []byte("other"))
	if err := q.ClaimBlob("a.png", sum, other, nil); !errors.Is(err, ErrClaimInFlight) {
		t.Errorf("ClaimBlob of another identity = %v, want ErrClaimInFlight", err)
	}
	writeUser(t, base, "a.png", "changed")
	if err := q.ClaimBlob("a.png", sum, id, nil); !errors.Is(err, ErrExternalEdit) {
		t.Errorf("ClaimBlob of the identity over other bytes = %v, want ErrExternalEdit", err)
	}
	if pending(q)["a.png"].Doc != id {
		t.Errorf("a refusal changed the pending claim: %+v", pending(q)["a.png"])
	}
}

// BN-3: a claimedDoc holding `|` is `<32 hex>|<content>`, nothing else: Go never writes any other, so a record that
// has one is refused, and so is a claim of one.
func TestOwnedRecordBlobClaim(t *testing.T) {
	_, id := blobClaim(t, "a.png", []byte("png"))
	if len(id) > MaxClaimedDoc {
		t.Fatalf("an identity of %d bytes does not fit MaxClaimedDoc %d", len(id), MaxClaimedDoc)
	}
	nodeID, c, _ := blob.SplitClaimIdentity(id)
	content := c.String()
	bad := []string{
		"|" + content,                      // no node id
		nodeID[:31] + "|" + content,        // a node id of 31 digits
		strings.ToUpper(nodeID) + "|" + id, // an upper-case node id, and a second `|`
		strings.ToUpper(nodeID) + "|" + content,
		nodeID + "|" + strings.ToUpper(content),
		nodeID + "|blake3:" + strings.Repeat("0", 64) + ":03",
		nodeID + "|",
		nodeID,
		"abc|def",
	}
	for _, doc := range append([]string{id}, bad...) {
		rec, err := json.Marshal(ownedRec{Path: "a.png", ClaimedDoc: doc})
		if err != nil {
			t.Fatal(err)
		}
		_, got := decodeOwnedRec(rec)
		if want := doc != id && strings.Contains(doc, blobIDSep); (got != nil) != want {
			t.Errorf("decodeOwnedRec(claimedDoc %q) = %v, refused should be %t", doc, got, want)
		}
		if _, text := decodeOwnedRec(rec); text == nil && doc != id && strings.Contains(doc, blobIDSep) {
			t.Errorf("a malformed blob identity %q was kept", doc)
		}
	}
	// A document with no `|` is a text claim's, untouched.
	if _, err := decodeOwnedRec([]byte(`{"path":"a.md","claimedDoc":"3Zp7Tq"}`)); err != nil {
		t.Errorf("a text claim's document refused: %v", err)
	}
	base := newBase(t)
	p := create(t, base, "p")
	writeUser(t, base, "a.png", "png")
	sum, _ := blobClaim(t, "a.png", []byte("png"))
	for _, doc := range bad {
		if err := p.ClaimBlob("a.png", sum, doc, nil); !errors.Is(err, ErrClaimDoc) {
			t.Errorf("ClaimBlob(%q) = %v, want ErrClaimDoc", doc, err)
		}
	}
	if err := claimFile(p, "a.png", "png", "x|"+content, true); !errors.Is(err, ErrClaimDoc) {
		t.Errorf("a text claim whose document holds `|` = %v, want ErrClaimDoc", err)
	}
}
