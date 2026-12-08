// SPDX-License-Identifier: MPL-2.0

package bridge

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// Spec Annex A.1, kind 18 (WantAttest, webview to Go): the payload is `doc str16 (1–64)` and nothing else.
func TestWantRoundTripAndBounds(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		ok   bool
	}{
		{"empty", "", false},
		{"one byte", "d", true},
		{"64 bytes", strings.Repeat("d", 64), true},
		{"65 bytes", strings.Repeat("d", 65), false},
	} {
		b, err := EncodeWant(Want{Doc: tc.doc})
		if (err == nil) != tc.ok {
			t.Errorf("%s: EncodeWant error = %v, want ok = %v", tc.name, err, tc.ok)
			continue
		}
		if !tc.ok {
			if !errors.Is(err, ErrMalformed) {
				t.Errorf("%s: EncodeWant error = %v, want ErrMalformed", tc.name, err)
			}
			continue
		}
		got, err := DecodeWant(b)
		if err != nil || got.Doc != tc.doc {
			t.Errorf("%s: DecodeWant(EncodeWant) = %+v, %v, want %q", tc.name, got, err, tc.doc)
		}
	}
}

func TestDecodeWantRefusals(t *testing.T) {
	for name, b := range map[string][]byte{
		"no payload":     nil,
		"one byte":       {0},
		"empty document": {0, 0},
		"truncated":      {0, 5, 'a', 'b'},
		"trailing":       {0, 1, 'a', 0},
		"65 bytes":       append([]byte{0, 65}, strings.Repeat("d", 65)...),
	} {
		if _, err := DecodeWant(b); !errors.Is(err, ErrMalformed) {
			t.Errorf("DecodeWant(%s) error = %v, want ErrMalformed", name, err)
		}
	}
}

// A WantAttest envelope names a peer and carries a want; an Encode or a Decode refuses anything else.
func TestWantAttestEnvelope(t *testing.T) {
	payload, err := EncodeWant(Want{Doc: "doc"})
	if err != nil {
		t.Fatal(err)
	}
	e := Envelope{Kind: WantAttest, Peer: "peerA", Payload: payload}
	b, err := Encode(e)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Decode(b)
	if err != nil || got.Kind != WantAttest || got.Peer != "peerA" || string(got.Payload) != string(payload) {
		t.Errorf("Decode(Encode) = %+v, %v, want the envelope back", got, err)
	}
	if WantAttest.String() != "WantAttest" {
		t.Errorf("WantAttest.String() = %q", WantAttest.String())
	}
	for name, bad := range map[string]Envelope{
		"no peer":    {Kind: WantAttest, Payload: payload},
		"no payload": {Kind: WantAttest, Peer: "peerA"},
		"trailing":   {Kind: WantAttest, Peer: "peerA", Payload: append(slices.Clip(payload), 0)},
	} {
		if _, err := Encode(bad); !errors.Is(err, ErrMalformed) {
			t.Errorf("Encode(%s) error = %v, want ErrMalformed", name, err)
		}
	}
}
