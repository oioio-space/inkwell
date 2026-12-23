//go:build rdv4spec

package invite_test

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/invite"
)

// RDV4-4 and RDV4-5: the error frame's known reasons map to inkwell's own constants by exact equality after JSON
// decoding — « crowded » (the server reports a third side on the nameplate: magic-wormhole mailbox server protocol)
// gets its own text — while any other value (a case or affix variant, a non-string, a missing member) keeps RDV2's
// constant, the member is ignored on every other frame type, and no byte of the reason ever enters the chain
// (plan docs/plans/2026-12-23-rdv4-ticket-address-and-known-reasons.md, spec §8.4.4).
func TestRDV4_ErrorFrameKnownReasons(t *testing.T) {
	const crowded = "invite: rendezvous server: read: error frame: a third side was reported on the nameplate"
	const other = "invite: rendezvous server: read: error frame"
	for name, c := range map[string]struct {
		frames []string // sent in order; the last one ends the read loop
		want   string
	}{
		"crowded":        {[]string{`{"type":"error","error":"crowded"}`}, crowded},
		"escaped":        {[]string{`{"type":"error","error":"\u0063rowded"}`}, crowded},
		"marker reason":  {[]string{`{"type":"error","error":"` + rdvMarker + `"}`}, other},
		"almost crowded": {[]string{`{"type":"error","error":"crowded2"}`}, other},
		"prefix":         {[]string{`{"type":"error","error":"crowd"}`}, other},
		"spaced":         {[]string{`{"type":"error","error":" crowded"}`}, other},
		"case":           {[]string{`{"type":"error","error":"Crowded"}`}, other},
		"trailing":       {[]string{`{"type":"error","error":"crowded\n"}`}, other},
		"null":           {[]string{`{"type":"error","error":null}`}, other},
		"number":         {[]string{`{"type":"error","error":12345}`}, other},
		"object":         {[]string{`{"type":"error","error":{"a":1}}`}, other},
		"absent":         {[]string{`{"type":"error"}`}, other},
		"other frame": {[]string{
			`{"type":"ack","error":12345}`, // tolerated: the member is ignored outside the error frame
			`{"type":"error","error":"crowded"}`,
		}, crowded},
	} {
		t.Run(name, func(t *testing.T) {
			var then []byte
			for _, f := range c.frames {
				then = append(then, serverFrame(0x1, []byte(f))...)
			}
			url, _ := rawServer(t, func(r *http.Request) string {
				return switching(acceptKey(r.Header.Get("Sec-WebSocket-Key")), "")
			}, then)
			m := dialFake(t, url)
			err := invite.MailboxEndedWhy(m)
			if err == nil || err.Error() != c.want {
				t.Fatalf("the read loop ended with %v, want %q", err, c.want)
			}
			if !errors.Is(err, invite.ErrRendezvous) {
				t.Errorf("err = %v, want ErrRendezvous in its chain", err)
			}
			// The constants contain neither the marker nor the word fragment, so any trace is the server's.
			for _, text := range chainTexts(err) {
				if strings.Contains(text, rdvMarker) || strings.Contains(text, "crowd") {
					t.Errorf("an error text carries the reason's bytes: %q", text)
				}
			}
		})
	}
}
