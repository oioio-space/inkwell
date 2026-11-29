# Adversarial review request — block BLOB1 (inkwell, Go, peer-to-peer blob server)

You are an adversarial reviewer from another model family. Review ONLY the hand-off design below for
(1) denial-of-service: can a malicious or slow peer make the server hold more reads, buffers, goroutines or
memory than the slots allow, starve other peers, or pin a slot forever; (2) correctness: lost or duplicated
answers, counters that drift (serving, busy, load.slots, load.sending, len(next)), map entries leaked or deleted
while still in use, races (everything shared is under v.mu), behaviour on context cancel and peer disconnect;
(3) spec conformance with §8.1 and §10.6 quoted below. Rate each finding Majeur / Mineur / Note, give the exact
line and a concrete interleaving or input that triggers it. Say plainly when you find nothing major. Do not
review style.

Context: messages from a peer arrive on one Run loop (Recv then handle, synchronously); each served Want runs in its
own goroutine; v.send blocks until the transport accepted the bytes (a slow reader makes it block). maxServingPerPeer
= 2, MaxServing default 8, maxBusyReplies = 32 (pre-existing). The Fetch client side is unchanged.

## Spec excerpts (docs/protocol/spec.md, French)
```
  une réponse s'apparie par (pair, hash) ; un SLICE **DOIT** reprendre l'`offset` demandé et la
  `length` demandée, **sauf** pour la plage qui contient la fin du blob, où `length` = taille −
  `offset` (`#slice-final-group`). Un SLICE, MISSING ou BUSY sans demande en cours pour (pair, hash) est
  **non sollicité** : jeté sans vérifier Bao ; c'est une faute seulement si aucune demande de
  ce hash n'a été annulée (délai, génération, abandon) depuis 60 s (`#slice-unsolicited`).
  Demander plus de 2 à la fois est une violation.
- **Délais au progrès.** Une demande échoue si **aucun octet** de réponse n'est arrivé en
  30 s ; une réponse qui progresse n'échoue jamais. La taille des demandes s'adapte au débit
  mesuré du pair : de 64 Kio au départ, doublée quand une réponse arrive en moins de 2 s,
  divisée par deux au-delà de 8 s, entre 16 Kio et 1 Mio.
- **BUSY** : le serveur est à sa capacité pour ce pair ; le demandeur attend `retry_ms` et
  redemande. Cinq BUSY de suite sur la même plage comptent pour un échec ; un serveur envoie
  au plus 32 BUSY par pair et par minute, au-delà il se tait (et le délai au progrès joue).

message qu'ils couvrent.

### 10.6 Plafonds partagés : parts réservées

> **Règle.** Un plafond `C` partagé par des **principaux** (pairs actifs, ou signataires
> debout) garantit à chacun une part `r = ⌊C / n⌋`, où `n` est le nombre courant de principaux
> éligibles. Un principal **sous sa part** est toujours admis : si `C` est atteint, on reprend
> à un principal **au-dessus** de sa part (le plus en excès, son élément le plus ancien),
> jamais à un principal sous sa part. Un principal au-dessus de sa part n'est admis que sur la
> place libre. Ce qu'on reprend suit la sémantique de sa classe : un élément d'état est oublié
> (il reviendra par l'anti-entropie ou la réconciliation) ; un élément de la classe dépôt est
> libéré avec la règle L.

**Parts fixes pour la mémoire réservée d'avance.** Quand une réservation n'est pas reprenable
(objet LARGE en cours de lecture), la part est **fixe** : `r = C / N_max`, avec `N_max` le
nombre maximal de principaux (64 pairs actifs, §16.1). La somme des réservations ne dépasse donc
jamais `C`, et tout nouvel objet ≤ `r` est admis aussitôt, même quand des pairs arrivent : il
n'y a rien à renégocier. Les parts dynamiques `⌊C / n⌋` restent pour ce qui est reprenable
(attestations, objets en attente).

Ainsi aucun principal, ni aucune coalition de `k` principaux, ne peut priver un principal
honnête de sa part ; un principal qui retient de la capacité (lecture au compte-gouttes) ne
retient que la sienne, plus du libre qu'on lui reprend dès qu'un autre en a besoin.

| Plafond `C` (§16) | Principaux | Reprise |
|---|---|---|
| attestations gardées : 65 536 clés, 64 Mio | signataires debout (écrivains) | oubli de sa plus ancienne (réconciliation §6.2) |
| objets LARGE réservés par le receveur : 256 Mio | **part fixe** `r = 256 Mio / 64 = 4 Mio` (64 = nombre maximal de pairs actifs) | jamais : un objet ≤ `r` est toujours admis ; plus grand, il est refusé et repris par pages ≤ `r`, ou tiré par le vrac s'il est indivisible (§7.2) |
| objets en attente de parents (SET) : 256 | pairs qui les ont livrés | oubli (tour suivant) |
| messages en attente de couverture ou d'auteur | pairs qui les ont livrés | refus, règle H |
| demandes de vrac servies : 2 par pair, `max(8, 2 × n)` au total | pairs actifs | BUSY |

Une borne qui est déjà **par principal sans total commun** (files d'un pair, budgets
```

## gates/BLOB1/ROOTCAUSE.md
# BLOB1 — root cause of `TestServingSlotsAreReleased/one_slot` (main CI run 46286763233)

## Symptom

`internal/blob/service_limits_test.go:110`: "request 5 answered with blob.Busy, want a Slice: a slot was not
released", under `MaxServing: 1`, with a client that sends one request at a time.

## Cause

`Service.handle` (internal/blob/service.go) took a serving slot for a `Want` and released it in the serving
goroutine **after** `v.serve` returned, and `serve` sends the reply inside. The reply is visible to the peer
before `Send` returns. So the peer can read the `Slice`, send its next `Want`, and have the `Run` loop handle
that `Want` before the goroutine decrements `serving` and `servingBy[peer]`. The second request then finds the
slot still held and gets `Busy`. Nothing orders "slot released" before "peer sees the reply". This is a real
ordering bug, not a test artefact: a real network allows the same order at any time (`Send` returns after
the bytes are handed over).

The same bug hits the default configuration. A client that keeps two requests outstanding is told `Busy` by
the per-peer limit (`maxServingPerPeer = 2`), and two outstanding requests is exactly what the spec allows
it.

## Proof (deterministic)

The new `TestServingSlotsAreReleased` runs the server on a `tailHeld` lane. The bytes of a `Slice` reach the
client at once, but `Send` returns only after the server's `Run` loop has handled the request the client
sends next (it detects this when `Recv` is called again). This forces the interleaving every time, with no
dependence on timing.

On the unfixed code, `go test -count=20 -run TestServingSlotsAreReleased -v` (through `scripts/heavy.sh`) gave:

- `one slot, one request at a time`: **20/20 FAIL**, "reply 1 is a blob.Busy, want a Slice";
- `default slots, two requests at a time`: **20/20 FAIL**, the per-peer limit;
- `default slots, one request at a time`: 20/20 PASS, as predicted (the second slot of the peer hides it).

## What the spec says

`docs/protocol/spec.md` §8.1, « Appariement »: a requester has at most one request in progress per (peer,
hash) and at most 2 per peer. A request is in progress until its answer arrives. §10.6 (table « demandes de
vrac servies : 2 par pair, `max(8, 2 × n)` au total ») and §8.1 « BUSY » (« le serveur est à sa capacité pour
ce pair ») set the server's per-peer capacity equal to what a requester may have outstanding. A request that
the peer has already been answered is therefore not part of the server's capacity for that peer. Saying
`Busy` to a conforming requester because of an answered request breaks that equality. So "a client within
the spec's outstanding limit is not told Busy for its own answered requests" is a spec rule, not the test's
overclaim. (`MaxServing: 1` is below the spec's total of `max(8, 2n)`. It is a test knob that isolates the
rule.)

## Why not release the slot before sending

Releasing before `Send` would let a peer pipeline requests while slow-reading. Each request would take a
slot, read up to 1 MiB, release the slot, then block in `Send` holding the buffer. The number of buffered
reads would become unbounded, which breaks the DoS bound that the slot exists for (§10.6). Retrying after
`Busy` (`Fetch` waits out `Retry`) only hides the bug: each spurious `Busy` costs the requester one second
and counts towards "5 BUSY in a row = failure".

## Fix: hand the slot over

A slot still lasts until its reply has been sent, so the bound on reads and buffers does not change. In
addition, each peer's `load` counts the slots whose reply is **being sent** (`sending`). A `Want` that finds
no free slot, while one of the peer's own slots is sending, waits as that slot's successor (`next`, at most
one per sending slot: `len(next) ≤ sending`). When the send returns, the goroutine serves the successor on
the same slot instead of releasing it (`serveSlot`). Otherwise it is `Busy` as before.

This removes the cause because the order "peer sees reply → peer asks again" can only occur while the
reply's slot is in `sending`. That is exactly when the new request is accepted as a successor rather than
counted against capacity. The bounds stay the same: reads in progress ≤ slots (unchanged), waiting requests
≤ 2 per peer (a `Want` value each, no buffer), then `Busy`, then silence (32 `Busy` per peer). A successor
attaches only to a slot of the **same** peer, so another peer's traffic never takes it (§10.6 fairness).

## Tests

- `TestServingSlotsAreReleased` (3 cases, forced interleaving): red 20/20 before the fix, green 50/50 after.
- `TestHandOffIsBounded`: while 2 replies are being sent, a peer asking 5 more gets 2 waiting and 3 `Busy`.
  After the sends return, the 2 that waited are served. Both manual mutants are killed: `len(next) <=
  sending` (one extra waiter) and the hand-off disabled (`case false`).
- `TestServerLimitsConcurrentRequests` is unchanged and green. Its held requests are in the read phase, so
  they are not handed off.

## Diff (git diff main -- internal/blob)
```diff
diff --git a/internal/blob/service.go b/internal/blob/service.go
index 5a44562..9866d8d 100644
--- a/internal/blob/service.go
+++ b/internal/blob/service.go
@@ -66,7 +66,8 @@ type ServiceOptions struct {
 	// Timeout bounds the wait for the answer to one request; zero means 30 s.
 	Timeout time.Duration
 	// MaxServing is how many requests are served at once; the others are
-	// answered Busy. Zero means 8.
+	// answered Busy, except one that follows a reply being sent to the same
+	// peer, which waits for its slot. Zero means 8.
 	MaxServing int
 }
 
@@ -94,8 +95,22 @@ type Service struct {
 	changed chan struct{}
 	serving int
 	busy    int
-	// servingBy counts the requests being served for each peer.
-	servingBy map[transport.PeerID]int
+	// servingBy is the serving load of each peer that has one.
+	servingBy map[transport.PeerID]*load
+}
+
+// load is what a server does for one peer: the slots it holds and the
+// requests that follow one of their replies.
+//
+// A slot is held until its reply is sent, so that a slow peer cannot make
+// reads pile up. But the peer has the reply, and may ask again, before the
+// send returns: from its side the request is over (§8.1 « Appariement »).
+// Such a request is not Busy: it takes over the slot whose reply is being
+// sent, at most one per such slot, and is served as soon as the send returns.
+type load struct {
+	slots   int    // slots held, ≤ maxServingPerPeer
+	sending int    // slots whose reply is being sent
+	next    []Want // requests waiting for a slot that is sending; len ≤ sending
 }
 
 // reqKey identifies the one request a peer may have outstanding for a blob.
@@ -139,7 +154,7 @@ func NewService(t transport.Transport, store *Store, o ServiceOptions) (*Service
 		faults:    make(map[transport.PeerID]int),
 		banned:    make(map[transport.PeerID]time.Time),
 		strikes:   make(map[transport.PeerID]int),
-		servingBy: make(map[transport.PeerID]int),
+		servingBy: make(map[transport.PeerID]*load),
 		changed:   make(chan struct{}),
 	}
 	if v.log == nil {
@@ -223,11 +238,20 @@ func (v *Service) handle(ctx context.Context, wg *sync.WaitGroup, peer transport
 			return
 		}
 		v.mu.Lock()
+		l := v.servingBy[peer]
 		var reply Message
 		switch {
-		case v.serving < v.opt.MaxServing && v.servingBy[peer] < maxServingPerPeer:
+		case v.serving < v.opt.MaxServing && (l == nil || l.slots < maxServingPerPeer):
+			if l == nil {
+				l = new(load)
+				v.servingBy[peer] = l
+			}
 			v.serving++
-			v.servingBy[peer]++
+			l.slots++
+		case l != nil && len(l.next) < l.sending:
+			l.next = append(l.next, m)
+			v.mu.Unlock()
+			return // served by the slot whose reply is being sent
 		case v.busy < maxBusyReplies:
 			v.busy++
 			reply = Busy{Hash: m.Hash, Retry: time.Second}
@@ -245,15 +269,7 @@ func (v *Service) handle(ctx context.Context, wg *sync.WaitGroup, peer transport
 			})
 			return
 		}
-		wg.Go(func() {
-			v.serve(ctx, peer, m)
-			v.mu.Lock()
-			if v.servingBy[peer]--; v.servingBy[peer] <= 0 {
-				delete(v.servingBy, peer)
-			}
-			v.serving--
-			v.mu.Unlock()
-		})
+		wg.Go(func() { v.serveSlot(ctx, peer, l, m) })
 	case Slice:
 		v.deliver(peer, m.Hash, m)
 	case Missing:
@@ -278,22 +294,45 @@ func (v *Service) deliver(peer transport.PeerID, h Hash, m Message) {
 	}
 }
 
-// serve answers one request of a peer that is allowed.
-func (v *Service) serve(ctx context.Context, peer transport.PeerID, w Want) {
-	if !v.opt.Referenced(w.Hash) {
-		v.send(ctx, peer, Missing{Hash: w.Hash})
+// serveSlot answers w with a slot of l, then each request that took the
+// slot over while its reply was being sent, and gives the slot back.
+func (v *Service) serveSlot(ctx context.Context, peer transport.PeerID, l *load, w Want) {
+	for {
+		reply := v.answer(w)
+		v.mu.Lock()
+		l.sending++
+		v.mu.Unlock()
+		v.send(ctx, peer, reply)
+		v.mu.Lock()
+		l.sending--
+		if len(l.next) > 0 {
+			w, l.next = l.next[0], l.next[1:]
+			v.mu.Unlock()
+			continue
+		}
+		v.serving--
+		if l.slots--; l.slots == 0 {
+			delete(v.servingBy, peer)
+		}
+		v.mu.Unlock()
 		return
 	}
+}
+
+// answer is the reply to one request of a peer that is allowed.
+func (v *Service) answer(w Want) Message {
+	if !v.opt.Referenced(w.Hash) {
+		return Missing{Hash: w.Hash}
+	}
 	s, err := v.store.ReadSlice(w.Hash, w.Offset, w.Length)
 	switch {
 	case err == nil:
-		v.send(ctx, peer, s)
+		return s
 	case errors.Is(err, ErrNotFound), errors.Is(err, ErrCorrupt):
-		v.send(ctx, peer, Missing{Hash: w.Hash})
 	default:
 		v.log.Warn("blob: serving a slice", "hash", w.Hash.Short(), "err", err)
-		v.send(ctx, peer, Missing{Hash: w.Hash})
 	}
+	return Missing{Hash: w.Hash}
 }
 
 // send encodes and sends m, logging a failure.
diff --git a/internal/blob/service_limits_test.go b/internal/blob/service_limits_test.go
index 6f8be00..f2c56a7 100644
--- a/internal/blob/service_limits_test.go
+++ b/internal/blob/service_limits_test.go
@@ -3,6 +3,7 @@ package blob_test
 import (
 	"context"
 	"errors"
+	"sync"
 	"sync/atomic"
 	"testing"
 	"testing/synctest"
@@ -67,50 +68,254 @@ func TestBusyWaitIsCapped(t *testing.T) {
 	})
 }
 
-// TestServingSlotsAreReleased: the slots a server counts requests in are
-// given back, so a client that asks one request after the other is never told
-// Busy, however many it asks, even with a single slot.
+// tailHeld is the lane of a server that is slow to return from sending a
+// slice: the bytes reach the client at once, but Send returns only once the
+// server has handled the request the client asks next. It forces the
+// interleaving a real network allows at any time: the client sees the reply
+// and asks again before the goroutine that sent the reply goes on.
+type tailHeld struct {
+	transport.Transport
+	window, total int // the reply to request k waits for request k+window
+
+	mu       sync.Mutex
+	returned int // index of the last request Recv returned, -1 for none
+	handled  int // index of the last request handled: Recv was called again
+	changed  chan struct{}
+}
+
+func newTailHeld(lane transport.Transport, window, total int) *tailHeld {
+	return &tailHeld{Transport: lane, window: window, total: total, returned: -1, handled: -1, changed: make(chan struct{})}
+}
+
+func (h *tailHeld) Recv(ctx context.Context) (transport.Event, error) {
+	h.mu.Lock()
+	h.handled = h.returned // the service handles one event before it asks the next
+	close(h.changed)
+	h.changed = make(chan struct{})
+	h.mu.Unlock()
+	ev, err := h.Transport.Recv(ctx)
+	if err == nil && ev.Kind == transport.Message {
+		if m, derr := blob.Decode(ev.Payload); derr == nil {
+			if w, ok := m.(blob.Want); ok {
+				h.mu.Lock()
+				h.returned = int(w.Offset / blob.GroupSize)
+				h.mu.Unlock()
+			}
+		}
+	}
+	return ev, err
+}
+
+func (h *tailHeld) Send(ctx context.Context, to transport.PeerID, b []byte) error {
+	err := h.Transport.Send(ctx, to, b)
+	m, derr := blob.Decode(b)
+	s, ok := m.(blob.Slice)
+	if err != nil || derr != nil || !ok {
+		return err
+	}
+	next := int(s.Offset/blob.GroupSize) + h.window
+	if next >= h.total {
+		return err // the client asks nothing more
+	}
+	for {
+		h.mu.Lock()
+		done, ch := h.handled >= next, h.changed
+		h.mu.Unlock()
+		if done {
+			return err
+		}
+		select {
+		case <-ch:
+		case <-ctx.Done():
+			return err
+		}
+	}
+}
+
+// TestServingSlotsAreReleased: a client that keeps at most the requests the
+// spec lets it have outstanding (§8.1 « Appariement » : 2 per peer) is never
+// told Busy, however many it asks, even with a single slot, and even when it
+// asks again before the goroutine that sent it a reply has gone on (the lane
+// [tailHeld] forces that order).
 func TestServingSlotsAreReleased(t *testing.T) {
-	for name, opt := range map[string]blob.ServiceOptions{
-		"one slot":     {MaxServing: 1},
-		"default slot": {},
+	const total = 12
+	for _, tc := range []struct {
+		name   string
+		opt    blob.ServiceOptions
+		window int
+	}{
+		{"one slot, one request at a time", blob.ServiceOptions{MaxServing: 1}, 1},
+		{"default slots, one request at a time", blob.ServiceOptions{}, 1},
+		{"default slots, two requests at a time", blob.ServiceOptions{}, 2},
 	} {
-		t.Run(name, func(t *testing.T) {
+		t.Run(tc.name, func(t *testing.T) {
 			synctest.Test(t, func(t *testing.T) {
 				n := newNet(t)
-				a := n.join("a", blob.Options{}, opt)
-				data := testData(blob.GroupSize*4, 122)
-				h := a.put(t, data)
+				a := &peer{id: "a", refs: map[blob.Hash]bool{}, denied: map[transport.PeerID]bool{}, log: new(logRecorder)}
+				a.lane = n.net.JoinBulk(a.id)
+				a.store, a.dir = openStore(t, "", blob.Options{})
+				a.start(t, a.store, newTailHeld(a.lane, tc.window, total), tc.opt)
+				h := a.put(t, testData(blob.GroupSize*total, 122))
 				client := n.net.JoinBulk("client")
 				n.link("a", "client")
-				for i := range 12 {
-					b, _ := blob.Encode(blob.Want{Hash: h, Offset: 0, Length: blob.MaxSlice})
+				ask := func(k int) {
+					b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
 					if err := client.Send(t.Context(), "a", b); err != nil {
 						t.Fatal(err)
 					}
-					ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
-					var reply blob.Message
-					for {
-						ev, err := client.Recv(ctx)
-						if err != nil {
-							cancel()
-							t.Fatalf("request %d: no answer: %v", i, err)
-						}
-						if ev.Kind == transport.Message {
-							reply, err = blob.Decode(ev.Payload)
-							if err != nil {
-								cancel()
-								t.Fatal(err)
-							}
-							break
-						}
+				}
+				for k := range tc.window {
+					ask(k)
+				}
+				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
+				defer cancel()
+				for got := 0; got < total; {
+					ev, err := client.Recv(ctx)
+					if err != nil {
+						t.Fatalf("after %d replies: no answer: %v", got, err)
+					}
+					if ev.Kind != transport.Message {
+						continue
+					}
+					reply, err := blob.Decode(ev.Payload)
+					if err != nil {
+						t.Fatal(err)
 					}
-					cancel()
 					if _, ok := reply.(blob.Slice); !ok {
-						t.Fatalf("request %d answered with %T, want a Slice: a slot was not released", i, reply)
+						t.Fatalf("reply %d is a %T, want a Slice: the server counted a request it had already answered", got, reply)
+					}
+					got++
+					if k := got + tc.window - 1; k < total {
+						ask(k)
 					}
 				}
 			})
 		})
 	}
 }
+
+// sendsHeld is the lane of a server whose sends of a slice return only once
+// release is closed; the bytes reach the client at once.
+type sendsHeld struct {
+	transport.Transport
+	release chan struct{}
+}
+
+func (h sendsHeld) Send(ctx context.Context, to transport.PeerID, b []byte) error {
+	err := h.Transport.Send(ctx, to, b)
+	if m, derr := blob.Decode(b); derr == nil {
+		if _, ok := m.(blob.Slice); ok {
+			select {
+			case <-h.release:
+			case <-ctx.Done():
+			}
+		}
+	}
+	return err
+}
+
+// TestHandOffIsBounded: the requests that follow a reply still being sent
+// wait for its slot, at most one per such slot; the peer that asks more is
+// answered Busy, so reads stay bounded by the slots (§10.6: 2 per peer).
+func TestHandOffIsBounded(t *testing.T) {
+	synctest.Test(t, func(t *testing.T) {
+		n := newNet(t)
+		a := &peer{id: "a", refs: map[blob.Hash]bool{}, denied: map[transport.PeerID]bool{}, log: new(logRecorder)}
+		a.lane = n.net.JoinBulk(a.id)
+		a.store, a.dir = openStore(t, "", blob.Options{})
+		release := make(chan struct{})
+		a.start(t, a.store, sendsHeld{a.lane, release}, blob.ServiceOptions{})
+		const asked = 7
+		h := a.put(t, testData(blob.GroupSize*asked, 123))
+		client := n.net.JoinBulk("client")
+		n.link("a", "client")
+		ask := func(k int) {
+			b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
+			if err := client.Send(t.Context(), "a", b); err != nil {
+				t.Fatal(err)
+			}
+		}
+		count := func() (slices, busy int) {
+			for _, m := range answers(t, client) {
+				switch m.(type) {
+				case blob.Slice:
+					slices++
+				case blob.Busy:
+					busy++
+				default:
+					t.Fatalf("unexpected %T", m)
+				}
+			}
+			return slices, busy
+		}
+		ask(0)
+		ask(1)
+		synctest.Wait() // both slots hold a reply being sent
+		for k := 2; k < asked; k++ {
+			ask(k)
+		}
+		synctest.Wait()
+		if s, b := count(); s != 2 || b != asked-4 {
+			t.Fatalf("while two replies are being sent: %d slices and %d Busy, want 2 and %d (two requests wait, one per slot)", s, b, asked-4)
+		}
+		close(release)
+		synctest.Wait()
+		if s, b := count(); s != 2 || b != 0 {
+			t.Errorf("once the sends returned: %d slices and %d Busy, want the 2 that waited", s, b)
+		}
+	})
+}
+
+// TestSlotAccountingSurvivesReleases: once a slot of a peer is given back while
+// its other slot still reads, the peer still holds that one (its limit of 2 is
+// not reset), and a request that finds both slots reading, none sending, is
+// Busy: it is not handed over to a slot that is not sending (§10.6).
+func TestSlotAccountingSurvivesReleases(t *testing.T) {
+	synctest.Test(t, func(t *testing.T) {
+		n := newNet(t)
+		a := n.join("a", blob.Options{}, blob.ServiceOptions{})
+		ha := a.put(t, testData(blob.GroupSize*2, 124))
+		hb := a.put(t, testData(blob.GroupSize, 125))
+		release := make(chan struct{})
+		free := sync.OnceFunc(func() { close(release) })
+		defer free() // a failure must not leave the reads held
+		a.mu.Lock()
+		a.gate = func(h blob.Hash) {
+			if h == ha {
+				<-release
+			}
+		}
+		a.mu.Unlock()
+		client := n.net.JoinBulk("client")
+		n.link("a", "client")
+		ask := func(h blob.Hash, k int) []blob.Message {
+			b, _ := blob.Encode(blob.Want{Hash: h, Offset: uint64(k) * blob.GroupSize, Length: blob.GroupSize})
+			if err := client.Send(t.Context(), "a", b); err != nil {
+				t.Fatal(err)
+			}
+			synctest.Wait()
+			return answers(t, client)
+		}
+		if got := ask(ha, 0); len(got) != 0 {
+			t.Fatalf("a request held while reading was answered: %v", got)
+		}
+		if got := ask(hb, 0); len(got) != 1 {
+			t.Fatalf("the second slot answered %d replies, want 1", len(got))
+		}
+		if got := ask(ha, 1); len(got) != 0 {
+			t.Fatalf("a request held while reading was answered: %v", got)
+		}
+		got := ask(hb, 0)
+		if len(got) != 1 {
+			t.Fatalf("with both slots reading, a third request got %d replies, want one Busy: it was counted in a fresh load or handed to a slot that is not sending", len(got))
+		}
+		if _, ok := got[0].(blob.Busy); !ok {
+			t.Fatalf("with both slots reading, a third request got a %T, want Busy (the per-peer limit of 2)", got[0])
+		}
+		free()
+		synctest.Wait()
+		if got := answers(t, client); len(got) != 2 {
+			t.Errorf("after the reads were released: %d replies, want the 2 held slices", len(got))
+		}
+	})
+}
```

## internal/blob/service.go after the change, lines 85-115 and 215-345
```go
	mu      sync.Mutex
	up      map[transport.PeerID]struct{}
	waiting map[reqKey]*waiter
	calls   map[Hash]*call
	faults  map[transport.PeerID]int
	banned  map[transport.PeerID]time.Time
	// strikes counts the requests a peer left unanswered since it last
	// answered, so that a silent peer is asked after the others.
	strikes map[transport.PeerID]int
	// changed is closed and replaced when the set of peers changes.
	changed chan struct{}
	serving int
	busy    int
	// servingBy is the serving load of each peer that has one.
	servingBy map[transport.PeerID]*load
}

// load is what a server does for one peer: the slots it holds and the
// requests that follow one of their replies.
//
// A slot is held until its reply is sent, so that a slow peer cannot make
// reads pile up. But the peer has the reply, and may ask again, before the
// send returns: from its side the request is over (§8.1 « Appariement »).
// Such a request is not Busy: it takes over the slot whose reply is being
// sent, at most one per such slot, and is served as soon as the send returns.
type load struct {
	slots   int    // slots held, ≤ maxServingPerPeer
	sending int    // slots whose reply is being sent
	next    []Want // requests waiting for a slot that is sending; len ≤ sending
}

// ...
	delete(v.up, peer)
	for k, w := range v.waiting {
		if k.peer == peer {
			select {
			case w.ch <- result{err: errPeerGone}:
			default:
			}
		}
	}
	v.changedLocked()
}

// handle processes one message of peer.
func (v *Service) handle(ctx context.Context, wg *sync.WaitGroup, peer transport.PeerID, payload []byte) {
	m, err := Decode(payload)
	if err != nil {
		v.misbehaved(peer, Hash{}, err.Error())
		return
	}
	switch m := m.(type) {
	case Want:
		if !v.opt.Allowed(peer) {
			v.log.Debug("blob: request from a peer that is not allowed", "peer", peer)
			return
		}
		v.mu.Lock()
		l := v.servingBy[peer]
		var reply Message
		switch {
		case v.serving < v.opt.MaxServing && (l == nil || l.slots < maxServingPerPeer):
			if l == nil {
				l = new(load)
				v.servingBy[peer] = l
			}
			v.serving++
			l.slots++
		case l != nil && len(l.next) < l.sending:
			l.next = append(l.next, m)
			v.mu.Unlock()
			return // served by the slot whose reply is being sent
		case v.busy < maxBusyReplies:
			v.busy++
			reply = Busy{Hash: m.Hash, Retry: time.Second}
		default:
			v.mu.Unlock()
			return // asked far more than we serve: say nothing
		}
		v.mu.Unlock()
		if reply != nil {
			wg.Go(func() {
				v.send(ctx, peer, reply)
				v.mu.Lock()
				v.busy--
				v.mu.Unlock()
			})
			return
		}
		wg.Go(func() { v.serveSlot(ctx, peer, l, m) })
	case Slice:
		v.deliver(peer, m.Hash, m)
	case Missing:
		v.deliver(peer, m.Hash, m)
	case Busy:
		v.deliver(peer, m.Hash, m)
	}
}

// deliver gives the answer m about h to the request waiting for it.
func (v *Service) deliver(peer transport.PeerID, h Hash, m Message) {
	v.mu.Lock()
	w := v.waiting[reqKey{peer, h}]
	v.mu.Unlock()
	if w == nil {
		v.log.Debug("blob: unsolicited answer", "peer", peer, "hash", h.Short())
		return
	}
	select {
	case w.ch <- result{msg: m}:
	default: // an answer was delivered already
	}
}

// serveSlot answers w with a slot of l, then each request that took the
// slot over while its reply was being sent, and gives the slot back.
func (v *Service) serveSlot(ctx context.Context, peer transport.PeerID, l *load, w Want) {
	for {
		reply := v.answer(w)
		v.mu.Lock()
		l.sending++
		v.mu.Unlock()
		v.send(ctx, peer, reply)
		v.mu.Lock()
		l.sending--
		if len(l.next) > 0 {
			w, l.next = l.next[0], l.next[1:]
			v.mu.Unlock()
			continue
		}
		v.serving--
		if l.slots--; l.slots == 0 {
			delete(v.servingBy, peer)
		}
		v.mu.Unlock()
		return
	}
}

// answer is the reply to one request of a peer that is allowed.
func (v *Service) answer(w Want) Message {
	if !v.opt.Referenced(w.Hash) {
		return Missing{Hash: w.Hash}
	}
	s, err := v.store.ReadSlice(w.Hash, w.Offset, w.Length)
	switch {
	case err == nil:
		return s
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrCorrupt):
	default:
		v.log.Warn("blob: serving a slice", "hash", w.Hash.Short(), "err", err)
	}
	return Missing{Hash: w.Hash}
}

// send encodes and sends m, logging a failure.
func (v *Service) send(ctx context.Context, peer transport.PeerID, m Message) {
	b, err := Encode(m)
	if err == nil {
		err = v.t.Send(ctx, peer, b)
	}
	if err != nil && ctx.Err() == nil {
		v.log.Debug("blob: sending", "peer", peer, "err", err)
```
