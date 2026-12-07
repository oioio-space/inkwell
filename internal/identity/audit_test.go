package identity_test

import (
	"bytes"
	"crypto/ed25519"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

func TestLoadOrCreateConcurrent(t *testing.T) {
	root, dir := newRoot(t)

	const n = 16
	pubs := make([]ed25519.PublicKey, n)
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			d, err := identity.LoadOrCreate(root)
			if err != nil {
				errs[i] = err
				return
			}
			pubs[i] = d.Public()
		})
	}
	wg.Wait()

	for i := range n {
		if errs[i] != nil {
			t.Fatalf("LoadOrCreate() #%d = %v", i, errs[i])
		}
		if !bytes.Equal(pubs[i], pubs[0]) {
			t.Errorf("LoadOrCreate() #%d key = %x, want %x", i, pubs[i], pubs[0])
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	if names := entryNames(entries); !slices.Equal(names, []string{"device-mldsa.key", "device.key"}) {
		t.Errorf("directory entries = %v, want only device-mldsa.key and device.key", names)
	}
}

// testKey is a valid ML-DSA key size, filled with b.
func testKey(b byte) []byte { return bytes.Repeat([]byte{b}, protocol.BoundKeyBytes) }

func TestFingerprintRejectsWrongLength(t *testing.T) {
	t.Parallel()
	valid := make(ed25519.PublicKey, ed25519.PublicKeySize)
	copy(valid, fixedKey()[:16]) // trailing zeros: a zero-padded short key would collide

	var calls atomic.Int32
	fingerprint, _ := identity.NewTestFingerprints(func([32]byte) [4]uint16 {
		calls.Add(1)
		return [4]uint16{1, 2, 3, 4}
	})

	for _, short := range []ed25519.PublicKey{nil, valid[:16], append(bytes.Clone(valid), 0)} {
		if got := fingerprint(short, testKey(1)); got != identity.InvalidFingerprint {
			t.Errorf("Fingerprint(id of len %d) = %q, want %q", len(short), got, identity.InvalidFingerprint)
		}
	}
	for _, key := range [][]byte{nil, testKey(1)[:1951], append(testKey(1), 0)} {
		if got := fingerprint(valid, key); got != identity.InvalidFingerprint {
			t.Errorf("Fingerprint(key of len %d) = %q, want %q", len(key), got, identity.InvalidFingerprint)
		}
	}
	if got := calls.Load(); got != 0 {
		t.Errorf("compute called %d times for invalid keys, want 0", got)
	}
	if got := fingerprint(valid, testKey(1)); got == identity.InvalidFingerprint {
		t.Errorf("Fingerprint(valid key) = %q after invalid calls, want real words", got)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("compute called %d times for the valid key, want 1", got)
	}
}

func TestFingerprintDoesNotSerializeKeys(t *testing.T) {
	t.Parallel()
	idA := fixedKey()
	idB := bytes.Clone(idA)
	idB[0] ^= 0xff
	key := testKey(2)
	digestA, err := fingerprint.Digest(idA, key)
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{})
	release := make(chan struct{})
	words, _ := identity.NewTestFingerprints(func(d [32]byte) [4]uint16 {
		if d == digestA {
			close(started)
			<-release // device A's computation hangs until B has finished
		}
		return [4]uint16{5, 6, 7, 8}
	})

	var wg sync.WaitGroup
	wg.Go(func() { words(idA, key) })
	<-started
	words(idB, key) // deadlocks if A's compute holds a global lock
	close(release)
	wg.Wait()
}

func TestFingerprintSingleflight(t *testing.T) {
	t.Parallel()
	id := fixedKey()
	var calls atomic.Int32
	release := make(chan struct{})
	words, _ := identity.NewTestFingerprints(func([32]byte) [4]uint16 {
		calls.Add(1)
		<-release
		return [4]uint16{9, 9, 9, 9}
	})

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() { words(id, testKey(3)) })
	}
	close(release)
	wg.Wait()
	if got := calls.Load(); got != 1 {
		t.Errorf("compute called %d times for one digest, want 1", got)
	}
}

func TestFingerprintCacheBounded(t *testing.T) {
	t.Parallel()
	var calls int
	words, cacheLen := identity.NewTestFingerprints(func([32]byte) [4]uint16 {
		calls++
		return [4]uint16{}
	})

	id := make(ed25519.PublicKey, ed25519.PublicKeySize)
	for i := range identity.FingerprintCacheMax + 10 {
		id[0], id[1] = byte(i), byte(i>>8)
		words(id, testKey(4))
	}
	if got := cacheLen(); got > identity.FingerprintCacheMax {
		t.Errorf("cache holds %d entries, want <= %d", got, identity.FingerprintCacheMax)
	}
	// The most recent device survived eviction; the oldest did not.
	before := calls
	words(id, testKey(4))
	if calls != before {
		t.Error("most recently used digest was evicted")
	}
	id[0], id[1] = 0, 0
	words(id, testKey(4))
	if calls != before+1 {
		t.Error("least recently used digest was not evicted")
	}
}

func TestCleanName(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "Alice's laptop", "Alices laptop"},
		{"bidi override", "evil\u202egpj.exe", "evilgpj.exe"},
		{"bidi isolate", "a\u2066b\u2069c", "abc"},
		{"zero width", "ad\u200bmin\u200d\ufeff", "admin"},
		{"control", "line\nbreak\x00\x7f", "linebreak"},
		{"trim", "  spaced  ", "spaced"},
		{"empty stays empty", "\u202e\u200b", ""},
		{"truncate", string(bytes.Repeat([]byte("é"), 60)), string(bytes.Repeat([]byte("é"), 40))},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := identity.CleanName(tc.in); got != tc.want {
				t.Errorf("CleanName(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
