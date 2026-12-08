// SPDX-License-Identifier: MPL-2.0

package attestwant_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/attestwant"
	"github.com/oioio-space/inkwell/protocol/conformance"
)

// Spec §8.7 « Demande d'attestations »: the body of the frame is the raw document, 1 to 64 bytes (§5.2).
func TestBodyBounds(t *testing.T) {
	for _, tc := range []struct {
		name string
		doc  string
		ok   bool
	}{
		{"empty", "", false},
		{"one byte", "d", true},
		{"typical", "4NMNnkMhL8jXrdJ9jamS58PAVdXu", true},
		{"64 bytes", strings.Repeat("d", 64), true},
		{"65 bytes", strings.Repeat("d", 65), false},
	} {
		body, err := attestwant.EncodeBody(tc.doc)
		if (err == nil) != tc.ok {
			t.Errorf("%s: EncodeBody error = %v, want ok = %v", tc.name, err, tc.ok)
			continue
		}
		if !tc.ok {
			if !errors.Is(err, attestwant.ErrMalformed) {
				t.Errorf("%s: EncodeBody error = %v, want ErrMalformed", tc.name, err)
			}
			if _, err := attestwant.DecodeBody([]byte(tc.doc)); !errors.Is(err, attestwant.ErrMalformed) {
				t.Errorf("%s: DecodeBody error = %v, want ErrMalformed", tc.name, err)
			}
			continue
		}
		got, err := attestwant.DecodeBody(body)
		if err != nil || got != tc.doc {
			t.Errorf("%s: DecodeBody(EncodeBody) = %q, %v, want %q", tc.name, got, err, tc.doc)
		}
	}
}

// Spec §16.1 (ATTEST_WANT row): 64 sent and 128 served per peer per 15 s, with a bucket that starts full and regains
// its capacity per period.
func TestMeters(t *testing.T) {
	t0 := time.Unix(1000, 0)
	for _, tc := range []struct {
		name string
		m    *attestwant.Meter
		cap  int
	}{
		{"sent", attestwant.NewSentMeter(), transport.AttestWantSentPerPeriod},
		{"served", attestwant.NewServedMeter(), transport.AttestWantServedPerPeriod},
	} {
		for i := range tc.cap {
			if !tc.m.Allow(t0) {
				t.Fatalf("%s: want %d of %d refused", tc.name, i+1, tc.cap)
			}
		}
		if tc.m.Allow(t0.Add(time.Millisecond)) {
			t.Errorf("%s: want %d allowed in the same period", tc.name, tc.cap+1)
		}
		if tc.m.Allow(t0.Add(-time.Hour)) {
			t.Errorf("%s: a time before the last one gave a token back", tc.name)
		}
		if !tc.m.Allow(t0.Add(attestwant.Period + time.Second)) {
			t.Errorf("%s: no token a period later", tc.name)
		}
		// Idle for ever: the bucket never holds more than its capacity.
		later := t0.Add(24 * time.Hour)
		n := 0
		for tc.m.Allow(later) {
			n++
		}
		if n != tc.cap {
			t.Errorf("%s: %d wants after a long idle, want %d", tc.name, n, tc.cap)
		}
	}
}

// Spec §16.1: served = 2 × sent, so an honest peer that sends within its cap is never ignored.
func TestServedIsTwiceSent(t *testing.T) {
	if transport.AttestWantServedPerPeriod != 2*transport.AttestWantSentPerPeriod {
		t.Errorf("served %d, want twice sent %d", transport.AttestWantServedPerPeriod, transport.AttestWantSentPerPeriod)
	}
}

// Spec §8.7 and §16.1: the corpus vectors/attestwant.json is this package's normative test, run here as well as in
// protocol/conformance, so that mutation testing of this package sees it.
func TestCorpus(t *testing.T) {
	results, err := conformance.Run(conformance.StepFromEnv(), func(v conformance.Vector) error {
		if v.File != "attestwant.json" {
			return nil
		}
		return conformance.Reference(v)
	})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range results {
		if r.Vector.File != "attestwant.json" {
			continue
		}
		n++
		if !r.Passed {
			t.Errorf("%s: %v", r.Vector.ID, r.Err)
		}
	}
	if n == 0 {
		t.Fatal("no attestwant vector")
	}
}
