package invite_test

import (
	"crypto/ed25519"
	"strings"
	"testing"

	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/trust"
)

func TestSmallOrderRedeemPreservesTicket(t *testing.T) {
	p := newProject(t)
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := transport.PeerID("01" + strings.Repeat("00", 31))
	badKey := make([]byte, 1952) // the request's key is irrelevant: the identity is refused first
	req := invite.RequestV2{Kind: invite.KindRedeem, Project: ticket.Project, Secret: ticket.Secret, Name: "bad", Key: badKey}.Encode()
	w := &answerLog{}
	if !p.host.ServeV2(t.Context(), bad, badKey, req, w) {
		t.Fatal("no refusal")
	}
	rep, err := invite.DecodeReply(w.bytes())
	if err != nil || rep.Kind == invite.ReplyWelcome {
		t.Fatal("accepted small-order key", err)
	}
	if len(p.list.Members()) != 1 {
		t.Fatal("changed membership")
	}
	bob := testDevice(t)
	if _, err := p.joiner(bob, "Bob").Redeem(t.Context(), ticket, p.clock.Now()); err != nil {
		t.Fatal("consumed ticket", err)
	}
	p.host.SetVisible(true, "")
	askReq := invite.RequestV2{Kind: invite.KindAsk, Name: "bad", Key: badKey}.Encode()
	if p.host.ServeV2(t.Context(), bad, badKey, askReq, &answerLog{}) {
		t.Fatal("accepted lobby ask")
	}
	if len(p.host.Pending()) != 0 {
		t.Fatal("queued invalid key")
	}
}

func TestSmallOrderWelcomeHost(t *testing.T) {
	p := newProject(t)
	bob := testDevice(t)
	p.member(t, bob)
	ticket, err := p.host.Invite(trust.RoleWriter, nil)
	if err != nil {
		t.Fatal(err)
	}
	reply := welcomeBytes(t, p.list)
	j := invite.Joiner{Caller: &direct{serve: forgedHost(reply, true), clock: p.clock, from: peerOf(bob), proven: bob.MLDSAPublicKey()}, Self: bob.Public(), Key: bob.MLDSAPublicKey(), Now: p.clock.Now, KeyOf: func(transport.PeerID) (ed25519.PublicKey, error) {
		key := make([]byte, 32)
		key[0] = 1
		return key, nil
	}}
	if joined, err := j.Redeem(t.Context(), ticket, p.clock.Now()); err == nil || joined != nil {
		t.Fatal("accepted small-order host")
	}
}
