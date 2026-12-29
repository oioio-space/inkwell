package invite_test

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
	pinvite "github.com/oioio-space/inkwell/protocol/invite"
)

// The repeatable admission of block IV1 (spec §8.2.1-§8.2.4, rules IV-1 to IV-4 and IV-8; ADR 0046). Each test fails
// with the text of the rule it proves.

// loseFirstReply is a LobbyCaller that loses the first answer after the host produced it, as a circuit closing would.
type loseFirstReply struct {
	invite.LobbyCaller
	lost bool
}

var errReplyLost = errors.New("connection closed before the Welcome arrived")

func (l *loseFirstReply) CallLobby(ctx context.Context, to transport.PeerID, versions []transport.LobbyVersion, gate transport.LobbyGate, exchange func(transport.LobbyVersion, transport.LobbyStream) error) error {
	err := l.LobbyCaller.CallLobby(ctx, to, versions, gate, exchange)
	if err != nil || l.lost {
		return err
	}
	l.lost = true
	return errReplyLost
}

// admittedThenLost redeems a new ticket as dev, losing its Welcome after the host signed, and returns the ticket, the
// joiner and the time of the first send.
func admittedThenLost(t *testing.T, p *project, dev *identity.Device) (invite.Ticket, invite.Joiner, time.Time) {
	t.Helper()
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	j := p.joiner(dev, "Bob")
	j.Caller = &loseFirstReply{LobbyCaller: j.Caller}
	sent := p.clock.Now()
	if _, err := j.Redeem(t.Context(), ticket, sent); !errors.Is(err, errReplyLost) {
		t.Fatalf("the first Redeem must lose only its reply: %v", err)
	}
	if p.list.Role(dev.Public()) != trust.RoleWriter {
		t.Fatal("the host did not sign the admission before the loss")
	}
	return ticket, j, sent
}

// addsOf counts the Adds of key in list.
func addsOf(list *trust.List, key ed25519.PublicKey) int {
	n := 0
	for _, op := range list.Since(nil) {
		if op.Kind == trust.OpAdd && op.Subject.Equal(key) {
			n++
		}
	}
	return n
}

func redeemOf(t invite.Ticket) invite.Request {
	return invite.Request{Kind: invite.KindRedeem, Project: t.Project, Secret: t.Secret, Name: "Bob"}
}

// TestRedeemAfterLostWelcome is the NS8 witness: the host signs Bob's Add, the Welcome is lost, and the same device's
// retry gets the Welcome with nothing more signed.
func TestRedeemAfterLostWelcome(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	ticket, j, sent := admittedThenLost(t, p, bob)
	n := p.list.Len()
	joined, err := j.Redeem(t.Context(), ticket, sent)
	if err != nil {
		t.Fatalf("IV-2 lost Welcome: the same device's retry after the host signed = %v, want the Welcome", err)
	}
	if joined.List.Project() != p.list.Project() || p.list.Len() != n || addsOf(p.list, bob.Public()) != 1 {
		t.Fatalf("IV-2 lost Welcome: the retry changed the list (%d ops, want %d) or gave another project", p.list.Len(), n)
	}
}

// TestRedeemRetryAfterExpiry: the key of the admission is the device's membership, which outlives the ticket.
func TestRedeemRetryAfterExpiry(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	ticket, j, sent := admittedThenLost(t, p, bob)
	n := p.list.Len()
	p.clock.Advance(invite.TicketTTL + time.Minute)
	if _, err := j.Redeem(t.Context(), ticket, sent); err != nil {
		t.Fatalf("IV-2 membership key: the retry past the ticket's expiry = %v, want the Welcome", err)
	}
	if p.list.Len() != n {
		t.Fatalf("IV-2 membership key: the retry signed (%d ops, want %d)", p.list.Len(), n)
	}
}

// TestRedeemRetryAfterHostRestart: a new host on the same list, with no ticket in memory, still welcomes Bob.
func TestRedeemRetryAfterHostRestart(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	ticket, _, sent := admittedThenLost(t, p, bob)
	n := p.list.Len()
	restarted := projectOf(t, p.admin, p.list)
	if _, err := restarted.joiner(bob, "Bob").Redeem(t.Context(), ticket, sent); err != nil {
		t.Fatalf("IV-2 restart: the retry to a restarted host = %v, want the Welcome", err)
	}
	if p.list.Len() != n {
		t.Fatalf("IV-2 restart: the retry signed (%d ops, want %d)", p.list.Len(), n)
	}
}

// TestMemberRedeemSpendsTicket: a member who joins again with a new invitation gets the Welcome, nothing signed, and
// the invitation is spent (IV-2, an invitation works once): another device cannot use it, and the host's table of
// open invitations does not fill up with tickets that served (more re-joins than its bound, SHEET-MU on IV1).
func TestMemberRedeemSpendsTicket(t *testing.T) {
	p := newProject(t)
	bob, eve := testDevice(t), testDevice(t)
	_, _, _ = admittedThenLost(t, p, bob)
	n := p.list.Len()
	for i := range 2 * invite.MaxTickets {
		ticket, err := p.host.Invite(trust.RoleWriter, nil)
		if err != nil {
			t.Fatalf("IV-2 re-join %d: Invite = %v, want a ticket (the earlier ones served)", i, err)
		}
		if _, err := p.joiner(bob, "Bob").Redeem(t.Context(), ticket, p.clock.Now()); err != nil {
			t.Fatalf("IV-2 re-join %d: the member's Redeem = %v, want the Welcome", i, err)
		}
		if p.host.Outstanding(ticket) {
			t.Fatalf("IV-2 re-join %d: the ticket a member presented stays outstanding", i)
		}
		if i == 0 {
			_, err = p.joiner(eve, "Eve").Redeem(t.Context(), ticket, p.clock.Now())
			if re, ok := errors.AsType[*invite.RefusedError](err); !ok || re.Reason != invite.ReasonInvalid {
				t.Fatalf("IV-1: another device presenting the ticket a member spent = %v, want Invalid", err)
			}
		}
	}
	if p.list.Len() != n || p.list.Role(eve.Public()) != 0 {
		t.Fatalf("IV-2: the members' re-joins signed (%d ops, want %d)", p.list.Len(), n)
	}
}

// TestReplayFromOtherDeviceRefused: the consumed secret presented by another device is Invalid and changes nothing.
func TestReplayFromOtherDeviceRefused(t *testing.T) {
	p := newProject(t)
	bob, eve := testDevice(t), testDevice(t)
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.joiner(bob, "Bob").Redeem(t.Context(), ticket, p.clock.Now()); err != nil {
		t.Fatal(err)
	}
	n := p.list.Len()
	_, err = p.joiner(eve, "Eve").Redeem(t.Context(), ticket, p.clock.Now())
	if re, ok := errors.AsType[*invite.RefusedError](err); !ok || re.Reason != invite.ReasonInvalid {
		t.Fatalf("IV-1 replay: another device presenting the consumed secret = %v, want Invalid", err)
	}
	if p.list.Len() != n || p.list.Role(eve.Public()) != 0 {
		t.Fatal("IV-1 replay: another device's replay changed the list")
	}
}

// TestRefusalChangesNothing: a signature that fails is refused before anything changes, and the ticket stays
// outstanding. (The Welcome that would not fit with the Add of lobby 1.0.0 has no counterpart: the Welcome of 2.0.0 is
// bounded by the sealed list, §8.9.1.)
func TestRefusalChangesNothing(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	check := func(what string, want invite.Reason) {
		t.Helper()
		signed := p.issued.Load() // the list may grow from elsewhere meanwhile: count this host's signatures
		rep, ok := serve(t, p, bob, redeemOf(ticket))
		if !ok || rep.Kind != invite.ReplyRefused || rep.Reason != want {
			t.Errorf("IV-3 refusal changed state: %s answered kind %d reason %d (%v), want reason %d", what, rep.Kind, rep.Reason, ok, want)
		}
		if p.issued.Load() != signed || p.list.Role(bob.Public()) != 0 || !p.host.Outstanding(ticket) {
			t.Errorf("IV-3 refusal changed state: %s: %d signatures, Bob's role %v, ticket outstanding %v",
				what, p.issued.Load()-signed, p.list.Role(bob.Public()), p.host.Outstanding(ticket))
		}
	}
	p.beforeIssue = func(trust.Op) error { return errors.New("the disk is full") }
	check("a failing signature", invite.ReasonFailed)
}

// TestDecisionDeadline: a signature that would come 10 s after the read signs nothing and answers Failed.
func TestDecisionDeadline(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	p.beforeIssue = func(trust.Op) error { p.clock.Advance(invite.DecisionTimeout); return nil }
	rep, ok := serve(t, p, bob, redeemOf(ticket))
	if !ok || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonFailed {
		t.Fatalf("IV-3 decision deadline: a signature at 10 s answered %+v (%v), want Failed", rep, ok)
	}
	if p.issued.Load() != 0 || p.list.Role(bob.Public()) != 0 || !p.host.Outstanding(ticket) {
		t.Fatal("IV-3 decision deadline: a late decision signed or consumed the ticket")
	}
}

// TestNewerRequestSupersedes: Bob's request that waits for the admission lock is superseded by his newer one, which
// alone decides. In a synctest bubble: once Carol's signature holds the lock and Bob's requests wait for it, every
// goroutine is durably blocked, so synctest.Wait observes « n requests wait » exactly, with no clock and no poll (MB3).
func TestNewerRequestSupersedes(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t)
		bob, carol := testDevice(t), testDevice(t)
		forCarol, err := p.host.Invite(trust.RoleWriter, nil)
		if err != nil {
			t.Fatal(err)
		}
		forBob, err := p.host.Invite(trust.RoleWriter, nil)
		if err != nil {
			t.Fatal(err)
		}
		release := make(chan struct{})
		free := sync.OnceFunc(func() { close(release) })
		defer free() // on a failed check, Carol is released, so the bubble does not end with a blocked goroutine
		bobSigned := 0
		p.beforeIssue = func(op trust.Op) error {
			if op.Subject.Equal(carol.Public()) {
				<-release
			} else {
				bobSigned++
			}
			return nil
		}
		carolDone := make(chan bool, 1)
		go func() {
			_, ok := serveRaw(t.Context(), p, carol, redeemOf(forCarol))
			carolDone <- ok
		}()
		synctest.Wait() // Carol holds the admission lock
		type result struct {
			b  []byte
			ok bool
		}
		send := func() chan result {
			c := make(chan result, 1)
			go func() { b, ok := serveRaw(t.Context(), p, bob, redeemOf(forBob)); c <- result{b, ok} }()
			return c
		}
		// waiting: Bob's requests wait for the lock; once the bubble is quiescent, n is exact.
		waiting := func(n int) {
			t.Helper()
			synctest.Wait()
			if got := invite.DecisionsWaiting(p.host); got != n {
				t.Fatalf("%d requests wait for the admission lock, want %d", got, n)
			}
		}
		older := send()
		waiting(1)
		newer := send()
		waiting(2)
		free()
		if !<-carolDone {
			t.Fatal("Carol's admission got no answer")
		}
		if r := <-older; r.ok {
			t.Errorf("IV-3 supersede: the older request was answered (%d bytes), want no answer", len(r.b))
		}
		r := <-newer
		project := forBob.Project
		welcome, err := pinvite.ReadWelcomeV2(bytes.NewReader(r.b), pinvite.Joiner{Project: &project, Public: bob.Public(), Key: bob.MLDSAPublicKey()}, nil)
		if !r.ok || err != nil || welcome.Role(bob.Public()) != trust.RoleWriter {
			t.Errorf("IV-3 supersede: the newer request = %d bytes, answered %v, read %v; want the Welcome that admits Bob", len(r.b), r.ok, err)
		}
		if bobSigned != 1 || addsOf(p.list, bob.Public()) != 1 {
			t.Errorf("IV-3 supersede: Bob signed %d times, %d Adds; want once", bobSigned, addsOf(p.list, bob.Public()))
		}
	})
}

// TestAskEndsWithWindow: the window « visible » ending by itself ends the waiting Ask with NoAnswer (nobody decided), which is then gone.
func TestAskEndsWithWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t)
		cfg := p.config()
		cfg.Now = time.Now
		p.host = invite.NewHost(cfg)
		zoe := testDevice(t)
		p.host.SetVisible(true, "")
		time.Sleep(invite.VisibleFor - time.Minute) // the window ends before T_ask
		n := p.list.Len()
		done := make(chan invite.Reply, 1)
		go func() {
			rep, ok := serve(t, p, zoe, invite.Request{Kind: invite.KindAsk, Name: "Zoé"})
			if !ok {
				t.Error("IV-4 window end: the Ask got no answer, want NoAnswer")
			}
			done <- rep
		}()
		synctest.Wait()
		pend := p.host.Pending()
		if len(pend) != 1 {
			t.Fatalf("Pending() = %v, want Zoé's request", pend)
		}
		time.Sleep(time.Minute)
		synctest.Wait()
		if rep := <-done; rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonNoAnswer {
			t.Errorf("IV-4 window end: the Ask answered %+v, want NoAnswer", rep)
		}
		if err := p.host.Answer(pend[0].ID, pend[0].Words, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
			t.Errorf("IV-4 window end: Answer(ended request) = %v, want ErrNoRequest", err)
		}
		if p.list.Len() != n || len(p.host.Pending()) != 0 {
			t.Error("IV-4 window end: the ended Ask signed or stayed pending")
		}
	})
}

// TestAskEndsWithStream: the end of the stream withdraws the waiting Ask, with no answer.
func TestAskEndsWithStream(t *testing.T) {
	p := newProject(t)
	zoe := testDevice(t)
	p.host.SetVisible(true, "")
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan bool, 1)
	go func() {
		_, ok := serveRaw(ctx, p, zoe, invite.Request{Kind: invite.KindAsk, Name: "Zoé"})
		done <- ok
	}()
	pend := waitPending(t, p.host, 1)
	cancel()
	if <-done {
		t.Error("IV-4 stream end: a withdrawn Ask was answered")
	}
	if len(p.host.Pending()) != 0 {
		t.Error("IV-4 stream end: the withdrawn Ask stays pending")
	}
	if err := p.host.Answer(pend[0].ID, pend[0].Words, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
		t.Errorf("IV-4 stream end: Answer(withdrawn request) = %v, want ErrNoRequest", err)
	}
	if p.list.Role(zoe.Public()) != 0 {
		t.Error("IV-4 stream end: a withdrawn Ask signed")
	}
}

// TestMemberAskOutsideWindow: a member's Ask is answered by the Welcome while the host is not visible, nothing signed.
func TestMemberAskOutsideWindow(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	p.member(t, bob)
	n := p.list.Len()
	joined, err := p.joiner(bob, "Bob").Ask(t.Context(), peerOf(p.admin), p.hostWords())
	if err != nil {
		t.Fatalf("IV-2 ask: a member's Ask while not visible = %v, want the Welcome", err)
	}
	if p.issued.Load() != 0 || p.list.Len() != n || joined.List.Len() != n {
		t.Fatal("IV-2 ask: a member's Ask signed")
	}
}

// TestEndedStreamSignsNothing: a request whose stream ended before it took the admission lock gets no answer and signs
// nothing, even when the lock is free at that moment (rule IV-3, review finding 3).
func TestEndedStreamSignsNothing(t *testing.T) {
	p := newProject(t)
	ended, cancel := context.WithCancel(t.Context())
	cancel()
	for range 32 {
		bob := testDevice(t)
		ticket, err := p.host.Invite(trust.RoleWriter, nil)
		if err != nil {
			t.Fatal(err)
		}
		if b, ok := serveRaw(ended, p, bob, redeemOf(ticket)); ok || p.list.Role(bob.Public()) != 0 {
			t.Fatalf("IV-3 ended stream: a Redeem whose stream had ended was answered (%d bytes) or signed", len(b))
		}
		p.host.Cancel(ticket)
	}
}

// TestDeclinedIsRemembered (rule IV-4, review finding 5): the Ask of a device declined less than T_ask ago is
// declined again at once, without asking the people of the project again; later it waits for them again.
func TestDeclinedIsRemembered(t *testing.T) {
	p := newProject(t)
	zoe := testDevice(t)
	p.host.SetVisible(true, "")
	ask := invite.Request{Kind: invite.KindAsk, Name: "Zoé"}
	first := make(chan invite.Reply, 1)
	go func() { rep, _ := serve(t, p, zoe, ask); first <- rep }()
	pend := waitPending(t, p.host, 1)
	if err := p.host.Answer(pend[0].ID, pend[0].Words, false, 0); err != nil {
		t.Fatal(err)
	}
	if rep := <-first; rep.Reason != invite.ReasonDeclined {
		t.Fatalf("the declined Ask answered %+v", rep.Kind)
	}
	p.clock.Advance(invite.AskTimeout - time.Millisecond)
	again, stop := context.WithTimeout(t.Context(), 5*time.Second)
	b, ok := serveRaw(again, p, zoe, ask) // its Declined was lost: the joiner asks again
	stop()
	rep, err := invite.DecodeReply(b)
	if !ok || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
		t.Errorf("IV-4 declined again: the Ask of a device declined just before = kind %d reason %d (%v, %v); want Declined at once, the people not asked again",
			rep.Kind, rep.Reason, ok, err)
	}
	p.clock.Advance(time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _, _ = serveRaw(ctx, p, zoe, ask) }()
	waitPending(t, p.host, 1) // T_ask later, the people are asked again
	cancel()
	<-done
}
