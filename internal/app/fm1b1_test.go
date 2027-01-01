package app

import (
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"log/slog"
	"path"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
	pblob "github.com/oioio-space/inkwell/protocol/blob"
)

// writeFile puts a file of the person's in the project folder of p.
func (p *filesPeer) writeFile(t *testing.T, rel string, content []byte) {
	t.Helper()
	if err := p.base.MkdirAll(p.proj.Dir()+"/"+path.Dir(rel), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := p.base.WriteFile(p.proj.Dir()+"/"+rel, content, 0o600); err != nil {
		t.Fatal(err)
	}
	p.age(t, rel) // a file older than the racy margin of the retired-stat cache
}

// age sets the modification time of rel an hour back on the test's clock, past the racy margin of the
// retired-stat cache (a file written now keeps a stat that a write in the same tick would not change).
func (p *filesPeer) age(t *testing.T, rel string) {
	t.Helper()
	when := time.Now().Add(-2 * time.Hour)
	if err := p.base.Chtimes(p.proj.Dir()+"/"+rel, when, when); err != nil {
		t.Fatal(err)
	}
}

// pendingDoc returns the identity of the pending claim of rel, "" if none.
func (p *filesPeer) pendingDoc(rel string) string {
	for _, c := range p.proj.PendingClaims() {
		if c.Path == rel {
			return c.Doc
		}
	}
	return ""
}

// BN-3, FD-4, FO-6: PutBlob's claim is the free claim. An accepted one is pending and servable; a refused one is not
// pending, and its bytes, stored before the claim, are served for their hour only (TestReferencedAfterDiscovery).
func TestPutBlobFreeClaim(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		a := newFilesPeer(t, net, "a", FilesOptions{})
		first := data(4000, 1)
		a.writeFile(t, "img/a.png", first)
		h, size, err := a.files.PutBlob("img/a.png")
		if err != nil || size != int64(len(first)) {
			t.Fatalf("PutBlob of a file nobody owns = %x, %d, %v", h, size, err)
		}
		if a.pendingDoc("img/a.png") == "" {
			t.Error("the accepted claim is not pending")
		}
		if !a.files.referenced(blob.Hash(h)) {
			t.Error("an accepted blob is not servable")
		}
		a.settle(t, "img/a.png", h, size)

		// The path is Go's now: other bytes there are refused, and never served.
		second := data(5000, 2)
		a.writeFile(t, "img/a.png", second)
		if _, _, err := a.files.PutBlob("img/a.png"); !errors.Is(err, project.ErrOwned) {
			t.Fatalf("PutBlob of an owned path = %v, want ErrOwned", err)
		}
		if !a.files.referenced(blob.HashOf(second)) {
			t.Error("the bytes stored before the claim are not servable for their hour")
		}
		if a.pendingDoc("img/a.png") != "" {
			t.Error("a refused claim is pending")
		}
	})
}

// FD-6: an opted-out file is refused before it is read: the store never holds its hash.
func TestPutBlobOptedOutNeverStored(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		a := newFilesPeer(t, net, "a", FilesOptions{})
		secret := data(3000, 7)
		a.writeFile(t, "secret.png", secret)
		if err := a.files.SetOptOut("secret.png", false); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("secret.png"); !errors.Is(err, project.ErrOptedOut) {
			t.Fatalf("PutBlob of an opted-out file = %v, want ErrOptedOut", err)
		}
		if a.files.Blobs().Has(blob.HashOf(secret)) {
			t.Error("the store holds the hash of an opted-out file")
		}
		if a.files.referenced(blob.HashOf(secret)) {
			t.Error("an opted-out file is servable")
		}
	})
}

// BN-2, BN-3: the claim's identity is the node id of the project's id, the bytes and the path, then the content.
func TestPutBlobIdentity(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		id := trust.ProjectID{1, 2, 3, 4, 5, 6, 7, 8, 9}
		a := newFilesPeer(t, net, "a", FilesOptions{Project: id})
		content := data(2500, 3)
		a.writeFile(t, "pics/logo.png", content)
		if _, _, err := a.files.PutBlob("pics/logo.png"); err != nil {
			t.Fatal(err)
		}
		c := pblob.Content{Hash: blob.HashOf(content), Size: int64(len(content))}
		node, err := pblob.NodeID(id, c, "pics/logo.png")
		if err != nil {
			t.Fatal(err)
		}
		if got, want := a.pendingDoc("pics/logo.png"), node+"|"+c.String(); got != want {
			t.Errorf("pending identity = %q, want %q", got, want)
		}
	})
}

// storePage plays the webview on the store stream of files.
type storePage struct {
	t    *testing.T
	conn *joinConn
	id   uint32
}

func newStorePage(t *testing.T, f *Files) *storePage {
	t.Helper()
	srv := bridge.NewStoreServer(f, f, f, slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	conn := &joinConn{ctx: ctx, cancel: cancel, in: make(chan []byte, 16), sent: make(chan []byte, 16)}
	var wg sync.WaitGroup
	wg.Go(func() { srv.Serve(conn) })
	t.Cleanup(func() { cancel(); wg.Wait() })
	return &storePage{t: t, conn: conn}
}

// call sends one request and returns its reply.
func (s *storePage) call(op bridge.StoreOp, key []string, data []byte) bridge.StoreResponse {
	s.t.Helper()
	s.id++
	b := binary.BigEndian.AppendUint32(nil, s.id)
	b = append(b, byte(op), byte(len(key)))
	for _, k := range key {
		b = append(append(b, byte(len(k))), k...)
	}
	s.conn.in <- append(b, data...)
	r, err := storeReply(<-s.conn.sent)
	if err != nil || r.ID != s.id {
		s.t.Fatalf("reply to request %d: %+v, %v", s.id, r, err)
	}
	return r
}

// referencedFrame is the data of OpReferenced for hashes.
func referencedFrame(hashes ...[bridge.HashSize]byte) []byte {
	b := binary.BigEndian.AppendUint32([]byte{1}, uint32(len(hashes)))
	for _, h := range hashes {
		b = append(b, h[:]...)
	}
	return b
}

// BN-3: the sequence of a discovery through the store stream, PutBlob, MarkNodeWritten, Referenced listing the
// hash, SettleClaim attested. Once the hour of the first service has passed, the blob is referenced by the index
// alone and the garbage collection keeps it; a blob put but never listed is not referenced.
func TestReferencedAfterDiscovery(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		clock := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
		var mu sync.Mutex
		now := func() time.Time { mu.Lock(); defer mu.Unlock(); return clock }
		advance := func(d time.Duration) { mu.Lock(); clock = clock.Add(d); mu.Unlock() }
		a := newFilesPeer(t, net, "a", FilesOptions{Blob: blob.Options{Now: now}, Project: trust.ProjectID{9}})
		listed, stray := data(6000, 1), data(7000, 2)
		a.writeFile(t, "listed.png", listed)
		a.writeFile(t, "stray.png", stray)
		page := newStorePage(t, a.files)

		put := func(rel string) [bridge.HashSize]byte {
			r := page.call(bridge.OpStoreBlob, []string{rel}, nil)
			if r.Status != bridge.StatusOK || len(r.Payload) != 1+bridge.HashSize+8 {
				t.Fatalf("StoreBlob(%q) = %d %x", rel, r.Status, r.Payload)
			}
			h := [bridge.HashSize]byte(r.Payload[1 : 1+bridge.HashSize])
			size := binary.BigEndian.Uint64(r.Payload[1+bridge.HashSize:])
			id, err := pblob.NodeID(trust.ProjectID{9}, pblob.Content{Hash: h, Size: int64(size)}, rel)
			if err != nil {
				t.Fatal(err)
			}
			node, err := hex.DecodeString(id)
			if err != nil {
				t.Fatal(err)
			}
			claim := binary.BigEndian.AppendUint64(append(node, h[:]...), size)
			if r := page.call(bridge.OpClaimBlob, []string{rel}, claim); r.Status != bridge.StatusOK {
				t.Fatalf("ClaimBlob(%q) = %d %x", rel, r.Status, r.Payload)
			}
			return h
		}
		h, other := put("listed.png"), put("stray.png")
		if h != [bridge.HashSize]byte(blob.HashOf(listed)) {
			t.Fatalf("StoreBlob hash = %x", h)
		}
		doc := a.pendingDoc("listed.png")
		if r := page.call(bridge.OpMarkNodeWritten, []string{"listed.png"}, []byte(doc)); r.Status != bridge.StatusOK {
			t.Fatalf("MarkNodeWritten = %d %x", r.Status, r.Payload)
		}
		if r := page.call(bridge.OpReferenced, nil, referencedFrame(h)); r.Status != bridge.StatusOK {
			t.Fatalf("Referenced = %d %x", r.Status, r.Payload)
		}
		if r := page.call(bridge.OpSettleClaim, []string{"listed.png"}, append([]byte{byte(project.SettleAttested)}, doc...)); r.Status != bridge.StatusOK {
			t.Fatalf("SettleClaim = %d %x", r.Status, r.Payload)
		}
		if !a.files.referenced(blob.Hash(h)) || !a.files.referenced(blob.Hash(other)) {
			t.Fatal("a fresh blob is not servable")
		}

		advance(recentFor + time.Minute)
		if !a.files.referenced(blob.Hash(h)) {
			t.Error("the blob G names is not referenced once the first hour has passed")
		}
		if a.files.referenced(blob.Hash(other)) {
			t.Error("a blob put but never in Referenced is referenced after the first hour")
		}
		advance(31 * 24 * time.Hour)
		a.files.poke()
		synctest.Wait()
		if !a.files.Blobs().Has(blob.Hash(h)) {
			t.Error("the garbage collection removed a referenced blob")
		}
	})
}

// BN-3: a claim settled with no node (retired) no longer serves the bytes it made servable; one attested does.
func TestSettleWithoutNodeUnreferences(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		a := newFilesPeer(t, net, "a", FilesOptions{Project: trust.ProjectID{4}})
		for rel, outcome := range map[string]project.SettleOutcome{
			"retired.png": project.SettleRetired, "released.png": project.SettleReleased, "attested.png": project.SettleAttested,
		} {
			content := data(1000+len(rel), 5)
			a.writeFile(t, rel, content)
			h, _, err := a.files.PutBlob(rel)
			if err != nil {
				t.Fatal(err)
			}
			if !a.files.referenced(blob.Hash(h)) {
				t.Fatalf("%s: not servable after PutBlob", rel)
			}
			if err := a.files.SettleClaim(rel, a.pendingDoc(rel), outcome); err != nil {
				t.Fatal(err)
			}
			if got, want := a.files.referenced(blob.Hash(h)), outcome == project.SettleAttested; got != want {
				t.Errorf("%s settled %d: referenced = %t, want %t", rel, outcome, got, want)
			}
		}
	})
}

// retirePut puts rel in a state Go retired: it is claimed by PutBlob, then settled retired, and a second
// PutBlob verifies that the bytes are still the kept ones. It returns the hash of the bytes.
func (p *filesPeer) retirePut(t *testing.T, rel string, content []byte) blob.Hash {
	t.Helper()
	p.writeFile(t, rel, content)
	h, _, err := p.files.PutBlob(rel)
	if err != nil {
		t.Fatal(err)
	}
	if err := p.files.SettleClaim(rel, p.pendingDoc(rel), project.SettleRetired); err != nil {
		t.Fatal(err)
	}
	if _, _, err := p.files.PutBlob(rel); !errors.Is(err, project.ErrRetired) {
		t.Fatalf("PutBlob of a retired path = %v, want ErrRetired", err)
	}
	return blob.Hash(h)
}

// FD-1 condition 9: a retired file, unchanged since Go verified it, is refused again without being read: the
// blob store sees no Put (here: the bytes dropped from the store are not stored again).
func TestPutBlobRetiredUnchangedIsNotRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Project: trust.ProjectID{4}})
		h := a.retirePut(t, "x.png", data(5000, 7))
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatalf("PutBlob of an unchanged retired file = %v, want ErrRetired", err)
		}
		if a.files.Blobs().Has(h) {
			t.Error("the unchanged retired file was read and stored again")
		}
	})
}

// Racy timestamp: a retired file modified within the margin of the check is not trusted, so the next PutBlob reads it
// once more; then, the check being past the margin, the stat is cached and the third is not read.
func TestPutBlobRetiredRacyStatIsReadAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Project: trust.ProjectID{4}})
		a.writeFile(t, "x.png", data(5000, 11))
		recent := time.Now().Add(-time.Second) // not strictly older than the check minus the margin
		if err := a.base.Chtimes(a.proj.Dir()+"/x.png", recent, recent); err != nil {
			t.Fatal(err)
		}
		h, _, err := a.files.PutBlob("x.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.files.SettleClaim("x.png", a.pendingDoc("x.png"), project.SettleRetired); err != nil {
			t.Fatal(err)
		}
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatalf("PutBlob of a retired file = %v, want ErrRetired", err)
		}
		if !a.files.Blobs().Has(h) {
			t.Fatal("a stat younger than the margin was trusted: the file was not read")
		}
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		time.Sleep(10 * time.Second) // the same stat is now older than the margin
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatalf("second PutBlob = %v, want ErrRetired", err)
		}
		if !a.files.Blobs().Has(h) {
			t.Fatal("the stat was cached before a read past the margin")
		}
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatalf("third PutBlob = %v, want ErrRetired", err)
		}
		if a.files.Blobs().Has(h) {
			t.Error("the verified stat, past the margin, was not trusted")
		}
	})
}

// Restored modification time: other bytes of the same size with the old modification time put back (cp -p,
// touch -r) keep size and mtime but move the change time, so the file is hashed again and is a new file.
func TestPutBlobRetiredRestoredModTimeIsHashed(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Project: trust.ProjectID{4}})
		h := a.retirePut(t, "x.png", data(5000, 12))
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) { // caches the verified stat
			t.Fatalf("PutBlob of a retired file = %v, want ErrRetired", err)
		}
		info, err := a.base.Stat(a.proj.Dir() + "/x.png")
		if err != nil {
			t.Fatal(err)
		}
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		a.writeFile(t, "x.png", data(5000, 13)) // same size, other bytes
		if err := a.base.Chtimes(a.proj.Dir()+"/x.png", info.ModTime(), info.ModTime()); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("x.png"); err != nil {
			t.Errorf("PutBlob of other bytes of the same size and time = %v, want a new file", err)
		}
	})
}

// A retired path whose modification time or bytes changed is hashed again: the same bytes are refused after a read, other
// bytes are a new file.
func TestPutBlobRetiredChangedIsHashedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Project: trust.ProjectID{4}})
		content := data(5000, 8)
		h := a.retirePut(t, "x.png", content)
		if err := a.files.Blobs().Remove(h); err != nil {
			t.Fatal(err)
		}
		when := time.Now().Add(-time.Hour)
		if err := a.base.Chtimes(a.proj.Dir()+"/x.png", when, when); err != nil {
			t.Fatal(err)
		}
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatalf("PutBlob after the time changed, same bytes = %v, want ErrRetired", err)
		}
		if !a.files.Blobs().Has(h) {
			t.Error("a file with another modification time was not read")
		}
		a.writeFile(t, "x.png", data(5001, 9)) // other size and bytes
		if _, _, err := a.files.PutBlob("x.png"); err != nil {
			t.Errorf("PutBlob of other bytes at a retired path = %v, want a new file", err)
		}
	})
}

// The listing marks a retired path whose stat is the verified one, and only that one.
func TestListMarksRetired(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := newFilesPeer(t, memnet.New(1, memnet.Faults{}), "a", FilesOptions{Project: trust.ProjectID{4}})
		retired := func() bool {
			list, err := a.proj.List()
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range list {
				if f.Path == "x.png" {
					return f.Retired
				}
			}
			t.Fatal("x.png not listed")
			return false
		}
		a.writeFile(t, "x.png", data(5000, 10))
		h, _, err := a.files.PutBlob("x.png")
		if err != nil {
			t.Fatal(err)
		}
		_ = h
		if retired() {
			t.Error("a claimed file is listed retired")
		}
		if err := a.files.SettleClaim("x.png", a.pendingDoc("x.png"), project.SettleRetired); err != nil {
			t.Fatal(err)
		}
		if retired() {
			t.Error("a retired file nobody verified yet is listed retired")
		}
		if _, _, err := a.files.PutBlob("x.png"); !errors.Is(err, project.ErrRetired) {
			t.Fatal(err)
		}
		if !retired() {
			t.Error("a verified retired file is not listed retired")
		}
		a.writeFile(t, "x.png", data(5001, 11))
		if retired() {
			t.Error("a retired path with other bytes is listed retired")
		}
	})
}

// BN-3, FD-4: a resume after a crash puts the same file again, its bytes stored already; the project quota,
// checked on the size alone before the read, must not refuse it (it would retire a never-published file). Other
// bytes over the quota are still refused.
func TestPutBlobResumeNotChargedAgain(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		a := newFilesPeer(t, net, "a", FilesOptions{Blob: blob.Options{MaxProject: 2000}})
		first := data(1500, 1)
		a.writeFile(t, "a.bin", first)
		h, size, err := a.files.PutBlob("a.bin")
		if err != nil || size != int64(len(first)) {
			t.Fatalf("PutBlob = %x, %d, %v", h, size, err)
		}
		// The crash: the claim stays pending, and the same file is put again.
		h2, size2, err := a.files.PutBlob("a.bin")
		if err != nil || h2 != h || size2 != size {
			t.Fatalf("the resume = %x, %d, %v; want %x, %d, accepted", h2, size2, err, h, size)
		}
		a.writeFile(t, "b.bin", data(1500, 2))
		if _, _, err := a.files.PutBlob("b.bin"); !errors.Is(err, bridge.ErrProjectQuota) {
			t.Fatalf("PutBlob of other bytes over the quota = %v, want ErrProjectQuota", err)
		}
	})
}

// FD-4: only the resume of a pending claim is exempt from the quota. Another file over it is refused with no read,
// even when its bytes are stored already (so a pass does not read every over-quota file again, and cannot be
// served from the store by a file that was never claimed).
func TestPutBlobOverQuotaWithoutPendingClaimIsNotRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		net := memnet.New(1, memnet.Faults{})
		a := newFilesPeer(t, net, "a", FilesOptions{Blob: blob.Options{MaxProject: 2000}})
		same := data(1500, 1)
		a.writeFile(t, "a.bin", same)
		if _, _, err := a.files.PutBlob("a.bin"); err != nil {
			t.Fatal(err)
		}
		a.writeFile(t, "b.bin", same) // its bytes are stored already, and no claim of b.bin is pending
		if _, _, err := a.files.PutBlob("b.bin"); !errors.Is(err, bridge.ErrProjectQuota) {
			t.Fatalf("PutBlob over the quota with no pending claim = %v, want ErrProjectQuota", err)
		}
	})
}
