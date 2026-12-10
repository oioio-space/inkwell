package invite_test

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
)

// Block PQ1d2c6 (spec §8.9.6 AV-1 to AV-4, §8.9.3 step 8; model docs/protocol/tla/AskMutual.tla): the device that joins
// compares the words of the connection that carries an Ask with the words its person typed, before the first byte, on
// every attempt, and keeps only a list that binds the host to the key it compared.

// Keys of the corpus (fingerprint.json fp-golden and fp-key-last-byte): the key a host proves, and the key a device that
// holds the host's identity but not its ML-DSA key proves (the quantum forger Q of the model).
var (
	keyH = bytes.Repeat([]byte{0x5a}, 1952)
	keyQ = func() []byte { k := bytes.Repeat([]byte{0x5a}, 1952); k[1951] = 0x5b; return k }()
)

// wordsOfHost is the entry of a person who reads the four words of (the host identity of p, key) from a screen.
func wordsOfHost(p *project, key []byte) string {
	w := identity.FingerprintV2(p.admin.Public(), key)
	return strings.Join(w[:], " ")
}

// probe is a direct caller that counts what the tests of this block look at: the calls made (one per attempt, a call
// that its gate refuses opens no stream), the request bytes written, and the key proven on the connection of each call.
type probe struct {
	direct
	// keyAt, if set, is the key the connection of each call proves, counted from 1 (a retry reaches the host on another
	// connection); hostKey by default.
	keyAt func(call int) []byte
	// firstKey is what the peer's first live link proved, which a lookup by peer (not by stream) would return.
	firstKey     []byte
	calls, wrote atomic.Int32
}

// FirstKey is the key proven on the peer's first live link, which an implementation that looked a key up by peer would
// use (spec §8.9.6, AV-1: never). Production code never calls it; the mutant G3 does.
func (c *probe) FirstKey(transport.PeerID) []byte { return c.firstKey }

// countingStream counts the request bytes written on a stream.
type countingStream struct {
	transport.LobbyStream
	n *atomic.Int32
}

func (s countingStream) Write(b []byte) (int, error) {
	s.n.Add(int32(len(b))) // #nosec G115 -- a request is a few KiB.
	return s.LobbyStream.Write(b)
}

// CallLobby counts the call and hands the gate the key of its connection, then calls as a direct caller does.
func (c *probe) CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, gate transport.LobbyGate, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error {
	call := int(c.calls.Add(1))
	key := c.hostKey
	if c.keyAt != nil {
		key = c.keyAt(call)
	}
	var judged transport.LobbyGate
	if gate != nil {
		judged = func([]byte) error { return gate(key) }
	}
	return c.direct.CallLobby(ctx, to, versions, judged, func(v transport.LobbyVersion, s transport.LobbyStream) error {
		return exchange(v, countingStream{s, &c.wrote})
	})
}

// askerOn is dev's joiner on c, a caller whose links prove the keys that the test says, whatever the host really holds:
// the host's real ML-DSA key is never involved before the Welcome.
func (p *project) askerOn(dev *identity.Device, c *probe) invite.Joiner {
	c.from, c.proven, c.clock = peerOf(dev), dev.MLDSAPublicKey(), p.clock
	if c.host == nil {
		c.host = p.host
	}
	return invite.Joiner{Caller: c, KeyOf: keyOf, Name: "Bob", Self: dev.Public(), Key: dev.MLDSAPublicKey(), Now: p.clock.Now}
}

// capture makes c's host record the request it reads and answer nothing: a lost attempt.
func capture(d *probe, got *[][]byte) {
	d.serve = func(_ context.Context, _ transport.PeerID, _, req []byte, _ transport.LobbyReply) bool {
		*got = append(*got, bytes.Clone(req))
		return false
	}
}

// TestAskComparesBeforeWrite (AV-1, MA1, MA9): a host whose link proves another key than the one whose words the person
// typed reads no byte of the request: the call ends with ErrWordsDiffer, nothing is written, and no request reaches the
// host. With the right key on the link the request is written, so that the refusal is the comparison's and not a
// stream that cannot be written.
func TestAskComparesBeforeWrite(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob := testDevice(t)
	entry := wordsOfHost(p, keyH)

	var served [][]byte
	forger := &probe{hostKey: keyQ}
	capture(forger, &served)
	_, err := p.askerOn(bob, forger).Ask(t.Context(), peerOf(p.admin), entry)
	if !errors.Is(err, invite.ErrWordsDiffer) {
		t.Fatalf("AV-1: an Ask on a link proving another key = %v, want ErrWordsDiffer", err)
	}
	if n := forger.wrote.Load(); n != 0 || len(served) != 0 || len(p.host.Pending()) != 0 {
		t.Errorf("AV-1: %d request bytes written, %d requests served, %d pending after the words differed; want none", n, len(served), len(p.host.Pending()))
	}

	honest := &probe{hostKey: keyH}
	capture(honest, &served)
	if _, err := p.askerOn(bob, honest).Ask(t.Context(), peerOf(p.admin), entry); !errors.Is(err, invite.ErrNoAnswer) {
		t.Fatalf("AV-1: an Ask on a link proving the typed key = %v, want the request written (lost: ErrNoAnswer)", err)
	}
	if honest.wrote.Load() == 0 || len(served) != 1 {
		t.Errorf("AV-1: %d request bytes written, %d requests served on a link whose words match; want the request", honest.wrote.Load(), len(served))
	}

	// What the person typed that does not read connects nothing: not even a stream is opened.
	none := &probe{hostKey: keyH}
	if _, err := p.askerOn(bob, none).Ask(t.Context(), peerOf(p.admin), "expect maid patient"); !errors.Is(err, invite.ErrEntryIllegible) || none.calls.Load() != 0 {
		t.Errorf("AV-2: an illegible entry = %v after %d calls, want ErrEntryIllegible with none made", err, none.calls.Load())
	}
}

// askAttempts runs the retry rule IV-5 over Ask as the application does: after a transport failure (ErrNoAnswer) it waits
// (the fake clock advances) and asks again, as invite.NextAttempt says; any other end stops. It returns the last result.
func askAttempts(ctx context.Context, p *project, j invite.Joiner, entry string) (*invite.Joined, error) {
	first := p.clock.Now()
	for n := 1; ; n++ {
		joined, err := j.Ask(ctx, peerOf(p.admin), entry)
		result := invite.ResultInvalidReply
		switch {
		case err == nil:
			result = invite.ResultWelcome
		case errors.Is(err, invite.ErrNoAnswer):
			result = invite.ResultTransport
		}
		next := invite.NextAttempt(invite.KindAsk, result, n, p.clock.Now().Sub(first))
		if next.Action != invite.ActionRetry {
			return joined, err
		}
		p.clock.Advance(next.After)
	}
}

// TestAskWordsDifferNoRetry (AV-1, IV-5): words that differ end the request with ErrWordsDiffer, which is not a
// transport failure: exactly one attempt is made, the retry rule says stop, and no wait is taken.
func TestAskWordsDifferNoRetry(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	d := &probe{hostKey: keyQ}
	var served [][]byte
	capture(d, &served)
	before := p.clock.Now()
	_, err := askAttempts(t.Context(), p, p.askerOn(bob, d), wordsOfHost(p, keyH))
	if !errors.Is(err, invite.ErrWordsDiffer) || errors.Is(err, invite.ErrNoAnswer) {
		t.Fatalf("IV-5: the end of an Ask on other words = %v, want ErrWordsDiffer and no ErrNoAnswer (no retry)", err)
	}
	if n := d.calls.Load(); n != 1 {
		t.Errorf("IV-5: %d calls for an Ask whose words differ, want exactly 1 (no retry)", n)
	}
	if waited := p.clock.Now().Sub(before); waited != 0 || d.wrote.Load() != 0 {
		t.Errorf("IV-5: waited %v and wrote %d bytes after words that differ, want neither", waited, d.wrote.Load())
	}
	if next := invite.NextAttempt(invite.KindAsk, invite.ResultInvalidReply, 1, 0); next.Action != invite.ActionStop {
		t.Errorf("NextAttempt(invalid reply) = %v, want a stop", next)
	}
}

// TestAskRetryRechecks (AV-1, MA5): the first attempt is on the host and its words match, and it is lost; the retry
// reaches the same peer on another connection that proves another key: the comparison is made again, and nothing is
// written on the second stream.
func TestAskRetryRechecks(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	var afterFirst int32 // the bytes written when the second stream opens: the first attempt's request
	d := &probe{}
	d.keyAt = func(call int) []byte {
		if call == 1 {
			return keyH
		}
		afterFirst = d.wrote.Load()
		return keyQ
	}
	var served [][]byte
	capture(d, &served)
	_, err := askAttempts(t.Context(), p, p.askerOn(bob, d), wordsOfHost(p, keyH))
	if !errors.Is(err, invite.ErrWordsDiffer) {
		t.Fatalf("AV-1: the retry on a link proving another key = %v, want ErrWordsDiffer", err)
	}
	if n := d.calls.Load(); n != 2 || len(served) != 1 {
		t.Errorf("AV-1: %d calls, %d requests reached the host; want 2 calls and the first attempt's request only", n, len(served))
	}
	if afterFirst == 0 || d.wrote.Load() != afterFirst {
		t.Errorf("AV-1: %d bytes written by the first attempt, %d over both; want the second stream to carry none", afterFirst, d.wrote.Load())
	}
}

// TestAskWordsOfTheAskConnection (AV-1, MA3, MA10): two links reach one peer. The first live link proves KA and served
// the Hello; the stream that would carry the Ask is on another, which proves KB. The person typed the words of KA: the
// words are those of the stream's own connection, so nothing is written on it.
func TestAskWordsOfTheAskConnection(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	keyA, keyB := keyH, keyQ
	d := &probe{hostKey: keyB, firstKey: keyA}
	var served [][]byte
	capture(d, &served)
	_, err := p.askerOn(bob, d).Ask(t.Context(), peerOf(p.admin), wordsOfHost(p, keyA))
	if !errors.Is(err, invite.ErrWordsDiffer) {
		t.Fatalf("AV-1: the words of another link than the stream's = %v, want ErrWordsDiffer", err)
	}
	if n := d.wrote.Load(); n != 0 || len(served) != 0 {
		t.Errorf("AV-1: %d request bytes written on the stream of the other connection, want none", n)
	}
	// The words of the stream's own connection do match.
	d2 := &probe{hostKey: keyB, firstKey: keyA}
	capture(d2, &served)
	if _, err := p.askerOn(bob, d2).Ask(t.Context(), peerOf(p.admin), wordsOfHost(p, keyB)); errors.Is(err, invite.ErrWordsDiffer) || d2.wrote.Load() == 0 {
		t.Errorf("AV-1: the words of the stream's connection = %v with %d bytes written, want the request written", err, d2.wrote.Load())
	}
}

// TestAskStep8HostBound (AV-3, MA6, spec §8.9.3 step 8): the person verified the words of a key that the host proves on
// its link, and the host serves a list that binds it to another key. The list is not kept: the end is ErrBadProject.
func TestAskStep8HostBound(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob := testDevice(t)
	// The link proves keyH, whose words the person typed; the list binds the host to its own key (p.admin's).
	d := &probe{hostKey: keyH}
	j := p.askerOn(bob, d)
	ctx, cancel := withTimeout(t)
	defer cancel()
	end := make(chan askEnd, 1)
	go func() {
		joined, err := j.Ask(ctx, peerOf(p.admin), wordsOfHost(p, keyH))
		end <- askEnd{joined, err}
	}()
	pend := waitPending(t, p.host, 1)
	if err := p.host.Answer(pend[0].ID, pend[0].Words, true, trust.RoleWriter); err != nil {
		t.Fatal(err)
	}
	e := <-end
	if !errors.Is(e.err, invite.ErrBadProject) || e.joined != nil {
		t.Fatalf("AV-3: a list binding the host to another key than the compared one = %v, %v; want ErrBadProject and nothing kept", e.joined, e.err)
	}
	if errors.Is(e.err, invite.ErrNoAnswer) {
		t.Errorf("AV-3: the failure of step 8 is final, not a transport failure: %v", e.err)
	}
}

// TestAskHonestJoins (AV-1, HonestJoins): whatever the losses before it (up to two attempts), an Ask whose entry is
// right joins; with a wrong word, whichever, it writes nothing at all and ends at the first attempt. The device asks as
// a member, so that the host answers with the Welcome and no person is needed.
func TestAskHonestJoins(t *testing.T) {
	p := newProject(t)
	hostKey := p.admin.MLDSAPublicKey()
	good := wordsOfHost(p, hostKey)
	rapid.Check(t, func(rt *rapid.T) {
		lost := rapid.IntRange(0, 2).Draw(rt, "lost attempts")
		wrong := rapid.Bool().Draw(rt, "a wrong word")
		which := rapid.IntRange(0, 3).Draw(rt, "which word")
		entry := good
		if wrong {
			words := strings.Fields(good)
			words[which] = map[bool]string{true: "abandon", false: "zoo"}[words[which] == "zoo"]
			entry = strings.Join(words, " ")
		}
		bob := testDevice(t)
		p.member(t, bob)
		d := &probe{hostKey: hostKey}
		j := p.askerOn(bob, d)
		serve := d.host.ServeV2
		var calls int
		d.serve = func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
			calls++
			if calls <= lost {
				return false // the answer never comes: a lost attempt
			}
			return serve(ctx, from, proven, req, w)
		}
		ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
		defer cancel()
		joined, err := askAttempts(ctx, p, j, entry)
		switch {
		case wrong && (!errors.Is(err, invite.ErrWordsDiffer) || d.wrote.Load() != 0 || d.calls.Load() != 1):
			rt.Fatalf("a wrong word (%d): %v, %d bytes written over %d calls; want ErrWordsDiffer, nothing written, one call", which, err, d.wrote.Load(), d.calls.Load())
		case !wrong && (err != nil || joined == nil || int(d.calls.Load()) != lost+1):
			rt.Fatalf("right words after %d lost attempts: %v, %v after %d calls; want joined after %d", lost, joined, err, d.calls.Load(), lost+1)
		}
	})
}
