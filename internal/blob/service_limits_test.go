package blob_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/oioio-space/inkwell/internal/blob"
	"github.com/oioio-space/inkwell/internal/transport"
)

// TestFetchRequestsAreBounded: a peer that only ever answers Busy is asked a
// bounded number of times: five waits that do not count, then eight attempts.
func TestFetchRequestsAreBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNet(t)
		store, _ := openStore(t, "", blob.Options{})
		data := testData(blob.GroupSize*3, 120)
		h, _ := store.PutBytes(data)
		sp := newScripted(t, n, "s", store)
		sp.handle = func(_ transport.PeerID, w blob.Want, _ func() blob.Message) []blob.Message {
			return []blob.Message{blob.Busy{Hash: w.Hash, Retry: time.Millisecond}}
		}
		b := n.join("b", blob.Options{}, blob.ServiceOptions{})
		n.link("s", "b")
		err := b.svc.Fetch(t.Context(), blob.Ref{Hash: h, Size: int64(len(data))})
		if !errors.Is(err, blob.ErrNoPeer) {
			t.Fatalf("Fetch from a peer that is always busy = %v, want ErrNoPeer", err)
		}
		const maxBusy, maxAttempts = 5, 8
		if got := len(sp.requested()); got != maxBusy+maxAttempts {
			t.Errorf("the peer was asked %d times, want %d (%d waited-out Busy answers, then %d attempts)", got, maxBusy+maxAttempts, maxBusy, maxAttempts)
		}
		if b.log.security() != 0 {
			t.Error("Busy answers were counted as faults")
		}
	})
}

// TestBusyWaitIsCapped: a server asking to wait a minute is waited for 5 s.
func TestBusyWaitIsCapped(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNet(t)
		store, _ := openStore(t, "", blob.Options{})
		data := testData(blob.GroupSize, 121)
		h, _ := store.PutBytes(data)
		sp := newScripted(t, n, "s", store)
		var calls atomic.Int32
		sp.handle = func(_ transport.PeerID, w blob.Want, def func() blob.Message) []blob.Message {
			if calls.Add(1) == 1 {
				return []blob.Message{blob.Busy{Hash: w.Hash, Retry: time.Minute}}
			}
			return []blob.Message{def()}
		}
		b := n.join("b", blob.Options{}, blob.ServiceOptions{})
		n.link("s", "b")
		start := time.Now()
		if err := b.svc.Fetch(t.Context(), blob.Ref{Hash: h, Size: int64(len(data))}); err != nil {
			t.Fatal(err)
		}
		if took := time.Since(start); took != 5*time.Second {
			t.Errorf("Fetch waited %v for a Busy of one minute, want the 5 s cap", took)
		}
	})
}

// tailHeld is the lane of a server that is slow to return from sending a
// slice: the bytes reach the client at once, but Send returns only once the
// server has handled the request the client asks next. It forces the
// interleaving a real network allows at any time: the client sees the reply
// and asks again before the goroutine that sent the reply goes on.
type tailHeld struct {
	transport.Transport
	window, total int // the reply to request k waits for request k+window

	mu       sync.Mutex
	returned int // index of the last request Recv returned, -1 for none
	handled  int // index of the last request handled: Recv was called again
	changed  chan struct{}
}

func newTailHeld(lane transport.Transport, window, total int) *tailHeld {
	return &tailHeld{Transport: lane, window: window, total: total, returned: -1, handled: -1, changed: make(chan struct{})}
}

func (h *tailHeld) Recv(ctx context.Context) (transport.Event, error) {
	h.mu.Lock()
	h.handled = h.returned // the service handles one event before it asks the next
	close(h.changed)
	h.changed = make(chan struct{})
	h.mu.Unlock()
	ev, err := h.Transport.Recv(ctx)
	if err == nil && ev.Kind == transport.Message {
		if m, derr := blob.Decode(ev.Payload); derr == nil {
			if w, ok := m.(blob.Want); ok {
				h.mu.Lock()
				h.returned = int(w.Offset / blob.GroupSize)
				h.mu.Unlock()
			}
		}
	}
	return ev, err
}

func (h *tailHeld) Send(ctx context.Context, to transport.PeerID, b []byte) error {
	err := h.Transport.Send(ctx, to, b)
	m, derr := blob.Decode(b)
	s, ok := m.(blob.Slice)
	if err != nil || derr != nil || !ok {
		return err
	}
	next := int(s.Offset/blob.GroupSize) + h.window
	if next >= h.total {
		return err // the client asks nothing more
	}
	for {
		h.mu.Lock()
		done, ch := h.handled >= next, h.changed
		h.mu.Unlock()
		if done {
			return err
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return err
		}
	}
}

// TestServingSlotsAreReleased: a client that keeps at most the requests the
// spec lets it have outstanding (§8.1 « Appariement » : 2 per peer) is never
// told Busy, however many it asks, even with a single slot, and even when it
// asks again before the goroutine that sent it a reply has gone on (the lane
// [tailHeld] forces that order).
func TestServingSlotsAreReleased(t *testing.T) {
	const total = 12
	for _, tc := range []struct {
		name   string
		opt    blob.ServiceOptions
		window int
	}{
		{"one slot, one request at a time", blob.ServiceOptions{MaxServing: 1}, 1},
		{"default slots, one request at a time", blob.ServiceOptions{}, 1},
		{"default slots, two requests at a time", blob.ServiceOptions{}, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				n := newNet(t)
				a := n.joinVia("a", blob.Options{}, tc.opt, func(l transport.Transport) transport.Transport {
					return newTailHeld(l, tc.window, total)
				})
				h := a.put(t, testData(blob.GroupSize*total, 122))
				client := n.net.JoinBulk("client")
				n.link("a", "client")
				ask := func(k int) {
					b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
					if err := client.Send(t.Context(), "a", b); err != nil {
						t.Fatal(err)
					}
				}
				for k := range tc.window {
					ask(k)
				}
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				for got := 0; got < total; {
					ev, err := client.Recv(ctx)
					if err != nil {
						t.Fatalf("after %d replies: no answer: %v", got, err)
					}
					if ev.Kind != transport.Message {
						continue
					}
					reply, err := blob.Decode(ev.Payload)
					if err != nil {
						t.Fatal(err)
					}
					if _, ok := reply.(blob.Slice); !ok {
						t.Fatalf("reply %d is a %T, want a Slice: the server counted a request it had already answered", got, reply)
					}
					got++
					if k := got + tc.window - 1; k < total {
						ask(k)
					}
				}
			})
		})
	}
}

// sendsHeld is the lane of a server whose sends of a slice return only once
// release is closed; the bytes reach the client at once.
type sendsHeld struct {
	transport.Transport
	release chan struct{}
}

func (h sendsHeld) Send(ctx context.Context, to transport.PeerID, b []byte) error {
	err := h.Transport.Send(ctx, to, b)
	if m, derr := blob.Decode(b); derr == nil {
		if _, ok := m.(blob.Slice); ok {
			select {
			case <-h.release:
			case <-ctx.Done():
			}
		}
	}
	return err
}

// TestHandOffIsBounded: the requests that follow a reply still being sent
// wait for its slot, at most one per such slot; the peer that asks more is
// answered Busy, so reads stay bounded by the slots (§10.6: 2 per peer).
func TestHandOffIsBounded(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNet(t)
		release := make(chan struct{})
		a := n.joinVia("a", blob.Options{}, blob.ServiceOptions{}, func(l transport.Transport) transport.Transport {
			return sendsHeld{l, release}
		})
		const asked = 7
		h := a.put(t, testData(blob.GroupSize*asked, 123))
		client := n.net.JoinBulk("client")
		n.link("a", "client")
		ask := func(k int) {
			b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
			if err := client.Send(t.Context(), "a", b); err != nil {
				t.Fatal(err)
			}
		}
		count := func() (slices, busy int) {
			for _, m := range answers(t, client) {
				switch m.(type) {
				case blob.Slice:
					slices++
				case blob.Busy:
					busy++
				default:
					t.Fatalf("unexpected %T", m)
				}
			}
			return slices, busy
		}
		ask(0)
		ask(1)
		synctest.Wait() // both slots hold a reply being sent
		for k := 2; k < asked; k++ {
			ask(k)
		}
		synctest.Wait()
		if s, b := count(); s != 2 || b != asked-4 {
			t.Fatalf("while two replies are being sent: %d slices and %d Busy, want 2 and %d (two requests wait, one per slot)", s, b, asked-4)
		}
		close(release)
		synctest.Wait()
		if s, b := count(); s != 2 || b != 0 {
			t.Errorf("once the sends returned: %d slices and %d Busy, want the 2 that waited", s, b)
		}
	})
}

// TestSlotAccountingSurvivesReleases: once a slot of a peer is given back while
// its other slot still reads, the peer still holds that one (its limit of 2 is
// not reset), and a request that finds both slots reading, none sending, is
// Busy: it is not handed over to a slot that is not sending (§10.6).
func TestSlotAccountingSurvivesReleases(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := newNet(t)
		a := n.join("a", blob.Options{}, blob.ServiceOptions{})
		ha := a.put(t, testData(blob.GroupSize*2, 124))
		hb := a.put(t, testData(blob.GroupSize, 125))
		release := make(chan struct{})
		free := sync.OnceFunc(func() { close(release) })
		defer free() // a failure must not leave the reads held
		a.mu.Lock()
		a.gate = func(h blob.Hash) {
			if h == ha {
				<-release
			}
		}
		a.mu.Unlock()
		client := n.net.JoinBulk("client")
		n.link("a", "client")
		ask := func(h blob.Hash, k int) []blob.Message {
			b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
			if err := client.Send(t.Context(), "a", b); err != nil {
				t.Fatal(err)
			}
			synctest.Wait()
			return answers(t, client)
		}
		if got := ask(ha, 0); len(got) != 0 {
			t.Fatalf("a request held while reading was answered: %v", got)
		}
		if got := ask(hb, 0); len(got) != 1 {
			t.Fatalf("the second slot answered %d replies, want 1", len(got))
		}
		if got := ask(ha, 1); len(got) != 0 {
			t.Fatalf("a request held while reading was answered: %v", got)
		}
		got := ask(hb, 0)
		if len(got) != 1 {
			t.Fatalf("with both slots reading, a third request got %d replies, want one Busy: it was counted in a fresh load or handed to a slot that is not sending", len(got))
		}
		if _, ok := got[0].(blob.Busy); !ok {
			t.Fatalf("with both slots reading, a third request got a %T, want Busy (the per-peer limit of 2)", got[0])
		}
		free()
		synctest.Wait()
		if got := answers(t, client); len(got) != 2 {
			t.Errorf("after the reads were released: %d replies, want the 2 held slices", len(got))
		}
	})
}
