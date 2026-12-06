// SPDX-License-Identifier: MPL-2.0

package conformance

import (
	"strings"
	"testing"
)

// Spec §8.4.8 (invitation v2 vectors): the reference runner fails a case whose verdict disagrees with the decoder,
// names an unknown error class, holds a context that is not strings, or names an end side other than host or
// joiner — a broken fixture is never a skipped check.
func TestInviteV2VerdictMismatchAndBrokenFixtures(t *testing.T) {
	for _, tc := range []struct {
		desc, id, verdict string
		fields            map[string]any
		want              string
	}{
		{"accepted input, verdict reject", "invite-v2-code-ok", "reject", nil, "expected reject, decoder accepted input"},
		{"refused input, verdict accept", "invite-v2-code-two-words", "accept", nil, "verdict accept: "},
		{"unknown error class", "invite-v2-code-two-words", "reject", map[string]any{"expect": map[string]string{"error": "nope"}}, "unknown error class"},
		{"wrong error class", "invite-v2-version-magic-wormhole", "reject", map[string]any{"expect": map[string]string{"error": "malformed"}}, "want class malformed"},
		{"context not strings", "invite-v2-pake-ok", "accept", map[string]any{"context": map[string]any{"own_pake_hex": 5}}, "is not a string"},
		{"context missing", "invite-v2-transcript", "accept", map[string]any{"context": nil}, "context"},
		{"sealed context missing", "invite-v2-sealed", "accept", map[string]any{"context": nil}, "context"},
		{"end side unknown", "invite-v2-end-done", "accept", map[string]any{"context": map[string]string{"side": "relay"}}, "context side"},
		{"end context missing", "invite-v2-end-done", "accept", map[string]any{"context": nil}, "context"},
	} {
		v := corpusVector(t, tc.id)
		err := Reference(with(t, v, tc.verdict, tc.fields))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: Reference(%s) = %v, want an error containing %q", tc.desc, tc.id, err, tc.want)
		}
	}
}
