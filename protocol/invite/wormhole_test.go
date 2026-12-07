// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"testing"
	"time"

	"filippo.io/edwards25519"

	transport "github.com/oioio-space/inkwell/protocol"
	"github.com/oioio-space/inkwell/protocol/conformance"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// TestInviteV2Vectors runs every invite_v2_* case of vectors/invite.json through the reference decoders of
// protocol/conformance (this package's code), whatever the migration step: spec §8.4.8.
func TestInviteV2Vectors(t *testing.T) {
	mine := func(v conformance.Vector) bool {
		return v.File == "invite.json" && strings.HasPrefix(v.Decoder, "invite_v2_")
	}
	results, err := conformance.Run(conformance.StepFromEnv(), func(v conformance.Vector) error {
		if !mine(v) {
			return nil
		}
		return conformance.Reference(v)
	})
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, r := range results {
		if !mine(r.Vector) {
			continue
		}
		n++
		if !r.Passed {
			t.Errorf("%s: %v", r.Vector.ID, r.Err)
		}
	}
	if n < 80 {
		t.Fatalf("invite.json has %d invite_v2 cases, want at least 80", n)
	}
}

// v2Ticket is a valid ticket whose text the tests seal.
func v2Ticket(t testing.TB) invite.TicketV2 {
	t.Helper()
	var p trust.ProjectID
	p[0] = 7
	host := transport.PeerID("12D3KooWD3eckifWpRn9wQpMG9R9hX3sD158z7EqHWmweQAJU5SA")
	return invite.TicketV2{
		Expires: time.Unix(1764943200, 0).UTC(), Host: host, Project: p,
		Secret: [16]byte{1, 2, 3}, Role: trust.RoleWriter,
		Addrs: []string{"/ip4/192.0.2.7/udp/7419/quic-v1/p2p/" + string(host)}, HostKeySHA256: sha256.Sum256([]byte("the host's ML-DSA key")),
	}
}

type sealCase struct {
	key    *invite.JoinerKey
	t, k   []byte
	sealed []byte
	ticket invite.TicketV2
}

func newSealCase(t *testing.T) sealCase {
	t.Helper()
	key, err := invite.NewJoinerKey(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		t.Fatal(err)
	}
	tr := invite.Transcript("7", "0a1b2c3d4e", "f9e8d7c6b5", bytes.Repeat([]byte{0x53}, 33), bytes.Repeat([]byte{0x54}, 33), key.PublicKey())
	k := bytes.Repeat([]byte{5}, 32)
	tk := v2Ticket(t)
	sealed, err := invite.SealTicket(key.PublicKey(), tr[:], k, tk.Text())
	if err != nil {
		t.Fatal(err)
	}
	return sealCase{key: key, t: tr[:], k: k, sealed: sealed, ticket: tk}
}

// TestSealTicketRoundTrip: Seal then Open under the joiner's key, T and K give the ticket back, in a Sealed
// message of exactly 2161 bytes (spec §8.4.2).
func TestSealTicketRoundTrip(t *testing.T) {
	c := newSealCase(t)
	if len(c.sealed) != invite.SealedMessageSize {
		t.Fatalf("Sealed is %d bytes, want %d", len(c.sealed), invite.SealedMessageSize)
	}
	got, err := invite.OpenSealed(c.sealed, c.key, c.t, c.k)
	if err != nil {
		t.Fatal(err)
	}
	if got.Text() != c.ticket.Text() {
		t.Errorf("opened ticket %q, want %q", got.Text(), c.ticket.Text())
	}
}

// TestOpenSealedRefusesTamperedKEMCiphertext: a byte of enc changed (ML-KEM part, then X25519 part).
func TestOpenSealedRefusesTamperedKEMCiphertext(t *testing.T) {
	c := newSealCase(t)
	for _, i := range []int{1 + 10, 1 + 1088 + 5} {
		b := bytes.Clone(c.sealed)
		b[i] ^= 0x80
		if _, err := invite.OpenSealed(b, c.key, c.t, c.k); !errors.Is(err, invite.ErrSealedTicket) {
			t.Errorf("enc byte %d changed: err = %v, want ErrSealedTicket", i, err)
		}
	}
}

// TestOpenSealedRefusesOtherTranscript: the Sealed of another exchange (another T) does not open.
func TestOpenSealedRefusesOtherTranscript(t *testing.T) {
	c := newSealCase(t)
	other := bytes.Clone(c.t)
	other[0] ^= 1
	if _, err := invite.OpenSealed(c.sealed, c.key, other, c.k); !errors.Is(err, invite.ErrSealedTicket) {
		t.Errorf("other transcript: err = %v, want ErrSealedTicket", err)
	}
}

// TestOpenSealedNeedsK: the X-Wing key alone, without K (another PSK), does not open the Sealed (mode_psk).
func TestOpenSealedNeedsK(t *testing.T) {
	c := newSealCase(t)
	if _, err := invite.OpenSealed(c.sealed, c.key, c.t, bytes.Repeat([]byte{6}, 32)); !errors.Is(err, invite.ErrSealedTicket) {
		t.Errorf("other K: err = %v, want ErrSealedTicket", err)
	}
}

// TestDecodePakeRefusesReflectedOrUntagged: m equal to ours, or m[0] != 0x53, is malformed (spec §8.4.2).
func TestDecodePakeRefusesReflectedOrUntagged(t *testing.T) {
	g := edwards25519.NewGeneratorPoint()
	own := append([]byte{0x53}, g.Bytes()...)
	peer := append([]byte{0x53}, new(edwards25519.Point).Add(g, g).Bytes()...)
	body := invite.PakeBody
	if _, err := invite.DecodePakeBody(body(own), own); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("reflected m: err = %v, want ErrMalformed", err)
	}
	untagged := bytes.Clone(peer)
	untagged[0] = 0x41
	if _, err := invite.DecodePakeBody(body(untagged), own); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("m[0] = 0x41: err = %v, want ErrMalformed", err)
	}
	if got, err := invite.DecodePakeBody(body(peer), own); err != nil || !bytes.Equal(got, peer) {
		t.Errorf("valid peer m: %x, %v", got, err)
	}
}

// TestDecodeVersionNeedsCanonicalTwo: 2.0, 2e0 and "2" are not the canonical integer 2: Update.
func TestDecodeVersionNeedsCanonicalTwo(t *testing.T) {
	for _, v := range []string{"2.0", "2e0", `"2"`, "1", "20"} {
		in := `{"app_versions":{"inkwell-invite":` + v + `}}`
		if err := invite.DecodeVersion([]byte(in)); !errors.Is(err, invite.ErrNeedsUpdate) {
			t.Errorf("%s: err = %v, want ErrNeedsUpdate", in, err)
		}
	}
	if err := invite.DecodeVersion(invite.VersionMessage()); err != nil {
		t.Errorf("VersionMessage() does not decode: %v", err)
	}
}

func seedVectors(f *testing.F, decoder string) {
	f.Helper()
	results, err := conformance.Run(conformance.StepFromEnv(), func(v conformance.Vector) error {
		if v.Decoder == decoder {
			var in string
			if v.Decode("input_hex", &in) == nil {
				if b, err := hex.DecodeString(in); err == nil {
					f.Add(b)
				}
			}
		}
		return nil
	})
	if err != nil || len(results) == 0 {
		f.Fatal(err)
	}
}

func FuzzDecodePakeBody(f *testing.F) {
	seedVectors(f, "invite_v2_pake")
	own := append([]byte{0x53}, make([]byte, 32)...)
	f.Fuzz(func(t *testing.T, b []byte) {
		m, err := invite.DecodePakeBody(string(b), own)
		if err == nil && (len(m) != 33 || m[0] != 0x53 || bytes.Equal(m, own)) {
			t.Fatalf("accepted m %x", m)
		}
	})
}

func FuzzDecodeVersion(f *testing.F) {
	seedVectors(f, "invite_v2_version")
	f.Fuzz(func(t *testing.T, b []byte) {
		err := invite.DecodeVersion(b)
		if err == nil && len(b) > 1024 {
			t.Fatal("accepted an oversized V")
		}
		if err != nil && !errors.Is(err, invite.ErrMalformed) && !errors.Is(err, invite.ErrNeedsUpdate) {
			t.Fatalf("unclassified error %v", err)
		}
	})
}

func FuzzDecodeKeyMessage(f *testing.F) {
	seedVectors(f, "invite_v2_key")
	f.Fuzz(func(t *testing.T, b []byte) {
		pk, err := invite.DecodeKeyMessage(b)
		if err == nil && (len(b) != invite.KeyMessageSize || !bytes.Equal(pk, b[1:])) {
			t.Fatal("accepted a key message of the wrong shape")
		}
	})
}

func FuzzOpenSealedTicket(f *testing.F) {
	seedVectors(f, "invite_v2_sealed")
	key, err := invite.NewJoinerKey(bytes.Repeat([]byte{9}, 32))
	if err != nil {
		f.Fatal(err)
	}
	tr := make([]byte, 32)
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := invite.OpenSealed(b, key, tr, tr); err == nil {
			t.Fatal("a fuzzed Sealed opened") // forging one needs the key schedule
		} else if !errors.Is(err, invite.ErrMalformed) && !errors.Is(err, invite.ErrSealedTicket) {
			t.Fatalf("unclassified error %v", err)
		}
	})
}

func FuzzDecodeEndMessage(f *testing.F) {
	seedVectors(f, "invite_v2_end")
	f.Fuzz(func(t *testing.T, b []byte) {
		for _, host := range []bool{true, false} {
			r, err := invite.DecodeEnd(b, host)
			if err == nil && (len(b) > 2 || r == invite.EndUnknown || (!host && r == invite.EndDone)) {
				t.Fatalf("accepted %x as %v (host %v)", b, r, host)
			}
		}
	})
}
