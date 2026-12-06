package gospake2

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"math/big"
	"os"
	"path/filepath"
	"testing"
)

// TestSymmetricMatchesPythonWithZeroTopByte replays the two exchanges of python-spake2 0.9 (what the magic-wormhole
// CLI uses) recorded in inkwell's protocol/testdata/spake2-python.json (from wormhole-william f4634821): an element
// whose 32-byte little-endian encoding ends in a zero byte, the shared element K in one, our message in the other.
// The unpatched module fails the « key » case (inkwell, docs/protocol/spec.md §8.4.1 and §8.4.6).
func TestSymmetricMatchesPythonWithZeroTopByte(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "protocol", "testdata", "spake2-python.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Identity string `json:"identity"`
		Vectors  []struct {
			ZeroTopByte string `json:"zero_top_byte"`
			Password    string `json:"password"`
			Scalar      string `json:"scalar"`
			OurMsg      string `json:"our_msg"`
			PeerMsg     string `json:"peer_msg"`
			Key         string `json:"key"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Vectors) != 2 {
		t.Fatalf("%d vectors, want 2", len(f.Vectors))
	}
	for _, v := range f.Vectors {
		t.Run(v.ZeroTopByte, func(t *testing.T) {
			x, ok := new(big.Int).SetString(v.Scalar, 10)
			if !ok {
				t.Fatalf("scalar %q", v.Scalar)
			}
			s := SPAKE2Symmetric(NewPassword(v.Password), NewIdentityS(f.Identity))
			s.setXyScalar(x)
			if got := hex.EncodeToString(s.Start()); got != v.OurMsg {
				t.Fatalf("message = %s, want %s", got, v.OurMsg)
			}
			peer, err := hex.DecodeString(v.PeerMsg)
			if err != nil {
				t.Fatal(err)
			}
			key, err := s.Finish(peer)
			if err != nil {
				t.Fatal(err)
			}
			if want, _ := hex.DecodeString(v.Key); !bytes.Equal(key, want) {
				t.Fatalf("key = %x, want %s", key, v.Key)
			}
		})
	}
}
