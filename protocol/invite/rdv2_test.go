//go:build rdv2rspec

// SPDX-License-Identifier: MPL-2.0

package invite_test

// RDV2: the host makes a code only of a nameplate every joiner reads back (spec §8.4.1): 1 to 30 ASCII digits, 30 being
// 64 less three hyphens less the longest odd, even and odd words of the list. The rule is public and pure, so it lives
// here, beside NewCode and ParseCode, as CheckNameplate; internal/invite calls it before it claims the nameplate
// (plan docs/plans/2026-12-22-rdv2-handshake-error-text.md, « Design »). Freeze guard: the build tag of the first
// line, removed by the implementation (gates/RDV2.toml, criterion structure).

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// nameplateForm is the spec's form of an allocated nameplate, written independently of CheckNameplate.
var nameplateForm = regexp.MustCompile(`^[0-9]{1,30}$`)

// widest returns the three bytes whose words are the longest of their columns: odd, even, odd (spec §8.4.1).
func widest() (b [3]byte) {
	for i := range b {
		for x := range 256 {
			c := b
			c[i] = byte(x)
			if len(invite.NewCode("7", c)) > len(invite.NewCode("7", b)) {
				b = c
			}
		}
	}
	return b
}

// nameplateMakesCodes fails t unless every code of nameplate, the longest included, is read back by ParseCode with
// that nameplate.
func nameplateMakesCodes(t *testing.T, nameplate string) {
	t.Helper()
	for _, b := range [][3]byte{{}, {255, 255, 255}, widest()} {
		code := invite.NewCode(nameplate, b)
		np, got, err := invite.ParseCode(code)
		if err != nil || np != nameplate || got != b {
			t.Fatalf("ParseCode(%q) = %q, %v, %v; want %q, %v: an accepted nameplate gave a code no joiner reads",
				code, np, got, err, nameplate, b)
		}
	}
}

// TestCheckNameplate: the cases of docs/plans/drafts/rdv2/vectors.md (invite_v2_nameplate) and the bound itself: 30
// digits make a code of exactly 64 characters with the widest words, 31 can pass 64, so the bound is exact.
func TestCheckNameplate(t *testing.T) {
	for _, c := range []struct {
		id, in string
		ok     bool
	}{
		{"one", "7", true},
		{"zeros", "007", true},
		{"longest", strings.Repeat("9", 30), true},
		{"too-long", strings.Repeat("9", 31), false},
		{"empty", "", false},
		{"plus", "+42", false},
		{"minus", "-1", false},
		{"letter", "4a", false},
		{"space", " 7", false},
		{"newline", "7\n", false},
		{"hyphen", "7-8", false},
		{"arabic-indic", "\u0663", false},
		{"fullwidth", "\uff17", false},
	} {
		t.Run(c.id, func(t *testing.T) {
			err := invite.CheckNameplate(c.in)
			if (err == nil) != c.ok {
				t.Fatalf("CheckNameplate(%q) = %v, want accepted %v", c.in, err, c.ok)
			}
			if c.ok {
				nameplateMakesCodes(t, c.in)
				return
			}
			if !errors.Is(err, invite.ErrMalformed) {
				t.Errorf("CheckNameplate(%q) = %v, want ErrMalformed", c.in, err)
			}
			if c.in != "" && strings.Contains(err.Error(), c.in) {
				t.Errorf("the error %q quotes the nameplate, which is the server's", err)
			}
		})
	}
	if n := len(invite.NewCode(strings.Repeat("9", 30), widest())); n != invite.MaxCodeLen {
		t.Errorf("the widest code of 30 digits has %d characters, want exactly %d", n, invite.MaxCodeLen)
	}
}

// TestRepeatedMemberIsNotQuoted: a JSON member name the peer or the server chose (here in V, spec §8.4.2) never enters
// the text of the refusal, as wrapJSON already drops the decoder's text (spec §8.4.4; variant of RDV2's cause).
func TestRepeatedMemberIsNotQuoted(t *testing.T) {
	const marker = "rdv2-member-marker-07c3"
	err := invite.DecodeVersion([]byte(`{"app_versions":{"inkwell-invite":2},"` + marker + `":1,"` + marker + `":2}`))
	if !errors.Is(err, invite.ErrMalformed) {
		t.Fatalf("DecodeVersion = %v, want ErrMalformed (a repeated member)", err)
	}
	if want := "invite: malformed: JSON member repeated"; err.Error() != want {
		t.Errorf("DecodeVersion = %q, want %q (the member's name is the peer's: never quoted)", err, want)
	}
}

// FuzzCheckNameplate: CheckNameplate accepts exactly the spec's form, and every nameplate it accepts makes codes that
// ParseCode reads back.
func FuzzCheckNameplate(f *testing.F) {
	for _, s := range []string{"7", "007", strings.Repeat("9", 30), strings.Repeat("9", 31), "", "+42", "7\n", "\u0663"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		err := invite.CheckNameplate(s)
		if (err == nil) != nameplateForm.MatchString(s) {
			t.Fatalf("CheckNameplate(%q) = %v, the spec's form says %v", s, err, nameplateForm.MatchString(s))
		}
		if err == nil {
			nameplateMakesCodes(t, s)
		}
	})
}
