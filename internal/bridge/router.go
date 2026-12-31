package bridge

import (
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/protocol"
)

// Conn is one open stream connection to the webview. It abstracts the Wails
// stream connection so the router is testable without a window.
type Conn interface {
	// Send writes one frame. The implementation takes ownership of b.
	Send(b []byte) error
	// Receive blocks for the next frame and returns an error once the
	// connection is closed.
	Receive() ([]byte, error)
	// Context is done when the connection closes.
	Context() context.Context
}

// Router connects the single attached [Conn] to a [transport.Transport].
// Create one with [NewRouter].
type Router struct {
	t    transport.Transport
	src  Source       // t, if it reports envelopes beyond transport events
	att  Attester     // t, if it controls who may write
	want AttestWanter // t, if it can ask a peer for attestations
	log  *slog.Logger
	cur  *session // attached connection, nil if none
	lim  limiter
	// counts are the per-peer failure counters, which outlive a session.
	counts map[transport.PeerID]*peerCounts
	// epoch is the origin of the stamps.
	epoch time.Time
	// linksPeriod is the period of the Links notifications, 0 for none.
	linksPeriod time.Duration
	drain       *Drain
	presenceOK  func(Conn, uint32)
	// active, if not nil, is told of every frame from the page: the person editing, or the open
	// document syncing (HP1, rule H-17).
	active func()
	mu     sync.Mutex
}

// session is one attached connection; mu serializes its writes, which come
// from both [Router.Run] and [Router.Serve].
type session struct {
	c   Conn
	ctx context.Context // done when the session ends
	wg  sync.WaitGroup  // the senders of out
	out map[transport.PeerID]*outbox
	// omu guards out. It is separate from mu, which a stuck write to the
	// webview may hold.
	omu sync.Mutex
	mu  sync.Mutex
}

// outbox is what waits to be sent to one peer and the stop of the goroutine
// that sends it. The router never waits on it and never judges the peer from
// it (rule OB-1): what does not fit is dropped (presence, OB-3) or leaves the
// peer owed a resync (sync, OB-4 and OB-5).
type outbox struct {
	// mu guards q, sync, large, pres, owed, asked and presLost.
	mu sync.Mutex
	q  []queuedMsg // head first; the sender takes the head
	// sync, large and pres are what waits (the message being written included) of each class:
	// sync charges len + [msgOverhead] to its bytes, large is at most one oversized message,
	// pres charges the payload.
	sync, large, pres lane
	// owed: a sync message did not fit, so the later ones are dropped and the sender resyncs the
	// peer once q is empty; asked: it did.
	owed, asked bool
	// presLost: a presence message was dropped since the last presence barrier was queued.
	presLost bool
	wake     chan struct{} // 1 deep: q grew or the peer is owed
	done     chan struct{}
	cancel   context.CancelFunc
	// msgs and bytes are what waits to be sent, the message being sent
	// included; head is when that one was enqueued (see [Router.stamp]), or 0.
	msgs, bytes, head atomic.Int64
}

// lane counts what waits of one class.
type lane struct{ msgs, bytes int }

// class says which bound a queued message is charged to.
type class uint8

const (
	classSync     class = iota // charged to [SyncWindow]
	classLarge                 // an oversized sync message, alone in its lane
	classPresence              // charged to the presence bound
)

// queuedMsg is a payload with the stamp of the time it was handed to the router.
type queuedMsg struct {
	payload []byte
	at      int64 // [Router.stamp]
	class   class
	barrier chan<- bool
	// lost, of a barrier: a presence message was dropped before it was queued.
	lost bool
}

// Bounds of what waits for one peer (spec §16.3, rules OB-3 and OB-4).
const (
	// SyncWindow bounds the sync bytes (each message counted with
	// [msgOverhead]) that wait for a peer, one oversized message excluded
	// (spec §16.2: 16 Mio).
	SyncWindow = protocol.RepoOutputBytesPerPeer
	// PresenceMsgs and PresenceBytes bound the presence messages that wait
	// for a peer: the receiver's own burst (spec §16.2).
	PresenceMsgs  = protocol.EphemeralBurst
	PresenceBytes = protocol.EphemeralBurst * protocol.MaxEphemeralBytes
	// msgOverhead is charged to the sync bound on top of each payload, as the
	// transport charges its own queues.
	msgOverhead = 64
)

// Resyncer is implemented by a transport that can restart the sync with a
// peer on its open connection: the stream is replaced, PeerDown then PeerUp
// follow ([p2p.Node.Resync], spec rule L). It never refuses and never closes
// the connection; it is paced, so a call made early runs when the cadence of
// the peer allows (rule OB-6). It must not block. It reports whether a PeerDown
// of the peer will follow (or has): if not, the router ends the epoch itself.
type Resyncer interface {
	Resync(who transport.PeerID) bool
}

// NewRouter returns a router over t that logs to log. If t implements
// [Source] the router relays its envelopes, and if it implements [Attester]
// it signs the Attest envelopes of the webview; otherwise those are refused.
func NewRouter(t transport.Transport, log *slog.Logger) *Router {
	r := &Router{t: t, log: log, counts: make(map[transport.PeerID]*peerCounts), linksPeriod: LinksPushPeriod, epoch: time.Now()}
	r.src, _ = t.(Source)
	r.att, _ = t.(Attester)
	r.want, _ = t.(AttestWanter)
	return r
}

// OnActivity makes the router call f for every frame the page sends: the app is in use (spec §8.6,
// rule H-17). It is called before the first [Router.Serve]; f must not block.
func (r *Router) OnActivity(f func()) { r.active = f }

// UseDrain makes d end this router's streams before a project change (see [Drain]). It is called
// before the first [Router.Serve].
func (r *Router) UseDrain(d *Drain) { r.drain = d }

// OnPresenceHandoff reports a successful local presence barrier before the
// stream replies. Install it before serving connections.
func (r *Router) OnPresenceHandoff(fn func(Conn, uint32)) { r.presenceOK = fn }

// stamp returns the nanoseconds since the router's epoch plus one, so that it
// is never zero: a monotonic reading that is cheaper to queue than a time.Time.
func (r *Router) stamp() int64 { return int64(time.Since(r.epoch)) + 1 }

func (r *Router) current() *session {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cur
}

// Run forwards transport events to the attached connection, dropping them
// while none is attached. It must be the only reader of the transport's Recv
// and returns the error that ended it: ctx's, or the transport's.
func (r *Router) Run(ctx context.Context) error {
	for {
		e, err := r.recv(ctx)
		if err != nil {
			return err
		}
		if s := r.current(); s != nil {
			if e.Kind == PeerDown {
				r.stopPeer(s, e.Peer)
			}
			r.send(s, e)
		}
	}
}

// recv returns the next envelope of the transport.
func (r *Router) recv(ctx context.Context) (Envelope, error) {
	if r.src != nil {
		return r.src.RecvEnvelope(ctx)
	}
	ev, err := r.t.Recv(ctx)
	if err != nil {
		return Envelope{}, err
	}
	return Envelope{Kind: Kind(ev.Kind), Peer: ev.Peer, Payload: ev.Payload}, nil
}

// warn logs a rate-limited warning: at most one per second per msg, with the
// count of those suppressed in between. args must never carry payload bytes.
func (r *Router) warn(msg string, args ...any) {
	r.lim.log(r.log, slog.LevelWarn, msg, args...)
}

// send encodes e and writes it to s, logging failures.
func (r *Router) send(s *session, e Envelope) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r.sendLocked(s, e)
}

// sendLocked is send for a caller that holds s.mu.
func (r *Router) sendLocked(s *session, e Envelope) {
	b, err := Encode(e)
	if err != nil {
		r.log.Error("bridge: encode", "kind", e.Kind, "err", err)
		return
	}
	if err := s.c.Send(b); err != nil {
		r.warn("bridge: send to webview", "kind", e.Kind, "err", err)
	}
}

// Serve attaches c, replacing any previous connection (a page reload), sends
// it a PeerUp for each currently connected peer and the current attestations
// (see [Attester.Notices]), then relays its frames to the transport until c
// fails or is replaced. Malformed frames and frames for unknown peers are
// logged, never their payloads, and skipped. Serve detaches
// c on return unless a newer connection already replaced it. Once its [Drain]
// drained, a frame is dropped and a new stream is closed at once.
func (r *Router) Serve(c Conn) {
	detach, ok := r.drain.attach(c)
	if !ok {
		return // the session is leaving: the stream is closed (rule N-16)
	}
	defer detach()
	var links []LinkEntry // the current links, for the first notification
	if r.linksPeriod > 0 {
		links = linkEntries(r.Links(), time.Now())
	}
	s := &session{c: c, out: make(map[transport.PeerID]*outbox)}
	// Hold the send lock from before s is published until the announce is
	// done, so events Run forwards cannot overtake the initial PeerUps.
	s.mu.Lock()
	r.mu.Lock()
	r.cur = s
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		if r.cur == s {
			r.cur = nil
		}
		r.mu.Unlock()
	}()

	if r.att != nil {
		for _, e := range r.att.Notices() {
			r.sendLocked(s, e)
		}
	}
	for _, p := range r.t.Peers() {
		r.sendLocked(s, Envelope{Kind: PeerUp, Peer: p})
	}
	if r.linksPeriod > 0 { // the current links go out at once; later ones when they change
		if e, ok := r.linksEnvelope(links); ok {
			r.sendLocked(s, e)
		}
	}
	s.mu.Unlock()

	// One sender per peer, so that a slow link delays only its own peer, and
	// FIFO per peer: the mux serves small frames ahead of the fragments of a
	// large one only if the router hands them over while it is being sent.
	var cancel context.CancelFunc
	s.ctx, cancel = context.WithCancel(c.Context())
	defer func() { cancel(); s.wg.Wait() }()
	if r.linksPeriod > 0 {
		last := stableLinks(links)
		s.wg.Go(func() { r.pushLinks(s, last) })
	}
	r.serveFrames(s)
}

func (r *Router) serveFrames(s *session) {
	c := s.c
	for {
		b, err := c.Receive()
		if err != nil {
			return
		}
		if r.current() != s {
			return // replaced while blocked in Receive
		}
		// Version zero is reserved here for the five-byte local presence
		// barrier (zero followed by a u32 token). It never goes to a peer.
		if len(b) == 5 && b[0] == 0 {
			if r.drain.Begin() {
				r.presenceBarrier(s, b)
				r.drain.End()
			}
			continue
		}
		e, err := Decode(b)
		if err != nil {
			r.warn("bridge: dropped frame", "bytes", len(b), "err", err)
			continue
		}
		if r.active != nil {
			r.active()
		}
		if !r.drain.Begin() { // read once the session is leaving: dropped; a peer's sync sends it again (rule N-16)
			r.warn("bridge: frame dropped, leaving", "kind", e.Kind)
			continue
		}
		switch e.Kind {
		case Message:
			r.enqueue(s, e.Peer, e.Payload, classSync)
		case Presence:
			r.enqueue(s, e.Peer, e.Payload, classPresence)
		case Attest:
			r.attest(c.Context(), e.Payload)
		case WantAttest:
			r.wantAttest(c.Context(), e)
		default:
			r.warn("bridge: dropped frame from webview", "kind", e.Kind)
		}
		r.drain.End()
	}
}

// verdict is what [outbox.admit] did with a message.
type verdict uint8

const (
	admitted verdict = iota
	droppedPresence
	overflowed // a sync message that does not fit: the peer is now owed a resync
	droppedOwed
)

// admit queues m unless a bound refuses it (OB-3, OB-4, OB-5).
func (o *outbox) admit(m queuedMsg) verdict {
	n := len(m.payload)
	o.mu.Lock()
	defer o.mu.Unlock()
	switch m.class {
	case classPresence:
		// While the peer is owed, presence is dropped too: a queue that presence keeps full never
		// drains, and the resync waits for it.
		if o.owed || o.pres.msgs >= PresenceMsgs || o.pres.bytes+n > PresenceBytes {
			o.presLost = true
			return droppedPresence
		}
		o.pres.add(n)
	default:
		if o.owed {
			return droppedOwed // it belongs to the epoch that is ending
		}
		if m.class == classLarge {
			if o.large.msgs > 0 {
				o.owed = true
				o.wakeUp()
				return overflowed
			}
			o.large.add(n)
		} else {
			if o.sync.bytes+n+msgOverhead > SyncWindow {
				o.owed = true
				o.wakeUp()
				return overflowed
			}
			o.sync.add(n + msgOverhead)
		}
	}
	o.msgs.Add(1)
	o.bytes.Add(int64(n))
	o.q = append(o.q, m)
	o.wakeUp()
	return admitted
}

func (l *lane) add(bytes int) { l.msgs++; l.bytes += bytes }
func (l *lane) sub(bytes int) { l.msgs--; l.bytes -= bytes }

// wakeUp tells the sender that q grew or that the peer is owed. o.mu is held.
func (o *outbox) wakeUp() {
	select {
	case o.wake <- struct{}{}:
	default:
	}
}

// release gives back what m was charged once it is sent.
func (o *outbox) release(m queuedMsg) {
	n := len(m.payload)
	o.mu.Lock()
	switch m.class {
	case classPresence:
		o.pres.sub(n)
	case classLarge:
		o.large.sub(n)
	default:
		o.sync.sub(n + msgOverhead)
	}
	o.mu.Unlock()
	o.msgs.Add(-1)
	o.bytes.Add(-int64(n))
}

// next returns the head of the queue. With the queue empty and the peer owed
// it reports resync once (the admitted prefix is drained, OB-5); otherwise it
// waits for ctx or for more.
func (o *outbox) next(ctx context.Context) (m queuedMsg, resync, ok bool) {
	for {
		o.mu.Lock()
		switch {
		case len(o.q) > 0:
			m = o.q[0]
			o.q[0] = queuedMsg{}
			o.q = o.q[1:]
			o.mu.Unlock()
			return m, false, true
		case o.owed && !o.asked:
			o.asked = true
			o.mu.Unlock()
			return m, true, true
		}
		o.mu.Unlock()
		select {
		case <-o.wake:
		case <-ctx.Done():
			return m, false, false
		}
	}
}

// enqueue hands payload of class c to the sender of peer, starting it if needed; a peer that is
// not in [transport.Transport.Peers] gets no sender, and the payload is dropped. It never waits
// and never judges the peer (rule OB-1): presence beyond its bound is dropped (OB-3), a sync
// message beyond [SyncWindow] is dropped and the peer is resynced once what was admitted is
// delivered (OB-4, OB-5).
func (r *Router) enqueue(s *session, peer transport.PeerID, payload []byte, c class) {
	s.omu.Lock()
	o := s.out[peer]
	if o == nil {
		// Asked under omu, which stopPeer takes: a peer leaves Peers before its PeerDown, so
		// either it is refused here or stopPeer removes the queue made here.
		if !slices.Contains(r.t.Peers(), peer) {
			s.omu.Unlock()
			r.warn("bridge: frame for an unknown peer dropped", "peer", peer)
			return
		}
		pctx, cancel := context.WithCancel(s.ctx)
		o = &outbox{wake: make(chan struct{}, 1), done: make(chan struct{}), cancel: cancel}
		s.out[peer] = o
		s.wg.Go(func() { r.sendTo(pctx, s, peer, o) })
	}
	s.omu.Unlock()
	if c == classSync && len(payload)+msgOverhead > SyncWindow {
		c = classLarge
	}
	switch o.admit(queuedMsg{payload: payload, at: r.stamp(), class: c}) {
	case droppedPresence:
		r.countsOf(peer).presenceDrops.Add(1)
		r.warn("bridge: presence dropped, the peer reads slowly", "peer", peer)
	case overflowed:
		r.warn("bridge: sync queue full, the peer is resynced once it is drained", "peer", peer)
	case droppedOwed:
		r.countsOf(peer).owedDrops.Add(1)
	case admitted:
	}
}

// stopPeer ends the sender of peer, and what waits in its queue.
func (r *Router) stopPeer(s *session, peer transport.PeerID) {
	s.omu.Lock()
	o := s.out[peer]
	delete(s.out, peer)
	s.omu.Unlock()
	if o != nil {
		o.cancel()
	}
}

// sendTo sends the payloads of o to peer, in order, until ctx is done. Once
// the queue is drained and the peer is owed, it resyncs it (OB-5); the peer's
// PeerDown then ends this sender with its outbox.
func (r *Router) sendTo(ctx context.Context, s *session, peer transport.PeerID, o *outbox) {
	defer close(o.done)
	failed := false
	for {
		m, resync, ok := o.next(ctx)
		switch {
		case !ok:
			return
		case resync:
			r.resync(s, peer)
			continue
		case m.barrier != nil:
			m.barrier <- !failed && !m.lost // a dropped presence message may be the goodbye
			failed = false
			continue
		}
		if ctx.Err() != nil {
			o.release(m)
			return
		}
		o.head.Store(m.at)
		err := r.t.Send(ctx, peer, m.payload)
		o.head.Store(0)
		o.release(m)
		if err != nil {
			failed = failed || !errors.Is(err, transport.ErrUnknownPeer)
			r.countsOf(peer).sendFailures.Add(1)
			r.warn("bridge: send to peer", "peer", peer, "err", err)
		}
	}
}

// resync restarts the sync with peer, after an overflow (OB-5). If the transport cannot promise a
// PeerDown of the peer, the router ends the epoch itself: the peer's queue is dropped (the next
// frame starts a fresh one, no longer owed), and the webview is told PeerDown then, if the peer is
// still connected, PeerUp, so that it sends again what the peer lacks.
func (r *Router) resync(s *session, peer transport.PeerID) {
	r.countsOf(peer).resyncs.Add(1)
	if d, ok := r.t.(Resyncer); ok && d.Resync(peer) {
		return
	}
	r.warn("bridge: no PeerDown follows the resync, ending the epoch", "peer", peer)
	r.stopPeer(s, peer)
	r.send(s, Envelope{Kind: PeerDown, Peer: peer})
	if slices.Contains(r.t.Peers(), peer) {
		r.send(s, Envelope{Kind: PeerUp, Peer: peer})
	}
}

// presenceBarrier confirms that each healthy peer's writer handed off all
// frames preceding the barrier. A disconnected peer uses ordinary link loss.
func (r *Router) presenceBarrier(s *session, token []byte) {
	ctx, cancel := context.WithTimeout(s.ctx, 5*time.Second)
	defer cancel()
	s.omu.Lock()
	boxes := make([]*outbox, 0, len(s.out))
	for _, o := range s.out {
		boxes = append(boxes, o)
	}
	s.omu.Unlock()
	ok := true
	for _, o := range boxes {
		ok = handoff(ctx, o) && ok
	}
	if s.ctx.Err() != nil || r.current() != s {
		return
	}
	ack := slices.Clone(token)
	if !ok {
		ack = append(ack, 1)
	} else if r.presenceOK != nil {
		r.presenceOK(s.c, binary.BigEndian.Uint32(token[1:]))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.c.Send(ack); err != nil && s.ctx.Err() == nil {
		r.warn("bridge: send presence barrier reply", "err", err)
	}
}

func handoff(ctx context.Context, o *outbox) bool {
	reply := make(chan bool, 1)
	o.mu.Lock()
	o.q = append(o.q, queuedMsg{barrier: reply, lost: o.presLost})
	o.presLost = false
	o.wakeUp()
	o.mu.Unlock()
	select {
	case ok := <-reply:
		return ok
	case <-o.done:
		return true
	case <-ctx.Done():
		return false
	}
}

// attest has the transport sign the heads in payload, a valid [Heads]
// encoding. It runs before the next frame is read, so the attestation is
// gossiped ahead of the repo frame that follows it.
func (r *Router) attest(ctx context.Context, payload []byte) {
	h, err := DecodeHeads(payload)
	if err != nil {
		r.warn("bridge: dropped attest", "err", err)
		return
	}
	if r.att == nil {
		r.warn("bridge: attest without enforcement")
		return
	}
	if err := r.att.Attest(ctx, h.Doc, h.Heads); err != nil {
		r.warn("bridge: attest refused", "err", err)
	}
}

// wantAttest has the transport ask e.Peer for the attestations of the document of e.Payload, a valid [Want]
// encoding (Decode checked it).
func (r *Router) wantAttest(ctx context.Context, e Envelope) {
	w, err := DecodeWant(e.Payload)
	if err != nil {
		r.warn("bridge: dropped want", "err", err)
		return
	}
	if r.want == nil {
		r.warn("bridge: want without enforcement")
		return
	}
	if err := r.want.AttestWant(ctx, e.Peer, w.Doc); err != nil {
		r.warn("bridge: want refused", "err", err)
	}
}
