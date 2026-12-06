// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"bytes"
	"crypto/mldsa"
	"crypto/sha256"
	"encoding/base32"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/oioio-space/inkwell/protocol/conformance"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// lobby2 is vectors/lobby2.json: its cases, in file order, and its test keys.
type lobby2 struct {
	Keys map[string]struct {
		Public string `json:"ed25519_public_hex"`
		MLSeed string `json:"mldsa65_seed_hex"`
	} `json:"keys"`
	Vectors []map[string]json.RawMessage `json:"vectors"`
}

func loadLobby2(t testing.TB) lobby2 {
	t.Helper()
	raw, err := vectors.FS.ReadFile("lobby2.json")
	if err != nil {
		t.Fatal(err)
	}
	var f lobby2
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// conformanceVector is case v as the conformance runner sees it.
func conformanceVector(t testing.TB, v map[string]json.RawMessage) conformance.Vector {
	t.Helper()
	out := conformance.Vector{File: "lobby2.json", Fields: v}
	for k, dst := range map[string]*string{"id": &out.ID, "decoder": &out.Decoder, "status": &out.Status, "enforce": &out.Enforce, "verdict": &out.Verdict} {
		if raw, ok := v[k]; ok {
			if err := json.Unmarshal(raw, dst); err != nil {
				t.Fatalf("%s: %v", k, err)
			}
		}
	}
	return out
}

// pqKey is the identity and ML-DSA-65 public key of a test device of lobby2.json.
type pqKey struct{ pub, ml []byte }

func (f lobby2) key(t testing.TB, name string) pqKey {
	t.Helper()
	k := f.Keys[name]
	seed, err := hex.DecodeString(k.MLSeed)
	if err != nil {
		t.Fatal(err)
	}
	ml, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := hex.DecodeString(k.Public)
	if err != nil {
		t.Fatal(err)
	}
	return pqKey{pub: pub, ml: ml.PublicKey().Bytes()}
}

// input returns the decoded input_hex of the case id.
func (f lobby2) input(t testing.TB, id string) []byte {
	t.Helper()
	for _, v := range f.Vectors {
		var vid, in string
		if json.Unmarshal(v["id"], &vid) == nil && vid == id {
			if err := json.Unmarshal(v["input_hex"], &in); err != nil {
				t.Fatalf("%s: input_hex: %v", id, err)
			}
			b, err := hex.DecodeString(in)
			if err != nil {
				t.Fatalf("%s: %v", id, err)
			}
			return b
		}
	}
	t.Fatalf("lobby2.json has no case %s", id)
	return nil
}

// welcomeOps returns the ops of a well-formed Welcome stream: header, then n × (len u16 ; op).
func welcomeOps(t testing.TB, stream []byte) [][]byte {
	t.Helper()
	n := int(stream[1])<<8 | int(stream[2])
	rest := stream[7:]
	var ops [][]byte
	for range n {
		size := int(rest[0])<<8 | int(rest[1])
		ops = append(ops, rest[2:2+size])
		rest = rest[2+size:]
	}
	return ops
}

// hybridList stores the encoded ops, genesis first, in a hybrid list.
func hybridList(t testing.TB, ops [][]byte) *trust.List {
	t.Helper()
	var l *trust.List
	for _, b := range ops {
		op, err := trust.Decode(b)
		if err != nil {
			t.Fatal(err)
		}
		if l == nil {
			l = trust.NewV3(trust.ProjectID(op.Hash()))
		}
		if err := l.Apply(op); err != nil {
			t.Fatalf("Apply: %v", err)
		}
	}
	return l
}

// TestLobbyV2Vectors runs every case of lobby2.json through protocol/invite's codecs (the conformance decoders of
// spec §8.9.8): ticket v2 (§8.3), the bind rule (§8.9.2), the Welcome stream (§8.9.3), its delays and IV-8's byte
// budget (§8.9.5).
func TestLobbyV2Vectors(t *testing.T) {
	f := loadLobby2(t)
	if len(f.Vectors) == 0 {
		t.Fatal("lobby2.json has no case")
	}
	for _, raw := range f.Vectors {
		v := conformanceVector(t, raw)
		t.Run(v.ID, func(t *testing.T) {
			if err := conformance.Reference(v); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// TestTicketV2RoundTrip: a ticket of version 2 carries its host's key pin through its text (§8.3); a text of version 1
// is refused with ErrOldTicket, and the version 1 parser refuses a text of version 2.
func TestTicketV2RoundTrip(t *testing.T) {
	want := invite.TicketV2{Ticket: sampleTicket(), HostKeySHA256: sha256.Sum256([]byte("host ML-DSA-65 key"))}
	text := want.Text()
	if !strings.HasPrefix(text, "inkwell2:") || len(text) > invite.MaxTextLen {
		t.Fatalf("Text() = %q, want the inkwell2: prefix within %d bytes", text, invite.MaxTextLen)
	}
	got, err := invite.ParseTextV2(text)
	if err != nil {
		t.Fatalf("ParseTextV2(Text()) = %v", err)
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("ParseTextV2(Text()) mismatch (-want +got):\n%s", diff)
	}
	pasted := " " + strings.ToLower(text[:30]) + "\n" + text[30:] + "\t"
	if got, err := invite.ParseTextV2(pasted); err != nil || !cmp.Equal(want, got) {
		t.Errorf("ParseTextV2(pasted) = %+v, %v; want the same ticket", got, err)
	}

	for _, old := range []string{sampleTicket().Text(), "inkwell1:", "INKWELL1:AAAA"} {
		if _, err := invite.ParseTextV2(old); !errors.Is(err, invite.ErrOldTicket) || !errors.Is(err, invite.ErrMalformed) {
			t.Errorf("ParseTextV2(%.20q) = %v, want ErrOldTicket and ErrMalformed", old, err)
		}
	}
	if _, err := invite.ParseText(text); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("ParseText(inkwell2: text) = %v, want ErrMalformed", err)
	}
	for name, s := range map[string]string{
		"no prefix":  text[len("inkwell2:"):],
		"other":      "inkwell3:" + text[len("inkwell2:"):],
		"bad base32": "inkwell2:!!!!",
		"too long":   "inkwell2:" + strings.Repeat("A", invite.MaxTextLen),
	} {
		if _, err := invite.ParseTextV2(s); !errors.Is(err, invite.ErrMalformed) || errors.Is(err, invite.ErrOldTicket) {
			t.Errorf("ParseTextV2(%s) = %v, want ErrMalformed only", name, err)
		}
	}

	zero := want
	zero.HostKeySHA256 = [32]byte{}
	if _, err := invite.ParseTextV2(zero.Text()); !errors.Is(err, invite.ErrMalformed) {
		t.Errorf("ParseTextV2(zero pin) = %v, want ErrMalformed", err)
	}
	// The pin is part of version 2 only: the same fields under version 1 have no pin to read.
	if got, err := invite.ParseText(want.Ticket.Text()); err != nil || !cmp.Equal(want.Ticket, got) {
		t.Errorf("ParseText(v1 of the same ticket) = %+v, %v", got, err)
	}
}

// TestRequestV2BindsProvenKey: the key an Add carries is the key proven on the link; a request naming another key, or
// a member whose link is not proven under its bound key, is reset, whatever the kind (§8.9.2). A Hello binds nothing.
func TestRequestV2BindsProvenKey(t *testing.T) {
	f := loadLobby2(t)
	kj, kq := f.key(t, "J"), f.key(t, "Q")
	for _, kind := range []invite.RequestKind{invite.KindAsk, invite.KindRedeem} {
		req := invite.RequestV2{Kind: kind, Name: "Jo", Key: kj.ml}
		if kind == invite.KindRedeem {
			req.Project, req.Secret = trust.ProjectID{1}, [16]byte{2}
		}
		got, err := invite.DecodeRequestV2(req.Encode())
		if diff := cmp.Diff(req, got); err != nil || diff != "" {
			t.Fatalf("kind %d: DecodeRequestV2(Encode()) = %v, mismatch (-want +got):\n%s", kind, err, diff)
		}
		for _, c := range []struct {
			name          string
			proven, bound []byte
			member        bool
			want          []byte
		}{
			{name: "stranger, own key", proven: kj.ml, want: kj.ml},
			{name: "stranger, relay's key", proven: kq.ml},
			{name: "member, bound key", proven: kj.ml, member: true, bound: kj.ml, want: kj.ml},
			{name: "member, link under another key", proven: kj.ml, member: true, bound: kq.ml},
			{name: "member without a bound key", proven: kj.ml, member: true},
		} {
			key, err := got.Bind(c.proven, c.member, c.bound)
			if c.want == nil {
				if !errors.Is(err, invite.ErrReset) || key != nil {
					t.Errorf("kind %d, %s: Bind = %x, %v; want ErrReset", kind, c.name, key, err)
				}
				continue
			}
			if err != nil || !bytes.Equal(key, c.want) {
				t.Errorf("kind %d, %s: Bind = %x, %v; want the proven key", kind, c.name, key, err)
			}
		}
	}
	if key, err := (invite.RequestV2{Kind: invite.KindHello}).Bind(kq.ml, true, kj.ml); key != nil || err != nil {
		t.Errorf("Hello: Bind = %x, %v; want nothing bound", key, err)
	}

	// On the host's stored list: J is a member bound to its key, Q a stranger.
	l := hybridList(t, welcomeOps(t, f.input(t, "wl-joined")))
	ask := func(key []byte) invite.RequestV2 {
		return invite.RequestV2{Kind: invite.KindAsk, Name: "x", Key: key}
	}
	if key, err := ask(kj.ml).BindIn(l, kj.pub, kj.ml); err != nil || !bytes.Equal(key, kj.ml) {
		t.Errorf("member J on its bound key: BindIn = %x, %v", key, err)
	}
	if _, err := ask(kq.ml).BindIn(l, kj.pub, kq.ml); !errors.Is(err, invite.ErrReset) {
		t.Errorf("member J on a link proven under Q's key: BindIn = %v, want ErrReset", err)
	}
	if key, err := ask(kq.ml).BindIn(l, kq.pub, kq.ml); err != nil || !bytes.Equal(key, kq.ml) {
		t.Errorf("stranger Q: BindIn = %x, %v; want its proven key", key, err)
	}
}

// FuzzParseTicketV2: no panic; a text that decodes re-encodes to the same bytes (§8.3).
func FuzzParseTicketV2(f *testing.F) {
	for _, v := range loadLobby2(f).Vectors {
		var ctx struct {
			Text string `json:"text"`
		}
		if json.Unmarshal(v["context"], &ctx) == nil && ctx.Text != "" {
			f.Add(ctx.Text)
		}
	}
	f.Add("inkwell2:")
	f.Fuzz(func(t *testing.T, s string) {
		tk, err := invite.ParseTextV2(s)
		if err != nil {
			return
		}
		text := tk.Text()
		if len(text) > invite.MaxTextLen {
			t.Fatalf("Text() of a parsed ticket is %d bytes", len(text))
		}
		if got, want := ticketBytes(t, text), ticketBytes(t, s); !bytes.Equal(got, want) {
			t.Fatalf("re-encoding %x, want %x", got, want)
		}
	})
}

// ticketBytes is the base32-decoded body of an invitation text, as ParseTextV2 reads it.
func ticketBytes(t *testing.T, s string) []byte {
	t.Helper()
	s = strings.Join(strings.Fields(s), "")
	b, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(s[len("inkwell2:"):]))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// FuzzDecodeRequestV2: no panic; a request that decodes re-encodes to the same bytes (§8.9.1).
func FuzzDecodeRequestV2(f *testing.F) {
	for _, v := range loadLobby2(f).Vectors {
		var dec, in string
		if json.Unmarshal(v["decoder"], &dec) == nil && dec == "lobby_request_v2+bind" && json.Unmarshal(v["input_hex"], &in) == nil {
			b, err := hex.DecodeString(in)
			if err != nil {
				f.Fatal(err)
			}
			f.Add(b)
		}
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		req, err := invite.DecodeRequestV2(b)
		if err != nil {
			return
		}
		if got := req.Encode(); !bytes.Equal(got, b) {
			t.Fatalf("Encode(DecodeRequestV2(%x)) = %x", b, got)
		}
	})
}
