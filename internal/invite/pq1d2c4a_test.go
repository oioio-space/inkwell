package invite_test

import (
	"bytes"
	"context"
	"errors"
	"maps"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	pinvite "github.com/oioio-space/inkwell/protocol/invite"
)

// wordsOf is what both people compare for dev: the English words of its identity and its own ML-DSA key.
func wordsOf(dev *identity.Device) [4]string {
	return identity.FingerprintV2(dev.Public(), dev.MLDSAPublicKey())
}

// askEnd is how a joiner's Ask ended.
type askEnd struct {
	joined *invite.Joined
	err    error
}

// startAsk has dev ask p's host to join through a real Joiner, and returns where its end arrives.
func startAsk(ctx context.Context, p *project, dev *identity.Device) <-chan askEnd {
	end := make(chan askEnd, 1)
	j := p.joiner(dev, "Bob")
	go func() {
		joined, err := j.Ask(ctx, peerOf(p.admin), p.hostWords())
		end <- askEnd{joined, err}
	}()
	return end
}

// TestJoinerWordsAreThoseOfItsRequest (I1, spec §8.9.6): Joiner.Words equals FingerprintV2 of the identity the host
// resolves from the peer of the stream (the host's own KeyOf, applied to the peer the host receives) and of the key in
// the request bytes it receives, decoded from what the joiner wrote. The host side of the same comparison, through a
// real Host, is TestAskWordsMatchAcrossSides.
func TestJoinerWordsAreThoseOfItsRequest(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	var got []byte
	var from transport.PeerID
	d := &direct{host: p.host, from: peerOf(bob), proven: bob.MLDSAPublicKey(), hostKey: p.admin.MLDSAPublicKey(), clock: p.clock}
	d.serve = func(_ context.Context, f transport.PeerID, _, req []byte, _ transport.LobbyReply) bool {
		got, from = bytes.Clone(req), f
		return false // no answer: the exchange ends, the request was captured
	}
	j := invite.Joiner{Caller: d, KeyOf: keyOf, Name: "Bob", Self: bob.Public(), Key: bob.MLDSAPublicKey(), Now: p.clock.Now}
	if _, err := j.Ask(t.Context(), peerOf(p.admin), p.hostWords()); !errors.Is(err, invite.ErrNoAnswer) {
		t.Fatalf("Ask against a host that resets = %v, want ErrNoAnswer", err)
	}
	req, err := pinvite.DecodeRequestV2(got)
	if err != nil {
		t.Fatalf("the captured request does not decode: %v", err)
	}
	id, err := keyOf(from)
	if err != nil {
		t.Fatal(err)
	}
	want := identity.FingerprintV2(id, req.Key)
	if w := j.Words(); w != want {
		t.Errorf("Joiner.Words() = %q, want the words of the request it sends %q", w, want)
	}
	if w, own := j.Words(), wordsOf(bob); w != own {
		t.Errorf("Joiner.Words() = %q, want the words of its own keys %q", w, own)
	}
	if j.Words() == wordsOf(testDevice(t)) {
		t.Error("the words of two devices are equal")
	}
}

// TestAskWordsMatchAcrossSides (I1, I2, I3): through a real Joiner.Ask and a real Host, the words the host shows are the
// ones the joiner computed; a request whose key is not the one proven on the link makes no pending at all.
func TestAskWordsMatchAcrossSides(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob := testDevice(t)
	ctx, cancel := withTimeout(t)
	defer cancel()
	end := startAsk(ctx, p, bob)
	pend := waitPending(t, p.host, 1)
	if want := p.joiner(bob, "Bob").Words(); pend[0].Words != want {
		t.Errorf("the host shows %q, the joiner computed %q: want the same four words", pend[0].Words, want)
	}
	english := identity.FingerprintV2(bob.Public(), bob.MLDSAPublicKey())
	if pend[0].Words != english {
		t.Errorf("the host shows %q, want the English words of bob's keys %q", pend[0].Words, english)
	}
	if err := p.host.Answer(pend[0].ID, pend[0].Words, true, trust.RoleWriter); err != nil {
		t.Fatal(err)
	}
	if e := <-end; e.err != nil || p.list.Role(bob.Public()) != trust.RoleWriter {
		t.Errorf("Ask = %v, role %v after the accept with the shown words, want joined as writer", e.err, p.list.Role(bob.Public()))
	}

	// A request whose key is not the one the link proved is reset before any pending exists (§8.9.2).
	eve, mallory := testDevice(t), testDevice(t)
	d := &direct{host: p.host, from: peerOf(eve), proven: mallory.MLDSAPublicKey(), hostKey: p.admin.MLDSAPublicKey(), clock: p.clock}
	j := invite.Joiner{Caller: d, KeyOf: keyOf, Name: "Eve", Self: eve.Public(), Key: eve.MLDSAPublicKey(), Now: p.clock.Now}
	if _, err := j.Ask(ctx, peerOf(p.admin), p.hostWords()); !errors.Is(err, invite.ErrNoAnswer) {
		t.Errorf("Ask with a key other than the proven one = %v, want no answer", err)
	}
	if n := len(p.host.Pending()); n != 0 {
		t.Errorf("%d pending after a request that names another key than the proven one, want none", n)
	}
}

// TestAnswerBoundToShownWords (I4): an answer applies only to the pending request whose words it carries; any other
// words, even one word altered, sign nothing and leave the request waiting.
func TestAnswerBoundToShownWords(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob := testDevice(t)
	ctx, cancel := withTimeout(t)
	defer cancel()
	end := startAsk(ctx, p, bob)
	pend := waitPending(t, p.host, 1)
	id, words := pend[0].ID, pend[0].Words

	wrong := map[string][4]string{"another device": wordsOf(testDevice(t)), "no words": {}}
	for k := range words {
		altered := words
		altered[k] = "zoo"
		if altered == words {
			altered[k] = "abandon"
		}
		wrong["word "+string(rune('1'+k))+" altered"] = altered
	}
	for name, shown := range wrong {
		if err := p.host.Answer(id, shown, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
			t.Errorf("Answer with %s = %v, want ErrNoRequest", name, err)
		}
	}
	if p.issued.Load() != 0 || p.list.Role(bob.Public()) != 0 {
		t.Fatal("an answer with other words signed")
	}
	if got := p.host.Pending(); len(got) != 1 || got[0] != pend[0] {
		t.Fatalf("Pending() = %v after answers with other words, want the request still waiting", got)
	}
	if err := p.host.Answer(id+1, words, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
		t.Errorf("Answer of another ID with the shown words = %v, want ErrNoRequest", err)
	}
	if err := p.host.Answer(id, words, true, trust.RoleReader); err != nil {
		t.Fatalf("Answer with the shown words = %v, want nil", err)
	}
	if e := <-end; e.err != nil || p.list.Role(bob.Public()) != trust.RoleReader || p.issued.Load() != 1 {
		t.Errorf("Ask = %v, role %v, %d signed: want joined as reader with one signature", e.err, p.list.Role(bob.Public()), p.issued.Load())
	}
}

// TestAnswerOfAnEarlierHostNeverReachesANewOne (I4): the same device asks again of a new Host and shows the very same
// words; the answer to the first Host's request, given back with those words, still signs nothing and leaves the new
// request waiting: an ID names one request of the process, never two.
func TestAnswerOfAnEarlierHostNeverReachesANewOne(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob := testDevice(t)
	ctx, cancel := withTimeout(t)
	defer cancel()
	first, cancelFirst := context.WithCancel(ctx)
	endFirst := startAsk(first, p, bob)
	old := waitPending(t, p.host, 1)[0]
	cancelFirst()
	<-endFirst

	p.host = invite.NewHost(p.config()) // the application's runtime restarted: a new Host over the same list
	p.host.SetVisible(true, "")
	end := startAsk(ctx, p, bob)
	cur := waitPending(t, p.host, 1)[0]
	if cur.Words != old.Words {
		t.Fatalf("the same device shows %q then %q, the test needs the same words", old.Words, cur.Words)
	}
	if cur.ID == old.ID {
		t.Fatalf("the new Host's request has the ID %d of the earlier Host's", cur.ID)
	}
	if err := p.host.Answer(old.ID, old.Words, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
		t.Errorf("the earlier Host's answer = %v, want ErrNoRequest", err)
	}
	if p.issued.Load() != 0 || len(p.host.Pending()) != 1 {
		t.Fatalf("the earlier Host's answer signed %d or ended the new request (%d waiting)", p.issued.Load(), len(p.host.Pending()))
	}
	if err := p.host.Answer(cur.ID, cur.Words, true, trust.RoleReader); err != nil {
		t.Fatal(err)
	}
	if e := <-end; e.err != nil || p.list.Role(bob.Public()) != trust.RoleReader {
		t.Errorf("Ask = %v, role %v, want joined as reader", e.err, p.list.Role(bob.Public()))
	}
}

// TestRedeemCreatesNoPending (I7): an invitation's Redeem shows no words, creates no pending, asks for no comparison:
// the ticket is the consent.
func TestRedeemCreatesNoPending(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "") // the window is open: a Redeem still is no Ask
	bob := testDevice(t)
	var duringSign atomic.Int32
	p.beforeIssue = func(trust.Op) error {
		duringSign.Add(int32(len(p.host.Pending())))
		return nil
	}
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.joiner(bob, "Bob").Redeem(t.Context(), tk, p.clock.Now()); err != nil {
		t.Fatalf("Redeem = %v", err)
	}
	if p.issued.Load() != 1 || p.list.Role(bob.Public()) != trust.RoleWriter {
		t.Fatalf("the Redeem signed %d, role %v: want joined as writer with one signature", p.issued.Load(), p.list.Role(bob.Public()))
	}
	if n := duringSign.Load(); n != 0 {
		t.Errorf("%d pending while the Redeem was decided, want none", n)
	}
	if n := len(p.host.Pending()); n != 0 {
		t.Errorf("%d pending after the Redeem, want none", n)
	}
}

// modelRow is a request the model expects to wait at the host: the device that asked, the ID and the words the host
// shows, and the end of the goroutine that serves it.
type modelRow struct {
	words  [4]string
	cancel context.CancelFunc
	done   chan struct{}
	w      *answerLog
	served bool // what ServeV2 returned; read after done
	dev    int
	id     int
}

// askModel is the reference model of the host's pending/answer life cycle (I4, I6): which requests wait, which devices
// were declined, who is a member and how many signatures were made. The host under test must agree after every action.
type askModel struct {
	rt       *rapid.T
	p        *project
	devs     []*identity.Device
	relay    *identity.Device
	host     *invite.Host
	rows     map[int]*modelRow
	declined map[int]bool
	members  map[int]trust.Role
	all      []*modelRow // every request ever shown, by any Host, waiting or ended
	base     int
	signed   int
	visible  bool
}

func (m *askModel) wait(row *modelRow) {
	m.rt.Helper()
	select {
	case <-row.done:
	case <-time.After(10 * time.Second):
		m.rt.Fatalf("the request of device %d (ID %d) did not end", row.dev, row.id)
	}
}

// ask has device d ask the current host: a stranger's request waits; a member's, a declined device's, one made while
// the window is closed and a relay's (a key the link did not prove) end at once and wait for nothing.
func (m *askModel) ask(d int) {
	m.rt.Helper()
	dev := m.devs[d]
	key := dev.MLDSAPublicKey()
	req := requestV2(invite.KindAsk, invite.Ticket{}, key)
	if m.members[d] > 0 || (m.declined[d] && m.visible) || !m.visible {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		m.host.ServeV2(ctx, peerOf(dev), key, req, &answerLog{})
		return
	}
	for _, r := range m.rows {
		if r.dev == d {
			return // this device already waits: a second request of it is no event of this model
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	row := &modelRow{dev: d, cancel: cancel, done: make(chan struct{}), w: &answerLog{}}
	host := m.host
	go func() {
		defer close(row.done)
		row.served = host.ServeV2(ctx, peerOf(dev), key, req, row.w)
	}()
	deadline := time.Now().Add(10 * time.Second)
	for len(host.Pending()) != len(m.rows)+1 {
		if time.Now().After(deadline) {
			cancel()
			m.rt.Fatalf("no request waits after the Ask of device %d", d)
		}
		time.Sleep(time.Millisecond)
	}
	for _, pd := range host.Pending() {
		if _, known := m.rows[pd.ID]; !known {
			row.id, row.words = pd.ID, pd.Words
		}
	}
	for _, old := range m.all {
		if old.id == row.id {
			m.rt.Fatalf("ID %d names two requests (devices %d and %d): an ID must never be reused", row.id, old.dev, row.dev)
		}
	}
	m.rows[row.id] = row
	m.all = append(m.all, row)
}

// askRelay is an Ask whose request names the relay's key on a link that proved another key: reset, nothing waits.
func (m *askModel) askRelay(d int) {
	m.rt.Helper()
	key := m.relay.MLDSAPublicKey()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if m.host.ServeV2(ctx, peerOf(m.relay), m.devs[d].MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, key), &answerLog{}) {
		m.rt.Fatal("a request naming a key the link did not prove was answered")
	}
}

// answer gives a decision under the ID and the words of a request shown earlier, by this Host or an earlier one, ended
// or not, with the words of any request shown, or with one word altered, or under an ID that never named a request.
func (m *askModel) answer() {
	m.rt.Helper()
	decision := rapid.SampledFrom([]string{"refuse", "reader", "writer"}).Draw(m.rt, "decision")
	if len(m.all) == 0 {
		m.answerWith(nil, 1, [4]string{}, decision)
		return
	}
	target := rapid.SampledFrom(m.all).Draw(m.rt, "request")
	id := target.id
	if rapid.Bool().Draw(m.rt, "unknown ID") {
		id = rapid.SampledFrom([]int{0, -1, 1 << 30}).Draw(m.rt, "id")
		target = nil
	}
	shown := rapid.SampledFrom(m.all).Draw(m.rt, "words").words
	if rapid.Bool().Draw(m.rt, "altered") {
		shown = alter(shown, rapid.IntRange(0, 3).Draw(m.rt, "word"))
	}
	m.answerWith(target, id, shown, decision)
}

// answerRow answers a waiting request with the words it shows, or, near, with one of its words altered (a near
// match, which must sign nothing).
func (m *askModel) answerRow(row *modelRow, near bool) {
	m.rt.Helper()
	shown := row.words
	if near {
		shown = alter(shown, rapid.IntRange(0, 3).Draw(m.rt, "word"))
	}
	m.answerWith(row, row.id, shown, rapid.SampledFrom([]string{"refuse", "reader", "writer"}).Draw(m.rt, "decision"))
}

// answerWith gives the decision under id with shown, as the answer to target (the request whose words were on screen;
// nil for none), and compares the host's verdict with the model's: the answer applies if and only if target is the
// request that waits now under id and shown are its words. A request of an earlier Host, or one that was retried,
// is another request even for the same device and the same words.
func (m *askModel) answerWith(target *modelRow, id int, shown [4]string, decision string) {
	m.rt.Helper()
	role := map[string]trust.Role{"reader": trust.RoleReader, "writer": trust.RoleWriter}[decision]
	want := target != nil && m.rows[id] == target && shown == target.words
	err := m.host.Answer(id, shown, decision != "refuse", role)
	if !want {
		if !errors.Is(err, invite.ErrNoRequest) {
			m.rt.Fatalf("Answer(%d, %q, %s) = %v, want ErrNoRequest: this is not the waiting request whose words were shown", id, shown, decision, err)
		}
		return
	}
	row := target
	if err != nil {
		m.rt.Fatalf("Answer(%d, %q, %s) = %v, want nil: the request waits with these words", id, shown, decision, err)
	}
	m.wait(row)
	delete(m.rows, id)
	b := row.w.bytes()
	if decision == "refuse" {
		m.declined[row.dev] = true
		if rep, err := invite.DecodeReply(b); err != nil || rep.Kind != invite.ReplyRefused {
			m.rt.Fatalf("a refused request got %v, %v, want Refused", rep, err)
		}
		return
	}
	if len(b) == 0 || b[0] != byte(invite.ReplyWelcome) {
		m.rt.Fatalf("an accepted request got %d bytes starting %v, want a Welcome", len(b), b[:min(len(b), 1)])
	}
	m.signed++
	m.members[row.dev] = role
}

// alter returns words with word k replaced by another one.
func alter(words [4]string, k int) [4]string {
	if words[k] == "zoo" {
		words[k] = "abandon"
	} else {
		words[k] = "zoo"
	}
	return words
}

// endRow withdraws a waiting request by cutting its stream.
func (m *askModel) endRow(row *modelRow) {
	row.cancel()
	m.wait(row)
	if row.served {
		m.rt.Fatalf("a request whose stream ended was answered (device %d)", row.dev)
	}
	delete(m.rows, row.id)
}

// check is the invariant: the host's view equals the model's after every action.
func (m *askModel) check() {
	m.rt.Helper()
	got := m.host.Pending()
	if len(got) != len(m.rows) {
		m.rt.Fatalf("Pending() has %d requests, the model %d", len(got), len(m.rows))
	}
	for _, pd := range got {
		row, ok := m.rows[pd.ID]
		if !ok || pd.Words != row.words || pd.Peer != peerOf(m.devs[row.dev]) || pd.Words != wordsOf(m.devs[row.dev]) {
			m.rt.Fatalf("Pending() holds %+v, the model has %+v (words must be those of the requester's own keys)", pd, row)
		}
	}
	if n := int(m.p.issued.Load()); n != m.signed {
		m.rt.Fatalf("%d signatures, the model expects %d: an Add is signed only for an accepted request whose words were given back", n, m.signed)
	}
	if n := m.p.list.Len(); n != m.base+m.signed {
		m.rt.Fatalf("the list has %d ops, want %d", n, m.base+m.signed)
	}
	for d, dev := range m.devs {
		if got := m.p.list.Role(dev.Public()); got != m.members[d] {
			m.rt.Fatalf("device %d has role %v in the list, the model %v", d, got, m.members[d])
		}
		if m.members[d] > 0 && !bytes.Equal(m.p.list.BoundKey(dev.Public()), dev.MLDSAPublicKey()) {
			m.rt.Fatalf("device %d was admitted under another key than the one its link proved", d)
		}
	}
}

// TestAskAnswerModel (I4, I6): random sequences of asks by up to three devices (and a relay that names a key the link
// did not prove), retries after a cut stream, answers carrying the ID and the words of any row ever shown, one word
// altered or not, the window closing and a new Host that reuses the IDs, against a reference model: an Add is signed
// if and only if an answer carried the words of that same waiting request and accepted; its key is the proven key.
func TestAskAnswerModel(t *testing.T) {
	admin := testDevice(t)
	devs := []*identity.Device{testDevice(t), testDevice(t), testDevice(t)}
	relay := testDevice(t)
	rapid.Check(t, func(rt *rapid.T) {
		p := projectOf(t, admin, nil)
		m := &askModel{
			rt: rt, p: p, devs: devs, relay: relay, host: p.host, visible: true, base: p.list.Len(),
			rows: map[int]*modelRow{}, declined: map[int]bool{}, members: map[int]trust.Role{},
		}
		p.host.SetVisible(true, "")
		defer func() {
			for _, row := range m.rows {
				row.cancel()
				<-row.done
			}
		}()
		// pickRow draws a waiting request; nil when none waits.
		pickRow := func() *modelRow {
			if len(m.rows) == 0 {
				return nil
			}
			ids := slices.Sorted(maps.Keys(m.rows))
			return m.rows[rapid.SampledFrom(ids).Draw(rt, "row")]
		}
		withRow := func(f func(*modelRow)) func(*rapid.T) {
			return func(*rapid.T) {
				if row := pickRow(); row != nil {
					f(row)
				}
			}
		}
		rt.Repeat(map[string]func(*rapid.T){
			"":           func(*rapid.T) { m.check() },
			"ask":        func(*rapid.T) { m.ask(rapid.IntRange(0, 2).Draw(rt, "device")) },
			"relay":      func(*rapid.T) { m.askRelay(rapid.IntRange(0, 2).Draw(rt, "device")) },
			"answer":     func(*rapid.T) { m.answer() },
			"answerRow":  withRow(func(row *modelRow) { m.answerRow(row, false) }),
			"answerNear": withRow(func(row *modelRow) { m.answerRow(row, true) }),
			"cut":        withRow(m.endRow),
			"windowOff": func(*rapid.T) {
				m.host.SetVisible(false, "")
				m.visible = false
				for _, row := range slices.Collect(func(yield func(*modelRow) bool) {
					for _, r := range m.rows {
						if !yield(r) {
							return
						}
					}
				}) {
					m.wait(row)
					delete(m.rows, row.id)
				}
			},
			"windowOn": func(*rapid.T) { m.host.SetVisible(true, ""); m.visible = true },
			"newHost": func(*rapid.T) {
				for _, row := range slices.Collect(func(yield func(*modelRow) bool) {
					for _, r := range m.rows {
						if !yield(r) {
							return
						}
					}
				}) {
					m.endRow(row)
				}
				m.host = invite.NewHost(p.config())
				m.host.SetVisible(true, "")
				m.visible = true
				m.declined = map[int]bool{}
			},
		})
	})
}
