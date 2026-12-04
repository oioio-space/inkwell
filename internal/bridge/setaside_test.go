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

// SetAside moves nothing in the fake storage of the store stream tests.
func (s *fakeStorage) SetAside(string, string, [sha256.Size]byte) (project.AsideOutcome, string, error) {
	return project.AsideChanged, "", nil
}

// ED-14 (ED1 rounds 3 and 4, B4): the SetAside decoder takes exactly a tag and a 32-byte hash, and
// the response is a known outcome and a UTF-8 name, never empty for a move: anything else is
// malformed, so no move is guessed.
func TestDecodeSetAsideRefusesMalformed(t *testing.T) {
	sum := sha256.Sum256([]byte("hers\n"))
	good, err := bridge.EncodeSetAside("ma version", sum)
	if err != nil {
		t.Fatal(err)
	}
	dst, got, err := bridge.DecodeSetAside(good)
	if err != nil || string(dst) != "ma version" || got != sum {
		t.Fatalf("DecodeSetAside(good) = %q, %x, %v", dst, got, err)
	}
	for name, data := range map[string][]byte{
		"empty":         nil,
		"path cut":      good[:4],
		"hash cut":      good[:len(good)-1],
		"trailing byte": append(bytes.Clone(good), 0),
		"no path":       append([]byte{0, 0}, sum[:]...),
	} {
		if _, _, err := bridge.DecodeSetAside(data); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("%s: DecodeSetAside(%x) = %v, want ErrMalformed", name, data, err)
		}
	}
	for _, b := range [][]byte{nil, {4}, {1}, {0, 0xff}} {
		if _, _, err := bridge.DecodeAside(b); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodeAside(%x) = %v, want ErrMalformed", b, err)
		}
	}
	for _, o := range []project.AsideOutcome{project.AsideChanged, project.AsideMoved, project.AsideTaken, project.AsideNotHers} {
		if back, name, err := bridge.DecodeAside(bridge.EncodeAside(o, "n (t).md")); err != nil || back != o || name != "n (t).md" {
			t.Errorf("DecodeAside(EncodeAside(%v)) = %v, %q, %v", o, back, name, err)
		}
	}
}

// FuzzSetAside: the request and response decoders never panic, and what they accept re-encodes to
// the same bytes.
func FuzzSetAside(f *testing.F) {
	seed, _ := bridge.EncodeSetAside("a (b).md", sha256.Sum256([]byte("x")))
	f.Add(seed)
	f.Add([]byte{0, 0})
	f.Add([]byte{0xff, 0xff})
	f.Fuzz(func(t *testing.T, b []byte) {
		if o, name, err := bridge.DecodeAside(b); err == nil && !bytes.Equal(bridge.EncodeAside(o, name), b) {
			t.Fatalf("aside payload %x re-encodes otherwise", b)
		}
		dst, sum, err := bridge.DecodeSetAside(b)
		if err != nil {
			if !errors.Is(err, bridge.ErrMalformed) {
				t.Fatalf("DecodeSetAside error %v does not wrap ErrMalformed", err)
			}
			return
		}
		back, err := bridge.EncodeSetAside(string(dst), sum)
		if err != nil || !bytes.Equal(back, b) {
			t.Fatalf("round trip = %x, %v; want %x", back, err, b)
		}
	})
}

// ED-14 through the store stream on a real project: SetAside answers what Go did and where: moved to the next free name
// while the first aside name holds another file (that file untouched), then to the first name once it is free.
func TestStoreSetAsideReportsTheMove(t *testing.T) {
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
	for name, body := range map[string]string{"p/notes.md": "hers\n", "p/notes (aside).md": "other\n"} {
		if err := base.WriteFile(name, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	srv := bridge.NewStoreServer(nil, p, projectTree{p}, quietLogger())
	c := &storeClient{t: t, conn: newFakeConn(t)}
	done := wait(func() { srv.Serve(c.conn) })
	t.Cleanup(func() { c.conn.close(); <-done })
	setAside := func(tag string) (project.AsideOutcome, string) {
		t.Helper()
		data, _ := bridge.EncodeSetAside(tag, sha256.Sum256([]byte("hers\n")))
		r := c.call(bridge.OpSetAside, []string{"notes.md"}, string(data))
		if r.Status != bridge.StatusOK {
			t.Fatalf("set aside: status %d %q", r.Status, r.Payload)
		}
		o, name, err := bridge.DecodeAside(r.Payload)
		if err != nil {
			t.Fatal(err)
		}
		return o, name
	}
	if o, name := setAside("aside"); o != project.AsideMoved || name != "notes (aside 2).md" {
		t.Fatalf("onto a taken name: %v, %q", o, name)
	}
	if err := base.WriteFile("p/notes.md", []byte("hers\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, _ := base.ReadFile("p/notes (aside).md"); string(got) != "other\n" {
		t.Fatalf("the taken name's file = %q", got)
	}
	if o, name := setAside("free"); o != project.AsideMoved || name != "notes (free).md" {
		t.Fatalf("to a free name: %v, %q", o, name)
	}
	if got, _ := base.ReadFile("p/notes (free).md"); string(got) != "hers\n" {
		t.Errorf("set aside = %q, want her text", got)
	}
}
