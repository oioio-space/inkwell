package identity_test

import (
	"crypto/ed25519"
	"encoding/hex"
	"encoding/json"
	"testing"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

func fixedKey() ed25519.PublicKey {
	seed := make([]byte, ed25519.SeedSize)
	for i := range seed {
		seed[i] = byte(i)
	}
	return ed25519.NewKeyFromSeed(seed).Public().(ed25519.PublicKey)
}

// TestFingerprintV2Vectors (spec §8.9.6, §8.9.8): every fingerprint_v2 case of fingerprint.json, through the application's
// cached function, called twice (the second call is served from the cache): the same four English words.
func TestFingerprintV2Vectors(t *testing.T) {
	data, err := vectors.FS.ReadFile("fingerprint.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Vectors []struct {
			ID       string `json:"id"`
			Decoder  string `json:"decoder"`
			InputHex string `json:"input_hex"`
			Expect   struct {
				WordsEN [4]string `json:"words_en"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, v := range doc.Vectors {
		if v.Decoder != "fingerprint_v2" {
			continue
		}
		n++
		t.Run(v.ID, func(t *testing.T) {
			in, err := hex.DecodeString(v.InputHex)
			if err != nil || len(in) != ed25519.PublicKeySize+protocol.BoundKeyBytes {
				t.Fatalf("input_hex: %d bytes, %v", len(in), err)
			}
			id, key := ed25519.PublicKey(in[:ed25519.PublicKeySize]), in[ed25519.PublicKeySize:]
			for _, pass := range []string{"first", "again"} {
				if got := identity.FingerprintV2(id, key); got != v.Expect.WordsEN {
					t.Errorf("FingerprintV2(%s, %s) = %q, want %q", v.ID, pass, got, v.Expect.WordsEN)
				}
			}
		})
	}
	if n != 4 {
		t.Errorf("%d fingerprint_v2 cases in fingerprint.json, want 4", n)
	}
}
