package app

import (
	"cmp"
	"errors"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/oioio-space/inkwell/internal/bridge"
	"github.com/oioio-space/inkwell/internal/project"
	"github.com/oioio-space/inkwell/internal/transport"
	"github.com/oioio-space/inkwell/internal/transport/p2p"
	"github.com/oioio-space/inkwell/internal/trust"
	"github.com/oioio-space/inkwell/protocol/attestwant"
)

// ErrSealed is returned when this device is asked to sign while the member
// list is sealed: membership is frozen and possibly stale, so the device
// vouches for nothing more. The user must create a new project (the webview is
// told with a [bridge.Sealed] envelope).
var ErrSealed = errors.New("app: member list sealed")

// ErrWantDeferred is returned by [Wiring.AttestWant] for a want past the per-peer sending cap: it is not sent, and the
// webview, which holds the message, asks again at its next period (spec §6.2, §16.1).
var ErrWantDeferred = errors.New("app: attestation want deferred")

// maxPending bounds the documents whose heads wait for this device to be
// admitted: one per text file of a project, so as many as its tree has nodes
// (ADR 0023). Each holds only a few heads.
const maxPending = project.MaxNodes

// attestKey identifies the attestations that supersede each other: those of
// one writer for one document.
type attestKey struct{ doc, signer string }

// attestStore keeps the latest attestation of each (document, signer). Only
// the goroutine of a [Wiring] writes it; the lock lets the bridge read it.
type attestStore struct {
	latest map[attestKey]trust.Attestation
	mu     sync.Mutex
}

// add stores a unless a newer or equal one (by Seq) is held, and reports
// whether a is new.
func (s *attestStore) add(a trust.Attestation) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	k := attestKey{a.Doc, string(a.Signer)}
	if cur, ok := s.latest[k]; ok && cur.Seq >= a.Seq {
		return false
	}
	s.latest[k] = a
	return true
}

// all returns the stored attestations, ordered by document then signer.
func (s *attestStore) all() []trust.Attestation {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Collect(maps.Values(s.latest))
	slices.SortFunc(out, func(x, y trust.Attestation) int {
		return cmp.Or(cmp.Compare(x.Doc, y.Doc), cmp.Compare(string(x.Signer), string(y.Signer)))
	})
	return out
}

// forDoc returns the stored attestations of doc, ordered by signer.
func (s *attestStore) forDoc(doc string) []trust.Attestation {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []trust.Attestation
	for k, a := range s.latest {
		if k.doc == doc {
			out = append(out, a)
		}
	}
	slices.SortFunc(out, func(x, y trust.Attestation) int { return cmp.Compare(string(x.Signer), string(y.Signer)) })
	return out
}

// seq returns the Seq of the latest attestation of doc by signer, or 0.
func (s *attestStore) seq(doc string, signer []byte) uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.latest[attestKey{doc, string(signer)}].Seq
}

// reset forgets every attestation.
func (s *attestStore) reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.latest)
}

// prune forgets the attestations for which keep is false, and returns the
// signers that lost some, in no particular order and without duplicates.
func (s *attestStore) prune(keep func(trust.Attestation) bool) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	gone := make(map[string]struct{})
	maps.DeleteFunc(s.latest, func(_ attestKey, a trust.Attestation) bool {
		if keep(a) {
			return false
		}
		gone[string(a.Signer)] = struct{}{}
		return true
	})
	return slices.Collect(maps.Keys(gone))
}

// Attest records an attestation made by this device's webview and gossips it
// to the members. It fails if the attestation is not valid for the project or
// its signer is not a writer.
func (w *Wiring) Attest(a trust.Attestation) error {
	var err error
	if derr := w.do(func() { err = w.offerAttest(a, "") }); derr != nil {
		return derr
	}
	return err
}

// AttestHeads signs the heads of doc on behalf of this device, which must be a
// writer, and gossips the attestation to the members ahead of whatever is sent
// to them next. It is how the webview vouches for the changes it holds.
//
// It fails with [trust.ErrNotWriter] for a reader or a removed member and with
// [ErrSealed] once the member list is sealed. A device that the list does not
// know yet, such as a guest whose admission is still in flight, is not refused:
// the heads are kept and signed if it turns out to be a writer. A suspended
// device is refused with [trust.ErrSuspended] and keeps the heads as well: they
// are signed and gossiped when it is let back, so that what it wrote offline
// is accepted then.
func (w *Wiring) AttestHeads(doc string, heads []trust.Hash) error {
	var err error
	if derr := w.do(func() { err = w.attestHeads(doc, heads) }); derr != nil {
		return derr
	}
	return err
}

func (w *Wiring) attestHeads(doc string, heads []trust.Hash) error {
	self := w.signer.Public()
	switch role := w.list().Role(self); {
	case w.list().Sealed():
		w.announceSealed()
		return ErrSealed
	case role == 0 && !w.adm.wasMember(self):
		w.keep(doc, heads)
		return nil
	case role < trust.RoleWriter:
		return trust.ErrNotWriter
	case w.list().Suspended(self):
		w.keep(doc, heads)
		return trust.ErrSuspended
	}
	delete(w.pending, doc)
	return w.sign(doc, heads)
}

// keep remembers the heads of doc, to sign them later, unless too many
// documents already wait.
func (w *Wiring) keep(doc string, heads []trust.Hash) {
	if _, held := w.pending[doc]; held || len(w.pending) < maxPending {
		w.pending[doc] = slices.Clone(heads)
	}
}

// sign attests heads as this device and offers the attestation.
func (w *Wiring) sign(doc string, heads []trust.Hash) error {
	self := w.signer.Public()
	// Time keeps Seq growing across restarts, since attestations are not
	// persisted and the members keep the highest Seq they saw.
	seq := max(w.att.seq(doc, self)+1, uint64(time.Now().UnixMilli())) // #nosec G115 -- the clock is after 1970.
	a, err := w.newAttestation(doc, heads, seq)
	if err != nil {
		return err
	}
	return w.offerAttest(a, "")
}

// newAttestation writes the attestation of heads: version 2, composite (spec §4.12).
func (w *Wiring) newAttestation(doc string, heads []trust.Hash, seq uint64) (trust.Attestation, error) {
	return trust.NewAttestationV2(w.signer, w.list().Project(), doc, heads, seq)
}

// flushPending signs the heads kept for the documents, once this device is
// known to be a writer and is not suspended, and forgets them if it is a
// reader.
func (w *Wiring) flushPending() {
	if len(w.pending) == 0 {
		return
	}
	role := w.list().Role(w.signer.Public())
	if role == 0 && !w.adm.wasMember(w.signer.Public()) {
		return // still unknown
	}
	if w.list().Suspended(w.signer.Public()) {
		return // they wait for the resume
	}
	pending := w.pending
	w.pending = make(map[string][]trust.Hash)
	if role < trust.RoleWriter || w.list().Sealed() {
		return
	}
	for _, doc := range slices.Sorted(maps.Keys(pending)) {
		if err := w.sign(doc, pending[doc]); err != nil {
			w.log.Debug("signing kept heads", "err", err)
		}
	}
}

// announceSealed tells the webview, once, that the member list is sealed.
func (w *Wiring) announceSealed() {
	if w.sealedSent {
		return
	}
	w.sealedSent = true
	w.notify(w.sealedEnvelope())
}

func (w *Wiring) sealedEnvelope() bridge.Envelope {
	return bridge.Envelope{Kind: bridge.Sealed, Peer: w.raw.Local()}
}

// attestedEnvelope reports a to the webview. It reports false for an
// attestation the bridge cannot carry, which [List.Verify] rules out.
func attestedEnvelope(a trust.Attestation) (bridge.Envelope, bool) {
	h := bridge.Heads{Doc: a.Doc, Heads: make([][bridge.HashSize]byte, len(a.Heads))}
	for i, x := range a.Heads {
		h.Heads[i] = x
	}
	payload, err := bridge.EncodeHeads(h)
	if err != nil {
		return bridge.Envelope{}, false
	}
	return bridge.Envelope{Kind: bridge.Attested, Peer: p2p.IDFromKey(a.Signer), Payload: payload}, true
}

// Attestations returns the latest attestation of each (document, signer),
// ordered by document then signer.
func (w *Wiring) Attestations() []trust.Attestation {
	var out []trust.Attestation
	if err := w.do(func() { out = w.att.all() }); err != nil {
		return nil
	}
	return out
}

// onAttest handles a frame of the attest channel: a gossiped attestation.
func (w *Wiring) onAttest(ev transport.Event) {
	if ev.Kind != transport.Message || netsimDropAttest() {
		return
	}
	if !w.isActive(ev.Peer) {
		// Not linked yet: a stranger is left alone, and a connected peer that may be about to
		// become a member has its attestations kept (see [Wiring.hold]).
		if _, connected := w.up[ev.Peer]; connected {
			if a, err := trust.DecodeAttestation(ev.Payload); err == nil {
				w.hold(ev.Peer, a)
			}
		}
		return
	}
	a, err := trust.DecodeAttestation(ev.Payload)
	if err != nil {
		w.log.Debug("attestation", "peer", ev.Peer, "err", err)
		if trust.Sanctioned(err) { // a higher version or an unassigned sigalg is ignored without sanction (§1.4.2)
			w.drop(ev.Peer)
		}
		return
	}
	if err := w.offerAttest(a, ev.Peer); err != nil {
		w.log.Debug("attestation", "peer", ev.Peer, "err", err)
	}
}

// offerAttest stores a, if it is valid and new, and relays it to the active
// peers except from. A duplicate (same or older Seq) is not relayed, which
// stops the gossip.
func (w *Wiring) offerAttest(a trust.Attestation, from transport.PeerID) error {
	if err := w.list().Verify(a); err != nil {
		return err
	}
	if !w.att.add(a) {
		return nil
	}
	if e, ok := attestedEnvelope(a); ok {
		w.notify(e)
	}
	data := trust.EncodeAttestation(a)
	for _, p := range w.activePeers() {
		if p != from {
			w.sendAttest(p, data)
		}
	}
	return nil
}

// sendAttestations sends p the latest attestation of each (document, signer).
func (w *Wiring) sendAttestations(p transport.PeerID) {
	for _, a := range w.att.all() {
		w.sendAttest(p, trust.EncodeAttestation(a))
	}
}

func (w *Wiring) sendAttest(p transport.PeerID, data []byte) {
	if err := w.attestCh.Send(w.ctx, p, data); err != nil && w.ctx.Err() == nil {
		w.log.Debug("sending attestation", "peer", p, "err", err)
	}
}

// maxHeld bounds the attestations kept for one connected peer that is not linked yet: a
// stranger may connect and send, and must not crowd out the host of a guest.
const maxHeld = 4 * maxPending

// hold keeps a, replayed by a connected peer that is not linked yet, for [Wiring.releaseHeld].
// A host replays its attestations as soon as it admits a guest, which still has to move to the
// host's project (and learn who the members are) before it listens to the host: what the guest
// dropped then would not be sent again, and it would join to an empty document. Nothing is
// trusted before release: the attestation is verified against the list as it is then.
func (w *Wiring) hold(p transport.PeerID, a trust.Attestation) {
	byKey := w.held[p]
	if byKey == nil {
		byKey = make(map[attestKey]trust.Attestation)
		w.held[p] = byKey
	}
	k := attestKey{a.Doc, string(a.Signer)}
	if _, replaced := byKey[k]; replaced || len(byKey) < maxHeld {
		byKey[k] = a
	}
}

// releaseHeld offers the attestations kept for p, now linked, as if they had just arrived.
func (w *Wiring) releaseHeld(p transport.PeerID) {
	held := w.held[p]
	delete(w.held, p)
	for _, a := range held {
		if err := w.offerAttest(a, p); err != nil {
			w.log.Debug("held attestation", "peer", p, "err", err)
		}
	}
}

// AttestWant asks peer, the member that delivered a message the webview holds as uncovered, for the attestations it
// keeps for doc (ATTEST_WANT, spec §6.2 « Réconciliation »). The cadence belongs to the webview, which owns the
// coverage: it asks at the hold, then every 15 s. At most [protocol.AttestWantSentPerPeriod] go to one peer per 15 s;
// a want past the cap is not sent and returns [ErrWantDeferred]. A peer that does not know the channel ignores the
// want (spec §1.4.2).
func (w *Wiring) AttestWant(peer transport.PeerID, doc string) error {
	var err error
	if derr := w.do(func() { err = w.attestWant(peer, doc) }); derr != nil {
		return derr
	}
	return err
}

func (w *Wiring) attestWant(p transport.PeerID, doc string) error {
	if !w.isActive(p) {
		return transport.ErrUnknownPeer
	}
	if w.wantCh == nil {
		return errors.ErrUnsupported // an old peer (tests)
	}
	body, err := attestwant.EncodeBody(doc)
	if err != nil {
		return err
	}
	if !w.wantMeters(p).sent.Allow(time.Now()) {
		return ErrWantDeferred
	}
	if err := w.wantCh.Send(w.ctx, p, body); err != nil {
		return err
	}
	w.log.Debug("attestation wanted", "peer", p)
	return nil
}

// wantMeters holds the two caps of one peer's wants: the ones sent to it and the ones it asks us to serve.
type wantMeters struct{ sent, served *attestwant.Meter }

// wantMeters returns the meters kept for p, made when there are none. Only the peers that are active members have
// some, so the map is bounded by the member list.
func (w *Wiring) wantMeters(p transport.PeerID) *wantMeters {
	m := w.wants[p]
	if m == nil {
		m = &wantMeters{sent: attestwant.NewSentMeter(), served: attestwant.NewServedMeter()}
		w.wants[p] = m
	}
	return m
}

// onAttestWant handles a frame of the want channel: a member asks for the attestations kept for a document. It
// answers on the attest channel with every attestation kept for that document and no other, unless the peer is past
// its serving cap ([protocol.AttestWantServedPerPeriod] per 15 s, twice what an honest peer sends), in which case the
// want is ignored. Every frame of an active peer pays for a token, a malformed one included.
func (w *Wiring) onAttestWant(ev transport.Event) {
	if ev.Kind != transport.Message || !w.isActive(ev.Peer) {
		return
	}
	if !w.wantMeters(ev.Peer).served.Allow(time.Now()) {
		return
	}
	doc, err := attestwant.DecodeBody(ev.Payload)
	if err != nil {
		w.log.Debug("attestation want", "peer", ev.Peer, "err", err)
		return
	}
	for _, a := range w.att.forDoc(doc) {
		w.sendAttest(ev.Peer, trust.EncodeAttestation(a))
	}
}
