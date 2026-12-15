package project

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// FD-4 (review round 1, items 4 and 5): the record of an owned path holds the pending claim
// (claimedDoc), the write-ahead mark (nodeWritten) and the retired state, in the bytes
// testdata/owned.json fixes.
func TestOwnedRecordVectors(t *testing.T) {
	raw, err := os.ReadFile("testdata/owned.json")
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Cases []struct {
			Name      string `json:"name"`
			Group     string `json:"group"`
			Record    string `json:"record"`
			Valid     bool   `json:"valid"`
			Canonical string `json:"canonical"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) == 0 {
		t.Fatal("no vectors")
	}
	// Each group of vectors ("" for the record's own fields) shows both sides of the decoder.
	sides := map[string][2]int{}
	for _, c := range v.Cases {
		n := sides[c.Group]
		if c.Valid {
			n[0]++
		} else {
			n[1]++
		}
		sides[c.Group] = n
	}
	for g, n := range sides {
		if n[0] == 0 || n[1] == 0 {
			t.Errorf("group %q: %d valid and %d refused vectors, want at least one of each", g, n[0], n[1])
		}
	}
	for _, c := range v.Cases {
		t.Run(c.Name, func(t *testing.T) {
			rec, err := decodeOwnedRec([]byte(c.Record))
			if (err == nil) != c.Valid {
				t.Fatalf("decodeOwnedRec = %v, want valid=%t", err, c.Valid)
			}
			if err != nil {
				return
			}
			got, err := encodeOwnedRec(rec)
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != c.Canonical {
				t.Errorf("encodeOwnedRec = %s, want %s", got, c.Canonical)
			}
		})
	}
}

// FD-4: whatever bytes a record holds, a record the decoder accepts encodes back to bytes that
// decode to the same record, and one it refuses never panics.
func FuzzDecodeOwnedRecord(f *testing.F) {
	raw, err := os.ReadFile("testdata/owned.json")
	if err != nil {
		f.Fatal(err)
	}
	var v struct {
		Cases []struct {
			Record string `json:"record"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &v); err != nil {
		f.Fatal(err)
	}
	for _, c := range v.Cases {
		f.Add([]byte(c.Record))
	}
	_, id := blobClaim(f, "a.png", []byte("png"))
	f.Add([]byte(`{"path":"a.png","hash":"` + hashOf([]byte("png")) + `","claimed":true,"claimedDoc":"` + id + `"}`))
	f.Add([]byte(`{"path":"a.png","claimedDoc":"abc|blake3:00:3"}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		rec, err := decodeOwnedRec(data)
		if err != nil {
			return
		}
		if strings.Contains(rec.ClaimedDoc, blobIDSep) && !validBlobIdentity(rec.ClaimedDoc) { // BN-3
			t.Fatalf("decodeOwnedRec accepted the claim identity %q", rec.ClaimedDoc)
		}
		if ValidatePath(rec.Path) != nil || (rec.NodeWritten && rec.ClaimedDoc == "") || (rec.Retired && rec.ClaimedDoc != "") {
			t.Fatalf("decodeOwnedRec accepted %+v", rec)
		}
		enc, err := encodeOwnedRec(rec)
		if err != nil {
			t.Fatal(err)
		}
		again, err := decodeOwnedRec(enc)
		if err != nil {
			t.Fatalf("a record the encoder wrote is refused: %v (%s)", err, enc)
		}
		enc2, err := encodeOwnedRec(again)
		if err != nil || string(enc2) != string(enc) {
			t.Fatalf("encoding is not stable: %s then %s (%v)", enc, enc2, err)
		}
	})
}
