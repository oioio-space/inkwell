package project

import (
	"encoding/json"
	"os"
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
	f.Fuzz(func(t *testing.T, data []byte) {
		rec, err := decodeOwnedRec(data)
		if err != nil {
			return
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
