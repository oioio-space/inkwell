package app

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/identity"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	"github.com/oioio-space/inkwell/protocol/attestwant"
)

// tapNode wraps a memnet node for a test: it counts the frames sent on each channel and discards the incoming frames
// of the channels it was told to (the loss of an attestation on the way in).
type tapNode struct {
	*dropNode
	mu      sync.Mutex
	sent    map[byte]int
	discard map[byte]bool
}

func (n *tapNode) Send(ctx context.Context, to transport.PeerID, payload []byte) error {
	n.mu.Lock()
	if len(payload) > 0 {
		n.sent[payload[0]]++
	}
	n.mu.Unlock()
	return n.dropNode.Send(ctx, to, payload)
}

func (n *tapNode) Recv(ctx context.Context) (transport.Event, error) {
	for {
		ev, err := n.dropNode.Recv(ctx)
		if err != nil {
			return ev, err
		}
		n.mu.Lock()
		lost := ev.Kind == transport.Message && len(ev.Payload) > 0 && n.discard[ev.Payload[0]]
		n.mu.Unlock()
		if !lost {
			return ev, nil
		}
	}
}

func (n *tapNode) sentOn(ch byte) int {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.sent[ch]
}

func (n *tapNode) lose(ch byte, on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.discard[ch] = on
}

// attestTrio returns a writer-admin A and two writers B and C of one project, linked in a triangle and each with its PeerUp
// consumed.
func attestTrio(t *testing.T, net *memnet.Network, optsB WiringOptions) (a, b, c *member, tapA, tapB *tapNode, devC *identity.Device) {
	t.Helper()
	devA, devB, devC := newDevice(t), newDevice(t), newDevice(t)
	listA := newProject(t, devA)
	for _, d := range []*identity.Device{devB, devC} {
		if _, err := issueOp(listA, devA, trust.OpAdd, d, trust.RoleWriter, "w"); err != nil {
			t.Fatal(err)
		}
	}
	tapped := func(dev *identity.Device, list *trust.List, o WiringOptions) (*member, *tapNode) {
		id := p2p.IDFromKey(dev.Public())
		m := &member{dev: dev, id: id, list: list, adm: NewMembership(list)}
		m.node = &dropNode{Node: net.Join(id), net: net, drops: make(chan transport.PeerID, 8)}
		tap := &tapNode{dropNode: m.node, sent: map[byte]int{}, discard: map[byte]bool{}}
		m.w = Wire(t.Context(), tap, dev, list, m.adm, o)
		t.Cleanup(func() { _ = m.w.Close() })
		return m, tap
	}
	a, tapA = tapped(devA, listA, WiringOptions{})
	b, tapB = tapped(devB, fork(t, listA), optsB)
	c, _ = tapped(devC, fork(t, listA), WiringOptions{})
	net.Link(a.id, b.id)
	net.Link(a.id, c.id)
	net.Link(b.id, c.id)
	synctest.Wait()
	for _, m := range []*member{a, b, c} {
		for range 2 {
			if e := nextEnvelope(t, m.w.Repo()); e.Kind != bridge.PeerUp {
				t.Fatalf("%s got %v, want PeerUp", m.id, e.Kind)
			}
		}
	}
	return a, b, c, tapA, tapB, devC
}

func wanter(t *testing.T, m *member) bridge.AttestWanter {
	t.Helper()
	w, ok := m.w.Repo().(bridge.AttestWanter)
	if !ok {
		t.Fatalf("%T is not a bridge.AttestWanter", m.w.Repo())
	}
	return w
}

// docsOf returns the documents of the attestations, with their signers, in order.
func docsOf(atts []trust.Attestation) []string {
	var out []string
	for _, a := range atts {
		out = append(out, a.Doc+"/"+string(a.Signer[:4]))
	}
	return out
}

// Spec §6.2 « Réconciliation »: a want for a document is answered, on the attest channel, with every attestation the
// node keeps for that document and no other. B lost A's attestations on the way in; one want brings back those of the
// document it names, from both signers, and nothing of the other document.
func TestAttestWantAnswersHeldAttestations(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b, c, _, tapB, devC := attestTrio(t, memnet.New(1, memnet.Faults{}), WiringOptions{})
		tapB.lose(wireAttest, true)

		h := func(s string) []trust.Hash { return []trust.Hash{sha256.Sum256([]byte(s))} }
		for _, doc := range []string{"d1", "d2"} {
			if err := attester(t, a).Attest(t.Context(), doc, [][bridge.HashSize]byte{head(doc)}); err != nil {
				t.Fatal(err)
			}
		}
		other, err := trust.NewAttestationV2(devC, a.list.Project(), "d1", h("c-d1"), 7)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.w.Attest(other); err != nil { // A keeps a second signer's attestation of d1
			t.Fatal(err)
		}
		synctest.Wait()
		if got := b.w.Attestations(); len(got) != 0 {
			t.Fatalf("B holds %v, want nothing: its attest channel lost everything", docsOf(got))
		}

		tapB.lose(wireAttest, false)
		if err := wanter(t, b).AttestWant(t.Context(), a.id, "d1"); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		got := b.w.Attestations()
		want := []string{"d1/" + string(a.dev.Public()[:4]), "d1/" + string(devC.Public()[:4])}
		slices.Sort(want)
		if !slices.Equal(docsOf(got), want) {
			t.Errorf("B holds %v after the want, want the two attestations of d1 and none of d2", docsOf(got))
		}
		_ = c
	})
}

// Spec §16.1 (ATTEST_WANT row): a node serves 128 wants per peer per 15 s, the 129th is ignored, and one is served
// again a period later. 128 is twice the 64 an honest peer sends, so a Byzantine flood is bounded and an honest peer
// is never ignored.
func TestAttestWantServedCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b, _, tapA, _, _ := attestTrio(t, memnet.New(1, memnet.Faults{}), WiringOptions{})
		if err := attester(t, a).Attest(t.Context(), "d1", [][bridge.HashSize]byte{head("x")}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		base := tapA.sentOn(wireAttest)
		want := func(n int) {
			t.Helper()
			for range n { // straight on the channel: the sending cap is not this test's
				if err := b.w.wantCh.Send(t.Context(), a.id, []byte("d1")); err != nil {
					t.Fatal(err)
				}
			}
			synctest.Wait()
		}
		want(128)
		if got := tapA.sentOn(wireAttest) - base; got != 128 {
			t.Fatalf("A answered %d of 128 wants, want 128", got)
		}
		want(1)
		if got := tapA.sentOn(wireAttest) - base; got != 128 {
			t.Errorf("A answered %d wants in a period, want the 129th ignored (128)", got)
		}
		time.Sleep(attestwant.Period + time.Second)
		want(1)
		if got := tapA.sentOn(wireAttest) - base; got != 129 {
			t.Errorf("A answered %d wants after a period, want 129", got)
		}
	})
}

// Spec §16.1 (ATTEST_WANT row): a node sends 64 wants per peer per 15 s; the 65th is not sent (the webview, which
// still holds the message, asks again at its next period) and goes a period later.
func TestAttestWantSentCap(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		_, b, _, _, tapB, _ := attestTrio(t, memnet.New(1, memnet.Faults{}), WiringOptions{})
		a := slices.Collect(func(yield func(transport.PeerID) bool) {
			for _, p := range b.w.activePeers() {
				if !yield(p) {
					return
				}
			}
		})[0]
		w := wanter(t, b)
		for i := range 64 {
			if err := w.AttestWant(t.Context(), a, "d1"); err != nil {
				t.Fatalf("want %d: %v", i+1, err)
			}
		}
		if err := w.AttestWant(t.Context(), a, "d1"); !errors.Is(err, ErrWantDeferred) {
			t.Errorf("want 65 = %v, want ErrWantDeferred", err)
		}
		synctest.Wait()
		if got := tapB.sentOn(chanAttestWant); got != 64 {
			t.Errorf("B sent %d wants in a period, want 64", got)
		}
		time.Sleep(attestwant.Period + time.Second)
		if err := w.AttestWant(t.Context(), a, "d1"); err != nil {
			t.Errorf("want a period later = %v, want it sent", err)
		}
		synctest.Wait()
		if got := tapB.sentOn(chanAttestWant); got != 65 {
			t.Errorf("B sent %d wants after a period, want 65", got)
		}
		// A bad document is refused before it costs a token or a frame.
		if err := w.AttestWant(t.Context(), a, ""); !errors.Is(err, attestwant.ErrMalformed) {
			t.Errorf("want of an empty document = %v, want ErrMalformed", err)
		}
		if err := w.AttestWant(t.Context(), "nobody", "d1"); !errors.Is(err, transport.ErrUnknownPeer) {
			t.Errorf("want to a stranger = %v, want ErrUnknownPeer", err)
		}
	})
}

// Spec §1.4.2, §8.7: a want sent to a peer without channel 0x04 is dropped by its mux as an unknown channel; the peer
// is not sanctioned, the session stays up and nothing is answered (the requester's wait ends at its expiry).
func TestAttestWantIgnoredByOldPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b, _, tapA, tapB, _ := attestTrio(t, memnet.New(1, memnet.Faults{}), WiringOptions{oldPeer: true})
		if err := attester(t, a).Attest(t.Context(), "d1", [][bridge.HashSize]byte{head("x")}); err != nil {
			t.Fatal(err)
		}
		synctest.Wait()
		before := tapB.sentOn(wireAttest) + tapB.sentOn(chanAttestWant) + tapB.sentOn(wireRepo)

		if err := wanter(t, a).AttestWant(t.Context(), b.id, "d1"); err != nil {
			t.Fatalf("AttestWant(old peer) = %v, want the want sent", err)
		}
		synctest.Wait()
		if got := tapA.sentOn(chanAttestWant); got != 1 {
			t.Fatalf("A sent %d wants, want 1", got)
		}
		if got := tapB.sentOn(wireAttest) + tapB.sentOn(chanAttestWant) + tapB.sentOn(wireRepo); got != before {
			t.Errorf("the old peer sent %d frames in answer, want none", got-before)
		}
		select {
		case who := <-a.node.drops:
			t.Errorf("A dropped %s: an unknown channel must not sanction the peer", who)
		default:
		}
		if !a.w.isActive(b.id) || !b.w.isActive(a.id) {
			t.Error("the session went down after the want, want it up on both sides")
		}
		// The old peer still gets what the link carries: a repo frame goes through.
		if err := a.w.Repo().Send(t.Context(), b.id, []byte("sync")); err != nil {
			t.Fatal(err)
		}
		if e := next(t, b.w.Repo()); e.Kind != transport.Message || string(e.Payload) != "sync" {
			t.Errorf("old peer got %v %q, want the repo frame", e.Kind, e.Payload)
		}
	})
}

// webviewConn plays the webview of a router: the test pushes the frames the page sends.
type webviewConn struct {
	ctx    context.Context
	cancel context.CancelFunc
	in     chan []byte
}

func newWebviewConn(t *testing.T) *webviewConn {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	return &webviewConn{ctx: ctx, cancel: cancel, in: make(chan []byte, 16)}
}

func (c *webviewConn) Send([]byte) error { return nil }
func (c *webviewConn) Receive() ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	case <-c.ctx.Done():
		return nil, io.EOF
	}
}
func (c *webviewConn) Context() context.Context { return c.ctx }

func (c *webviewConn) push(t *testing.T, e bridge.Envelope) {
	t.Helper()
	b, err := bridge.Encode(e)
	if err != nil {
		t.Fatal(err)
	}
	c.in <- b
}

// Spec §5.5 rule H, ADR 0011: the history-request and its cadence belong to the webview, which owns the coverage; Go
// only carries. The message the webview sends for a peer reaches that peer, the one that delivered the held message,
// as the opaque bytes it was, in order with the repo frames sent to that peer before and after, and no other peer.
func TestHistoryRequestCarriedToDeliveringPeer(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, b, c, _, _, _ := attestTrio(t, memnet.New(1, memnet.Faults{}), WiringOptions{})
		// The delivering peer is the one that sorts last, so that "the first peer" is never it.
		deliverer, bystander := a, b
		if b.id > a.id {
			deliverer, bystander = b, a
		}
		conn := newWebviewConn(t)
		r := bridge.NewRouter(c.w.Repo(), nil)
		go r.Serve(conn)
		synctest.Wait()

		hist := []byte("\xa4history-request\x00\xff") // opaque: the router never reads it
		for _, p := range [][]byte{[]byte("sync-1"), hist, []byte("sync-2")} {
			conn.push(t, bridge.Envelope{Kind: bridge.Message, Peer: deliverer.id, Payload: p})
		}
		synctest.Wait()
		for i, want := range [][]byte{[]byte("sync-1"), hist, []byte("sync-2")} {
			e := nextEnvelope(t, deliverer.w.Repo())
			if e.Kind != bridge.Message || e.Peer != c.id || string(e.Payload) != string(want) {
				t.Fatalf("frame %d at the delivering peer = %v from %s %q, want %q from C", i, e.Kind, e.Peer, e.Payload, want)
			}
		}
		nothing(t, bystander.w.Repo())
	})
}
