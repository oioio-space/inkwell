//go:build fm1c2a1spec

package app

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"runtime"
	"strings"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// The two requests that publish a found blob (docs/protocol/spec.md §4.10.3, FO-6): StoreBlob reads, stores and
// answers; ClaimStoredBlob claims the path under the node id the webview chose, or refuses.

// ranked is a node id no rank 1 gives: what the webview sends for a file whose rank 1 is a moved node's.
const ranked = "20444e2c51c3620388126dd5f9d9de6d"

// fm1c2a1Bubble runs body on a device of its own, in a synctest bubble.
func fm1c2a1Bubble(t *testing.T, body func(t *testing.T, a *filesPeer)) {
	t.Helper()
	synctest.Test(t, func(t *testing.T) {
		body(t, newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{}))
	})
}

// store runs request 1 for rel and returns the content it answers.
func (p *filesPeer) store(t *testing.T, rel string) pblob.Content {
	t.Helper()
	h, size, err := p.files.StoreBlob(rel)
	if err != nil {
		t.Fatalf("StoreBlob(%q) = %v", rel, err)
	}
	return pblob.Content{Hash: h, Size: size}
}

func TestFM1c2a1StoreClaimsNothing(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		content := data(4000, 1)
		a.writeFile(t, "img/a.png", content)
		c := a.store(t, "img/a.png")
		if c.Hash != blob.HashOf(content) || c.Size != int64(len(content)) {
			t.Errorf("StoreBlob = %+v, want the file's hash and %d bytes", c, len(content))
		}
		if claims := a.proj.PendingClaims(); len(claims) != 0 {
			t.Errorf("StoreBlob claimed the path: %+v", claims)
		}
		if !a.files.referenced(c.Hash) {
			t.Error("the stored blob is not servable for its hour")
		}
	})
}

func TestFM1c2a1ClaimTakesTheIDGiven(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		a.writeFile(t, "a.png", data(4000, 1))
		c := a.store(t, "a.png")
		want := pblob.ClaimIdentity(ranked, c)
		for range 2 { // the second is a resumption (FO-7): the same identity is no refusal
			if err := a.files.ClaimStoredBlob("a.png", ranked, c); err != nil {
				t.Fatalf("ClaimStoredBlob = %v", err)
			}
			if got := a.pendingDoc("a.png"); got != want {
				t.Fatalf("the pending claim is %q, want %q: the id the webview chose", got, want)
			}
		}
		other := "ff" + ranked[2:]
		if err := a.files.ClaimStoredBlob("a.png", other, c); !errors.Is(err, project.ErrClaimInFlight) {
			t.Errorf("a claim under another id = %v, want ErrClaimInFlight", err)
		}
	})
}

func TestFM1c2a1ChangedBetweenTheRequests(t *testing.T) {
	for _, after := range [][]byte{data(4000, 2), data(10, 2)} { // the same size, then another
		t.Run(fmt.Sprintf("%d bytes", len(after)), func(t *testing.T) {
			fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
				a.writeFile(t, "a.png", data(4000, 1))
				c := a.store(t, "a.png")
				a.writeFile(t, "a.png", after)
				if err := a.files.ClaimStoredBlob("a.png", ranked, c); !errors.Is(err, project.ErrExternalEdit) {
					t.Fatalf("a claim of a changed file = %v, want ErrExternalEdit (« changed »)", err)
				}
				if doc := a.pendingDoc("a.png"); doc != "" {
					t.Errorf("a refused claim is pending: %q", doc)
				}
			})
		})
	}
}

// With no memory of request 1 (a restart: FO-7), the claim reads the file again and compares its BLAKE3 hash.
func TestFM1c2a1ClaimAfterARestart(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		content := data(4000, 1)
		a.writeFile(t, "a.png", content)
		a.writeFile(t, "b.png", content)
		a.writeFile(t, "c.png", data(4000, 3))
		c := a.store(t, "a.png") // the store holds the bytes; nothing is remembered of b.png nor c.png
		if err := a.files.ClaimStoredBlob("b.png", ranked, c); err != nil {
			t.Errorf("a claim of a file that holds the bytes = %v", err)
		}
		if err := a.files.ClaimStoredBlob("c.png", ranked, c); !errors.Is(err, project.ErrExternalEdit) {
			t.Errorf("a claim of a file that holds other bytes = %v, want ErrExternalEdit", err)
		}
		lost := pblob.Content{Hash: blob.HashOf(data(4000, 3)), Size: 4000}
		if err := a.files.ClaimStoredBlob("c.png", ranked, lost); !errors.Is(err, blob.ErrNotFound) {
			t.Errorf("a claim of bytes the store lacks = %v, want blob.ErrNotFound (request 1 again)", err)
		}
		if doc := a.pendingDoc("c.png"); doc != "" {
			t.Errorf("a refused claim is pending: %q", doc)
		}
	})
}

func TestFM1c2a1RefusalsOfTheRequests(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		secret := data(3000, 7)
		a.writeFile(t, "secret.png", secret)
		if err := a.files.SetOptOut("secret.png", false); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.StoreBlob("secret.png"); !errors.Is(err, project.ErrOptedOut) {
			t.Errorf("StoreBlob of an opted-out file = %v, want ErrOptedOut", err)
		}
		if a.files.blobs.Has(blob.HashOf(secret)) {
			t.Error("the store holds an opted-out file's bytes")
		}
		if _, _, err := a.files.StoreBlob("gone.png"); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("StoreBlob of an absent file = %v, want fs.ErrNotExist", err)
		}
		a.writeFile(t, "a.png", data(4000, 1))
		c := a.store(t, "a.png")
		for _, bad := range []string{"", "../../etc/passwd", strings.ToUpper(ranked), ranked[2:]} {
			if err := a.files.ClaimStoredBlob("a.png", bad, c); err == nil {
				t.Errorf("a claim under the id %q succeeded", bad)
			}
		}
		if err := a.files.ClaimStoredBlob("a.png", ranked, c); err != nil {
			t.Fatal(err)
		}
		if err := a.files.SettleClaim("a.png", pblob.ClaimIdentity(ranked, c), project.SettleAttested); err != nil {
			t.Fatal(err)
		}
		if err := a.files.ClaimStoredBlob("a.png", ranked, c); !errors.Is(err, project.ErrOwned) {
			t.Errorf("a claim of a path Go owns = %v, want ErrOwned", err)
		}
	})
}

// FO-10: a claim whose id another writer's node took ends « taken », marked or not: Go stops owning the path, keeps no
// « retired » record, touches no file, and the same bytes are claimed again under the next rank's id.
func TestFM1c2a1TakenClaimLeavesTheFile(t *testing.T) {
	const next = "ffffffffffffffffffffffffffffffff"
	for _, marked := range []bool{false, true} {
		t.Run(fmt.Sprintf("marked %v", marked), func(t *testing.T) {
			fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
				content := data(4000, 1)
				a.writeFile(t, "a.png", content)
				c := a.store(t, "a.png")
				id := pblob.ClaimIdentity(ranked, c)
				if err := a.files.ClaimStoredBlob("a.png", ranked, c); err != nil {
					t.Fatal(err)
				}
				if marked {
					if err := a.files.MarkNodeWritten("a.png", id); err != nil {
						t.Fatal(err)
					}
				}
				if err := a.files.SettleClaim("a.png", id, project.SettleTaken); err != nil {
					t.Fatalf("SettleClaim(taken) = %v", err)
				}
				if doc := a.pendingDoc("a.png"); doc != "" {
					t.Errorf("the claim is still pending: %q", doc)
				}
				if got, err := a.proj.ReadImage("a.png"); err != nil || !bytes.Equal(got, content) {
					t.Errorf("the file holds %d bytes, %v; want hers, untouched", len(got), err)
				}
				if c := a.store(t, "a.png"); a.files.ClaimStoredBlob("a.png", next, c) != nil {
					t.Error("the same bytes are refused at the next rank: the path is still owned, or retired")
				}
			})
		})
	}
}

// FO-10, for a text: the same, and the document's record goes with the claim.
func TestFM1c2a1TakenTextIsClaimedAgain(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		text := []byte("x\n")
		a.writeFile(t, "notes.md", text)
		claim := func(doc string) error {
			return a.files.ClaimText("notes.md", sha256.Sum256(text), []byte(`{"heads":["a"],"fingerprint":1}`), doc, true)
		}
		if err := claim("rank2"); err != nil {
			t.Fatal(err)
		}
		if err := a.files.SettleClaim("notes.md", "rank2", project.SettleTaken); err != nil {
			t.Fatalf("SettleClaim(taken) = %v", err)
		}
		if err := claim("rank3"); err != nil {
			t.Errorf("a claim of the same text at the next rank = %v, want none refused", err)
		}
		if got := a.pendingDoc("notes.md"); got != "rank3" {
			t.Errorf("the pending claim is %q, want rank3", got)
		}
	})
}

// FO-7: a pending text claim tells by its own sync point, set again as it is, whether the file still holds the claimed
// bytes: what the webview asks before it computes any rank.
func TestFM1c2a1ClaimTellsAChangedFile(t *testing.T) {
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		text := []byte("x\n")
		a.writeFile(t, "notes.md", text)
		point := []byte(`{"heads":["a"],"fingerprint":1}`)
		if err := a.files.ClaimText("notes.md", sha256.Sum256(text), point, "rank2", true); err != nil {
			t.Fatal(err)
		}
		got, err := a.proj.SyncPoint("notes.md")
		if err != nil || !bytes.Equal(got, point) {
			t.Fatalf("SyncPoint of the claim = %q, %v; want %q", got, err, point)
		}
		if err := a.proj.SetSyncPoint("notes.md", got); err != nil {
			t.Errorf("SetSyncPoint of the claimed bytes = %v, want none refused", err)
		}
		a.writeFile(t, "notes.md", []byte("other\n"))
		if err := a.proj.SetSyncPoint("notes.md", got); !errors.Is(err, project.ErrExternalEdit) {
			t.Errorf("SetSyncPoint of a changed file = %v, want ErrExternalEdit", err)
		}
		if doc := a.pendingDoc("notes.md"); doc != "rank2" {
			t.Errorf("the pending claim is %q, want rank2: a question ends nothing", doc)
		}
	})
}

// FO-10, BN-3: « Garder le mien » names a node that is there: its claim is never « taken », and stays as it was.
func TestFM1c2a1ReplacementIsNeverTaken(t *testing.T) {
	c := newEditedCopy(t, FilesOptions{Project: trust.ProjectID{7}}, herPicture)
	c.restart(t)
	h, size, err := c.files.ReplaceBlob("pic.png", ranked)
	if err != nil {
		t.Fatal(err)
	}
	id := pblob.ClaimIdentity(ranked, pblob.Content{Hash: h, Size: size})
	if err := c.files.SettleClaim("pic.png", id, project.SettleTaken); !errors.Is(err, project.ErrNoClaim) {
		t.Errorf("SettleClaim(taken) of a replacement = %v, want ErrNoClaim", err)
	}
	if got := c.pendingDoc("pic.png"); got != id {
		t.Errorf("the pending claim is %q, want %q", got, id)
	}
}

// FO-6: with a trusted stat the second request reads nothing. The kernel counts what the process reads
// (/proc/self/io, rchar), so nothing of the implementation is assumed: storing 32 MiB reads them, claiming does not.
func TestFM1c2a1TrustedStatReadsNothing(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("the bytes a process reads are counted by /proc/self/io, on Linux only")
	}
	const size = 32 << 20
	fm1c2a1Bubble(t, func(t *testing.T, a *filesPeer) {
		a.writeFile(t, "big.png", make([]byte, size))
		start := bytesRead(t)
		c := a.store(t, "big.png")
		stored := bytesRead(t)
		if stored-start < size {
			t.Fatalf("StoreBlob read %d bytes of a file of %d: the counter does not see the reads", stored-start, size)
		}
		if err := a.files.ClaimStoredBlob("big.png", ranked, c); err != nil {
			t.Fatal(err)
		}
		if n := bytesRead(t) - stored; n > size/4 {
			t.Errorf("the claim read %d bytes, want none of the file: its stat is the one of the first reading", n)
		}
	})
}

// bytesRead is what the process has read so far, whatever the source (rchar of /proc/self/io).
func bytesRead(t *testing.T) int64 {
	t.Helper()
	raw, err := os.ReadFile("/proc/self/io")
	if err != nil {
		t.Fatal(err)
	}
	var n int64
	if _, err := fmt.Sscanf(string(raw), "rchar: %d", &n); err != nil {
		t.Fatalf("/proc/self/io: %q: %v", raw, err)
	}
	return n
}
