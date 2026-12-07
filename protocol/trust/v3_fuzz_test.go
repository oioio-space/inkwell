// SPDX-License-Identifier: MPL-2.0

package trust

import (
	"bytes"
	"encoding/binary"
	"testing"

	"github.com/oioio-space/inkwell/protocol/internal/testutil"
	"github.com/oioio-space/inkwell/protocol/sig"
)

// Spec §4.11.1, §4.11.8: hostile op bytes never panic, and an accepted op re-encodes to the same bytes.
func FuzzDecodeOpV3(f *testing.F) {
	for _, c := range casesOf(f, "hybrid.json", "trust_op_v3+verify") {
		f.Add(testutil.Unhex(f, c.Input))
	}
	for _, c := range casesOf(f, "hybrid.json", "trust_list") {
		for _, in := range c.Inputs {
			f.Add(testutil.Unhex(f, in))
		}
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		o, err := Decode(b)
		if err == nil && !bytes.Equal(Encode(o), b) {
			t.Fatalf("an accepted op v3 re-encodes to other bytes")
		}
	})
}

// Spec §4.12, §4.11.8: hostile attestation bytes never panic, and an accepted version 2 attestation re-encodes to the
// same bytes.
func FuzzDecodeAttestationV2(f *testing.F) {
	for _, c := range casesOf(f, "attest_v2.json", "attestation_v2+verify") {
		f.Add(testutil.Unhex(f, c.Input))
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		a, err := DecodeAttestation(b)
		if err != nil {
			return
		}
		// One attestation format: whatever decodes is version 2 with the composite sigalg (review 2026-12-07).
		if a.Version != attestV2Version || a.Sigalg != sig.SigalgComposite {
			t.Fatalf("an accepted attestation has version %d, sigalg %d; want 2 and %d", a.Version, a.Sigalg, sig.SigalgComposite)
		}
		if !bytes.Equal(EncodeAttestation(a), b) {
			t.Fatalf("an accepted attestation v2 re-encodes to other bytes")
		}
	})
}

// frames splits data into u16-length-prefixed chunks; a short tail is dropped.
func frames(data []byte) [][]byte {
	var out [][]byte
	for len(data) >= 2 {
		n := int(binary.BigEndian.Uint16(data))
		data = data[2:]
		if n > len(data) {
			break
		}
		out = append(out, data[:n])
		data = data[n:]
	}
	return out
}

// Spec §4.11.3, §4.11.5: a hybrid list fed arbitrary op sequences never panics, and what it stores is what a fresh
// replica stores from those ops alone: no op kept that K-1 or K-2 refuse when judged again from scratch.
func FuzzListV3Apply(f *testing.F) {
	var project ProjectID
	for _, c := range casesOf(f, "hybrid.json", "trust_list") {
		copy(project[:], testutil.Unhex(f, c.Context["project_hex"].(string)))
		var seed []byte
		for _, in := range c.Inputs {
			b := testutil.Unhex(f, in)
			seed = binary.BigEndian.AppendUint16(seed, uint16(len(b))) // #nosec G115 -- an op v3 is at most 16 KiB.
			seed = append(seed, b...)
		}
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, data []byte) {
		l := NewV3(project)
		for _, b := range frames(data) {
			if o, err := Decode(b); err == nil {
				_ = l.Apply(o)
			}
		}
		stored := l.Since(nil)
		again := NewV3(project)
		if _, err := again.ApplyAll(stored); err != nil {
			t.Fatalf("a fresh replica refuses stored ops: %v", err)
		}
		if again.Len() != l.Len() {
			t.Fatalf("a fresh replica stores %d of the %d stored ops", again.Len(), l.Len())
		}
	})
}
