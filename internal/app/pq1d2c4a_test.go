package app

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/i18n"
	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	"github.com/oioio-space/inkwell/protocol/fingerprint"
)

// ownWordsOf is what the person who asks to join reads aloud for r: the English words of its identity and its key.
func ownWordsOf(r *Runtime) [4]string {
	return identity.FingerprintV2(r.inv.dev.Public(), r.inv.dev.MLDSAPublicKey())
}

// entryOf is what a person types for four words they read from a screen.
func entryOf(words [4]string) string { return strings.Join(words[:], " ") }

// legibleEntry is four words of the list that nobody's screen shows: an entry that reads, for the tests that never reach
// the comparison.
const legibleEntry = "abandon ability able about"

// english is the set of the English BIP-39 list, read through [fingerprint.Words].
var english = sync.OnceValue(func() map[string]bool {
	set := make(map[string]bool, 2048)
	for i := range 2048 {
		set[fingerprint.Words([4]uint16{uint16(i)})[0]] = true
	}
	return set
})

// inEnglish reports whether every word is an entry of the English BIP-39 list.
func inEnglish(words [4]string) bool {
	return !slices.ContainsFunc(words[:], func(w string) bool { return !english()[w] })
}

// nullReply is a lobby reply nobody reads.
type nullReply struct{ io.Writer }

func (nullReply) SetWriteDeadline(time.Time) error { return nil }

// TestOwnWordsAreEnglish (W105, spec §8.9.6): the words of the person who asks (Session.OwnWords) and those the host
// shows (JoinRequest.Words) are entries of the English list and the English output of FingerprintV2, the same for the
// same device. Nothing in the runtime takes an interface language (it lives in the webview and cmd/inkwell), so no
// language can reach the words; this pins that no one adds one.
func TestOwnWordsAreEnglish(t *testing.T) {
	host, _ := startRuntime(t, nil, false)
	asker, _ := startRuntime(t, nil, false)
	own, err := asker.Session.OwnWords()
	if err != nil {
		t.Fatal(err)
	}
	if want := ownWordsOf(asker); own != want || !inEnglish(own) {
		t.Errorf("OwnWords() = %q, want the English words %q", own, want)
	}
	if hostWords, _ := host.Session.OwnWords(); hostWords == own {
		t.Error("two devices have the same words")
	}

	// The same person as the host shows it: a request of asker's device, as its link would prove it.
	if err := host.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	key := asker.inv.dev.MLDSAPublicKey()
	req := invite.RequestV2{Kind: invite.KindAsk, Name: "Bob", Key: key}.Encode()
	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan struct{})
	go func() {
		defer close(served)
		host.inv.currentHost().ServeV2(ctx, asker.Node.Local(), key, req, nullReply{io.Discard})
	}()
	defer func() { cancel(); <-served }()
	var reqs []JoinRequest
	waitUntil(t, "the request", func() bool { reqs = host.Session.Requests(); return len(reqs) == 1 })
	if got := reqs[0].Words; got != own || !inEnglish(got) {
		t.Errorf("the host shows %q for %q, want the same English words as the asker's OwnWords", got, own)
	}
}

// TestLanAskWordsMatchAndBindAnswer (I1 to I4, W105): two runtimes over mDNS. The words the host shows are the joiner's
// OwnWords, English; an answer carrying other words is request-gone and admits nobody, the request still waits; the
// refusal with the shown words reaches the joiner as ask-declined; the accept with the shown words admits.
func TestLanAskWordsMatchAndBindAnswer(t *testing.T) {
	a, _ := startRuntime(t, nil, true)
	b, _ := startRuntime(t, nil, true)
	c, _ := startRuntime(t, nil, true)
	if err := errors.Join(a.Node.LANError(), b.Node.LANError(), c.Node.LANError()); err != nil {
		t.Fatalf("mDNS is not available here (this test never skips): %v", err)
	}
	if err := a.Session.SetVisible(true, ""); err != nil {
		t.Fatal(err)
	}
	hostWords, err := a.Session.OwnWords()
	if err != nil {
		t.Fatal(err)
	}

	codeOf := func(err error) i18n.Code {
		if e, ok := errors.AsType[*i18n.Error](err); ok {
			return e.Code
		}
		return ""
	}
	ask := func(r *Runtime, name string) <-chan error {
		near := nearbyHost(t, r)
		end := make(chan error, 1)
		go func() {
			_, err := r.Session.Ask(context.Background(), near[0].Peer, name, entryOf(hostWords))
			end <- err
		}()
		return end
	}
	var reqs []JoinRequest
	wait := func(what string) JoinRequest {
		waitUntil(t, what, func() bool { reqs = a.Session.Requests(); return len(reqs) == 1 })
		return reqs[0]
	}

	// b: other words sign nothing and leave the request waiting; a refusal with the shown words ends it.
	bOwn, _ := b.Session.OwnWords()
	endB := ask(b, "Bob")
	row := wait("Bob's request")
	if row.Words != bOwn || !inEnglish(row.Words) || row.Words == hostWords {
		t.Fatalf("the host shows %q for Bob, Bob's OwnWords are %q, the host's own %q: want Bob's, in English", row.Words, bOwn, hostWords)
	}
	for name, other := range map[string][4]string{"the host's own": hostWords, "a word altered": {row.Words[0], row.Words[1], row.Words[2], "zoo"}} {
		err := a.Session.Answer(row.ID, "writer", other)
		if codeOf(err) != i18n.CodeRequestGone {
			t.Errorf("Answer with %s words = %v, want the code request-gone", name, err)
		}
	}
	if a.role(b) != 0 || len(a.Session.Requests()) != 1 {
		t.Fatalf("an answer with other words admitted (role %v) or ended the request (%d waiting)", a.role(b), len(a.Session.Requests()))
	}
	if err := a.Session.Answer(row.ID, "refuse", row.Words); err != nil {
		t.Fatal(err)
	}
	if err := <-endB; codeOf(err) != i18n.CodeAskDeclined {
		t.Errorf("Ask after a refusal = %v, want the code ask-declined", err)
	}
	if a.role(b) != 0 {
		t.Error("a refused request made a member")
	}

	// c: the accept with the shown words admits it.
	cOwn, _ := c.Session.OwnWords()
	endC := ask(c, "Carol")
	row = wait("Carol's request")
	if row.Words != cOwn || row.Name != "Carol" {
		t.Fatalf("the host shows %+v for Carol, her OwnWords are %q", row, cOwn)
	}
	if err := a.Session.Answer(row.ID, "writer", row.Words); err != nil {
		t.Fatal(err)
	}
	if err := <-endC; err != nil {
		t.Fatalf("Ask accepted = %v", err)
	}
	if got := a.role(c); got != trust.RoleWriter {
		t.Errorf("host sees the joiner as %v, want writer", got)
	}
}

// TestAskOutcomeCodes: each reason an Ask ends without admission reaches the webview as a code, never a Go text.
func TestAskOutcomeCodes(t *testing.T) {
	cut := fmt.Errorf("join: %w: %w", invite.ErrNoAnswer, io.ErrUnexpectedEOF) // the transport ended every retry
	tests := []struct {
		err  error
		name string
		want i18n.Code
	}{
		{&invite.RefusedError{Reason: invite.ReasonDeclined}, "declined", i18n.CodeAskDeclined},
		{&invite.RefusedError{Reason: invite.ReasonNoAnswer}, "no answer", i18n.CodeAskNoAnswer},
		{fmt.Errorf("join: %w", &invite.RefusedError{Reason: invite.ReasonNoAnswer}), "wrapped no answer", i18n.CodeAskNoAnswer},
		{&invite.RefusedError{Reason: invite.ReasonBusy}, "busy", i18n.CodeAskBusy},
		{&invite.RefusedError{Reason: invite.ReasonFailed}, "failed", i18n.CodeAskFailed},
		{&invite.RefusedError{Reason: invite.ReasonInvalid}, "invalid", i18n.CodeJoinInvalid},
		{fmt.Errorf("join: %w", &invite.RefusedError{Reason: invite.ReasonDeclined}), "wrapped declined", i18n.CodeAskDeclined},
		{cut, "transport stop", i18n.CodeAskUnreachable},
		{fmt.Errorf("join: %w: %w", invite.ErrNoAnswer, transport.ErrUnknownPeer), "no connection", i18n.CodeAskUnreachable},
		{fmt.Errorf("%w: %w", invite.ErrHostNeedsUpdate, io.EOF), "host of another version", i18n.CodeHostUpdate},
		{fmt.Errorf("%w: reply does not verify", invite.ErrBadProject), "reply that does not verify", i18n.CodeJoinInvalid},
		{fmt.Errorf("%w: reply exceeds", invite.ErrMalformed), "malformed reply", i18n.CodeJoinInvalid},
		{fmt.Errorf("join: %w", invite.ErrWordsDiffer), "words differ (AV-1)", i18n.CodeAskWordsDiffer},
		{invite.CheckEntry("one two"), "entry illegible (AV-2)", i18n.CodeAskWordsIllegible},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := askCoded(tc.err)
			e, ok := errors.AsType[*i18n.Error](got)
			if !ok || e.Code != tc.want {
				t.Fatalf("askCoded(%v) = %v, want the code %q", tc.err, got, tc.want)
			}
			if !errors.Is(got, tc.err) {
				t.Errorf("the cause is lost: %v", got)
			}
			if string(i18n.MarshalError(got)) != fmt.Sprintf(`{"code":%q}`, tc.want) {
				t.Errorf("the webview receives %s, want the code alone", i18n.MarshalError(got))
			}
		})
	}
	// Through Session.Ask: a device that is not nearby is no answer, as a failed connection is.
	rt, _ := startRuntime(t, nil, false)
	if _, err := rt.Session.Ask(t.Context(), "nobody", "Bob", legibleEntry); codeOfErr(err) != i18n.CodeAskUnreachable {
		t.Errorf("Ask of a device that is not nearby = %v, want the code ask-unreachable", err)
	}
	if askCoded(nil) != nil {
		t.Error("askCoded(nil) is an error")
	}
	if got := askCoded(context.Canceled); !errors.Is(got, context.Canceled) {
		t.Errorf("a cancellation became %v, want it unchanged", got)
	}
	if got := askCoded(errLeaving); !errors.Is(got, errLeaving) {
		t.Errorf("an already coded error became %v", got)
	}
}

func codeOfErr(err error) i18n.Code {
	if e, ok := errors.AsType[*i18n.Error](err); ok {
		return e.Code
	}
	return ""
}
