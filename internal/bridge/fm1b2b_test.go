package bridge_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/project"
)

// fakeBlobStates is what the fake storage's BlobState answers, by path: every state, « unsafe » included, which in
// the product only app.Files knows; « edited » carries the base the fake makes of the path (fakeBlobBase).
var fakeBlobStates = map[string]project.BlobState{
	"held.png": project.BlobHeld, "visible.png": project.BlobVisible, "absent.png": project.BlobAbsent,
	"unsafe.png": project.BlobUnsafe, "edited.png": project.BlobEdited, "notes.typ": project.BlobNone, "gone.png": project.BlobNone,
}

// fakeBlobBase is the base the fake storage gives the edited path rel.
func fakeBlobBase(rel string) [sha256.Size]byte { return sha256.Sum256([]byte("base of " + rel)) }

// BlobState answers fakeBlobStates, with a sum made from the path (none for a state without a file), and for an
// edited path its base.
func (s *fakeStorage) BlobState(rel string) (project.BlobState, [sha256.Size]byte, [sha256.Size]byte, error) {
	st, ok := fakeBlobStates[rel]
	switch {
	case !ok:
		return 0, [sha256.Size]byte{}, [sha256.Size]byte{}, fmt.Errorf("project: %q: %w", rel, project.ErrNotOwned)
	case st == project.BlobAbsent || st == project.BlobNone:
		return st, [sha256.Size]byte{}, [sha256.Size]byte{}, nil
	case st == project.BlobEdited:
		return st, sha256.Sum256([]byte(rel)), fakeBlobBase(rel), nil
	}
	return st, sha256.Sum256([]byte(rel)), [sha256.Size]byte{}, nil
}

// ReplaceBlob records the replacement claim and answers as StoreBlob does; « visible.png » is not held.
func (s *fakeStorage) ReplaceBlob(rel, node string) ([bridge.HashSize]byte, int64, error) {
	s.mu.Lock()
	s.calls = append(s.calls, "replace "+rel+" "+node)
	s.mu.Unlock()
	if rel == "visible.png" {
		return [bridge.HashSize]byte{}, 0, fmt.Errorf("%w: %q", project.ErrNotHeld, rel)
	}
	return s.StoreBlob(rel)
}

// PublishBlob records the publication's claim with the base the webview saw, and answers as ReplaceBlob does.
func (s *fakeStorage) PublishBlob(rel, node string, base [bridge.HashSize]byte) ([bridge.HashSize]byte, int64, error) {
	s.mu.Lock()
	s.calls = append(s.calls, fmt.Sprintf("publish %s %s %x", rel, node, base))
	s.mu.Unlock()
	return s.StoreBlob(rel)
}

// BN-7: a tree entry carries the writer of a blob's `content` (flag 1 << 1, then a length-prefixed peer id) or none;
// a writer on a text or a folder, an empty one, or one past the peer id's bound (64 bytes of printable ASCII) is
// malformed.
func TestTreeAuthorRoundTrip(t *testing.T) {
	h := sha256.Sum256([]byte("png"))
	entries := []project.TreeEntry{
		{Path: "a.png", Type: project.NodeBlob, Hash: h, Size: 3, Author: "12D3KooWAlice"},
		{Path: "b.png", Type: project.NodeBlob, Hash: h, Size: 3},
		{Path: "c.typ", Type: project.NodeText, URL: "automerge:3Ab"},
	}
	b, err := bridge.EncodeTree(entries)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bridge.DecodeTree(b)
	if err != nil || !slices.EqualFunc(got, entries, sameEntry) {
		t.Fatalf("DecodeTree(EncodeTree) = %+v, %v; want %+v", got, err, entries)
	}
	// The flag is bit 1 of the first entry's flags byte (version, count, type, then flags).
	if b[6] != 1<<1 {
		t.Errorf("flags of the entry with a writer = %#x, want 0x02", b[6])
	}
	for _, bad := range []struct {
		name   string
		author string
		typ    project.NodeType
	}{
		{name: "past its bound", author: strings.Repeat("a", 65), typ: project.NodeBlob},
		{name: "a space", author: "Alice B", typ: project.NodeBlob},
		{name: "on a text", author: "Alice", typ: project.NodeText},
	} {
		e := project.TreeEntry{Path: "x", Type: bad.typ, Author: bad.author}
		if bad.typ == project.NodeBlob {
			e.Hash = h
		} else {
			e.URL = "automerge:1"
		}
		wire := rawTreeEntry(e)
		if _, err := bridge.DecodeTree(wire); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodeTree of a writer %s = %v, want ErrMalformed", bad.name, err)
		}
	}
	// The flag with an empty writer, or with nothing after the reference.
	empty := rawTreeEntry(project.TreeEntry{Path: "x", Type: project.NodeBlob, Hash: h, Author: "-"})
	empty = append(empty[:len(empty)-2], 0)
	if _, err := bridge.DecodeTree(empty); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("DecodeTree of an empty writer = %v, want ErrMalformed", err)
	}
	if _, err := bridge.DecodeTree(empty[:len(empty)-1]); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("DecodeTree of a flag with no writer = %v, want ErrMalformed", err)
	}
}

// rawTreeEntry encodes a one-entry tree as the wire says, whatever the entry holds (EncodeTree refuses what is bad).
func rawTreeEntry(e project.TreeEntry) []byte {
	b := binary.BigEndian.AppendUint32([]byte{1}, 1)
	b = append(b, byte(e.Type), 1<<1)
	b = binary.BigEndian.AppendUint64(b, uint64(e.Size))
	b = binary.BigEndian.AppendUint16(b, uint16(len(e.Path)))
	b = append(b, e.Path...)
	switch e.Type {
	case project.NodeBlob:
		b = append(append(b, 32), e.Hash[:]...)
	case project.NodeText:
		b = append(append(b, byte(len(e.URL))), e.URL...)
	default:
		b = append(b, 0)
	}
	return append(append(b, byte(len(e.Author))), e.Author...)
}

// BN-5, ED-14: OpBlobState answers the state the server's Tree gives, as its byte, then the SHA-256 of the file:
// every state, « unsafe » included.
func TestStoreServerBlobState(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	want := map[string]byte{"notes.typ": 0, "absent.png": 1, "visible.png": 2, "held.png": 3, "unsafe.png": 4}
	for rel, b := range want {
		got := c.call(bridge.OpBlobState, strings.Split(rel, "/"), "")
		_, sum, _, _ := st.BlobState(rel)
		if got.Status != bridge.StatusOK || !bytes.Equal(got.Payload, append([]byte{b}, sum[:]...)) {
			t.Errorf("BlobState(%q) = %d %x, want OK %d then its sum", rel, got.Status, got.Payload, b)
		}
		state, dsum, _, err := bridge.DecodeBlobState(got.Payload)
		if err != nil || byte(state) != b || dsum != sum {
			t.Errorf("DecodeBlobState(%x) = %d, %x, %v", got.Payload, state, dsum, err)
		}
	}
	if got := c.call(bridge.OpBlobState, []string{"nothing.png"}, ""); got.Status != bridge.StatusError {
		t.Errorf("BlobState of a path the project refuses = %+v, want StatusError", got)
	}
	c.conn.push([]byte{0, 0, 0, 99, byte(bridge.OpBlobState), 1, 8, 'h', 'e', 'l', 'd', '.', 'p', 'n', 'g', 'x'}) // data: malformed
	if got := c.recv(); got.ID != 99 || got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
		t.Errorf("BlobState with data = %+v, want malformed", got)
	}
}

// BN-11: OpBlobState of an edited path answers state 5, her SHA-256 and the base of the path, what the server's tree
// gave; no other state carries a base. The webview's recheck at the write of G compares the node's `content` with
// it. The read does not end the path's notice, as for a held file: it comes back after a reload.
func TestStoreServerBlobStateEdited(t *testing.T) {
	st, _ := newFakeStorage(t)
	srv, c, stop := startStore(t, st)
	srv.NotifyExternal("edited.png")
	if r := c.recv(); r.ID != 0 || r.Status != bridge.StatusExternal || string(r.Payload) != "edited.png" {
		t.Fatalf("notice = %+v, want the external notice of edited.png", r)
	}
	got := c.call(bridge.OpBlobState, []string{"edited.png"}, "")
	sum, base := sha256.Sum256([]byte("edited.png")), fakeBlobBase("edited.png")
	want := slices.Concat([]byte{byte(project.BlobEdited)}, sum[:], base[:])
	if got.Status != bridge.StatusOK || !bytes.Equal(got.Payload, want) {
		t.Fatalf("BlobState(edited.png) = %d %x, want OK %x (state 5, her sum, the base)", got.Status, got.Payload, want)
	}
	if state, dsum, dbase, err := bridge.DecodeBlobState(got.Payload); err != nil || state != project.BlobEdited || dsum != sum || dbase != base {
		t.Errorf("DecodeBlobState = %d, %x, %x, %v", state, dsum, dbase, err)
	}
	if got := c.call(bridge.OpBlobState, []string{"held.png"}, ""); len(got.Payload) != 1+sha256.Size {
		t.Errorf("a held file's payload is %d bytes, want %d: only an edited one carries a base", len(got.Payload), 1+sha256.Size)
	}
	if _, _, _, err := bridge.DecodeBlobState(want[:1+sha256.Size]); err == nil {
		t.Error("DecodeBlobState accepted state 5 without its base")
	}
	stop()
	conn := newFakeConn(t)
	c2 := &storeClient{t: t, conn: conn}
	done := wait(func() { srv.Serve(conn) })
	defer func() { conn.close(); <-done }()
	if r := c2.recv(); r.ID != 0 || r.Status != bridge.StatusExternal || string(r.Payload) != "edited.png" {
		t.Errorf("after the read, the next connection got %+v, want the notice of edited.png again (not ended by the read)", r)
	}
}

// BN-3, BN-5: PutBlob with the replacement flag and the node's id is « Garder le mien »: Go makes a replacement
// claim of that node; without the flag it is the free claim; anything else in the data is malformed.
func TestStoreServerPutBlobReplace(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	const node = "0123456789abcdef0123456789abcdef"
	data, err := bridge.EncodePutBlob(node)
	if err != nil {
		t.Fatal(err)
	}
	got := c.call(bridge.OpPutBlob, []string{"held.png"}, string(data))
	if hash, size, err := bridge.DecodeBlobInfo(got.Payload); got.Status != bridge.StatusOK || err != nil || hash != sha256.Sum256([]byte("held.png")) || size != 8 {
		t.Errorf("PutBlob(replace) = %+v (%x, %d, %v)", got, hash, size, err)
	}
	if got := c.call(bridge.OpPutBlob, []string{"visible.png"}, string(data)); got.Status != bridge.StatusRefused || !bytes.Equal(got.Payload, []byte{byte(bridge.RefusedOwned)}) {
		t.Errorf("PutBlob(replace) of a path not held = %+v, want Refused owned", got)
	}
	if got := c.call(bridge.OpPutBlob, []string{"held.png"}, ""); got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
		t.Errorf("PutBlob without data = %+v, want malformed", got)
	}
	st.mu.Lock()
	calls := slices.Clone(st.calls)
	st.mu.Unlock()
	if want := []string{"replace held.png " + node, "replace visible.png " + node}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	for _, bad := range [][]byte{{1}, {0}, append([]byte{2}, node...), append([]byte{1}, strings.ToUpper(node)...), append([]byte{1}, node[:31]...)} {
		if got := c.call(bridge.OpPutBlob, []string{"held.png"}, string(bad)); got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
			t.Errorf("PutBlob with data %x = %+v, want malformed", bad, got)
		}
	}
}

// FuzzDecodePutBlob: the PutBlob data decoder never panics, refuses only with ErrMalformed, and what it accepts
// encodes back to the same bytes.
func FuzzDecodePutBlob(f *testing.F) {
	good, err := bridge.EncodePutBlob("0123456789abcdef0123456789abcdef")
	if err != nil {
		f.Fatal(err)
	}
	f.Add(good)
	f.Add([]byte{})
	f.Add([]byte{1})
	f.Add(append([]byte{3}, good[1:]...))
	f.Add(bridge.EncodePutBlobBase("0123456789abcdef0123456789abcdef", [bridge.HashSize]byte{9}))
	f.Fuzz(func(t *testing.T, data []byte) {
		node, base, err := bridge.DecodePutBlob(data)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodePutBlob error %v does not wrap ErrMalformed", err)
			}
			return
		}
		back, err := bridge.EncodePutBlob(node)
		if base != nil {
			back = bridge.EncodePutBlobBase(node, *base)
		}
		if err != nil || !bytes.Equal(back, data) {
			t.Fatalf("round trip of %x gave %x, %v", data, back, err)
		}
	})
}

// §14 point 8: a write the folder cannot make safely answers its own code, unsafe-folder, which the catalogue says
// in French and in English; never CodeInternal nor an outside edit. A lost lease keeps CodeInternal until OI3.
func TestStoreServerNoSafeReplaceCode(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	got := c.call(bridge.OpWriteProjection, []string{"nosafe.typ"}, "x")
	if got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeUnsafeFolder) {
		t.Errorf("WriteProjection(nosafe.typ) = %d %q, want StatusError %q", got.Status, got.Payload, i18n.CodeUnsafeFolder)
	}
	if i18n.CodeUnsafeFolder != "unsafe-folder" {
		t.Errorf("CodeUnsafeFolder = %q, want the catalogue key « error.unsafe-folder »", i18n.CodeUnsafeFolder)
	}
	if got := c.call(bridge.OpWriteProjection, []string{"leaselost.typ"}, "x"); got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeInternal) {
		t.Errorf("WriteProjection(leaselost.typ) = %d %q, want StatusError internal", got.Status, got.Payload)
	}
	cats, err := i18n.Load(os.DirFS("../../frontend/src/i18n"))
	if err != nil {
		t.Fatal(err)
	}
	for _, lang := range []string{"fr", "en"} {
		if text, ok := cats.Message([]string{lang}, "error.unsafe-folder"); !ok || text == "" {
			t.Errorf("catalogue %s has no text for error.unsafe-folder", lang)
		}
	}
}

// noticesOf reads n displaced notices and returns them by number, with the path and kept name each carries.
func noticesOf(t *testing.T, c *storeClient, n int) map[uint32]string {
	t.Helper()
	out := map[uint32]string{}
	for range n {
		got := c.recv()
		if got.ID != 0 || got.Status != bridge.StatusDisplaced || len(got.Payload) < 4 {
			t.Fatalf("notice = %+v", got)
		}
		out[binary.BigEndian.Uint32(got.Payload)] = string(got.Payload[4:])
	}
	return out
}

// ack acknowledges the notice seq of rel and wants StatusOK.
func ack(t *testing.T, c *storeClient, rel string, seq uint32) {
	t.Helper()
	if got := c.call(bridge.OpAckDisplaced, strings.Split(rel, "/"), string(binary.BigEndian.AppendUint32(nil, seq))); got.Status != bridge.StatusOK {
		t.Fatalf("OpAckDisplaced(%s, %d) = %+v", rel, seq, got)
	}
}

// FM1b-2a review note 7, round 1 minor 4: each displaced notice carries a number Go assigns, which its
// acknowledgement echoes: a path displaced twice keeps both notices, and a kept name used again while an
// acknowledgement is in flight loses nothing.
func TestStoreServerDisplacedTwiceBeforeAck(t *testing.T) {
	// serve attaches a new connection, reads n notices, and returns the client and a stop.
	serve := func(t *testing.T, srv *bridge.StoreServer, n int) (*storeClient, map[uint32]string, func()) {
		t.Helper()
		conn := newFakeConn(t)
		c := &storeClient{t: t, conn: conn}
		done := wait(func() { srv.Serve(conn) })
		notices := noticesOf(t, c, n)
		return c, notices, func() { conn.close(); <-done }
	}
	t.Run("same-path", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		srv := bridge.NewStoreServer(st, st, st, quietLogger())
		srv.NotifyDisplaced("img/a.png", "img/a (ma version).png")
		srv.NotifyDisplaced("img/a.png", "img/a (ma version 2).png")
		c, got, stop := serve(t, srv, 2)
		var n1, n2 uint32
		for seq, p := range got {
			switch p {
			case "img/a.png\x00img/a (ma version).png":
				n1 = seq
			case "img/a.png\x00img/a (ma version 2).png":
				n2 = seq
			}
		}
		if n1 == 0 || n2 == 0 || n1 >= n2 {
			t.Fatalf("notices = %v, want both, numbered n1 < n2, never 0", got)
		}
		ack(t, c, "img/a.png", n1)
		stop()
		c, got, stop = serve(t, srv, 1)
		if want := map[uint32]string{n2: "img/a.png\x00img/a (ma version 2).png"}; len(got) != 1 || got[n2] != want[n2] {
			t.Errorf("after acknowledging n1: %v, want only n2", got)
		}
		// Not 4 bytes: malformed. An unknown number, or a number of another path: OK, and it ends nothing.
		for _, data := range []string{"", "\x00\x00\x01", "\x00\x00\x00\x01\x00"} {
			if r := c.call(bridge.OpAckDisplaced, []string{"img", "a.png"}, data); r.Status != bridge.StatusError || string(r.Payload) != string(i18n.CodeMalformed) {
				t.Errorf("OpAckDisplaced with data %x = %+v, want malformed", data, r)
			}
		}
		ack(t, c, "img/a.png", n2+100)
		ack(t, c, "other.png", n2)
		stop()
		c, got, stop = serve(t, srv, 1)
		if len(got) != 1 || got[n2] == "" {
			t.Errorf("after acknowledgements that end nothing: %v, want n2 still", got)
		}
		ack(t, c, "img/a.png", n2)
		stop()
		c, _, stop = serve(t, srv, 0)
		if r := c.call(bridge.OpLoad, []string{"x"}, ""); r.Status != bridge.StatusNotFound {
			t.Errorf("first frame after every notice was acknowledged = %+v, want the answer", r)
		}
		stop()
	})
	t.Run("kept-name-reused", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		srv := bridge.NewStoreServer(st, st, st, quietLogger())
		srv.NotifyDisplaced("notes.md", "notes (ma version).md")
		c, got, stop := serve(t, srv, 1)
		var n1 uint32
		for seq := range got {
			n1 = seq
		}
		// Her kept file left; the page sends its acknowledgement, and before it arrives the same kept name serves again.
		srv.NotifyDisplaced("notes.md", "notes (ma version).md")
		live := noticesOf(t, c, 1)
		var n2 uint32
		for seq, p := range live {
			n2 = seq
			if p != "notes.md\x00notes (ma version).md" {
				t.Errorf("live notice = %v", p)
			}
		}
		if n2 == n1 || n2 == 0 {
			t.Fatalf("the second notice is numbered %d, the first %d: want a new number", n2, n1)
		}
		ack(t, c, "notes.md", n1)
		stop()
		_, got, stop = serve(t, srv, 1)
		if got[n2] != "notes.md\x00notes (ma version).md" {
			t.Errorf("after the late acknowledgement of n1: %v, want n2 still sent", got)
		}
		stop()
	})
}

// ReplaceBlob is not served by the real project's tree in these tests: the replacement claim is the app's.
func (projectTree) ReplaceBlob(string, string) ([bridge.HashSize]byte, int64, error) {
	return [bridge.HashSize]byte{}, 0, errors.ErrUnsupported
}

// PublishBlob, like ReplaceBlob, is the app's.
func (projectTree) PublishBlob(string, string, [bridge.HashSize]byte) ([bridge.HashSize]byte, int64, error) {
	return [bridge.HashSize]byte{}, 0, errors.ErrUnsupported
}

// UndoAside answers « moved » for edited.png and refuses any other path, as the project refuses what it did not publish.
func (s *fakeStorage) UndoAside(rel, tag string, sum [sha256.Size]byte) (project.AsideOutcome, string, error) {
	if rel != "edited.png" || sum != sha256.Sum256([]byte("edited.png")) {
		return 0, "", fmt.Errorf("%w: %q", project.ErrUndoRefused, rel)
	}
	return project.AsideMoved, "edited (" + tag + ").png", nil
}

// BN-11: OpUndoAside carries OpSetAside's data and answers its outcome and name; a refusal is an error, never an
// outcome of OpSetAside.
func TestStoreServerUndoAside(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	data, err := bridge.EncodeSetAside("ma version", sha256.Sum256([]byte("edited.png")))
	if err != nil {
		t.Fatal(err)
	}
	got := c.call(bridge.OpUndoAside, []string{"edited.png"}, string(data))
	if want := bridge.EncodeAside(project.AsideMoved, "edited (ma version).png"); got.Status != bridge.StatusOK || !bytes.Equal(got.Payload, want) {
		t.Errorf("UndoAside = %d %q, want OK %q", got.Status, got.Payload, want)
	}
	if got := c.call(bridge.OpUndoAside, []string{"held.png"}, string(data)); got.Status != bridge.StatusRefused || !bytes.Equal(got.Payload, []byte{byte(bridge.RefusedUndo)}) {
		t.Errorf("UndoAside of a path that is not hers to undo = %+v, want Refused(RefusedUndo)", got)
	}
	if got := c.call(bridge.OpUndoAside, []string{"edited.png"}, ""); got.Status != bridge.StatusError {
		t.Errorf("UndoAside with no data = %+v, want StatusError", got)
	}
}
