package invite_test

import (
	"context"
	"crypto/ed25519"
	"errors"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
)

// The repeatable admission of block IV1 (spec §8.2.1-§8.2.4, rules IV-1 to IV-4 and IV-8; ADR 0046). Each test fails
// with the text of the rule it proves.

// loseFirstReply is a Lobby that loses the first reply after the host produced it, as a circuit closing would.
type loseFirstReply struct {
	invite.Lobby
	lost bool
}

var errReplyLost = errors.New("connection closed before the Welcome arrived")

func (l *loseFirstReply) AskLobby(ctx context.Context, to transport.PeerID, req []byte) ([]byte, error) {
	b, err := l.Lobby.AskLobby(ctx, to, req)
	if err != nil || l.lost {
		return b, err
	}
	l.lost = true
	return nil, errReplyLost
}

// admittedThenLost redeems a new ticket as dev, losing its Welcome after the host signed, and returns the ticket, the
// joiner and the time of the first send.
func admittedThenLost(t *testing.T, p *project, dev *identity.Device) (invite.AnyTicket, invite.Joiner, time.Time) {
	t.Helper()
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	j := p.joiner(dev, "Bob")
	j.Lobby = &loseFirstReply{Lobby: j.Lobby}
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

// welcomeSize is the size of the Welcome of list.
func welcomeSize(list *trust.List) int {
	return len(invite.Reply{Kind: invite.ReplyWelcome, RootURL: "automerge:root", Ops: list.Since(nil)}.Encode())
}

// grow adds members to p's list, outside the lobby, until its Welcome is at least size bytes.
func grow(t *testing.T, p *project, size int) {
	t.Helper()
	name := strings.Repeat("n", trust.MaxName)
	for welcomeSize(p.list) < size {
		var batch []trust.Op
		for range 32 {
			pub, _, err := ed25519.GenerateKey(nil)
			if err != nil {
				t.Fatal(err)
			}
			batch = append(batch, trust.Op{Kind: trust.OpAdd, Subject: pub, Role: trust.RoleReader, Name: name})
		}
		if _, err := p.list.IssueBatch(p.admin, batch); err != nil {
			t.Fatal(err)
		}
	}
}

func serve(t *testing.T, p *project, dev *identity.Device, req invite.Request) (invite.Reply, bool) {
	t.Helper()
	b, ok := p.host.Serve(t.Context(), peerOf(dev), req.Encode())
	if !ok {
		return invite.Reply{}, false
	}
	rep, err := invite.DecodeReply(b)
	if err != nil {
		t.Fatal(err)
	}
	return rep, true
}

func redeemOf(t invite.AnyTicket) invite.Request {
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
		p.clock.Advance(invite.WelcomeInterval) // IV-8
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

// TestRefusalChangesNothing: a Welcome that would not fit and a signature that fails are refused before anything
// changes, and the ticket stays outstanding.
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
	p.beforeIssue = func(trust.Op) error { // the list grows from elsewhere between the decision and the signature
		p.beforeIssue = nil
		grow(t, p, invite.MaxReply-4-trust.MaxOpSize+1)
		return nil
	}
	check("a list grown past the bound while the Add waited for its signature", invite.ReasonTooLarge)
	check("a Welcome that would not fit with the Add", invite.ReasonTooLarge)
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
// alone decides.
func TestNewerRequestSupersedes(t *testing.T) {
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
	holding, release := make(chan struct{}), make(chan struct{})
	bobSigned := 0
	p.beforeIssue = func(op trust.Op) error {
		if op.Subject.Equal(carol.Public()) {
			close(holding)
			<-release
		} else {
			bobSigned++
		}
		return nil
	}
	carolDone := make(chan bool, 1)
	go func() {
		_, ok := p.host.Serve(t.Context(), peerOf(carol), redeemOf(forCarol).Encode())
		carolDone <- ok
	}()
	<-holding
	type result struct {
		b  []byte
		ok bool
	}
	send := func() chan result {
		c := make(chan result, 1)
		go func() { b, ok := p.host.Serve(t.Context(), peerOf(bob), redeemOf(forBob).Encode()); c <- result{b, ok} }()
		return c
	}
	waitFor := func(n int) {
		t.Helper()
		for deadline := time.Now().Add(10 * time.Second); invite.DecisionsWaiting(p.host) != n; {
			if time.Now().After(deadline) {
				t.Fatalf("%d requests never waited for the admission lock", n)
			}
			time.Sleep(time.Millisecond)
		}
	}
	older := send()
	waitFor(1)
	newer := send()
	waitFor(2)
	close(release)
	if !<-carolDone {
		t.Fatal("Carol's admission got no answer")
	}
	if r := <-older; r.ok {
		t.Errorf("IV-3 supersede: the older request was answered (%d bytes), want no answer", len(r.b))
	}
	r := <-newer
	rep, err := invite.DecodeReply(r.b)
	if !r.ok || err != nil || rep.Kind != invite.ReplyWelcome {
		t.Errorf("IV-3 supersede: the newer request = %+v, %v, %v; want the Welcome", rep, r.ok, err)
	}
	if bobSigned != 1 || addsOf(p.list, bob.Public()) != 1 {
		t.Errorf("IV-3 supersede: Bob signed %d times, %d Adds; want once", bobSigned, addsOf(p.list, bob.Public()))
	}
}

// TestAskEndsWithWindow: the window « visible » ending by itself declines the waiting Ask, which is then gone.
func TestAskEndsWithWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := newProject(t)
		cfg := p.config()
		cfg.Now = time.Now
		p.host = invite.NewHost(cfg)
		zoe := testDevice(t)
		p.host.SetVisible(true)
		time.Sleep(invite.VisibleFor - time.Minute) // the window ends before T_ask
		n := p.list.Len()
		done := make(chan invite.Reply, 1)
		go func() {
			rep, ok := serve(t, p, zoe, invite.Request{Kind: invite.KindAsk, Name: "Zoé"})
			if !ok {
				t.Error("IV-4 window end: the Ask got no answer, want Declined")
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
		if rep := <-done; rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
			t.Errorf("IV-4 window end: the Ask answered %+v, want Declined", rep)
		}
		if err := p.host.Answer(pend[0].ID, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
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
	p.host.SetVisible(true)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan bool, 1)
	go func() {
		_, ok := p.host.Serve(ctx, peerOf(zoe), invite.Request{Kind: invite.KindAsk, Name: "Zoé"}.Encode())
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
	if err := p.host.Answer(pend[0].ID, true, trust.RoleWriter); !errors.Is(err, invite.ErrNoRequest) {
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
	if _, err := p.list.Issue(p.admin, trust.OpAdd, bob.Public(), trust.RoleWriter, "Bob"); err != nil {
		t.Fatal(err)
	}
	n := p.list.Len()
	joined, err := p.joiner(bob, "Bob").Ask(t.Context(), peerOf(p.admin))
	if err != nil {
		t.Fatalf("IV-2 ask: a member's Ask while not visible = %v, want the Welcome", err)
	}
	if p.issued.Load() != 0 || p.list.Len() != n || joined.List.Len() != n {
		t.Fatal("IV-2 ask: a member's Ask signed")
	}
}

// TestWelcomeRate: one Welcome per peer every 2 s; a request for one sooner gets no answer.
func TestWelcomeRate(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	if _, err := p.list.Issue(p.admin, trust.OpAdd, bob.Public(), trust.RoleWriter, "Bob"); err != nil {
		t.Fatal(err)
	}
	ask := invite.Request{Kind: invite.KindAsk, Name: "Bob"}
	if rep, ok := serve(t, p, bob, ask); !ok || rep.Kind != invite.ReplyWelcome {
		t.Fatalf("IV-8 rate: the first Welcome = %+v, %v", rep, ok)
	}
	p.clock.Advance(invite.WelcomeInterval - time.Millisecond)
	if rep, ok := serve(t, p, bob, ask); ok {
		t.Errorf("IV-8 rate: a second Welcome within 2 s = %+v, want no answer", rep)
	}
	p.clock.Advance(time.Millisecond)
	if rep, ok := serve(t, p, bob, ask); !ok || rep.Kind != invite.ReplyWelcome {
		t.Errorf("IV-8 rate: a Welcome 2 s after the last = %+v, %v; want the Welcome", rep, ok)
	}
}

// TestMemberWelcomeTooLarge (review C1): a member whose list outgrew 262 144 bytes since its admission gets TooLarge,
// with nothing signed or consumed.
func TestMemberWelcomeTooLarge(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	_, _, _ = admittedThenLost(t, p, bob)
	grow(t, p, invite.MaxReply+1)
	other, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	n, signed := p.list.Len(), p.issued.Load()
	b, ok := p.host.Serve(t.Context(), peerOf(bob), redeemOf(other).Encode())
	rep, err := invite.DecodeReply(b)
	if !ok || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonTooLarge {
		t.Fatalf("IV-2 member too large: a member's retry over 262 144 bytes = %d bytes %+v, %v, %v; want TooLarge", len(b), rep.Kind, ok, err)
	}
	if p.list.Len() != n || p.issued.Load() != signed || !p.host.Outstanding(other) {
		t.Fatal("IV-2 member too large: the refusal signed or consumed a ticket")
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
		if b, ok := p.host.Serve(ended, peerOf(bob), redeemOf(ticket).Encode()); ok || p.list.Role(bob.Public()) != 0 {
			t.Fatalf("IV-3 ended stream: a Redeem whose stream had ended was answered (%d bytes) or signed", len(b))
		}
		p.host.Cancel(ticket)
	}
}

// TestMemberWelcomeBuilds (review finding 1): a member's requests refused by IV-8 build no Welcome, and the Welcome of
// an unchanged list is built once, so a member cannot make the host encode its list again and again.
func TestMemberWelcomeBuilds(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	if _, err := p.list.Issue(p.admin, trust.OpAdd, bob.Public(), trust.RoleWriter, "Bob"); err != nil {
		t.Fatal(err)
	}
	ask := invite.Request{Kind: invite.KindAsk, Name: "Bob"}
	if _, ok := serve(t, p, bob, ask); !ok {
		t.Fatal("the first Welcome got no answer")
	}
	before := invite.WelcomeBuilds(p.host)
	for range 10 {
		if _, ok := serve(t, p, bob, ask); ok {
			t.Fatal("IV-8 rate: a Welcome within 2 s")
		}
	}
	if got := invite.WelcomeBuilds(p.host) - before; got != 0 {
		t.Errorf("IV-8 rate: 10 requests refused for their rate built the Welcome %d times, want none", got)
	}
	p.clock.Advance(invite.WelcomeInterval)
	if _, ok := serve(t, p, bob, ask); !ok {
		t.Fatal("no Welcome 2 s later")
	}
	if got := invite.WelcomeBuilds(p.host) - before; got != 0 {
		t.Errorf("the Welcome of an unchanged list was built %d more times, want it reused", got)
	}
}

// TestDeclinedIsRemembered (rule IV-4, review finding 5): the Ask of a device declined less than T_ask ago is
// declined again at once, without asking the people of the project again; later it waits for them again.
func TestDeclinedIsRemembered(t *testing.T) {
	p := newProject(t)
	zoe := testDevice(t)
	p.host.SetVisible(true)
	ask := invite.Request{Kind: invite.KindAsk, Name: "Zoé"}
	first := make(chan invite.Reply, 1)
	go func() { rep, _ := serve(t, p, zoe, ask); first <- rep }()
	pend := waitPending(t, p.host, 1)
	if err := p.host.Answer(pend[0].ID, false, 0); err != nil {
		t.Fatal(err)
	}
	if rep := <-first; rep.Reason != invite.ReasonDeclined {
		t.Fatalf("the declined Ask answered %+v", rep.Kind)
	}
	p.clock.Advance(invite.AskTimeout - time.Millisecond)
	again, stop := context.WithTimeout(t.Context(), 5*time.Second)
	b, ok := p.host.Serve(again, peerOf(zoe), ask.Encode()) // its Declined was lost: the joiner asks again
	stop()
	rep, err := invite.DecodeReply(b)
	if !ok || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
		t.Errorf("IV-4 declined again: the Ask of a device declined just before = kind %d reason %d (%v, %v); want Declined at once, the people not asked again",
			rep.Kind, rep.Reason, ok, err)
	}
	p.clock.Advance(time.Millisecond)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { defer close(done); _, _ = p.host.Serve(ctx, peerOf(zoe), ask.Encode()) }()
	waitPending(t, p.host, 1) // T_ask later, the people are asked again
	cancel()
	<-done
}
