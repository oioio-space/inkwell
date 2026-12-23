package invite_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	limits "github.com/oioio-space/inkwell/protocol"
	pinvite "github.com/oioio-space/inkwell/protocol/invite"
)

// TestJoinerV2RefusesOversizedReply (§8.9.1): a one-object reply over MaxReply is a malformed answer, not a truncated valid reply.
func TestJoinerV2RefusesOversizedReply(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	d := &direct{host: p.host, from: peerOf(bob), proven: bob.MLDSAPublicKey(), clock: p.clock}
	d.serve = func(_ context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
		_, err := w.Write(append([]byte{byte(invite.ReplyHello)}, bytes.Repeat([]byte{'x'}, invite.MaxReply)...))
		return err == nil
	}
	j := p.joiner(bob, "Bob")
	j.Caller = d
	if _, err := j.Hello(t.Context(), peerOf(testDevice(t))); !errors.Is(err, invite.ErrMalformed) || !strings.Contains(err.Error(), "reply exceeds") {
		t.Fatalf("Hello(oversized reply) = %v, want the bounded-read ErrMalformed verdict", err)
	}
}

// serveV2 runs p's host on one 2.0.0 request from dev, proven under proven, and returns whether it answered and what.
func (p *project) serveV2(ctx context.Context, dev *identity.Device, proven, req []byte) (bool, *answerLog) {
	w := &answerLog{}
	return p.host.ServeV2(ctx, peerOf(dev), proven, req, w), w
}

// TestHostV2BindsProvenKey (§8.9.2): a request whose key is not the link's proven key, or a member whose link is not
// proven under its bound key, is reset without reply, and nothing changes; otherwise the Add carries the proven key.
func TestHostV2BindsProvenKey(t *testing.T) {
	p := newProject(t)
	bob, eve := testDevice(t), testDevice(t)
	bobKey, eveKey := bob.MLDSAPublicKey(), eve.MLDSAPublicKey()
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.host.SetVisible(true, "")
	unchanged := func(what string, before int) {
		t.Helper()
		if p.list.Len() != before || !p.host.Outstanding(tk) || len(p.host.Pending()) != 0 {
			t.Errorf("%s changed something: %d ops (want %d), ticket outstanding %v, %d waiting", what, p.list.Len(), before, p.host.Outstanding(tk), len(p.host.Pending()))
		}
	}
	n := p.list.Len()
	for name, c := range map[string]struct {
		kind          invite.RequestKind
		named, proven []byte
	}{
		"redeem naming its key on a link proven under another": {invite.KindRedeem, bobKey, eveKey},
		"redeem naming another's key on its own link":          {invite.KindRedeem, eveKey, bobKey},
		"ask naming its key on a link proven under another":    {invite.KindAsk, bobKey, eveKey},
	} {
		if ok, w := p.serveV2(t.Context(), bob, c.proven, requestV2(c.kind, tk, c.named)); ok || len(w.writes) != 0 {
			t.Errorf("%s: answered %v with %d writes, want a reset", name, ok, len(w.writes))
		}
		unchanged(name, n)
	}
	if ok, _ := p.serveV2(t.Context(), bob, bobKey, requestV2(invite.KindRedeem, tk, bobKey)); !ok {
		t.Fatal("a Redeem naming the proven key got no answer")
	}
	if got := p.list.BoundKey(bob.Public()); !bytes.Equal(got, bobKey) {
		t.Error("the Add does not carry the key proven on the link")
	}
	// Bob is a member now: a link proven under another key than its bound one is reset, even naming that key.
	n = p.list.Len()
	if ok, w := p.serveV2(t.Context(), bob, eveKey, requestV2(invite.KindAsk, tk, bobKey)); ok || len(w.writes) != 0 {
		t.Error("a member naming its bound key over a link proven under another key was answered")
	}
	if p.list.Len() != n || !bytes.Equal(p.list.BoundKey(bob.Public()), bobKey) {
		t.Error("a member's reset request changed the list")
	}
}

// TestHostV2StreamsWelcome (§8.9.1, §8.9.5 « Mémoire »): the Welcome is the header, then one op per write, each of at
// most 2 + 16 384 bytes, genesis first in causal order; the joiner's reader accepts it.
func TestHostV2StreamsWelcome(t *testing.T) {
	p := newProject(t)
	for range 3 {
		p.member(t, testDevice(t))
	}
	bob := testDevice(t)
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	ok, w := p.serveV2(t.Context(), bob, bob.MLDSAPublicKey(), requestV2(invite.KindRedeem, tk, bob.MLDSAPublicKey()))
	if !ok {
		t.Fatal("ServeV2(Redeem) got no answer")
	}
	head := w.writes[0]
	if len(head) != 7 || head[0] != byte(invite.ReplyWelcome) {
		t.Fatalf("first write %x, want the 7-byte header of a Welcome", head)
	}
	n := int(binary.BigEndian.Uint16(head[1:3]))
	if n != p.list.Len() || len(w.writes) != 1+n {
		t.Fatalf("header announces %d ops in %d object writes; the list has %d", n, len(w.writes)-1, p.list.Len())
	}
	ops := p.list.Since(nil)
	for i, obj := range w.writes[1:] {
		if len(obj) > 2+limits.MaxWelcomeV2ObjectBytes || !bytes.Equal(obj[2:], trust.Encode(ops[i])) {
			t.Errorf("object %d: %d bytes, not one op in causal order", i, len(obj))
		}
	}
	if ops[0].Kind != trust.OpGenesis {
		t.Error("the Welcome does not begin with the genesis")
	}
	project := tk.Project
	l, err := pinvite.ReadWelcomeV2(bytes.NewReader(w.bytes()), pinvite.Joiner{Project: &project, Public: bob.Public(), Key: bob.MLDSAPublicKey()}, nil)
	if err != nil || l.Len() != p.list.Len() {
		t.Errorf("ReadWelcomeV2(the host's Welcome) = %v; want the host's list", err)
	}
}

// TestHostV2MemberBudget (§8.9.5): IV-8 version 2 on the host. A member's Welcomes are served while its bucket, full
// at the start, holds them (exactly B / total of them), then reset until r refills total; a Welcome cut midway gives
// back its unwritten bytes; an admission's Welcome is not charged; concurrent requests never overdraw the bucket.
func TestHostV2MemberBudget(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	p.member(t, bob)
	ask := func(dev *identity.Device, failAt int) bool { return askV2(t, p, dev, &answerLog{failAt: failAt}) }
	welcome := func() int {
		w, err := pinvite.NewWelcomeV2(p.list)
		if err != nil {
			t.Fatal(err)
		}
		return w.Total()
	}
	refill := refillTime
	drain := func(dev *identity.Device) int {
		n := 0
		for ask(dev, 0) {
			n++
		}
		return n
	}
	total := welcome()
	if got, want := drain(bob), limits.LobbyWelcomeBudgetBytes/total; got != want {
		t.Errorf("a full bucket served %d Welcomes of %d bytes, want B / total = %d", got, total, want)
	}
	p.clock.Advance(refill(total))
	if !ask(bob, 0) || ask(bob, 0) {
		t.Error("after r refilled one Welcome, want one served, the next reset")
	}
	// A Welcome cut after its header and first op: the rest comes back, so the time of that op alone serves the next.
	p.clock.Advance(refill(total))
	if ask(bob, 2) {
		t.Fatal("a Welcome whose stream was cut reported an answer")
	}
	first := len(trust.Encode(p.list.Since(nil)[0]))
	p.clock.Advance(refill(first))
	if !ask(bob, 0) {
		t.Error("a cut Welcome did not give back its unwritten bytes")
	}
	// On a fresh full bucket, cutting after the header and first op must leave exactly B-written bytes.
	q := newProject(t)
	cutMember := testDevice(t)
	q.member(t, cutMember)
	qw, err := pinvite.NewWelcomeV2(q.list)
	if err != nil {
		t.Fatal(err)
	}
	total = qw.Total()
	cut := &answerLog{failAt: 2}
	if q.host.ServeV2(t.Context(), peerOf(cutMember), cutMember.MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, cutMember.MLDSAPublicKey()), cut) {
		t.Fatal("an interrupted Welcome reported an answer")
	}
	if len(cut.writes) != 2 {
		t.Fatalf("interrupted Welcome wrote %d objects, want header and first op", len(cut.writes))
	}
	written := len(cut.writes[1]) - 2 // the object's two-byte length is framing, outside the budget
	available := limits.LobbyWelcomeBudgetBytes - written
	servedAfterCut := 0
	for {
		w := &answerLog{}
		if !q.host.ServeV2(t.Context(), peerOf(cutMember), cutMember.MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, cutMember.MLDSAPublicKey()), w) {
			break
		}
		servedAfterCut++
	}
	if want := available / total; servedAfterCut != want {
		t.Errorf("after writing %d bytes before a cut, budget served %d whole Welcomes, want %d from %d remaining bytes", written, servedAfterCut, want, available)
	}
	remainder := available % total
	if remainder > 0 {
		q.clock.Advance(refill(total - remainder))
		w := &answerLog{}
		if !q.host.ServeV2(t.Context(), peerOf(cutMember), cutMember.MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, cutMember.MLDSAPublicKey()), w) {
			t.Errorf("refilling %d bytes to the exact next-Welcome threshold did not serve it", total-remainder)
		}
	}
	// An admission is not charged: Carol, admitted by a ticket, still has a full bucket.
	carol := testDevice(t)
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	if ok, _ := p.serveV2(t.Context(), carol, carol.MLDSAPublicKey(), requestV2(invite.KindRedeem, tk, carol.MLDSAPublicKey())); !ok {
		t.Fatal("Carol's admission got no answer")
	}
	total = welcome()
	if got, want := drain(carol), limits.LobbyWelcomeBudgetBytes/total; got != want {
		t.Errorf("after her admission Carol was served %d Welcomes, want %d: the admission was charged", got, want)
	}
	// Concurrent requests never overdraw the bucket, and a request that is not served is not charged. Four concurrent
	// requests of one device are served once or twice, as a newer one supersedes a waiting one (IV-3) and the schedule
	// decides how many wait together (MB1; TestMB1_* fix the schedules); under any schedule, the burst and the requests
	// asked one after another are served exactly the two Welcomes the bucket holds.
	_ = drain(bob)
	p.clock.Advance(refill(2 * total))
	var served atomic.Int32
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			if ask(bob, 0) {
				served.Add(1)
			}
		})
	}
	wg.Wait()
	after := 0
	for range 3 {
		if ask(bob, 0) {
			after++
		}
	}
	if burst := int(served.Load()); burst < 1 || burst > 2 || burst+after != 2 {
		t.Errorf("on a bucket of 2 Welcomes, 4 concurrent requests served %d, then 3 in turn %d; want 1 or 2, and 2 in all", burst, after)
	}
}

// TestHostV2CutsStalledReader (§8.9.5): a joiner that stops reading is cut at WelcomeDeadline: D_obj after the last
// whole object, renewed by each object, and within the body's total; the stream is reset.
func TestHostV2CutsStalledReader(t *testing.T) {
	p := newProject(t)
	for range 5 {
		p.member(t, testDevice(t))
	}
	bob := testDevice(t)
	p.member(t, bob)
	pp := &pipe{clock: p.clock, capacity: 8 << 10}
	res := make(chan bool, 1)
	go func() {
		res <- p.host.ServeV2(t.Context(), peerOf(bob), bob.MLDSAPublicKey(), requestV2(invite.KindAsk, invite.Ticket{}, bob.MLDSAPublicKey()), hostEnd{pp})
	}()
	defer pp.end(true)
	settle := func() { // the host has written what fits
		for prev := -1; prev != pp.inFlight(); {
			prev = pp.inFlight()
			time.Sleep(50 * time.Millisecond)
		}
	}
	notCut := func(at string) {
		t.Helper()
		select {
		case <-res:
			t.Fatalf("the host was cut at %s, before its deadline", at)
		case <-time.After(100 * time.Millisecond):
		}
	}
	settle()
	p.clock.Advance(20 * time.Second)
	notCut("20 s")
	buf := make([]byte, 6<<10) // the joiner reads: the host writes its next object, which renews its deadline
	if _, err := pp.Read(buf); err != nil {
		t.Fatal(err)
	}
	settle()
	p.clock.Advance(15 * time.Second) // 35 s: past D_obj from the header, within D_obj of the last object
	notCut("35 s")
	p.clock.Advance(16 * time.Second) // 51 s: past both D_obj from the last object and the body's total
	select {
	case ok := <-res:
		if ok {
			t.Error("a host whose joiner stalled finished its Welcome")
		}
	case <-time.After(5 * time.Second):
		t.Error("the host was not cut past its deadline")
	}
}

// forgedHost answers a 2.0.0 request with body, then nothing more; it ends the stream when end is set.
func forgedHost(body []byte, end bool) func(context.Context, transport.PeerID, []byte, []byte, transport.LobbyReply) bool {
	return func(ctx context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
		if _, err := w.Write(body); err != nil || end {
			return err == nil
		}
		<-ctx.Done()
		return false
	}
}

// welcomeBytes is the Welcome of l, as a host streams it.
func welcomeBytes(t *testing.T, l *trust.List) []byte {
	t.Helper()
	w, err := pinvite.NewWelcomeV2(l)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err := w.Send(&b, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// TestJoinerV2StopsAtRefusedObject (§8.9.3): a refused object (a bad op, another project, an Add under another key)
// ends the request at once with « invitation non valable » (ErrBadProject, not a transport failure: no IV-5 retry),
// the stream reset, nothing held.
func TestJoinerV2StopsAtRefusedObject(t *testing.T) {
	p := newProject(t)
	bob, eve := testDevice(t), testDevice(t)
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	g := trust.Encode(p.list.Since(nil)[0])
	bad := []byte{byte(invite.ReplyWelcome), 0, 2, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(bad[3:], uint32(len(g)+100))
	bad = binary.BigEndian.AppendUint16(bad, uint16(len(g)))
	bad = append(bad, g...)
	bad = binary.BigEndian.AppendUint16(bad, 100)
	bad = append(bad, make([]byte, 100)...)
	other := newProject(t)
	other.member(t, bob)
	wrongKey := newProject(t)
	if _, err := wrongKey.list.IssueWith(wrongKey.admin, trust.Op{Kind: trust.OpAdd, Subject: bob.Public(), Role: trust.RoleWriter, Name: "b", Key: eve.MLDSAPublicKey()}); err != nil {
		t.Fatal(err)
	}
	forWrongKey := tk // its project's genesis passes step 4: the failure is step 7
	forWrongKey.Project, forWrongKey.Host = wrongKey.list.Project(), peerOf(wrongKey.admin)
	for _, c := range []struct {
		name   string
		body   []byte
		ticket invite.Ticket
	}{
		{"a-bad-op", bad, tk},
		{"another-project", welcomeBytes(t, other.list), tk},
		{"an-Add-under-another-key", welcomeBytes(t, wrongKey.list), forWrongKey},
	} {
		t.Run(c.name, func(t *testing.T) {
			j := p.joiner(bob, "Bob")
			d := j.Caller.(*direct)
			var calls atomic.Int32
			forged := forgedHost(c.body, true)
			d.serve = func(ctx context.Context, from transport.PeerID, proven, req []byte, w transport.LobbyReply) bool {
				calls.Add(1)
				return forged(ctx, from, proven, req, w)
			}
			joined, err := j.Redeem(t.Context(), c.ticket, p.clock.Now())
			if joined != nil || !errors.Is(err, invite.ErrBadProject) || errors.Is(err, invite.ErrNoAnswer) {
				t.Errorf("Redeem(%s) = %v, %v; want ErrBadProject, final, nothing held", c.name, joined, err)
			}
			if calls.Load() != 1 {
				t.Errorf("the host was asked %d times, want once", calls.Load())
			}
		})
	}
}

// TestJoinerV2CutsStalledHost (§8.9.5, JoinEnds): a host idle past D_obj, or past the body's total, is a transport
// failure (ErrNoAnswer), which IV-5 retries; the retry, on a fresh stream, joins.
func TestJoinerV2CutsStalledHost(t *testing.T) {
	p := newProject(t)
	for range 5 {
		p.member(t, testDevice(t))
	}
	bob := testDevice(t)
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	full := welcomeBytes(t, p.list)
	if bodyLimit(len(full)-7) >= 29*time.Second+limits.LobbyWelcomeObjectTimeout {
		t.Fatal("the list is too large for the body's total to come before the idle bound")
	}
	header := full[:7]
	obj := func(i int) []byte { // the i-th object of full, from 0
		off := 7
		for range i {
			off += 2 + int(binary.BigEndian.Uint16(full[off:]))
		}
		return full[off : off+2+int(binary.BigEndian.Uint16(full[off:]))]
	}
	for _, c := range []struct {
		name  string
		steps []time.Duration // clock advances, one object written after each but the last
	}{
		{"idle past D_obj", []time.Duration{31 * time.Second}},
		// Objects at 0 and 29 s, each within D_obj of the last; the body's total, D_obj + total / F, comes first.
		{"body past its total", []time.Duration{29 * time.Second, bodyLimit(len(full)-7) - 29*time.Second + time.Second}},
	} {
		t.Run(strings.ReplaceAll(c.name, " ", "-"), func(t *testing.T) {
			j := p.joiner(bob, "Bob")
			d := j.Caller.(*direct)
			next := make(chan []byte, len(c.steps))
			d.serve = func(ctx context.Context, _ transport.PeerID, _, _ []byte, w transport.LobbyReply) bool {
				if _, err := w.Write(append(bytes.Clone(header), obj(0)...)); err != nil {
					return false
				}
				for {
					select {
					case b := <-next:
						if _, err := w.Write(b); err != nil {
							return false
						}
					case <-ctx.Done():
						return false
					}
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			res := make(chan error, 1)
			go func() { _, err := j.Redeem(ctx, tk, p.clock.Now()); res <- err }()
			time.Sleep(100 * time.Millisecond) // the joiner has read the header and the first object
			for i, step := range c.steps {
				p.clock.Advance(step)
				if i < len(c.steps)-1 {
					next <- obj(i + 1)
					time.Sleep(100 * time.Millisecond)
					select {
					case err := <-res:
						t.Fatalf("the joiner gave up within its delays: %v", err)
					default:
					}
				}
			}
			select {
			case err := <-res:
				if !errors.Is(err, invite.ErrNoAnswer) {
					t.Errorf("a stalled host gave %v, want a transport failure (ErrNoAnswer)", err)
				}
			case <-time.After(5 * time.Second):
				cancel()
				if err := <-res; err != nil {
					t.Logf("the joiner ended, once cancelled, with %v", err)
				}
				t.Fatal("the joiner was not cut past its deadline")
			}
			d.serve = nil // the retry, on a fresh stream, meets the honest host
			if _, err := j.Redeem(t.Context(), tk, p.clock.Now()); err != nil {
				t.Errorf("the retry = %v, want joined", err)
			}
		})
	}
}

// bodyLimit is the body's total delay of §8.9.5 for total bytes of ops: D_obj + ⌈1000 × total / F⌉ ms.
func bodyLimit(total int) time.Duration {
	ms := (1000*int64(total) + limits.LobbyWelcomeFloorRate - 1) / limits.LobbyWelcomeFloorRate
	return limits.LobbyWelcomeObjectTimeout + time.Duration(ms)*time.Millisecond
}

// TestAskFingerprintV2 (§8.9.6): a hybrid host's Pending.Words is FingerprintV2(requester, proven key), and changes
// when only the proven ML-DSA key does.
func TestAskFingerprintV2(t *testing.T) {
	p := newProject(t)
	p.host.SetVisible(true, "")
	bob, other := testDevice(t), testDevice(t)
	pending := func(proven []byte) [4]string {
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		go func() {
			defer close(done)
			p.host.ServeV2(ctx, peerOf(bob), proven, requestV2(invite.KindAsk, invite.Ticket{}, proven), &answerLog{})
		}()
		defer func() { cancel(); <-done }()
		return waitPending(t, p.host, 1)[0].Words
	}
	got := pending(bob.MLDSAPublicKey())
	if want := identity.FingerprintV2(bob.Public(), bob.MLDSAPublicKey()); got != want {
		t.Errorf("Pending words %q, want FingerprintV2 of the identity and the proven key %q", got, want)
	}
	if again := pending(other.MLDSAPublicKey()); again == got {
		t.Error("the words did not change with the proven ML-DSA key alone")
	}
}

// TestHostServesLobbyV2 (§8.3, §8.9.7): a host answers 2.0.0 requests, and its tickets are of version 2, pinning its own
// ML-DSA key; an Ask of 1.0.0 (without the joiner's key) is no request of 2.0.0 and gets no answer.
func TestHostServesLobbyV2(t *testing.T) {
	h := newProject(t)
	h.host.SetVisible(true, "")
	hello := invite.Request{Kind: invite.KindHello}
	if ok, w := h.serveV2(t.Context(), testDevice(t), testDevice(t).MLDSAPublicKey(), invite.RequestV2{Request: hello, Key: testDevice(t).MLDSAPublicKey()}.Encode()); !ok || len(w.writes) == 0 {
		t.Error("a host did not answer a Hello of 2.0.0")
	}
	old := invite.Request{Kind: invite.KindAsk, Name: "Bob"}
	if ok, w := h.serveV2(t.Context(), testDevice(t), testDevice(t).MLDSAPublicKey(), old.Encode()); ok || len(w.writes) != 0 {
		t.Error("a host answered an Ask of 1.0.0 (without the joiner's key)")
	}
	tk, err := h.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	if tk.HostKeySHA256 != pinOf(h.admin.MLDSAPublicKey()) || !strings.HasPrefix(tk.Text(), "inkwell2:") {
		t.Errorf("a host's ticket: pin %x, text %.9q; want version 2 pinning its own key", tk.HostKeySHA256, tk.Text())
	}
	if back, err := invite.ParseTextV2(tk.Text()); err != nil || back.HostKeySHA256 != tk.HostKeySHA256 {
		t.Errorf("ParseTextV2(Text()) = %v; want the pin back", err)
	}
}

// TestHostV2MemberRedeemRefusedByBudgetKeepsTicket (§8.9.5, MI21): a member's Redeem of a re-invite ticket that the
// byte budget refuses is reset without an answer and does not spend the ticket; once the bucket refills, the same
// ticket serves, and only then is it spent.
func TestHostV2MemberRedeemRefusedByBudgetKeepsTicket(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	p.member(t, bob)
	p.host.SetVisible(true, "")
	key := bob.MLDSAPublicKey()
	tk, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Empty bob's bucket with Asks.
	for p.host.ServeV2(t.Context(), peerOf(bob), key, requestV2(invite.KindAsk, invite.Ticket{}, key), &answerLog{}) {
	}
	if ok, w := p.serveV2(t.Context(), bob, key, requestV2(invite.KindRedeem, tk, key)); ok || len(w.writes) != 0 {
		t.Fatalf("a member's Redeem with an empty bucket answered %v with %d writes, want a reset", ok, len(w.writes))
	}
	if !p.host.Outstanding(tk) {
		t.Fatal("a Redeem refused by the byte budget spent the ticket (MI21)")
	}
	p.clock.Advance(time.Hour)
	if ok, _ := p.serveV2(t.Context(), bob, key, requestV2(invite.KindRedeem, tk, key)); !ok {
		t.Fatal("the same ticket did not serve once the bucket had refilled")
	}
	if p.host.Outstanding(tk) {
		t.Error("the served member Redeem did not spend the ticket")
	}
}
