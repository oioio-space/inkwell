// SPDX-License-Identifier: MPL-2.0

package repo

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

const testNode = "0123456789abcdef0123456789abcdef"

// presenceMessage encodes an ephemeral message carrying payload as its data, for testCtx.
func presenceMessage(t testing.TB, payload any) []byte {
	t.Helper()
	data, err := Encode(payload)
	if err != nil {
		t.Fatal(err)
	}
	b, err := Encode(envelope("ephemeral", map[string]any{"sessionId": "s1", "count": uint64(1), "data": data}))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func presence1(m map[string]any) map[string]any { return map[string]any{"__presence": m} }

func update(channel string, value any) map[string]any {
	return presence1(map[string]any{"type": "update", "channel": channel, "value": value})
}

func snapshot(state map[string]any) map[string]any {
	return presence1(map[string]any{"type": "snapshot", "state": state})
}

// wantDecode checks that Decode refuses payload with exactly reason, or accepts it when reason is empty.
func wantDecode(t *testing.T, name string, payload any, reason string) {
	t.Helper()
	ctx := testCtx()
	ctx.Known = true
	res, err := Decode(presenceMessage(t, payload), ctx)
	switch {
	case reason == "" && err != nil:
		t.Errorf("%s: refused: %v", name, err)
	case reason == "" && (res.Ignored || res.Message.Type != "ephemeral"):
		t.Errorf("%s: not an accepted ephemeral: %+v", name, res)
	case reason != "" && (err == nil || err.Error() != reason):
		t.Errorf("%s: err = %v, want %q", name, err, reason)
	}
}

// Spec §9.5 PF-1, PF-2, PF-5: `file` is the G node id, exactly 32 lowercase hexadecimal characters; a path, any other
// length or case, or a value that is not text refuses the whole message with presence.file; the state is closed over
// four keys.
// Vectors: repo.json#presence-file-*.
func TestPresenceFile(t *testing.T) {
	four := map[string]any{"name": "Béa", "file": testNode, "anchor": "12", "head": "12"}
	for _, tc := range []struct {
		name    string
		payload any
		reason  string
	}{
		{"update", update("file", testNode), ""},
		{"snapshot of four keys", snapshot(four), ""},
		{"path", update("file", "main.typ"), reasonPresenceFile},
		{"path in a snapshot", snapshot(map[string]any{"name": "Alice", "file": "main.typ"}), reasonPresenceFile},
		{"31 characters", update("file", testNode[1:]), reasonPresenceFile},
		{"33 characters", update("file", testNode+"0"), reasonPresenceFile},
		{"uppercase", update("file", strings.ToUpper(testNode)), reasonPresenceFile},
		{"not hexadecimal", update("file", strings.Repeat("g", 32)), reasonPresenceFile},
		{"empty", update("file", ""), reasonPresenceFile},
		{"bytes", update("file", make([]byte, 16)), reasonPresenceFile},
		{"missing value", presence1(map[string]any{"type": "update", "channel": "file"}), reasonPresenceFile},
		{"five keys", snapshot(map[string]any{"name": "Béa", "file": testNode, "anchor": "1", "head": "2", "x": "1"}), reasonPresenceKey},
		{"unknown key", snapshot(map[string]any{"name": "Béa", "x": "1"}), reasonPresenceKey},
		{"bad file before bad anchor", snapshot(map[string]any{"file": "x", "anchor": 1}), reasonPresenceFile},
	} {
		wantDecode(t, tc.name, tc.payload, tc.reason)
	}
	for _, id := range []string{testNode, strings.Repeat("f", 32), strings.Repeat("0", 32)} {
		if !nodeID(id) {
			t.Errorf("nodeID(%q) = false", id)
		}
	}
}

// Spec §9.5 PF-5: the four messages are closed maps and the reasons come in the order of the table.
// Vectors: repo.json#presence-*-extra-key, #presence-snapshot-*, #presence-type-*, #presence-update-*.
func TestPresenceClosedMaps(t *testing.T) {
	for _, tc := range []struct {
		name    string
		payload map[string]any
		reason  string
	}{
		{"heartbeat", map[string]any{"type": "heartbeat"}, ""},
		{"goodbye", map[string]any{"type": "goodbye"}, ""},
		{"heartbeat key", map[string]any{"type": "heartbeat", "x": uint64(1)}, reasonPresenceKey},
		{"goodbye key", map[string]any{"type": "goodbye", "x": uint64(1)}, reasonPresenceKey},
		{"update key", map[string]any{"type": "update", "channel": "name", "value": "Béa", "x": uint64(1)}, reasonPresenceKey},
		{"snapshot key", map[string]any{"type": "snapshot", "state": map[string]any{}, "x": uint64(1)}, reasonPresenceKey},
		{"empty snapshot", map[string]any{"type": "snapshot", "state": map[string]any{}}, ""},
		{"no state", map[string]any{"type": "snapshot"}, reasonPresenceState},
		{"state array", map[string]any{"type": "snapshot", "state": []any{}}, reasonPresenceState},
		{"key before state", map[string]any{"type": "snapshot", "x": uint64(1)}, reasonPresenceKey},
		{"unknown type", map[string]any{"type": "cursor"}, reasonPresenceType},
		{"no type", map[string]any{"channel": "name", "value": "Béa"}, reasonPresenceType},
		{"type not text", map[string]any{"type": uint64(1)}, reasonPresenceType},
		{"unknown channel", map[string]any{"type": "update", "channel": "cursor", "value": "1"}, reasonPresenceChannel},
		{"no channel", map[string]any{"type": "update", "value": "1"}, reasonPresenceChannel},
		{"name without value", map[string]any{"type": "update", "channel": "name"}, reasonPresenceName},
		{"anchor 65", map[string]any{"type": "update", "channel": "anchor", "value": strings.Repeat("a", 65)}, reasonPresenceAnchor},
		{"anchor 64", map[string]any{"type": "update", "channel": "anchor", "value": strings.Repeat("a", 64)}, ""},
		{"head not text", map[string]any{"type": "snapshot", "state": map[string]any{"head": uint64(12)}}, reasonPresenceHead},
		{"name before head", map[string]any{"type": "snapshot", "state": map[string]any{"head": uint64(1), "name": uint64(2)}}, reasonPresenceName},
		{"__proto__ key", map[string]any{"type": "snapshot", "state": map[string]any{"name": "Béa", "__proto__": "x"}}, reasonPresenceKey},
	} {
		wantDecode(t, tc.name, presence1(tc.payload), tc.reason)
	}
	for name, payload := range map[string]any{
		"critical inner key": snapshot(map[string]any{"name": "Béa", "!x": uint64(1)}),
	} {
		wantDecode(t, name, payload, "unknown must-understand key (inner payload)")
	}
	wantDecode(t, "presence not a map", map[string]any{"__presence": uint64(1)}, reasonPresenceType)
}

// Spec §9.5 PF-4: a name is at most 128 bytes of UTF-8 (not units, not code points) and holds no code point of H;
// ZWJ, ZWNJ, U+FE0E and U+FE0F stay allowed; PresenceName produces what the receiver accepts.
// Vectors: repo.json#presence-name-*.
func TestPresenceNameSet(t *testing.T) {
	for _, tc := range []struct {
		name   string
		s      string
		reason string
	}{
		{"128 ASCII", strings.Repeat("x", 128), ""},
		{"129 ASCII", strings.Repeat("x", 129), reasonPresenceNameLen},
		{"128 bytes of emoji", strings.Repeat("😀", 32), ""},
		{"129 bytes of euro", strings.Repeat("€", 43), reasonPresenceNameLen},
		{"128 bytes of euro and ASCII", strings.Repeat("€", 42) + "xx", ""},
		{"empty", "", ""},
		{"ZWJ sequence", "\U0001F469\u200D\U0001F4BB", ""},
		{"ZWNJ", "\u0645\u06CC\u200C\u062E", ""},
		{"VS16", "\u2764\uFE0F", ""},
		{"VS15", "\u2764\uFE0E", ""},
		{"VS17", "a\U000E0100b", reasonPresenceNameH},
		{"right-to-left override", "a\u202Eb", reasonPresenceNameH},
		{"zero width space", "a\u200Bb", reasonPresenceNameH},
		{"NUL", "a\x00b", reasonPresenceNameH},
		{"U+13430 is not hidden", "a\U00013430b", ""},
		{"too long and hidden: length first", strings.Repeat("\u200B", 43), reasonPresenceNameLen},
	} {
		wantDecode(t, tc.name, update("name", tc.s), tc.reason)
		wantDecode(t, tc.name+" in a snapshot", snapshot(map[string]any{"name": tc.s}), tc.reason)
	}
	wantDecode(t, "name before file", snapshot(map[string]any{"name": "a\u202Eb", "file": "x"}), reasonPresenceNameH)
	wantDecode(t, "name of bytes", update("name", []byte("x")), reasonPresenceName)

	for _, tc := range []struct{ in, want string }{
		{"Béa", "Béa"},
		{"a\u202Eb\u200Bc", "abc"},
		{"\U0001F469\u200D\U0001F4BB", "\U0001F469\u200D\U0001F4BB"},
		{"\u2764\uFE0F\u2764\uFE0E", "\u2764\uFE0F\u2764\uFE0E"},
		{"a\U000E0100b\uFE00", "ab"},
		{strings.Repeat("€", 43), strings.Repeat("€", 42)},
		{strings.Repeat("x", 200), strings.Repeat("x", 128)},
		{strings.Repeat("\u200B", 300) + "ok", "ok"},
		{strings.Repeat("x", 127) + "€", strings.Repeat("x", 127)},
		{"", ""},
	} {
		got := PresenceName(tc.in)
		if got != tc.want {
			t.Errorf("PresenceName(%q) = %q, want %q", tc.in, got, tc.want)
		}
		if r := channelReason("name", got); r != "" || !utf8.ValidString(got) {
			t.Errorf("PresenceName(%q) = %q is refused by the receiver: %q", tc.in, got, r)
		}
	}
}

// Spec §9.5 PF-4: the predicate is exactly the membership in protocol/testdata/presence-h.json, for every code
// point (surrogates are not valid UTF-8 text), read here without the generated table.
func TestPresenceNameSetAll(t *testing.T) {
	raw, err := os.ReadFile("../testdata/presence-h.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Ranges [][2]string `json:"ranges"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	var want [0x110000]bool
	members := 0
	for _, rg := range file.Ranges {
		lo, errLo := strconv.ParseUint(rg[0], 16, 32)
		hi, errHi := strconv.ParseUint(rg[1], 16, 32)
		if errLo != nil || errHi != nil || lo > hi || hi > 0x10FFFF {
			t.Fatalf("bad range %v", rg)
		}
		for cp := lo; cp <= hi; cp++ {
			want[cp] = true
			members++
		}
	}
	if members != 4235 {
		t.Fatalf("presence-h.json has %d code points, spec §9.5 says 4235", members)
	}
	for cp := rune(0); cp <= 0x10FFFF; cp++ {
		if cp >= 0xD800 && cp <= 0xDFFF {
			continue
		}
		if got := inH(cp); got != want[cp] {
			t.Fatalf("inH(U+%04X) = %v, presence-h.json says %v", cp, got, want[cp])
		}
		wantReason := ""
		if want[cp] {
			wantReason = reasonPresenceNameH
		}
		if got := channelReason("name", "a"+string(cp)+"b"); got != wantReason {
			t.Fatalf("name with U+%04X: reason %q, want %q", cp, got, wantReason)
		}
	}
}

// Spec §9.4 AH-1: a sync, request or doc-unavailable, fully validated, for a document outside the admitted set
// while that set is not known, is undecided; every other type, and every message once the set is known, is refused.
// Vectors: repo.json#undecided-*.
func TestUndecided(t *testing.T) {
	data := []byte{1}
	presenceData, err := Encode(presence1(map[string]any{"type": "heartbeat"}))
	if err != nil {
		t.Fatal(err)
	}
	messages := map[string]map[string]any{
		"sync":            {"data": data},
		"request":         {"data": data},
		"doc-unavailable": {},
		"ephemeral":       {"data": presenceData, "sessionId": "s1", "count": uint64(1)},
		"history-request": {"have": []any{}, "max": uint64(HistoryMax)},
		"history-page":    {"changes": []any{data}, "last": true},
	}
	held := map[string]bool{"sync": true, "request": true, "doc-unavailable": true}
	for typ, extra := range messages {
		b, err := Encode(envelope(typ, extra))
		if err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			name      string
			known     bool
			admitted  bool
			undecided bool
			refused   bool
		}{
			{"unknown set, outside", false, false, held[typ], !held[typ]},
			{"known set, outside", true, false, false, true},
			{"unknown set, inside", false, true, false, false},
			{"known set, inside", true, true, false, false},
		} {
			ctx := testCtx()
			ctx.Known = tc.known
			if !tc.admitted {
				ctx.Admitted = nil
			}
			res, err := Decode(b, ctx)
			if got := err != nil; got != tc.refused {
				t.Errorf("%s, %s: err = %v, refused want %v", typ, tc.name, err, tc.refused)
			}
			if tc.refused && err != nil && err.Error() != reasonNotAdmitted {
				t.Errorf("%s, %s: reason %q, want %q", typ, tc.name, err, reasonNotAdmitted)
			}
			if res.Message.Undecided != tc.undecided {
				t.Errorf("%s, %s: Undecided = %v, want %v", typ, tc.name, res.Message.Undecided, tc.undecided)
			}
		}
	}

	// Entirely validated: an undecided message with a bad body, or a bad document id, is refused for that.
	ctx := testCtx()
	ctx.Admitted = nil
	for name, tc := range map[string]struct {
		extra map[string]any
		want  string
	}{
		"data not bytes":  {map[string]any{"data": "x"}, "data is not a byte string"},
		"bad document id": {map[string]any{"data": data, "documentId": "0OIl"}, "documentId"},
	} {
		b, err := Encode(envelope("sync", tc.extra))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Decode(b, ctx); err == nil || err.Error() != tc.want {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
}
