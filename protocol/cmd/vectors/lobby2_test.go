// SPDX-License-Identifier: MPL-2.0

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"

	"github.com/oioio-space/inkwell/protocol/sig"
	"github.com/oioio-space/inkwell/protocol/vectors"
)

// This file is the reference runner of vectors/lobby2.json (spec §8.3 ticket v2, §8.9 /inkwell/lobby/2.0.0; block
// PQ1d2b). It judges every case with code written from the spec text, independently of the encoders of lobby2.go; the
// §4.11.3 storage rules are those of hybrid_test.go's reference (refDecodeV3, refList), written from §4.11.

// refTicketV2 is §8.3, version 2: the text after whitespace removal is at most 1024 bytes, "inkwell2:" (any case), then
// unpadded base32 of version 2, flags (bit 0 only), role 1-3, project, person if bit 0, secret (not all zero), expires
// (≤ 2^62), host (a PeerID of a valid key), a non-zero pin, at most 16 printable addresses starting with "/", nothing more.
func refTicketV2(text string) (map[string]any, error) {
	s := strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return r
	}, text)
	if len(s) > 1024 || len(s) < 9 || !strings.EqualFold(s[:9], "inkwell2:") {
		return nil, errRefused
	}
	raw, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(strings.ToUpper(s[9:]))
	if err != nil {
		return nil, errRefused
	}
	r := &refReader{b: raw}
	version, flags, role := r.u8(), r.u8(), r.u8()
	project := r.take(32)
	person := flags&1 != 0
	if person {
		r.take(32)
	}
	secret := r.take(16)
	exp := r.take(8)
	host := string(r.take(int(r.u8())))
	pin := r.take(32)
	n := int(r.u8())
	var addrs int
	for range n {
		a := r.take(int(r.u8()))
		if r.fail || len(a) == 0 || a[0] != '/' || bytes.ContainsFunc(a, func(c rune) bool { return c <= ' ' || c > '~' }) {
			return nil, errRefused
		}
		addrs++
	}
	if r.fail || len(r.b) != 0 || version != 2 || flags&^1 != 0 || role < 1 || role > 3 || n > 16 ||
		bytes.Equal(secret, make([]byte, 16)) || bytes.Equal(pin, make([]byte, 32)) ||
		binary.BigEndian.Uint64(exp) > 1<<62 || !refPeerIDOfValidKey(host) {
		return nil, errRefused
	}
	return map[string]any{
		"project_hex": hex.EncodeToString(project), "host": host, "host_key_sha256": hex.EncodeToString(pin),
		"role": float64(role), "naddr": float64(addrs), "person": person,
	}, nil
}

// refPeerIDOfValidKey: base58btc of the identity multihash of the protobuf Ed25519 key (§3.1), the key valid (§3.2).
func refPeerIDOfValidKey(s string) bool {
	const alpha = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
	x := new(big.Int)
	for _, c := range []byte(s) {
		i := strings.IndexByte(alpha, c)
		if i < 0 {
			return false
		}
		x.Mul(x, big.NewInt(58)).Add(x, big.NewInt(int64(i)))
	}
	b := x.Bytes()
	for _, c := range []byte(s) {
		if c != '1' {
			break
		}
		b = append([]byte{0}, b...)
	}
	prefix := []byte{0x00, 0x24, 0x08, 0x01, 0x12, 0x20}
	return len(b) == 38 && bytes.HasPrefix(b, prefix) && sig.ValidatePublicKey(b[6:]) == nil
}

// refRequestV2 is §8.9.1 and §8.9.2: "malformed" for any decoding fault, "reset" when the key field is not the proven
// key or a member's proven key is not its bound key, else "serve" with the kind and the key the Add will carry.
func refRequestV2(in, proven, bound []byte) (result, kind string, key []byte) {
	if len(in) > 4096 || len(in) == 0 {
		return "malformed", "", nil
	}
	r := &refReader{b: in[1:]}
	switch in[0] {
	case 1:
		if len(r.b) != 0 {
			return "malformed", "", nil
		}
		return "serve", "hello", nil
	case 2:
		kind = "ask"
	case 3:
		kind = "redeem"
		r.take(32 + 16)
	default:
		return "malformed", "", nil
	}
	name := r.take(int(r.u8()))
	if r.fail || !utf8.Valid(name) || r.u8() != 2 {
		return "malformed", "", nil
	}
	key = r.take(1952)
	if r.fail || len(r.b) != 0 {
		return "malformed", "", nil
	}
	if !bytes.Equal(key, proven) || (bound != nil && !bytes.Equal(proven, bound)) {
		return "reset", "", nil
	}
	return "serve", kind, proven
}

// refWelcome is §8.9.3: the stream verified in order; it returns where it stops ("header", an object index or "end")
// and the step, or the list's size and ProjectID when the device joins.
//
// host and hostKey, for an Ask, are the identity of the connection and the key it proved: step 8 (block PQ1d2c6) wants
// the host an admin at the fold, bound to that key (nil host: no step 8, a Redeem).
func refWelcome(in, project, ownPub, ownKey, host, hostKey []byte) (at any, step, ops int, pid []byte) {
	if len(in) < 7 || in[0] != 2 {
		return "header", 1, 0, nil
	}
	n := int(binary.BigEndian.Uint16(in[1:3]))
	total := int(binary.BigEndian.Uint32(in[3:7]))
	if n < 1 || n > 1024 || total < n || total > 16777216 {
		return "header", 1, 0, nil
	}
	rest, sum := in[7:], 0
	l := &refList{stored: map[[32]byte]refOp{}, past: map[[32]byte]map[[32]byte]bool{}}
	var order []refOp
	for i := range n {
		if len(rest) < 2 {
			return i, 2, 0, nil
		}
		ln := int(binary.BigEndian.Uint16(rest))
		if ln < 1 || ln > 16384 || sum+ln > total || len(rest) < 2+ln {
			return i, 2, 0, nil
		}
		raw := rest[2 : 2+ln]
		rest, sum = rest[2+ln:], sum+ln
		o, _, _, err := refDecodeV3(raw)
		if err != nil {
			return i, 3, 0, nil
		}
		if i == 0 {
			if o.kind != 1 || (len(project) > 0 && !bytes.Equal(o.hash[:], project)) {
				return i, 4, 0, nil
			}
			l.project = o.hash
		}
		if _, dup := l.stored[o.hash]; dup {
			return i, 5, 0, nil
		}
		if _, ok := l.store(raw); !ok {
			return i, 5, 0, nil
		}
		order = append(order, o)
	}
	if sum != total || len(rest) != 0 {
		return "end", 6, 0, nil
	}
	all := map[[32]byte]bool{}
	for h := range l.stored {
		all[h] = true
	}
	keys := l.boundIn(all, ownPub)
	// Role at the fold (§4.9): these scenarios are one chain by admins, so the fold is the ops applied in order.
	roleOf := func(who []byte) byte {
		role := byte(0)
		for _, o := range order {
			if bytes.Equal(o.subject, who) {
				switch o.kind {
				case 1, 2, 3:
					role = o.role
				case 4:
					role = 0
				}
			}
		}
		return role
	}
	if len(keys) != 1 || !bytes.Equal(keys[0], ownKey) || roleOf(ownPub) == 0 {
		return "end", 7, 0, nil
	}
	if host != nil {
		hk := l.boundIn(all, host)
		if roleOf(host) != 3 || len(hk) != 1 || len(hostKey) == 0 || !bytes.Equal(hk[0], hostKey) {
			return "end", 8, 0, nil
		}
	}
	return nil, 0, n, l.project[:]
}

// refWordsOf is « Mise en mots » (§8.9.6), from the spec text and not from protocol/fingerprint: d = SHA-256("inkwell/fingerprint/v2"
// || id || key); t = Argon2id(d, salt "inkwell-fp-v2", t = 1, m = 65 536 KiB, p = 1, 8 bytes); the 44 high bits of t read
// big-endian make four 11-bit indices, the first word from the most significant bits. It returns false for an identity
// or a key of another size (there are no words for it).
func refWordsOf(id, key []byte) ([4]int, bool) {
	if len(id) != 32 || len(key) != 1952 {
		return [4]int{}, false
	}
	h := sha256.New()
	h.Write([]byte("inkwell/fingerprint/v2"))
	h.Write(id)
	h.Write(key)
	tag := argon2.IDKey(h.Sum(nil), []byte("inkwell-fp-v2"), 1, 65536, 1, 8)
	v := binary.BigEndian.Uint64(tag) >> 20
	var idx [4]int
	for k := range idx {
		idx[k] = int(v >> (11 * (3 - k)) & 0x7ff)
	}
	return idx, true
}

// refEntryList is the English list (BIP-39, SHA-256 pinned by §8.9.6), read from the file the Go module embeds.
func refEntryList(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("../../fingerprint/wordlist/en.txt")
	if err != nil {
		t.Fatal(err)
	}
	if sum := sha256.Sum256(raw); hex.EncodeToString(sum[:]) != "2f5eed53a4727b4bf8880d8f3f199efc90e58503646d9ff8eff3a2ed3b24dbda" {
		t.Fatalf("the English list has SHA-256 %x, not the pinned one", sum)
	}
	return strings.Fields(string(raw))
}

// refEntry is « Saisie des mots » (§8.9.6): words are the maximal runs of letters (L*) and decimal digits (Nd), lowered
// A-Z only; a word with a digit or a character outside a-z is "not-a-z", one that is no entry (the first four letters
// for a word of four or more, the whole word for a shorter one) "not-a-word", the first fault from the left deciding;
// then exactly four words, else "count". It returns the indices or the cause.
func refEntry(list []string, entry string) ([]int, string) {
	words := strings.FieldsFunc(entry, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
	var idx []int
	for _, w := range words {
		w = strings.Map(func(r rune) rune {
			if r >= 'A' && r <= 'Z' {
				return r + 32
			}
			return r
		}, w)
		if strings.ContainsFunc(w, func(r rune) bool { return r < 'a' || r > 'z' }) {
			return nil, "not-a-z"
		}
		found := -1
		for i, e := range list {
			if len(w) >= 4 && len(e) >= 4 && e[:4] == w[:4] || len(w) < 4 && e == w {
				found = i
			}
		}
		if found < 0 {
			return nil, "not-a-word"
		}
		idx = append(idx, found)
	}
	if len(idx) != 4 {
		return nil, "count"
	}
	return idx, ""
}

// refAskCheck is the joiner's comparison before it writes an Ask (§8.9.6, AV-1, AV-2): the entry must read (checked
// first), then the four words of the identity and the key must be the entry's.
func refAskCheck(list []string, host, key []byte, entry string) (result, why string) {
	want, bad := refEntry(list, entry)
	if bad != "" {
		return "stop", "entry-illegible"
	}
	got, ok := refWordsOf(host, key)
	if !ok || !slices.Equal(got[:], want) {
		return "stop", "words-differ"
	}
	return "send", ""
}

// refTimingCut is §8.9.5: cut once idle ≥ 30 000 ms or elapsed ≥ 30 000 + ⌈1000 × total / 2048⌉ ms.
func refTimingCut(total, elapsed, idle int64) bool {
	return idle >= 30000 || elapsed >= 30000+(1000*total+2047)/2048
}

// refBudget replays a lobby_welcome_budget script (§8.9.5) in thousandths of a byte, so that the refill at 131 072
// bytes per second is exact at every millisecond.
func refBudget(t *testing.T, evs []map[string]any) {
	t.Helper()
	const capacity, rate = int64(16777216) * 1000, int64(131072)
	level, last, reserved := capacity, int64(0), int64(0)
	for i, e := range evs {
		at := int64(e["at_ms"].(float64))
		level = min(capacity, level+rate*(at-last))
		last = at
		switch e["op"] {
		case "request":
			total := int64(e["total"].(float64)) * 1000
			got := "serve"
			switch {
			case e["admission"].(bool):
				reserved = 0
			case level >= total:
				level -= total
				reserved = total
			default:
				got = "reset"
			}
			if got != e["expect"] {
				t.Errorf("event %d (request at %d ms): %s, want %s", i, at, got, e["expect"])
			}
		case "end":
			written := int64(e["written"].(float64)) * 1000
			level = min(capacity, level+reserved-min(written, reserved))
			reserved = 0
		default:
			t.Fatalf("event %d: unknown op %v", i, e["op"])
		}
	}
}

// refShownName is the cleaning of a name read from §8.9.1 « Nettoyage d'un nom »: keep only the code points of the
// Unicode categories L* and Nd, U+0020 and "-_.[]"; drop the spaces at both ends; keep the first 40 code points, then drop
// the spaces at the end again.
func refShownName(s string) string {
	var kept []rune
	for _, r := range s {
		if unicode.In(r, unicode.L, unicode.Nd) || r == ' ' || strings.ContainsRune("-_.[]", r) {
			kept = append(kept, r)
		}
	}
	for len(kept) > 0 && kept[0] == ' ' {
		kept = kept[1:]
	}
	for len(kept) > 0 && kept[len(kept)-1] == ' ' {
		kept = kept[:len(kept)-1]
	}
	if len(kept) > 40 {
		kept = kept[:40]
	}
	for len(kept) > 0 && kept[len(kept)-1] == ' ' {
		kept = kept[:len(kept)-1]
	}
	return string(kept)
}

// refReplyV2 is §8.9.1's one-object reply, read by the joiner: at most 769 bytes; kind 1, a Hello of three strings (one
// length byte, 0 to 255 bytes of UTF-8: machine, title, name); kind 3, a Refused and one reason of the registry §20.7
// (1, 2, 3, 4 or 6); nothing more. It returns the fields an accepted reply announces, or false when it is malformed.
func refReplyV2(in []byte) (map[string]any, bool) {
	if len(in) == 0 || len(in) > 1+3*256 {
		return nil, false
	}
	rest := in[1:]
	switch in[0] {
	case 1:
		var f [3]string
		for i := range f {
			if len(rest) == 0 || len(rest) < 1+int(rest[0]) {
				return nil, false
			}
			n := int(rest[0])
			if !utf8.Valid(rest[1 : 1+n]) {
				return nil, false
			}
			f[i], rest = string(rest[1:1+n]), rest[1+n:]
		}
		if len(rest) != 0 {
			return nil, false
		}
		shown := refShownName(f[2])
		if shown == "" {
			shown = refShownName(f[0])
		}
		return map[string]any{"kind": "hello", "machine": f[0], "title": f[1], "name": f[2], "shown": shown}, true
	case 3:
		if len(rest) != 1 || rest[0] == 0 || rest[0] == 5 || rest[0] > 6 {
			return nil, false
		}
		return map[string]any{"kind": "refused", "reason": int(rest[0])}, true
	}
	return nil, false
}

func runLobby2(t *testing.T, v map[string]json.RawMessage) string {
	t.Helper()
	ctx := map[string]any{}
	if v["context"] != nil {
		ctx = field[map[string]any](t, v, "context")
	}
	exp := map[string]any{}
	if v["expect"] != nil {
		exp = field[map[string]any](t, v, "expect")
	}
	str := func(m map[string]any, k string) string { s, _ := m[k].(string); return s }
	check := func(got map[string]any) {
		for k, want := range exp {
			if fmt.Sprint(got[k]) != fmt.Sprint(want) {
				t.Errorf("expect.%s = %v, computed %v", k, want, got[k])
			}
		}
	}
	switch dec := field[string](t, v, "decoder"); dec {
	case "ticket_v2":
		got, err := refTicketV2(str(ctx, "text"))
		if err == nil {
			check(got)
		}
		return verdictOf(err)
	case "lobby_request_v2+bind":
		var bound []byte
		if b := str(ctx, "bound_key_hex"); b != "" {
			bound = hexb(t, b)
		}
		result, kind, key := refRequestV2(hexb(t, field[string](t, v, "input_hex")), hexb(t, str(ctx, "proven_key_hex")), bound)
		got := map[string]any{"result": result, "kind": kind}
		if key != nil {
			h := sha256.Sum256(key)
			got["key_sha256"] = hex.EncodeToString(h[:])
		}
		check(got)
		if result == "serve" {
			return "accept"
		}
		return "reject"
	case "lobby_reply_v2":
		got, ok := refReplyV2(hexb(t, str(ctx, "input_hex")))
		if ok {
			check(got)
			return "accept"
		}
		return "reject"
	case "lobby_welcome_v2":
		var host, hostKey []byte
		if h := str(ctx, "host_hex"); h != "" {
			host, hostKey = hexb(t, h), hexb(t, str(ctx, "host_key_hex"))
		}
		at, step, ops, pid := refWelcome(hexb(t, field[string](t, v, "input_hex")), hexb(t, str(ctx, "project_hex")),
			hexb(t, str(ctx, "own_public_hex")), hexb(t, str(ctx, "own_key_hex")), host, hostKey)
		if step != 0 {
			check(map[string]any{"result": "stop", "at": at, "step": step})
			return "reject"
		}
		check(map[string]any{"result": "joined", "ops": ops, "project_id_hex": hex.EncodeToString(pid)})
		return "accept"
	case "lobby_ask_check":
		result, why := refAskCheck(refEntryList(t), hexb(t, str(ctx, "host_hex")), hexb(t, str(ctx, "proven_key_hex")), str(ctx, "entry"))
		got := map[string]any{"result": result}
		if why != "" {
			got["why"] = why
		}
		check(got)
		return "accept"
	case "lobby_welcome_timing":
		num := func(k string) int64 { return int64(ctx[k].(float64)) }
		check(map[string]any{"cut": refTimingCut(num("total"), num("elapsed_ms"), num("idle_ms"))})
		return "accept"
	case "lobby_welcome_budget":
		refBudget(t, field[[]map[string]any](t, v, "events"))
		return "accept"
	default:
		t.Fatalf("unknown decoder %q", dec)
	}
	return ""
}

// TestLobby2Vectors runs every case of vectors/lobby2.json through the reference runner above: ticket v2 (§8.3), the
// request's key bound to the link (§8.9.2), the Welcome stream and where it stops (§8.9.3), its delays and IV-8's byte
// budget (§8.9.5).
func TestLobby2Vectors(t *testing.T) {
	raw, err := vectors.FS.ReadFile("lobby2.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Vectors []map[string]json.RawMessage `json:"vectors"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Vectors) == 0 {
		t.Fatal("lobby2.json has no vector")
	}
	for _, v := range file.Vectors {
		t.Run(field[string](t, v, "id"), func(t *testing.T) {
			if got, want := runLobby2(t, v), field[string](t, v, "verdict"); got != want {
				t.Fatalf("verdict %s, want %s", got, want)
			}
		})
	}
}
