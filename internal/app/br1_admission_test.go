package app

import (
	"context"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/memnet"
	"github.com/oioio-space/inkwell/internal/trust"
)

// br1Port is the wiring's repo port that records the peers the router sends to.
type br1Port struct {
	*repoPort
	to []transport.PeerID
	mu sync.Mutex
}

func (p *br1Port) Send(ctx context.Context, to transport.PeerID, payload []byte) error {
	p.mu.Lock()
	p.to = append(p.to, to)
	p.mu.Unlock()
	return p.repoPort.Send(ctx, to, payload)
}

func (p *br1Port) sends(to transport.PeerID) (n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, id := range p.to {
		if id == to {
			n++
		}
	}
	return n
}

// br1Conn is a webview that sends what the test pushes and reads everything.
type br1Conn struct {
	ctx context.Context
	in  chan []byte
}

func (c br1Conn) Send([]byte) error        { return nil }
func (c br1Conn) Context() context.Context { return c.ctx }
func (c br1Conn) Receive() ([]byte, error) {
	select {
	case b := <-c.in:
		return b, nil
	case <-c.ctx.Done():
		return nil, c.ctx.Err()
	}
}

// TestBR1LateFrameForARemovedMemberIsNotSent (BR1-3, BR1-4) goes through the product's admission,
// [Wiring.activePeers]: once a member that had a queue is suspended or removed, a late frame of
// the page for it reaches no sender.
func TestBR1LateFrameForARemovedMemberIsNotSent(t *testing.T) {
	for name, kind := range map[string]trust.OpKind{"suspend": trust.OpSuspend, "remove": trust.OpRemove} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				net := memnet.New(1, memnet.Faults{})
				a, b, _, devB, _ := trio(t, net)
				port := &br1Port{repoPort: a.w.Repo().(*repoPort)}
				r := bridge.NewRouter(port, slog.New(slog.DiscardHandler))
				ctx, cancel := context.WithCancel(t.Context())
				c := br1Conn{ctx: ctx, in: make(chan []byte)}
				var wg sync.WaitGroup
				wg.Go(func() { _ = r.Run(ctx) })
				wg.Go(func() { r.Serve(c) })
				defer func() { cancel(); wg.Wait() }()
				push := func() {
					t.Helper()
					frame, err := bridge.Encode(bridge.Envelope{Kind: bridge.Message, Peer: b.id, Payload: []byte("x")})
					if err != nil {
						t.Fatal(err)
					}
					c.in <- frame
					synctest.Wait()
				}

				push()
				if got := port.sends(b.id); got != 1 {
					t.Fatalf("%d sends to the member, want 1", got)
				}
				if _, err := issueW(a.w, kind, devB, 0, ""); err != nil {
					t.Fatal(err)
				}
				synctest.Wait()
				if slices.Contains(port.Peers(), b.id) {
					t.Fatal("the member is still admitted")
				}
				push()
				if got := port.sends(b.id); got != 1 {
					t.Errorf("%d sends to the member, want none after the first: the late frame got a queue", got)
				}
			})
		})
	}
}
