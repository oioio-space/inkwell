// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"crypto/sha256"
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// TestSealedTicketV2: a Sealed message carries the text of a ticket v2 with its pin, and still the text of a ticket v1;
// both seal to the same 2161 bytes, and a text that is no ticket is malformed (spec §8.4.2).
func TestSealedTicketV2(t *testing.T) {
	c := newSealCase(t)
	v2 := invite.TicketV2{Ticket: c.ticket, HostKeySHA256: sha256.Sum256([]byte("the host's ML-DSA key"))}
	sealed, err := invite.SealTicket(c.key.PublicKey(), c.t, c.k, v2.Text())
	if err != nil {
		t.Fatalf("SealTicket(ticket v2) = %v", err)
	}
	if len(sealed) != invite.SealedMessageSize || len(c.sealed) != invite.SealedMessageSize {
		t.Errorf("Sealed sizes %d (v2) and %d (v1), want %d each", len(sealed), len(c.sealed), invite.SealedMessageSize)
	}
	got, err := invite.OpenSealed(sealed, c.key, c.t, c.k)
	if err != nil {
		t.Fatalf("OpenSealed(ticket v2) = %v", err)
	}
	if got.Pin == nil || *got.Pin != v2.HostKeySHA256 {
		t.Fatalf("OpenSealed(ticket v2) pin = %v, want %x", got.Pin, v2.HostKeySHA256)
	}
	if again := (invite.TicketV2{Ticket: got.Ticket, HostKeySHA256: *got.Pin}).Text(); again != v2.Text() {
		t.Errorf("OpenSealed(ticket v2) = %q, want %q", again, v2.Text())
	}
	if _, err := invite.OpenSealedTicket(sealed, c.key, c.t, c.k); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("OpenSealedTicket(ticket v2) = %v, want ErrMalformed: it opens version 1 only", err)
	}

	v1, err := invite.OpenSealed(c.sealed, c.key, c.t, c.k)
	if err != nil || v1.Pin != nil || v1.Text() != c.ticket.Text() {
		t.Errorf("OpenSealed(ticket v1) = %q, pin %v, %v; want %q without a pin", v1.Text(), v1.Pin, err, c.ticket.Text())
	}
	if old, err := invite.OpenSealedTicket(c.sealed, c.key, c.t, c.k); err != nil || old.Text() != c.ticket.Text() {
		t.Errorf("OpenSealedTicket(ticket v1) = %q, %v", old.Text(), err)
	}

	for _, text := range []string{v2.Text() + "A", "inkwell2:AAAAAAAAAAAA", "not a ticket text"} {
		s, err := invite.SealTicket(c.key.PublicKey(), c.t, c.k, text)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := invite.OpenSealed(s, c.key, c.t, c.k); !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("OpenSealed(%.20q…) = %v, want ErrMalformed", text, err)
		}
	}
}
