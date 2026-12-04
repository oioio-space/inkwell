package bridge_test

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// ClaimText records what the webview claimed, for the fake storage of the store stream tests.
func (s *fakeStorage) ClaimText(rel string, sum [sha256.Size]byte, point []byte) error {
	if rel == "changed.csv" {
		return project.ErrExternalEdit
	}
	return s.AcknowledgeAt(rel, point)
}

// ED-3: the ClaimText decoder takes exactly a sync point and a 32-byte hash; a truncated, padded
// or point-less frame is malformed, and nothing reaches the project.
func TestDecodeClaimTextRefusesTruncated(t *testing.T) {
	sum := sha256.Sum256([]byte("a,b\n"))
	good, err := bridge.EncodeClaimText([]byte(`["h"]`), sum)
	if err != nil {
		t.Fatal(err)
	}
	point, got, err := bridge.DecodeClaimText(good)
	if err != nil || string(point) != `["h"]` || got != sum {
		t.Fatalf("DecodeClaimText(good) = %q, %x, %v", point, got, err)
	}
	empty, err := bridge.EncodeClaimText(nil, sum)
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"empty":           nil,
		"one byte":        good[:1],
		"point cut":       good[:4],
		"hash cut":        good[:len(good)-1],
		"trailing byte":   append(bytes.Clone(good), 0),
		"no sync point":   empty,
		"length overflow": {0xff, 0xff, 1, 2, 3},
	} {
		if _, _, err := bridge.DecodeClaimText(data); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("%s: DecodeClaimText(%x) = %v, want ErrMalformed", name, data, err)
		}
	}
}

// FuzzClaimText: the decoder of a frame that carries bytes relayed from a peer never panics, and
// what it accepts re-encodes to the same frame.
func FuzzClaimText(f *testing.F) {
	sum := sha256.Sum256([]byte("x"))
	seed, _ := bridge.EncodeClaimText([]byte(`["h"]`), sum)
	f.Add(seed)
	f.Add([]byte{0, 0})
	f.Add([]byte{0xff, 0xff})
	f.Fuzz(func(t *testing.T, b []byte) {
		point, got, err := bridge.DecodeClaimText(b)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeClaimText error %v does not wrap ErrMalformed", err)
			}
			return
		}
		if len(point) == 0 {
			t.Fatal("accepted a claim without a sync point")
		}
		back, err := bridge.EncodeClaimText(point, got)
		if err != nil || !bytes.Equal(back, b) {
			t.Fatalf("round trip = %x, %v; want %x", back, err, b)
		}
	})
}

// projectTree serves a real project as the Tree of the store stream.
type projectTree struct{ *project.Project }

func (p projectTree) SetTree(entries []project.TreeEntry) ([]project.Rejection, error) {
	res, err := p.ApplyTree(entries)
	return res.Rejected, err
}

func (projectTree) SetReferenced([][bridge.HashSize]byte) error { return nil }

func (projectTree) PutBlob(string) ([bridge.HashSize]byte, int64, error) {
	return [bridge.HashSize]byte{}, 0, errors.ErrUnsupported
}

// ED-3, ED-7, ED-9 through the store stream on a real project: the webview claims a user's CRLF
// file, sends a tree listing it as a text node, writes the document's text, and the disk holds
// that text with the file's own line endings. A claim of a file changed since it was read is
// answered EditedOutside and takes nothing.
func TestStoreClaimTextTreeWrite(t *testing.T) {
	base, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	p, err := project.Create(base, "p", "automerge:root")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if err := base.WriteFile("p/data.csv", []byte("a,b\r\n1,2\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := bridge.NewStoreServer(nil, p, projectTree{p}, quietLogger())
	c := &storeClient{t: t, conn: newFakeConn(t)}
	done := wait(func() { srv.Serve(c.conn) })
	t.Cleanup(func() { c.conn.close(); <-done })

	key := []string{"data.csv"}
	stale, _ := bridge.EncodeClaimText([]byte(`["g"]`), sha256.Sum256([]byte("a,b\n9,9\n")))
	if r := c.call(bridge.OpClaimText, key, string(stale)); r.Status != bridge.StatusEditedOutside {
		t.Fatalf("stale claim: status %d, want EditedOutside", r.Status)
	}
	claim, _ := bridge.EncodeClaimText([]byte(`["g"]`), sha256.Sum256([]byte("a,b\n1,2\n")))
	if r := c.call(bridge.OpClaimText, key, string(claim)); r.Status != bridge.StatusOK {
		t.Fatalf("claim: status %d %q", r.Status, r.Payload)
	}
	tree, err := bridge.EncodeTree([]project.TreeEntry{{Path: "data.csv", Type: project.NodeText, URL: "automerge:file"}})
	if err != nil {
		t.Fatal(err)
	}
	if r := c.call(bridge.OpTree, nil, string(tree)); r.Status != bridge.StatusOK {
		t.Fatalf("tree: status %d", r.Status)
	} else if n, err := bridge.DecodeTreeResult(r.Payload); err != nil || len(n) != 0 {
		t.Fatalf("tree refused %v, %v", n, err)
	}
	write, _ := bridge.EncodeWriteAt([]byte(`["e"]`), []byte("a,b\nx,2\n"))
	if r := c.call(bridge.OpWriteProjectionAt, key, string(write)); r.Status != bridge.StatusOK {
		t.Fatalf("write: status %d %q", r.Status, r.Payload)
	}
	if got, _ := base.ReadFile("p/data.csv"); string(got) != "a,b\r\nx,2\r\n" {
		t.Errorf("disk = %q, want the edit with CRLF kept", got)
	}
}

// ED1 (review item 8): FileInfo says whether Go owns the file, for any listed file of the project:
// the webview tells a file Inkwell wrote from the person's own without inferring it from an error.
func TestStoreFileInfoOwned(t *testing.T) {
	base, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = base.Close() })
	p, err := project.Create(base, "p", "automerge:root")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = p.Close() })
	if err := base.WriteFile("p/mine.csv", []byte("a\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	srv := bridge.NewStoreServer(nil, p, projectTree{p}, quietLogger())
	c := &storeClient{t: t, conn: newFakeConn(t)}
	done := wait(func() { srv.Serve(c.conn) })
	t.Cleanup(func() { c.conn.close(); <-done })
	info := func() bridge.FileInfo {
		t.Helper()
		r := c.call(bridge.OpFileInfo, []string{"mine.csv"}, "")
		if r.Status != bridge.StatusOK {
			t.Fatalf("file info: status %d", r.Status)
		}
		i, err := bridge.DecodeFileInfo(r.Payload)
		if err != nil {
			t.Fatal(err)
		}
		return i
	}
	if i := info(); i.Owned || i.EOL != project.CRLF {
		t.Errorf("a person's file: %+v, want not owned, CRLF", i)
	}
	claim, _ := bridge.EncodeClaimText([]byte(`["g"]`), sha256.Sum256([]byte("a\n")))
	if r := c.call(bridge.OpClaimText, []string{"mine.csv"}, string(claim)); r.Status != bridge.StatusOK {
		t.Fatalf("claim: status %d", r.Status)
	}
	if i := info(); !i.Owned {
		t.Errorf("a claimed file: %+v, want owned", i)
	}
}

// ReadProjectText serves the fake storage's files as not owned.
func (s *fakeStorage) ReadProjectText(rel string) (project.Text, error) { return s.ReadText(rel) }
