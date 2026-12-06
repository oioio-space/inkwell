// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"strings"
	"testing"

	"filippo.io/edwards25519"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// TestParseCodeLength: a code is at most 64 characters (spec §8.4.2, « Code »), the 64th included.
func TestParseCodeLength(t *testing.T) {
	words := invite.NewCode("", [3]byte{1, 2, 3})
	code := strings.Repeat("7", invite.MaxCodeLen-len(words)) + words
	if np, b, err := invite.ParseCode(code); err != nil || len(code) != invite.MaxCodeLen || b != [3]byte{1, 2, 3} || len(np) == 0 {
		t.Errorf("ParseCode(%d characters) = %q, %v, %v; want accepted", len(code), np, b, err)
	}
	if _, _, err := invite.ParseCode("7" + code); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("ParseCode(%d characters) = %v, want ErrMalformed", len(code)+1, err)
	}
}

// TestDecodePakeBodyLength: a pake body is at most 256 hexadecimal characters (spec §8.4.2, « Corps »), the 256th
// included; JSON whitespace is allowed inside.
func TestDecodePakeBodyLength(t *testing.T) {
	g := edwards25519.NewGeneratorPoint()
	own := append([]byte{0x53}, g.Bytes()...)
	peer := append([]byte{0x53}, new(edwards25519.Point).Add(g, g).Bytes()...)
	head := `{"pake_v1":"` + hex.EncodeToString(peer) + `"`
	padded := func(n int) string { return hex.EncodeToString([]byte(head + strings.Repeat(" ", n-len(head)-1) + "}")) }
	if m, err := invite.DecodePakeBody(padded(128), own); err != nil || !bytes.Equal(m, peer) {
		t.Errorf("DecodePakeBody(256 characters) = %x, %v; want the peer's message", m, err)
	}
	if _, err := invite.DecodePakeBody(padded(129), own); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("DecodePakeBody(258 characters) = %v, want ErrMalformed", err)
	}
}

// TestDecodeVersionDepth: a member ignored by V (spec §8.4.2) may nest objects or arrays 16 levels deep, not 17: the
// JSON reader's bound on hostile input.
func TestDecodeVersionDepth(t *testing.T) {
	nest := func(open, closing string, levels int) string {
		return strings.Repeat(open, levels) + "1" + strings.Repeat(closing, levels)
	}
	for name, deep := range map[string]func(int) string{
		"arrays":  func(n int) string { return nest("[", "]", n) },
		"objects": func(n int) string { return nest(`{"a":`, "}", n) },
	} {
		v := func(levels int) []byte {
			return []byte(`{"app_versions":{"inkwell-invite":2},"x":` + deep(levels) + `}`)
		}
		// The member's value is at depth 1: 15 levels put the innermost number at depth 16.
		if err := invite.DecodeVersion(v(15)); err != nil {
			t.Errorf("%s: DecodeVersion(value at depth 16) = %v, want accepted", name, err)
		}
		if err := invite.DecodeVersion(v(16)); !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("%s: DecodeVersion(value at depth 17) = %v, want ErrMalformed", name, err)
		}
	}
}

// TestSealTicketTextBounds: the sealed text is 10 to 1024 bytes without a 0x00 (spec §8.4.2, « enc ‖ ct »), both
// bounds included.
func TestSealTicketTextBounds(t *testing.T) {
	c := newSealCase(t)
	for _, c2 := range []struct {
		text string
		ok   bool
	}{
		{text: strings.Repeat("a", 10), ok: true},
		{text: strings.Repeat("a", 1024), ok: true},
		{text: strings.Repeat("a", 9)},
		{text: strings.Repeat("a", 1025)},
		{text: "\x00" + strings.Repeat("a", 10)},
		{text: strings.Repeat("a", 10) + "\x00"},
	} {
		_, err := invite.SealTicket(c.key.PublicKey(), c.t, c.k, c2.text)
		if c2.ok != (err == nil) || (err != nil && !errors.Is(err, invite.ErrMalformed)) {
			t.Errorf("SealTicket(%d bytes, NUL at %d) = %v, want accepted %v", len(c2.text), strings.IndexByte(c2.text, 0), err, c2.ok)
		}
	}
}
