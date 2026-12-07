// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// TestSealedTicketV2: a Sealed message carries the text of a ticket v2 with its pin, in exactly 2161 bytes; a text that
// is no ticket, a ticket text with a byte too many, and the text of a ticket of version 1 are malformed (spec §8.4.2).
func TestSealedTicketV2(t *testing.T) {
	c := newSealCase(t)
	v2 := c.ticket
	if len(c.sealed) != invite.SealedMessageSize {
		t.Errorf("Sealed size %d, want %d", len(c.sealed), invite.SealedMessageSize)
	}
	got, err := invite.OpenSealed(c.sealed, c.key, c.t, c.k)
	if err != nil {
		t.Fatalf("OpenSealed(ticket v2) = %v", err)
	}
	if got.HostKeySHA256 != v2.HostKeySHA256 || got.Text() != v2.Text() {
		t.Errorf("OpenSealed(ticket v2) = %q, pin %x; want %q, pin %x", got.Text(), got.HostKeySHA256, v2.Text(), v2.HostKeySHA256)
	}

	for _, text := range []string{v2.Text() + "A", "inkwell2:AAAAAAAAAAAA", "inkwell1:" + v2.Text()[len("inkwell2:"):], "not a ticket text"} {
		s, err := invite.SealTicket(c.key.PublicKey(), c.t, c.k, text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := invite.OpenSealed(s, c.key, c.t, c.k); !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("OpenSealed(%.20q…) = %v, want ErrMalformed", text, err)
		}
	}
}
