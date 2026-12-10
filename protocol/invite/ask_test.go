// SPDX-License-Identifier: MPL-2.0

package invite_test

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"testing"

	"github.com/oioio-space/inkwell/protocol/fingerprint"
	"github.com/oioio-space/inkwell/protocol/invite"
	"github.com/oioio-space/inkwell/protocol/trust"
)

// vectorCtx is the context of the case id of lobby2.json, as strings.
func (f lobby2) vectorCtx(t testing.TB, id string) map[string]string {
	t.Helper()
	for _, v := range f.Vectors {
		var vid string
		if json.Unmarshal(v["id"], &vid) == nil && vid == id {
			var ctx map[string]string
			if err := json.Unmarshal(v["context"], &ctx); err != nil {
				t.Fatalf("%s: context: %v", id, err)
			}
			return ctx
		}
	}
	t.Fatalf("lobby2.json has no case %s", id)
	return nil
}

func unhex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestAskCheckOrder (AV-1, AV-2, spec §8.9.6): an entry that does not read is [invite.ErrEntryIllegible] before any key
// is looked at (a nil host and key, which no digest accepts, still give the entry's error); a legible entry against a
// key of the wrong size is [invite.ErrWordsDiffer], never a match; the words of the host's identity and key are a match;
// any other words, the same four in another order or one of them changed are not.
func TestAskCheckOrder(t *testing.T) {
	f := loadLobby2(t)
	c := f.vectorCtx(t, "ac-match")
	host, key := unhex(t, c["host_hex"]), unhex(t, c["proven_key_hex"])
	if err := invite.AskCheck(nil, nil, "expect maid patient"); !errors.Is(err, invite.ErrEntryIllegible) {
		t.Errorf("AskCheck(no key, three words) = %v, want ErrEntryIllegible before any key work", err)
	}
	if err := invite.AskCheck(nil, nil, "expect maid patient cushion"); !errors.Is(err, invite.ErrWordsDiffer) {
		t.Errorf("AskCheck(no key, four words) = %v, want ErrWordsDiffer", err)
	}
	for name, k := range map[string][]byte{"short key": key[:len(key)-1], "long key": append(bytes.Clone(key), 0), "no key": nil} {
		if err := invite.AskCheck(host, k, "expect maid patient cushion"); !errors.Is(err, invite.ErrWordsDiffer) {
			t.Errorf("AskCheck(%s) = %v, want ErrWordsDiffer", name, err)
		}
	}
	if err := invite.AskCheck(host[:31], key, "expect maid patient cushion"); !errors.Is(err, invite.ErrWordsDiffer) {
		t.Errorf("AskCheck(short identity) = %v, want ErrWordsDiffer", err)
	}
	d, err := fingerprint.Digest(host, key)
	if err != nil {
		t.Fatal(err)
	}
	words := fingerprint.Words(fingerprint.Indices(fingerprint.Tag(d)))
	typed := words[0] + " " + words[1] + " " + words[2] + " " + words[3]
	if err := invite.AskCheck(host, key, typed); err != nil {
		t.Errorf("AskCheck(the host's words %q) = %v, want a match", typed, err)
	}
	for name, entry := range map[string]string{
		"swapped": words[1] + " " + words[0] + " " + words[2] + " " + words[3],
		"last":    words[0] + " " + words[1] + " " + words[2] + " cute",
	} {
		if err := invite.AskCheck(host, key, entry); !errors.Is(err, invite.ErrWordsDiffer) {
			t.Errorf("AskCheck(%s words) = %v, want ErrWordsDiffer", name, err)
		}
	}
	if err := invite.CheckEntry(typed); err != nil {
		t.Errorf("CheckEntry(%q) = %v, want nil", typed, err)
	}
	if err := invite.CheckEntry("one two"); !errors.Is(err, invite.ErrEntryIllegible) {
		t.Errorf("CheckEntry(two words) = %v, want ErrEntryIllegible", err)
	}
}

// TestWelcomeStep8Vectors (§8.9.3 step 8, AV-3): an Ask Welcome is kept only when the host the person verified (the
// identity of the connection, the key it proved) is an admin of the received list bound to that key; a key proved
// other than the bound one, a host that is not an admin, a host that is not in the list all stop at step 8, at the end,
// with nothing kept. Step 7 (the joiner's own key) is judged first. A Redeem has no step 8.
func TestWelcomeStep8Vectors(t *testing.T) {
	f := loadLobby2(t)
	for _, c := range []struct {
		id      string
		stopped bool
	}{
		{"wv-ask-host-bound", false}, {"wv-ask-host-other-key", true}, {"wv-ask-host-not-admin", true}, {"wv-ask-host-absent", true},
	} {
		t.Run(c.id, func(t *testing.T) {
			ctx := f.vectorCtx(t, c.id)
			j := invite.Joiner{
				Public: unhex(t, ctx["own_public_hex"]), Key: unhex(t, ctx["own_key_hex"]),
				Host: unhex(t, ctx["host_hex"]), HostKey: unhex(t, ctx["host_key_hex"]),
			}
			l, err := invite.ReadWelcomeV2(bytes.NewReader(f.input(t, c.id)), j, nil)
			if !c.stopped {
				if err != nil || l == nil {
					t.Fatalf("ReadWelcomeV2 = %v, %v; want the list", l, err)
				}
				return
			}
			wantStop(t, c.id, l, err, 8, 0)
			// The joiner's own key is checked first: the same stream for a device that is not admitted stops at step 7.
			other := f.key(t, "Q")
			j.Public, j.Key = other.pub, other.ml
			l, err = invite.ReadWelcomeV2(bytes.NewReader(f.input(t, c.id)), j, nil)
			wantStop(t, c.id+" (not admitted)", l, err, 7, 0)
		})
	}
	// A Redeem has no host to compare: its Joiner carries none, and the pinned case still joins.
	pid := trust.ProjectID(unhex(t, f.vectorCtx(t, "wl-joined")["project_hex"]))
	if l, err := invite.ReadWelcomeV2(bytes.NewReader(f.input(t, "wl-joined")), joinerJ(t, f, &pid), nil); err != nil || l == nil {
		t.Errorf("a Redeem Welcome = %v, %v; want it joined without step 8", l, err)
	}
}
