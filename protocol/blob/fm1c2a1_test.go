//go:build fm1c2a1spec

// SPDX-License-Identifier: MPL-2.0

package blob_test

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/oioio-space/inkwell/protocol/blob"
)

// FO-1 (docs/protocol/spec.md §4.10.3): the ranked node ids of protocol/vectors/blobnode.json. Rank 1 is BN-2's form,
// byte for byte; rank 0 has no id. The runner of protocol/conformance reads the same vectors (context `rank`).
func TestFM1c2a1RankedNodeIDVectors(t *testing.T) {
	raw, err := os.ReadFile("../vectors/blobnode.json")
	if err != nil {
		t.Fatal(err)
	}
	var corpus struct {
		Vectors []struct {
			ID      string `json:"id"`
			Context struct {
				ProjectIDHex string  `json:"project_id_hex"`
				HashHex      string  `json:"hash_hex"`
				Path         string  `json:"path"`
				Rank         *uint32 `json:"rank"`
				Size         int64   `json:"size"`
			} `json:"context"`
			Expect struct {
				NodeID string `json:"node_id"`
				Reason string `json:"reason"`
			} `json:"expect"`
		} `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &corpus); err != nil {
		t.Fatal(err)
	}
	ran := 0
	for _, v := range corpus.Vectors {
		if v.Context.Rank == nil {
			continue
		}
		ran++
		t.Run(v.ID, func(t *testing.T) {
			var project [32]byte
			if _, err := hex.Decode(project[:], []byte(v.Context.ProjectIDHex)); err != nil {
				t.Fatal(err)
			}
			hash, err := blob.ParseHash(blob.HashPrefix + v.Context.HashHex)
			if err != nil {
				t.Fatal(err)
			}
			c := blob.Content{Hash: hash, Size: v.Context.Size}
			got, err := blob.NodeIDAt(project, c, v.Context.Path, *v.Context.Rank)
			if v.Expect.Reason != "" {
				ce, ok := errors.AsType[*blob.ContentError](err)
				if !ok || ce.Reason != v.Expect.Reason || got != "" {
					t.Fatalf("NodeIDAt = %q, %v; want the refusal %s", got, err, v.Expect.Reason)
				}
				return
			}
			if err != nil || got != v.Expect.NodeID {
				t.Fatalf("NodeIDAt = %q, %v; want %s", got, err, v.Expect.NodeID)
			}
			if *v.Context.Rank == 1 {
				if today, err := blob.NodeID(project, c, v.Context.Path); err != nil || today != got {
					t.Errorf("rank 1 = %s, NodeID = %s, %v: today's bytes changed", got, today, err)
				}
			}
		})
	}
	if ran < 5 {
		t.Fatalf("%d ranked vectors in blobnode.json, want at least 5", ran)
	}
}

// FO-1: the fields before the path have a fixed width, so two different entries never hash the same bytes: no two
// (rank, path) pairs give one id, whatever bytes the path holds.
func FuzzFM1c2a1RankedNodeID(f *testing.F) {
	f.Add(uint32(2), "a.png", uint32(3), "a.png")
	f.Add(uint32(2), "\x00\x00\x00\x03a.png", uint32(2), "a.png")
	f.Add(uint32(1), "\x00\x00\x00\x02a.png", uint32(2), "a.png")
	f.Fuzz(func(t *testing.T, rankA uint32, pathA string, rankB uint32, pathB string) {
		c := blob.Content{Hash: blob.HashOf([]byte("abc")), Size: 3}
		a, errA := blob.NodeIDAt([32]byte{1}, c, pathA, rankA)
		b, errB := blob.NodeIDAt([32]byte{1}, c, pathB, rankB)
		if (errA != nil) != (rankA == 0 || pathA == "") || (errB != nil) != (rankB == 0 || pathB == "") {
			t.Fatalf("NodeIDAt(%d, %q) = %v, NodeIDAt(%d, %q) = %v", rankA, pathA, errA, rankB, pathB, errB)
		}
		if errA != nil || errB != nil {
			return
		}
		if (a == b) != (rankA == rankB && pathA == pathB) {
			t.Fatalf("(%d, %q) and (%d, %q) give %s and %s", rankA, pathA, rankB, pathB, a, b)
		}
		if !blob.ValidNodeID(a) {
			t.Fatalf("%q is no node id", a)
		}
	})
}
