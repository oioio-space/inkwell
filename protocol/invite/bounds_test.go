// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"encoding/base32"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/protocol/invite"
)

// The bounds of the ticket text (spec §8.3) and of the lobby messages (spec §8.2), each tested at its edge: the
// largest value accepted is accepted, the next one refused.

// maxRaw is the largest ticket encoding whose text fits in MaxTextLen (spec §8.3).
const maxRaw = (invite.MaxTextLen - len("inkwell2:")) * 5 / 8

func rawLen(t *testing.T, text string) int {
	t.Helper()
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(text[len("inkwell2:"):]))
	if err != nil {
		t.Fatal(err)
	}
	return len(raw)
}

func addr(short string) string { return short + "/p2p/" + string(testHost) }

// TestTicketTextKeepsWhatFits: every address that fits is kept, in order, up to the text's bound, and the first
// one left out would not have fitted.
func TestTicketTextKeepsWhatFits(t *testing.T) {
	exact := false
	for last := 1; last <= 255; last++ {
		tk := sampleTicket()
		tk.Addrs = []string{addr("/" + strings.Repeat("a", 254)), addr("/" + strings.Repeat("b", last-1))}
		text := tk.Text()
		if len(text) > invite.MaxTextLen {
			t.Fatalf("last %d: Text() is %d bytes, want <= %d", last, len(text), invite.MaxTextLen)
		}
		got, err := invite.ParseTextV2(text)
		if err != nil {
			t.Fatalf("last %d: ParseText(Text()) = %v", last, err)
		}
		exact = exact || len(text) == invite.MaxTextLen
		if n := len(got.Addrs); n < len(tk.Addrs) {
			dropped := len(tk.Addrs[n]) - len("/p2p/"+string(testHost))
			if rawLen(t, text)+1+dropped <= maxRaw {
				t.Errorf("last %d: an address of %d bytes left out though %d bytes of room remain", last, dropped, maxRaw-rawLen(t, text))
			}
		}
	}
	if !exact {
		t.Error("no ticket text reached MaxTextLen exactly: the edge is not tested")
	}
}

// TestTicketTextLongestAddress: an address of 255 bytes, the longest, is kept.
func TestTicketTextLongestAddress(t *testing.T) {
	tk := sampleTicket()
	tk.Addrs = []string{addr("/" + strings.Repeat("a", 254))}
	got, err := invite.ParseTextV2(tk.Text())
	if err != nil || len(got.Addrs) != 1 || got.Addrs[0] != tk.Addrs[0] {
		t.Errorf("ParseText(Text()) with a 255-byte address = %v, %v; want it kept", got.Addrs, err)
	}
}

// TestTicketTextSixteenAddresses: 16 addresses, the most, are kept and parsed.
func TestTicketTextSixteenAddresses(t *testing.T) {
	tk := sampleTicket()
	tk.Addrs = nil
	for i := range 17 {
		tk.Addrs = append(tk.Addrs, addr("/ip4/10.0.0."+strings.Repeat("1", i%3+1)))
	}
	got, err := invite.ParseTextV2(tk.Text())
	if err != nil || len(got.Addrs) != 16 {
		t.Errorf("ParseText(Text()) of 17 addresses = %d addresses, %v; want 16", len(got.Addrs), err)
	}
}

// TestTicketTextAddressCharacters: an address is printable ASCII: '~' is, a space is not.
func TestTicketTextAddressCharacters(t *testing.T) {
	tk := sampleTicket()
	tk.Addrs = []string{addr("/dns/a~b")}
	if got, err := invite.ParseTextV2(tk.Text()); err != nil || len(got.Addrs) != 1 {
		t.Errorf("ParseText(an address with ~) = %v, %v; want it kept", got.Addrs, err)
	}
	tk.Addrs = []string{addr("/dns/a b")}
	if _, err := invite.ParseTextV2(tk.Text()); err == nil {
		t.Error("ParseText(an address with a space) = nil, want an error")
	}
}

// TestParseTextLengths: a text of exactly MaxTextLen parses, and so does one padded with spaces to twice that.
func TestParseTextLengths(t *testing.T) {
	var text string
	for last := 1; last <= 255 && len(text) != invite.MaxTextLen; last++ {
		tk := sampleTicket()
		tk.Addrs = []string{addr("/" + strings.Repeat("a", 254)), addr("/" + strings.Repeat("b", last-1))}
		text = tk.Text()
	}
	if len(text) != invite.MaxTextLen {
		t.Fatal("no ticket text of exactly MaxTextLen")
	}
	if _, err := invite.ParseTextV2(text); err != nil {
		t.Errorf("ParseText(a text of MaxTextLen) = %v", err)
	}
	padded := text + strings.Repeat(" ", invite.MaxTextLen)
	if _, err := invite.ParseTextV2(padded); err != nil {
		t.Errorf("ParseText(a text padded to twice MaxTextLen) = %v", err)
	}
	if _, err := invite.ParseTextV2(padded + " "); err == nil {
		t.Error("ParseText(longer than twice MaxTextLen) = nil, want an error")
	}
}

// TestTicketLatestExpiry: the latest expiry the text takes, 2^62 s, is accepted.
func TestTicketLatestExpiry(t *testing.T) {
	tk := sampleTicket()
	tk.Expires = time.Unix(1<<62, 0).UTC()
	if got, err := invite.ParseTextV2(tk.Text()); err != nil || !got.Expires.Equal(tk.Expires) {
		t.Errorf("ParseText(expiry 2^62 s) = %v, %v; want accepted", got.Expires, err)
	}
	tk.Expires = time.Unix(1<<62+1, 0).UTC()
	if _, err := invite.ParseTextV2(tk.Text()); err == nil {
		t.Error("ParseText(expiry 2^62 + 1 s) = nil, want an error")
	}
}

// TestReplyBounds: every registered reason decodes (1 to 4 and 6, §20.7), and only those (0, 5, once TooLarge and
// now reserved, and every unassigned value are refused); a Hello of three strings of 255 bytes, 769 bytes, decodes and
// one byte more is refused (§8.9.1). (The Welcome, which this test also bounded in the lobby 1.0.0, is a stream of its
// own since 2.0.0: TestWelcomeV2BoundsBeforeRead bounds it.)
func TestReplyBounds(t *testing.T) {
	for r := range 256 {
		_, err := invite.DecodeReply([]byte{byte(invite.ReplyRefused), byte(r)})
		valid := r >= int(invite.ReasonInvalid) && r <= int(invite.ReasonFailed) || r == int(invite.ReasonNoAnswer)
		if (err == nil) != valid {
			t.Errorf("DecodeReply(Refused %d) = %v, want valid %v", r, err, valid)
		}
	}
	if invite.ReasonNoAnswer != 6 {
		t.Errorf("ReasonNoAnswer = %d, want 6 (§20.7)", invite.ReasonNoAnswer)
	}
	hello := []byte{byte(invite.ReplyHello)}
	for range 3 {
		hello = append(append(hello, 255), strings.Repeat("m", 255)...)
	}
	if len(hello) != 769 || invite.MaxReply != 769 {
		t.Fatalf("the largest Hello is %d bytes and MaxReply %d, want 769 (1 + 3 x 256)", len(hello), invite.MaxReply)
	}
	if rep, err := invite.DecodeReply(hello); err != nil || len(rep.Name) != 255 {
		t.Errorf("DecodeReply(Hello of 769 bytes) = %d-byte name, %v, want accepted", len(rep.Name), err)
	}
	if _, err := invite.DecodeReply(append(hello, 0)); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("DecodeReply(Hello of 770 bytes) = %v, want ErrMalformed", err)
	}
}

// TestRetryAttemptsBound: a fourth attempt is the last, even with time left (an Ask), and no attempt is not one.
func TestRetryAttemptsBound(t *testing.T) {
	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, invite.RetryAttempts, 0); n.Action != invite.ActionStop {
		t.Errorf("IV-5: NextAttempt after the 4th attempt of an Ask at 0 s = %+v, want stop", n)
	}
	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, invite.RetryAttempts-1, 0); n.Action != invite.ActionRetry {
		t.Errorf("IV-5: NextAttempt after the 3rd attempt of an Ask at 0 s = %+v, want a retry", n)
	}
	if n := invite.NextAttempt(invite.KindAsk, invite.ResultTransport, 0, 0); n.Action != invite.ActionStop {
		t.Errorf("IV-5: NextAttempt after no attempt = %+v, want stop", n)
	}
}

// TestEncodeKeepsALongestName: a name of exactly 255 bytes, the longest, is written as it is, even when it does not
// start as valid UTF-8; only a longer one is cut (at a rune boundary).
func TestEncodeKeepsALongestName(t *testing.T) {
	name := "\xff" + strings.Repeat("a", 254)
	b := invite.Request{Kind: invite.KindAsk, Name: name}.Encode()
	if len(b) != 2+255 || b[1] != 255 || string(b[2:]) != name {
		t.Errorf("Encode(Ask with a 255-byte name) = %d bytes, length byte %d; want the name kept", len(b), b[1])
	}
}
