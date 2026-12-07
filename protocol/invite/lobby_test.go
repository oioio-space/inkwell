// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// The replies a host sends on a stream of its own kind: Hello and Refused. The Welcome of lobby 2.0.0 is not a Reply:
// it has its own stream (§8.9.3, welcome2_test.go), and the requests are RequestV2 (lobby2_test.go).
func TestReplyRoundTrip(t *testing.T) {
	for _, rep := range []invite.Reply{
		{Kind: invite.ReplyHello, Machine: "laptop", Title: "Mon livre"},
		{Kind: invite.ReplyRefused, Reason: invite.ReasonDeclined},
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
		"refused extra": {byte(invite.ReplyRefused), byte(invite.ReasonInvalid), 0},
	} {
		if _, err := invite.DecodeReply(b); !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("DecodeReply(%s) = %v, want ErrMalformed", name, err)
		}
	}
}

func FuzzReplyDecode(f *testing.F) {
	f.Add(invite.Reply{Kind: invite.ReplyHello, Machine: "m", Title: "t"}.Encode())
	f.Add(invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonBusy}.Encode())
	f.Add([]byte{byte(invite.ReplyWelcome), 0xff, 0xff, 0xff, 0xff})
	f.Fuzz(func(t *testing.T, b []byte) {
		if rep, err := invite.DecodeReply(b); err == nil {
			again, err := invite.DecodeReply(rep.Encode())
			if err != nil || !cmp.Equal(rep, again) {
				t.Fatalf("reply does not round-trip: %+v then %+v, %v", rep, again, err)
			}
		}
	})
}
