// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// The replies a host sends on a stream of its own kind: Hello and Refused. The Welcome of lobby 2.0.0 is not a Reply:
// it has its own stream (§8.9.3, welcome2_test.go), and the requests are RequestV2 (lobby2_test.go).
func TestReplyRoundTrip(t *testing.T) {
	for _, rep := range []invite.Reply{
		{Kind: invite.ReplyHello, Machine: "laptop", Title: "Mon livre", Name: "Marc"},
		{Kind: invite.ReplyHello, Machine: "laptop", Title: "Mon livre"},
		{Kind: invite.ReplyHello, Machine: "laptop", Title: "Mon livre", Name: strings.Repeat("é", 127) + "a"},
		{Kind: invite.ReplyRefused, Reason: invite.ReasonDeclined},
		{Kind: invite.ReplyRefused, Reason: invite.ReasonNoAnswer},
	} {
		got, err := invite.DecodeReply(rep.Encode())
		if err != nil || !cmp.Equal(rep, got) {
			t.Errorf("DecodeReply(%+v) = %+v, %v", rep, got, err)
		}
	}
}

func TestReplyDecodeRejects(t *testing.T) {
	for name, b := range map[string][]byte{
		"empty":         nil,
		"unknown kind":  {0x7f},
		"welcome":       {byte(invite.ReplyWelcome), 0, 0, 0, 1},
		"no reason":     {byte(invite.ReplyRefused)},
		"bad reason":    {byte(invite.ReplyRefused), 99},
		"hello bad":     {byte(invite.ReplyHello), 3, 'a'},
		"hello no name": {byte(invite.ReplyHello), 1, 'm', 1, 't'},
		"reason 5":      {byte(invite.ReplyRefused), 5},
		"refused extra": {byte(invite.ReplyRefused), byte(invite.ReasonInvalid), 0},
	} {
		if _, err := invite.DecodeReply(b); !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("DecodeReply(%s) = %v, want ErrMalformed", name, err)
		}
	}
}

func FuzzReplyDecode(f *testing.F) {
	f.Add(invite.Reply{Kind: invite.ReplyHello, Machine: "m", Title: "t", Name: "n"}.Encode())
	f.Add(invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonNoAnswer}.Encode())
	f.Add(invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonBusy}.Encode())
	f.Add([]byte{byte(invite.ReplyWelcome), 0xff, 0xff, 0xff, 0xff})
	maxHello := []byte{byte(invite.ReplyHello)}
	for range 3 {
		maxHello = append(append(maxHello, 255), strings.Repeat("m", 255)...)
	}
	f.Add(maxHello)            // the largest Hello, 769 bytes
	f.Add(append(maxHello, 0)) // and one byte more
	f.Add([]byte{byte(invite.ReplyHello), 1, 'm', 1, 't', 2, 0xff, 0xfe})
	f.Fuzz(func(t *testing.T, b []byte) {
		if rep, err := invite.DecodeReply(b); err == nil {
			again, err := invite.DecodeReply(rep.Encode())
			if err != nil || !cmp.Equal(rep, again) {
				t.Fatalf("reply does not round-trip: %+v then %+v, %v", rep, again, err)
			}
		}
	})
}

// TestCleanNameRule: the normative cleaning of a name (§8.9.1 « Nettoyage d'un nom »): letters (L*), decimal digits
// (Nd), the space and "-_.[]" are kept, everything else goes; the spaces at both ends go; at most 40 code points (not
// bytes), the spaces at the end going again after the cut; the result may be empty.
func TestCleanNameRule(t *testing.T) {
	for _, tc := range []struct{ name, in, want string }{
		{"plain", "Marc", "Marc"},
		{"spaces at both ends", "  Marc  ", "Marc"},
		{"inner space kept", "Marc Dupont", "Marc Dupont"},
		{"allowed punctuation", "a-b_c.d[e]f", "a-b_c.d[e]f"},
		{"other punctuation", "a'b\"c,d;e!f", "abcdef"},
		{"control and override", "  \u202eMarc\x07  ", "Marc"},
		{"zero width", "\u200b\u200b", ""},
		{"mark removed", "e\u0301", "e"},
		{"accent kept", "Zoé", "Zoé"},
		{"decimal digits of every script", "7٣", "7٣"},
		{"other numbers", "a½b²c", "abc"},
		{"symbols and emoji", "a€b😀c", "abc"},
		{"tab and newline", "a\tb\nc", "abc"},
		{"empty", "", ""},
		{"40 code points kept", strings.Repeat("é", 40), strings.Repeat("é", 40)},
		{"41 code points cut at 40, not at 40 bytes", strings.Repeat("é", 41), strings.Repeat("é", 40)},
		{"space left at the cut goes", strings.Repeat("a", 39) + " b", strings.Repeat("a", 39)},
		{"spaces then letters", strings.Repeat(" ", 3) + strings.Repeat("a", 45), strings.Repeat("a", 40)},
	} {
		if got := invite.CleanName(tc.in); got != tc.want {
			t.Errorf("CleanName(%s) = %q, want %q", tc.name, got, tc.want)
		}
	}
}
