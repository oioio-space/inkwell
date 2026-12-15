package bridge_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
)

// sameEntry compares two tree entries, their lost values included (a TreeEntry holds a slice: no ==).
func sameEntry(a, b project.TreeEntry) bool { return reflect.DeepEqual(a, b) }

// lostHash is a distinct 32-byte hash for the lost values of the tests.
func lostHash(n byte) [32]byte { return [32]byte(bytes.Repeat([]byte{n}, 32)) }

// lostTree is the OpTree payload of one blob entry with n lost values, built by hand: the lost values follow the
// reference (no writer), after flags bit 2, as a count u8 and the hashes.
func lostTree(n int, hashes int) []byte {
	b := binary.BigEndian.AppendUint32([]byte{1}, 1)
	b = append(b, byte(project.NodeBlob), 1<<2)
	b = binary.BigEndian.AppendUint64(b, 3)
	b = binary.BigEndian.AppendUint16(b, uint16(len("a.png")))
	b = append(b, "a.png"...)
	b = append(b, 32)
	b = append(b, bytes.Repeat([]byte{0xab}, 32)...)
	b = append(b, byte(n))
	for i := range hashes {
		h := lostHash(byte(i + 1))
		b = append(b, h[:]...)
	}
	return b
}

// BN-5a: a blob entry's lost values (this device's own losing values of the node's `content`) round-trip through
// EncodeTree and DecodeTree, one or several, with and without a writer; the decoder refuses a count of 0, a count
// past project.MaxLost, a short hash, and lost values on a text or folder entry.
func TestTreeLostValuesRoundTrip(t *testing.T) {
	h := lostHash(0xab)
	many := make([][32]byte, project.MaxLost)
	for i := range many {
		many[i] = lostHash(byte(i + 1))
	}
	entries := []project.TreeEntry{
		{Path: "a.png", Type: project.NodeBlob, Hash: h, Size: 3, Lost: [][32]byte{lostHash(1)}},
		{Path: "b.png", Type: project.NodeBlob, Hash: h, Size: 3, Author: "12D3KooWAlice", Lost: many},
		{Path: "c.png", Type: project.NodeBlob, Hash: h, Size: 3, Author: "12D3KooWBob"},
		{Path: "d.typ", Type: project.NodeText, URL: "automerge:3Ab"},
	}
	b, err := bridge.EncodeTree(entries)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bridge.DecodeTree(b)
	if err != nil || len(got) != len(entries) {
		t.Fatalf("DecodeTree(EncodeTree) = %+v, %v; want %+v", got, err, entries)
	}
	for i := range got {
		if !sameEntry(got[i], entries[i]) {
			t.Errorf("entry %d = %+v, want %+v", i, got[i], entries[i])
		}
	}
	if got, err := bridge.DecodeTree(lostTree(1, 1)); err != nil || len(got) != 1 || len(got[0].Lost) != 1 ||
		got[0].Lost[0] != lostHash(1) {
		t.Errorf("DecodeTree of a hand-built entry with one lost value = %+v, %v", got, err)
	}
	tooMany := project.TreeEntry{Path: "a.png", Type: project.NodeBlob, Hash: h, Lost: append(many, lostHash(0xee))}
	if _, err := bridge.EncodeTree([]project.TreeEntry{tooMany}); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("EncodeTree of %d lost values = %v, want ErrMalformed", project.MaxLost+1, err)
	}
	text := binary.BigEndian.AppendUint32([]byte{1}, 1)
	text = append(text, byte(project.NodeText), 1<<2)
	text = binary.BigEndian.AppendUint64(text, 0)
	text = binary.BigEndian.AppendUint16(text, 5)
	text = append(text, "d.typ"...)
	text = append(text, 3)
	text = append(text, "a:b"...)
	text = append(text, 1)
	text = append(text, bytes.Repeat([]byte{1}, 32)...)
	folder := binary.BigEndian.AppendUint32([]byte{1}, 1)
	folder = append(folder, byte(project.NodeDir), 1<<2)
	folder = binary.BigEndian.AppendUint64(folder, 0)
	folder = binary.BigEndian.AppendUint16(folder, 3)
	folder = append(folder, "dir"...)
	folder = append(folder, 0, 1)
	folder = append(folder, bytes.Repeat([]byte{1}, 32)...)
	for name, wire := range map[string][]byte{
		"count 0":            lostTree(0, 0),
		"count past bound":   lostTree(project.MaxLost+1, project.MaxLost+1),
		"short hash":         lostTree(2, 2)[:len(lostTree(2, 2))-1],
		"no hash":            lostTree(1, 0),
		"lost on a text":     text,
		"lost on a folder":   folder,
		"count byte missing": lostTree(1, 0)[:len(lostTree(1, 0))-1],
	} {
		if got, err := bridge.DecodeTree(wire); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodeTree, %s = %+v, %v; want ErrMalformed", name, got, err)
		}
	}
	lostText := project.TreeEntry{Path: "d.typ", Type: project.NodeText, URL: "automerge:3Ab", Lost: [][32]byte{lostHash(1)}}
	if _, err := bridge.EncodeTree([]project.TreeEntry{lostText}); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("EncodeTree of lost values on a text = %v, want ErrMalformed", err)
	}
}

// BN-11: a pending replacement claim published from the path carries the base it replaces (flags bit 2, then the
// 32-byte base after the path), so that a restart writes `content` only while the node is still at that base.
func TestPendingClaimsCarryBase(t *testing.T) {
	claims := []project.PendingClaim{
		{
			Path: "a.png", Doc: "0123456789abcdef0123456789abcdef|blake3:" + strings.Repeat("a", 64) + ":3", Replace: true,
			NodeWritten: true, OnlyIfBase: true, Base: lostHash(9),
		},
		{Path: "b.png", Doc: "0123456789abcdef0123456789abcdef|blake3:" + strings.Repeat("b", 64) + ":3", Replace: true},
	}
	b, err := bridge.EncodePendingClaims(claims)
	if err != nil {
		t.Fatal(err)
	}
	got, err := bridge.DecodePendingClaims(b)
	if err != nil || !reflect.DeepEqual(got, claims) {
		t.Errorf("DecodePendingClaims(EncodePendingClaims) = %+v, %v; want %+v", got, err, claims)
	}
	if b[4] != 1|1<<1|1<<2 {
		t.Errorf("flags of the claim with a base = %#x, want 0x07", b[4])
	}
	one, err := bridge.EncodePendingClaims(claims[:1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bridge.DecodePendingClaims(one[:len(one)-1]); !errors.Is(err, bridge.ErrMalformed) {
		t.Errorf("a claim whose base is cut short = %v, want ErrMalformed", err)
	}
}

// BN-11 (LostRace): a publication from the path tells Go the base the webview saw (flags bit 1, then 32 bytes after
// the node id), which Go's claim keeps; « Garder le mien » sends none. A base flag without the replacement, or a
// base cut short, is malformed.
func TestPutBlobPublishCarriesBase(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	const node = "0123456789abcdef0123456789abcdef"
	base := lostHash(7)
	data := bridge.EncodePutBlobBase(node, base)
	if got := c.call(bridge.OpPutBlob, []string{"held.png"}, string(data)); got.Status != bridge.StatusOK {
		t.Errorf("PutBlob(publish) = %+v, want OK", got)
	}
	st.mu.Lock()
	calls := slices.Clone(st.calls)
	st.mu.Unlock()
	if want := []string{fmt.Sprintf("publish held.png %s %x", node, base)}; !slices.Equal(calls, want) {
		t.Errorf("calls = %q, want %q", calls, want)
	}
	for _, bad := range [][]byte{data[:len(data)-1], append(slices.Clone(data), 0), slices.Concat([]byte{2}, data[1:])} {
		if _, _, err := bridge.DecodePutBlob(bad); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("DecodePutBlob(%x) = %v, want ErrMalformed", bad, err)
		}
	}
	if n, b, err := bridge.DecodePutBlob(data); err != nil || n != node || b == nil || *b != base {
		t.Errorf("DecodePutBlob = %q, %v, %v; want %q with its base", n, b, err, node)
	}
}
