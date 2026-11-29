package p2p_test

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/invite"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
)

// TestSweepSparesLobbyExchange (rule IV-6): the end of a stranger window spares a connection that carries a lobby
// exchange in progress, on the host's side (request read, reply not written) and on the joiner's (request sent,
// reply not read). The reply arrives, then the connection closes.
func TestSweepSparesLobbyExchange(t *testing.T) {
	stranger := func(transport.PeerID) bool { return false }
	declined := invite.Reply{Kind: invite.ReplyRefused, Reason: invite.ReasonDeclined}.Encode()
	for _, side := range []string{"host", "joiner"} {
		t.Run(side, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				s := newSimNet(t)
				host := s.node(t, 1, "1.0.0.1", p2p.Options{Admit: stranger})
				joiner := s.node(t, 2, "1.0.0.2", p2p.Options{Admit: stranger})
				host.SetOpen(time.Now().Add(time.Hour))
				joiner.SetOpen(time.Now().Add(time.Hour))
				read, answer := make(chan struct{}), make(chan struct{})
				host.HandleLobby(func(context.Context, transport.PeerID, []byte) ([]byte, bool) {
					close(read)
					<-answer
					return declined, true
				})
				s.connect(t, joiner, host)
				expectUp(t, host, joiner) // the sync session stands, as long before a window ends in a real join
				type result struct {
					b   []byte
					err error
				}
				got := make(chan result, 1)
				go func() {
					b, err := joiner.AskLobby(t.Context(), host.Local(), invite.Request{Kind: invite.KindAsk, Name: "Zoé"}.Encode())
					got <- result{b, err}
				}()
				<-read
				closing := map[string]*p2p.Node{"host": host, "joiner": joiner}[side]
				closing.SetOpen(time.Time{}) // the window ends while the exchange is in progress
				time.Sleep(time.Second)
				synctest.Wait()
				if !connected(host, joiner) || !connected(joiner, host) {
					t.Errorf("IV-6 exchange cut: the %s's window end closed the connection of a lobby exchange in progress", side)
				}
				close(answer)
				r := <-got
				rep, err := invite.DecodeReply(r.b)
				if r.err != nil || err != nil || rep.Kind != invite.ReplyRefused || rep.Reason != invite.ReasonDeclined {
					t.Fatalf("IV-6 exchange cut: the reply after the %s's window end = %+v, %v, %v; want Declined", side, rep, r.err, err)
				}
				time.Sleep(time.Second)
				synctest.Wait()
				if connected(host, joiner) || connected(joiner, host) {
					t.Errorf("IV-6 exchange cut: the exchange ended and the %s's window is closed, but the connection stays", side)
				}
			})
		})
	}
}

// TestLobbyContextEndsWithStream (rule IV-4): the handler's context ends when the stranger resets its stream.
func TestLobbyContextEndsWithStream(t *testing.T) {
	a, b := lobbyPair(t, nil)
	read, ended := make(chan struct{}), make(chan struct{})
	a.HandleLobby(func(ctx context.Context, _ transport.PeerID, _ []byte) ([]byte, bool) {
		close(read)
		<-ctx.Done()
		close(ended)
		return nil, false
	})
	if err := connect(t, b, a); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { _, err := b.AskLobby(ctx, a.Local(), []byte("ask")); done <- err }()
	<-read
	cancel() // the stranger resets its stream
	if err := <-done; err == nil {
		t.Error("AskLobby() after its context ended = nil, want an error")
	}
	select {
	case <-ended:
	case <-time.After(wait):
		t.Fatal("IV-4 stream end: the stranger reset its stream, and the handler's context did not end")
	}
}

// TestAllowLetsInThatPeerOnly (rule IV-7, review finding 4): a joiner's window lets in the host it contacts and no
// other stranger, and its end closes that host's connection.
func TestAllowLetsInThatPeerOnly(t *testing.T) {
	stranger := func(transport.PeerID) bool { return false }
	joiner := loopbackNode(t, 1, p2p.Options{Admit: stranger})
	host := loopbackNode(t, 2, p2p.Options{})
	other := loopbackNode(t, 3, p2p.Options{})
	joiner.HandleLobby(func(context.Context, transport.PeerID, []byte) ([]byte, bool) { return []byte("ok"), true })
	joiner.Allow(host.Local(), time.Now().Add(time.Hour))
	ask := func(from *p2p.Node) error {
		ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
		defer cancel()
		if err := connect(t, from, joiner); err != nil {
			return err
		}
		_, err := from.AskLobby(ctx, joiner.Local(), nil)
		return err
	}
	if err := ask(host); err != nil {
		t.Fatalf("IV-7 join window: the allowed host cannot reach the joiner: %v", err)
	}
	if err := ask(other); err == nil {
		t.Error("IV-7 join window: another stranger got in while the joiner let in its host only")
	}
	joiner.Allow(host.Local(), time.Time{})
	waitFor(t, "the host's connection to close at the window's end", func() bool { return !connected(joiner, host) })
}
