package project

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"os"
	"testing"
)

// TestOwnedRecordSwapMark (spec §14 point 8): the record of a path carries the write-ahead swap
// mark of a projection write. A mark Go writes decodes and encodes back to its bytes, for an owned,
// a retired and an unowned path; names that are not 26 base32 characters, two equal names and a
// bad hash are refused (the swap vectors of testdata/owned.json).
func TestOwnedRecordSwapMark(t *testing.T) {
	m := &swapMark{Temp: rand.Text(), Aside: rand.Text(), Next: hashOf([]byte("new")), Point: json.RawMessage(`["h"]`)}
	for _, rec := range []ownedRec{
		{Path: "a.md", Hash: hashOf([]byte("old")), Point: json.RawMessage(`["g"]`), Swap: m},
		{Path: "d/a.png", Hash: hashOf([]byte("old")), Retired: true, Swap: m},
		{Path: "a.md", Unowned: true, Swap: m},
	} {
		data, err := encodeOwnedRec(rec)
		if err != nil {
			t.Fatal(err)
		}
		got, err := decodeOwnedRec(data)
		if err != nil {
			t.Fatalf("decodeOwnedRec(%s) = %v", data, err)
		}
		again, err := encodeOwnedRec(got)
		if err != nil || !bytes.Equal(again, data) {
			t.Errorf("record %s encodes back to %s, %v", data, again, err)
		}
		if s := got.Swap; s == nil || s.Temp != m.Temp || s.Aside != m.Aside || s.Next != m.Next || !bytes.Equal(s.Point, m.Point) {
			t.Errorf("decoded mark %+v, want %+v", got.Swap, m)
		}
	}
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
	var valid, refused int
	for _, c := range v.Cases {
		if c.Group != "swap" {
			continue
		}
		rec, err := decodeOwnedRec([]byte(c.Record))
		if (err == nil) != c.Valid {
			t.Errorf("%s: decodeOwnedRec = %+v, %v; want valid=%t", c.Name, rec, err, c.Valid)
			continue
		}
		if err != nil {
			refused++
			continue
		}
		valid++
		if got, err := encodeOwnedRec(rec); err != nil || string(got) != c.Canonical {
			t.Errorf("%s: encodeOwnedRec = %s, %v; want %s", c.Name, got, err, c.Canonical)
		}
	}
	if valid < 4 || refused < 6 {
		t.Errorf("swap vectors: %d valid, %d refused; want at least 4 and 6", valid, refused)
	}
}
