package bridge_test

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"testing"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/i18n"
)

// revivedSize is the stored size the fake store holds for a hash that starts with 1: more than 32 bits, so that a size
// encoded on fewer than 8 bytes shows.
const revivedSize = 0x0102030405

// ReviveBlob serves a hash that starts with 1 and lacks any other, and records the hashes asked.
func (s *fakeStorage) ReviveBlob(h [bridge.HashSize]byte) (int64, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, fmt.Sprintf("revive %x", h[:2]))
	if h[0] != 1 {
		return 0, fmt.Errorf("revive blob: %w", blob.ErrNotFound)
	}
	return revivedSize, nil
}

// BlobsHeld holds the hashes whose first byte is even, and records the call.
func (s *fakeStorage) BlobsHeld(hashes [][bridge.HashSize]byte) ([]bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, fmt.Sprintf("held %d", len(hashes)))
	held := make([]bool, len(hashes))
	for i, h := range hashes {
		held[i] = h[0]%2 == 0
	}
	return held, nil
}

func (s *fakeStorage) callLog() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.calls...)
}

// hashesWith returns n hashes whose first byte is i (mod 256) and second the high part of i, so that each is distinct.
func hashesWith(n int) [][bridge.HashSize]byte {
	out := make([][bridge.HashSize]byte, n)
	for i := range out {
		out[i][0], out[i][1] = byte(i), byte(i>>8)
	}
	return out
}

// BN-13 (RestoreHistoricSize, RestoreUnrevived): OpReviveBlob answers the stored size as 8 bytes, big-endian, for a
// blob the store holds, StatusNotFound for one it lacks, and refuses Data that is not exactly the hash, or a key,
// without calling the Tree.
func TestStoreServerReviveBlob(t *testing.T) {
	hash := func(first byte) string {
		b := make([]byte, bridge.HashSize)
		b[0] = first
		return string(b)
	}
	t.Run("stored", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		_, c, stop := startStore(t, st)
		defer stop()
		got := c.call(bridge.OpReviveBlob, nil, hash(1))
		if got.Status != bridge.StatusOK || len(got.Payload) != 8 || binary.BigEndian.Uint64(got.Payload) != revivedSize {
			t.Errorf("ReviveBlob of a stored blob = %d %x, want OK and the u64 size %d", got.Status, got.Payload, revivedSize)
		}
	})
	t.Run("missing", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		_, c, stop := startStore(t, st)
		defer stop()
		got := c.call(bridge.OpReviveBlob, nil, hash(2))
		if got.Status != bridge.StatusNotFound || len(got.Payload) != 0 {
			t.Errorf("ReviveBlob of a missing blob = %d %x, want NotFound with no payload", got.Status, got.Payload)
		}
	})
	t.Run("malformed", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		_, c, stop := startStore(t, st)
		defer stop()
		for name, req := range map[string]struct {
			key  []string
			data string
		}{
			"31 bytes": {nil, hash(1)[:31]}, "33 bytes": {nil, hash(1) + "x"}, "none": {nil, ""},
		} {
			got := c.call(bridge.OpReviveBlob, req.key, req.data)
			if got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
				t.Errorf("ReviveBlob with %s = %d %q, want StatusError malformed", name, got.Status, got.Payload)
			}
		}
		// A key cannot be encoded: the frame is built by hand (id 77, op, one key component « a », then the hash).
		c.conn.push(append([]byte{0, 0, 0, 77, byte(bridge.OpReviveBlob), 1, 1, 'a'}, hash(1)...))
		if got := c.recv(); got.ID != 77 || got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
			t.Errorf("ReviveBlob with a key = %+v, want StatusError malformed", got)
		}
		if calls := st.callLog(); len(calls) != 0 {
			t.Errorf("the Tree was called for malformed requests: %v", calls)
		}
	})
}

// BN-12: OpBlobsHeld answers, through the server, the bitmap of the answers of Tree.BlobsHeld, one bit per hash in
// order.
func TestStoreServerBlobsHeld(t *testing.T) {
	st, _ := newFakeStorage(t)
	_, c, stop := startStore(t, st)
	defer stop()
	hashes := hashesWith(11) // held: first byte even, so bits 0, 2, 4, 6, 8, 10
	data, err := bridge.EncodeBlobsHeld(hashes)
	if err != nil {
		t.Fatal(err)
	}
	got := c.call(bridge.OpBlobsHeld, nil, string(data))
	if want := []byte{0x55, 0x05}; got.Status != bridge.StatusOK || !bytes.Equal(got.Payload, want) {
		t.Errorf("BlobsHeld = %d %x, want OK %x", got.Status, got.Payload, want)
	}
	if calls := st.callLog(); len(calls) != 1 || calls[0] != "held 11" {
		t.Errorf("Tree calls = %v, want one BlobsHeld of 11 hashes", calls)
	}
}

// BN-12 (the bound), BN-13 (the bitmap): a request of 1 to 256 hashes is taken, 257 or 0 or a count the bytes do not
// match is ErrMalformed; the bitmap has ceil(n / 8) bytes, bit i in byte i >> 3 at mask 1 << (i & 7), spare bits zero.
func TestBlobsHeldBounded(t *testing.T) {
	raw := func(count uint16, n int) []byte {
		b := binary.BigEndian.AppendUint16(nil, count)
		for _, h := range hashesWith(n) {
			b = append(b, h[:]...)
		}
		return b
	}
	t.Run("at-bound", func(t *testing.T) {
		got, err := bridge.DecodeBlobsHeld(raw(bridge.MaxBlobsHeld, bridge.MaxBlobsHeld))
		if err != nil || len(got) != bridge.MaxBlobsHeld || got[255][0] != 255 {
			t.Errorf("DecodeBlobsHeld of 256 hashes = %d, %v; want all 256", len(got), err)
		}
		one, err := bridge.DecodeBlobsHeld(raw(1, 1))
		if err != nil || len(one) != 1 {
			t.Errorf("DecodeBlobsHeld of 1 hash = %d, %v", len(one), err)
		}
	})
	t.Run("past-bound", func(t *testing.T) {
		for name, b := range map[string][]byte{"257": raw(257, 257), "count 0": raw(0, 0), "count 0 with a hash": raw(0, 1), "no header": {1}} {
			if _, err := bridge.DecodeBlobsHeld(b); !errors.Is(err, bridge.ErrMalformed) {
				t.Errorf("DecodeBlobsHeld of %s = %v, want ErrMalformed", name, err)
			}
		}
		if _, err := bridge.EncodeBlobsHeld(hashesWith(257)); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("EncodeBlobsHeld of 257 hashes = %v, want ErrMalformed", err)
		}
		if _, err := bridge.EncodeBlobsHeld(nil); !errors.Is(err, bridge.ErrMalformed) {
			t.Errorf("EncodeBlobsHeld of none = %v, want ErrMalformed", err)
		}
	})
	t.Run("short", func(t *testing.T) {
		for name, b := range map[string][]byte{"count 3, 2 hashes": raw(3, 2), "count 2, 3 hashes": raw(2, 3), "a partial hash": raw(1, 1)[:20]} {
			if _, err := bridge.DecodeBlobsHeld(b); !errors.Is(err, bridge.ErrMalformed) {
				t.Errorf("DecodeBlobsHeld of %s = %v, want ErrMalformed", name, err)
			}
		}
	})
	t.Run("bitmap", func(t *testing.T) {
		st, _ := newFakeStorage(t)
		_, c, stop := startStore(t, st)
		defer stop()
		for _, n := range []int{1, 7, 8, 9, 15, 16, 17, bridge.MaxBlobsHeld} {
			data, err := bridge.EncodeBlobsHeld(hashesWith(n))
			if err != nil {
				t.Fatal(err)
			}
			got := c.call(bridge.OpBlobsHeld, nil, string(data))
			if got.Status != bridge.StatusOK || len(got.Payload) != (n+7)/8 {
				t.Fatalf("BlobsHeld of %d hashes = %d, %d bytes; want OK, %d bytes", n, got.Status, len(got.Payload), (n+7)/8)
			}
			for i := range n {
				if held := got.Payload[i>>3]&(1<<(i&7)) != 0; held != (i%2 == 0) {
					t.Errorf("n=%d: bit %d = %t, want %t", n, i, held, i%2 == 0)
				}
			}
			for i := n; i < len(got.Payload)*8; i++ {
				if got.Payload[i>>3]&(1<<(i&7)) != 0 {
					t.Errorf("n=%d: spare bit %d set", n, i)
				}
			}
		}
		if got := c.call(bridge.OpBlobsHeld, nil, string(raw(257, 257))); got.Status != bridge.StatusError || string(got.Payload) != string(i18n.CodeMalformed) {
			t.Errorf("BlobsHeld of 257 hashes through the server = %d %q, want malformed", got.Status, got.Payload)
		}
	})
}

// ReviveBlob and BlobsHeld are the app's, not the project's: the real project's tree does not serve them in these tests.
func (projectTree) ReviveBlob([bridge.HashSize]byte) (int64, error) { return 0, errors.ErrUnsupported }

func (projectTree) BlobsHeld([][bridge.HashSize]byte) ([]bool, error) {
	return nil, errors.ErrUnsupported
}
