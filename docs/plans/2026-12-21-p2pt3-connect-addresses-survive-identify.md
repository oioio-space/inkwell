# P2PT3: a dial of the node keeps the addresses its caller gave while identify sweeps

Block P2PT3 (standard tier), `PROGRESS.md`. A regression on `main` since P2PT2 (6fecd24f): `TestResumedLinkKeepsHybrid`
(`internal/transport/p2p/pqlink_test.go`) fails intermittently with `pqlink_test.go:377: Connect 2: ... failed to dial:
failed to dial <peer>: no addresses`. The person-facing effect is that reconnecting to someone right after a link
closes can fail. Gate: `gates/P2PT3.toml`.

## 1. Cause, proven

Module `github.com/libp2p/go-libp2p v0.52.0`, replaced by `github.com/oioio-space/go-libp2p
v0.51.1-0.20261124064146-306109ec5fa0` (LP1 fork). Line numbers are the fork's. Upstream `master` has the same three
pieces of code (checked 2026-12-21 with `scripts/ghx.sh api repos/libp2p/go-libp2p/contents/<path>`).

- `p2p/host/basic/basic_host.go:545-559`, `BasicHost.Connect`: it writes the caller's addresses into the shared
  peerstore with `TempAddrTTL` (547), without identify's `addrMu`, then asks the swarm to dial the peer by id (558).
- `p2p/net/swarm/swarm_dial.go:293-297`, `addrsForDial`: the dial worker reads the addresses it dials from the
  peerstore only (`s.peers.Addrs(p)`, 294), once per dial request (`dial_worker.go:180`), and fails with
  `ErrNoAddresses` when there are none. No context option carries addresses (`core/network/context.go` offers
  force-direct, simultaneous-connect, no-dial, dial timeout and limited-connection options only).
- `p2p/protocol/identify/id.go:1039-1072`, `netNotifiee.Disconnected`, run from a goroutine after `ClosePeer` returned
  (`swarm_conn.go` `doClose`, P2PT2 § 1): once no connection is left, under `addrMu` it reads the peer's addresses
  (1059), re-times its `ConnectedAddrTTL` addresses to `TempAddrTTL` (1070), re-adds the addresses it read with
  `RecentlyConnectedAddrTTL` (1071), then deletes **every** `TempAddrTTL` address of the peer (1072,
  `UpdateAddrs(p, TempAddrTTL, 0)`).
- `p2p/host/peerstore/pstoremem/addr_book.go`: one entry per address; `AddAddrs` only raises a TTL (502-505), never
  lowers it; `UpdateAddrs` matches on the exact TTL (586).

So the host's write of the caller's addresses (`TempAddrTTL`) and identify's sweep of the previous connection share
one entry and one TTL class. Before P2PT2, the re-add at 1071 lifted every address identify had read out of the
`TempAddrTTL` class (`RecentlyConnectedAddrTTL` is larger), so an address the peer had announced survived the sweep
wherever the host's write fell. P2PT2's guard drops that re-add for a peer the node does not want (rule P2PT2-3; a peer
reached only by `Node.Connect` is one), so the sweep now deletes the address, the caller's write included, whenever
that write comes before the sweep and the swarm's read after it.

The integrator's hypothesis is confirmed, with one correction. « The window existed before P2PT2 but was narrower »
holds for the cause, not for this test: before P2PT2 the window was closed for an address identify had recorded (the
re-add covers it, and `AddAddrs` never lowers a TTL), and open only for an address identify did not hold. That was a
new address of the peer, an address past `recentlyConnectedPeerMaxAddrs` (20), or the node's own dial loop
(`dial.go` `Node.dial`), which clears the peer's addresses before it connects: the node's `ClearAddrs`, identify's
read (1059, now empty), the host's write, identify's re-time (1070), its re-add of nothing (1071), then its sweep
(1072). That interleaving fails the same way,
for a wanted peer too, and on any version. The cause is therefore general, not P2PT2's. A dial's addresses reach the
swarm only through a shared peerstore entry whose TTL class another component manages. The pinned peerstore's
per-peer cap on unconnected addresses (`addr_book.go:486-494`, « Every existing addr is protected; drop the new one »)
is a second writer that can take a caller's address away the same way. P2PT2 made one interleaving of that cause
frequent.

Proof:
- **Deterministic**, `TestP2PT3_1ConnectAfterDisconnectDialsItsAddresses` (§ 6). It holds identify's sweep
  (`UpdateAddrs(target, TempAddrTTL, 0)`) until the second `Node.Connect` has written its addresses, then holds the
  swarm's read until the sweep is done, which is an order a real scheduler allows because none of the three takes a
  lock the others hold. It is red on `main` 9799211d with `Connect 2, identify's sweep between the host's address write
  and the swarm's read: p2p: connect to 12D3KooW…: failed to dial: failed to dial 12D3KooW…: no addresses`, the exact
  failure of `TestResumedLinkKeepsHybrid`, and green on the prototype fix (§ 6).
- **Statistical** (`TestResumedLinkKeepsHybrid`, `-race`), table in § 6: it fails on `main` and never on 6fecd24f^
  (before P2PT2) nor with the guard's drop disabled (mutant G1 of P2PT2 as an overlay on `main`, which is the
  pre-P2PT2 behaviour of the re-add with everything else of `main`). That isolates the guard's drop of the re-add as
  the factor that made the window frequent. Every failure on `main` is `no addresses`.

### 1.1 Second symptom: `TestUpgradeLateLinkClosed/kept_renewed_circuit`

Reported by the integrator on 2026-12-21. During a full `go test ./...` under load on the RDV1 tree, which is
identical to `main` for `internal/transport/p2p`, the test failed with « relay redial failed ». It passed 10 of 10
alone. The test (`upgrade_late_sim_test.go:454-482`) closes b's circuits to a, waits until none is left, then calls
`b.Connect(a, relayAddrs(a))` (472). b does not want a and a is not a relay, so on b identify's last-disconnect
handler for the last circuit sweeps a's `TempAddrTTL` addresses (the guard drops the re-add). That includes the
circuit addresses `/…/p2p/<relay>/p2p-circuit` the second `Connect` has just written. The guard's relay exemption
does not apply: it covers writes of the relay's own peer id, while circuit addresses are stored under a's. So this is
the same cause as § 1, and the replay confirms it. Every failure is `upgrade_late_sim_test.go:472: Connect through
the relay again: p2p: connect to <a>: failed to dial: failed to dial <a>: no addresses`.

| `-race`, `-run '^TestUpgradeLateLinkClosed$/^kept_renewed_circuit$'` | main | before P2PT2 (6fecd24f^) | prototype |
|---|---|---|---|
| ×200 alone | 0 | 0 | 0 |
| 4 copies ×100 at once (load) | 2 failed, both `no addresses` | 0 | 0 |
| 4 copies ×500 at once (load) | 10 failed, all `no addresses` (228 s) | 0 (231 s) | 0 (231 s) |

« Before P2PT2 » is `main` with the six files P2PT2 changed taken from 6fecd24f^ and its two new files removed, as a
build overlay (`git diff --stat 6fecd24f^ 9799211d -- internal/` lists only P2PT2's files). Under load, `main` fails
12 in 2400 (0.5 %), the two other columns 0 in 2600 each: the regression is P2PT2's, alone it hides. Folded into P2PT3: the
prototype's pin closes it, and the named criterion runs `TestUpgradeLateLinkClosed`. Its forced-order twin is
`TestP2PT3_1ReconnectThroughRelayDialsItsAddresses`: direct links blocked in the simulated network, b connects to a
through the relay, its circuits close, and the same hold puts identify's sweep between the second `Connect`'s write of
the circuit addresses and the swarm's read (results in § 6).

## 2. Prior art (searched 2026-12-21, `scripts/ghx.sh` search of libp2p/go-libp2p issues and PRs)

- No issue or PR reports a `Connect` failing with « no addresses » because identify's sweep deleted the caller's
  addresses (queries: « identify TempAddrTTL », « no addresses race », « UpdateAddrs race », « addrMu identify »,
  « dial addresses context », « peerstore temporary addresses dial », « Connect TempAddrTTL expired identify »).
- #1992 (open, 2023, « host / swarm: move the peerstore out of the swarm »): the maintainers' own description of this
  design. To dial, you must « put the new addresses into the peerstore » then « ask the swarm to dial ». The proposed
  first step is `DialPeer(ctx, peer.ID, []ma.Multiaddr)`, so the dial's addresses do not go through the shared store.
  It is not implemented in the fork or on `master` (`addrsForDial` above).
- #2412 (open, 2023, « Allow encouraging (or forcing) dials with specific properties »): dial parameters through the
  context are listed as a possible mechanism. None carries addresses today.
- #1901 (closed, « identify: simplify TTL handling of existing addresses »): identify uses the TTL as the marker of
  the addresses it owns, which the maintainers call « kind of crude ». `TempAddrTTL` is shared by identify's sweep,
  the host's `Connect`, the swarm (`swarm_dial.go:312`) and the circuit client, so the marker cannot tell them apart.
- #823 (closed, « The Identify/push/delta protocols are async and racy ») and #3486 (closed, « cap unconnected addrs
  per peer »): identify's writes are not ordered with the application's, and since #3486 the store may also drop or
  evict an unconnected address.

What libp2p users do: hold the addresses they dial themselves (#2355, « a radically simpler Peerstore », open) and
treat the peerstore as a cache. inkwell already keeps its own record (the address book of RC1); what remains is to
hand the dial its addresses without that cache deciding.

## 3. Rules

**P2PT3-1.** A dial of the node (`Node.Connect`, the dial loop's `Node.dial`, the upgrader's `dialDirect`, the hole
punch's `punchService.dial`) dials at least the addresses its caller gave, whatever identify or the peerstore writes
meanwhile. In particular, identify's last-disconnect sweep of the previous connection (`id.go:1072`) never leaves the
dial with « no addresses » when the caller gave some.

**P2PT3-2.** A dial's pin lives from before the host's `Connect` until it returns, and only then. While it lives,
the guard's `Addrs` returns the pinned addresses with the stored ones. Each call's pin is its own: two calls to one
peer, one ends, and the other's addresses stay. A pinned address is read as the peerstore stores it (without the
`/p2p/<id>` suffix, never under another peer's id, as `pstoremem` does at `addr_book.go:473-482`), so an address both
pinned and stored is read once and outlives the pin as the peerstore's own.

Who sees a pin: every caller of the guard's `Addrs`. In the build that is three readers (grep of `Peerstore().Addrs(`,
`peers.Addrs(` over `go list -deps ./internal/transport/p2p`, 2026-12-21; autorelay, the routed host and libp2p's own
hole puncher read it too but are not enabled):
- the swarm's dial (`swarm_dial.go:294`), the purpose;
- the hole punch's check before a preliminary direct dial (`dcutr.go:186`), which only reads (it looks for a public
  direct address, so it sees a dial's pinned public address as it sees the host's `TempAddrTTL` write of it today);
- identify's last-disconnect read (`id.go:1059`), the one reader that writes back what it read: it re-adds it with
  `RecentlyConnectedAddrTTL` (1071). That record is identify's, not the pin, and it outlives the call only where the
  guard keeps it, for a peer the node wants or a relay (P2PT2-3; for a stranger it is dropped). It is the record
  identify makes today of the host's own `TempAddrTTL` write of the same address, read the same way. The only
  difference is when the address is visible: from the pin on (a few instructions before the host's write) and until
  the call returns, even after a sweep. Closing that window is the purpose of the pin; for a wanted peer its
  consequence is a 15-minute record of an address the node itself dials. `TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite`
  proves the equivalence for a wanted peer and for a stranger.

Pins are kept out of no reader. Keeping them out of identify's read alone (Codex's review, 2026-12-21) is neither
simple nor needed. It is not simple because the peerstore API carries no provenance: the swarm and identify make the
same `Addrs` call, so telling them apart needs the caller's stack or a second view of the peerstore given to one of
them, which libp2p does not offer. It is not needed because the copy it would prevent is the one identify makes today
of the host's write.

**P2PT2 stays intact.** P2PT2-3 (the write policy) is untouched, because pins are not writes. P2PT2-1 and P2PT2-2 read
« the peerstore holds no address of it » once identify's handler has run. **Restated (one place, this one; P2PT2's
plan points here):** « no address but those of a dial of the node to it still in flight (P2PT3-2) », which is the
node's own new attempt, not identify's record. The P2PT2 tests stay in the named criterion and kill mutant T3, a pin that outlives its call. The guard's
lock order is unchanged. `pinMu` is a leaf: nothing is called under it, and `Addrs` takes it after the inner
peerstore's read, under whatever its caller holds (identify's `addrMu`, nothing for the swarm's dial worker), so no
cycle can include it.

## 4. Design (chosen: pin the dial's addresses in the node's peerstore guard)

The swarm reads dial addresses from the node's peerstore. Since P2PT2 that is inkwell's own type (`addrGuard`,
`libp2p.Peerstore`), so the dial can hand the swarm its addresses at the very read the swarm makes, without a write
into the TTL-classed store that another component manages. This is #1992's `DialPeer(ctx, p, addrs)` built at the
only seam the pinned libp2p gives us.

`internal/transport/p2p/addrguard.go` (anchors of `p2pt3.mutants.toml`):

```go
	// pinMu, a leaf lock, guards pins: the addresses of the node's dials in flight, per peer (P2PT3-1, -2).
	pinMu sync.Mutex
	pins  map[peer.ID][]*[]ma.Multiaddr

// pin makes Addrs(id) hold addrs until unpin is called (P2PT3-1, -2): the swarm reads the addresses
// it dials from the peerstore only (swarm_dial.go addrsForDial), and identify's last-disconnect
// handler may delete the TempAddrTTL entry the host's Connect wrote for them (id.go:1072).
func (g *addrGuard) pin(id peer.ID, addrs []ma.Multiaddr) (unpin func()) {
	own := make([]ma.Multiaddr, 0, len(addrs))
	for _, a := range addrs {
		// as pstoremem stores it (addr_book.go:473-482): without the /p2p/<id> suffix, never another peer's
		if t, pid := peer.SplitAddr(a); t != nil && (pid == "" || pid == id) {
			own = append(own, t)
		}
	}
	p := &own
	g.pinMu.Lock()
	g.pins[id] = append(g.pins[id], p)
	g.pinMu.Unlock()
	return func() {
		g.pinMu.Lock()
		defer g.pinMu.Unlock()
		if g.pins[id] = slices.DeleteFunc(g.pins[id], func(q *[]ma.Multiaddr) bool { return q == p }); len(g.pins[id]) == 0 {
			delete(g.pins, id)
		}
	}
}

// Addrs is the inner peerstore's addresses of id and those of the node's dials to id in flight.
func (g *addrGuard) Addrs(id peer.ID) []ma.Multiaddr {
	addrs := g.Peerstore.Addrs(id)
	g.pinMu.Lock()
	defer g.pinMu.Unlock()
	for _, p := range g.pins[id] {
		for _, a := range *p {
			if !slices.ContainsFunc(addrs, a.Equal) {
				addrs = append(addrs, a)
			}
		}
	}
	return addrs
}
```

`internal/transport/p2p/node.go`: one call site of the host's `Connect`, which the four dials use (`Node.Connect`,
`Node.dial`, `dialDirect`; `punchService` gets `n.connect` as a function field instead of calling `s.host.Connect`).

```go
// connect is the node's call of the host's Connect (P2PT3-1): info's addresses stay in the
// peerstore's Addrs for the whole call, whatever identify sweeps meanwhile.
func (n *Node) connect(ctx context.Context, info peer.AddrInfo) error {
	defer n.ps.pin(info.ID, info.Addrs)()
	return n.h.Connect(ctx, info)
}
```

The host's `Connect` still writes its `TempAddrTTL` entry, so libp2p's own bookkeeping is unchanged; the pin only
guarantees the read. Readers that bypass the guard's `Addrs` (`pstoremem`'s `PeerInfo`, `PeersWithAddrs`,
`AddrStream`) do not see pins; none of them feeds a dial in the build (`addrsForDial` is the swarm's only address read,
`grep -n 'peers.Addrs\|addrsForDial' p2p/net/swarm/*.go`). Cost: one leaf mutex and one map lookup per `Addrs` call
(per dial, per identify handler), not per byte; `internal/transport/p2p` is not a `HOT_PATHS` package.

`errConnectInFlight` stays. `Node.dial` refuses to run while a `Node.Connect` to the same peer is in flight
(`dial.go:354-373`, `errConnectInFlight` at 58-59) for two reasons. The first is that its `ClearAddrs` would leave that `Connect` no address to dial;
the pin removes it, since `ClearAddrs` does not touch pins. The second remains: the dial loop dials its own addresses
and only them, in its order, and a concurrent `Connect`'s pin would add that call's addresses to the loop's dial. The
implementation rewrites `Node.dial`'s comment to give that remaining reason only. Removing the refusal is a change of
the dial loop's behaviour, not of P2PT3's cause, so it is not in this block.

Why this one: it is the simplest change that removes the cause. The dial's addresses no longer depend on a peerstore
entry that identify, the store's cap or a clear may change. It is deterministic (no ordering with identify's `addrMu`,
which the node cannot reach), it covers every dial of the node and every variant of § 1 (P2PT2's, a new address, the
dial loop's clear, the store's cap), and it touches neither identify, nor the fork, nor P2PT2's write policy.

## 5. Alternatives set aside

- **A TTL class of the node's own for the caller's addresses** (`AddAddrs(id, addrs, connectAddrTTL)` before the
  host's `Connect`): unsound. `AddAddrs` never lowers a TTL and the store keeps one entry per address, so an address
  identify already holds at `ConnectedAddrTTL` stays in that class, identify's handler re-times it to `TempAddrTTL` and
  sweeps it: exactly this test's case (the dialled address is the one the peer announced). Forcing the class with
  `SetAddrs` would downgrade a connected peer's identify-managed address, and the class would have to be handed back
  after the call without ordering against identify's `addrMu`.
- **Swarm dial with the addresses in the context, or `DialPeer(ctx, p, addrs)`**: no such API in the fork or on
  upstream `master` (#1992, #2412 open). It would need a patch to the LP1 fork and a push to it, which the owner
  decides (CLAUDE.md, closed list), and it would still have to be proposed upstream. The pin gives the same result
  at the guard that already exists.
- **The guard treating identify's sequence as one unit** (re-time, re-add, sweep): the peerstore API carries no
  provenance. `UpdateAddrs(…, TempAddrTTL, 0)` also ends every identify response (`id.go:817`), and the caller's entry
  is the same entry as identify's, so no unit drawn by the guard can keep one and drop the other.
- **Keeping identify's re-add while a `Node.Connect` is in flight** (mirror `connecting` into the guard): unsound.
  When the re-add is decided before `connecting` is counted and the host's write lands before the sweep, the address
  is lost as on `main`. It also leaves the dial loop's variant and a new address open.
- **Retry on `ErrNoAddresses`, or waiting for identify's handler before dialling**: the first silences the symptom
  (golden rule), and for the second no event marks the end of identify's handler (P2PT2 § 7, the notifiee map order).
- **Patch identify in the fork** (no sweep in `Disconnected`): fork commit and push (owner), and the sweep is
  identify's intended clean-up of addresses tried by dials. It would also leave the store's cap variant open.
- **Undo P2PT2's drop for peers reached by `Connect`**: removes a P2PT2 guarantee and does not close the dial-loop and
  new-address variants.

## 6. Evidence (2026-12-21, worktree inkwell-P2PT3, development machine shared with other work)

`main` = 9799211d. « G1 » = `main` with P2PT2's mutant G1 as an overlay (`if g.keepsLocked(id) {` → `if true {`: the
guard keeps identify's re-add, the pre-P2PT2 behaviour). « prototype » = `main` plus § 4 as an overlay
(`addrguard.go`, `node.go`, `dial.go`, `upgrade.go`; the hole punch not wired in the prototype). Overlays and logs in
the session scratch (`p2pt3/`), tree never written. Every run uses `-race`.

| Run | main | G1 | prototype |
|---|---|---|---|
| `TestP2PT3_1ConnectAfterDisconnectDialsItsAddresses` | red, `no addresses` (0.08 s) | — | green |
| `TestP2PT3_1ReconnectThroughRelayDialsItsAddresses` | red ×5 of 5, `no addresses` (no stale order) | — | green |
| `TestP2PT3_2IdentifyRecordsAPinAsTheHostWrite` | does not build (no `pin`) | — | green (wanted: identify's record, as today; stranger: nothing) |
| `TestResumedLinkKeepsHybrid` ×200 (worker replay, integrator) | 11 failed; 6fecd24f^: 0 | — | — |
| `TestResumedLinkKeepsHybrid` ×100 (integrator, 9799211d) | 6 failed | — | — |
| `TestResumedLinkKeepsHybrid` ×200 (this block) | 1 failed, `no addresses` | 0 | 0 |
| `TestResumedLinkKeepsHybrid` ×1000 (this block) | 7 failed, all `no addresses` (53 s) | 0 (54 s) | 0 (53 s) |

On the prototype (same overlay, both tags):
- the named list after the reviews (four P2PT3 tests, the eleven P2PT2 tests, `TestHangupKeepsWant`,
  `TestResumedLinkKeepsHybrid`, `TestUpgradeLateLinkClosed`): 18 passed, 0 failed (6 s);
- the four P2PT3 tests ×20 on 1, 2 and 4 CPUs: green (16 s);
- each mutant of `p2pt3.mutants.toml` applied to the prototype, its named tests failing in their own events: T1 (Addrs
  ignores pins) → P2PT3-1 (`no addresses`) and P2PT3-2 (`two calls in flight, after identify's sweep: Addrs = []`);
  T2 (no pin) → P2PT3-1; T3 (pin outlives its call) → `TestP2PT2_1HangupForgetsAfterRestore` and
  `TestP2PT2_1DropForgetsAfterRestore` (`after the last disconnect the peerstore holds …`); T4 (unpin removes every
  pin) → P2PT3-2 (`the first call ended: Addrs = [], want [/ip4/5.6.7.8/udp/4001/quic-v1]`); T5 (pins not read as
  the store stores them) → P2PT3-2 (`a pinned address the peerstore also stores, and another peer's: Addrs =
  [/ip4/1.2.3.4/udp/4001/quic-v1 /ip4/1.2.3.4/udp/4001/quic-v1/p2p/12D3KooW…]`). T1 and T2 also fail the relay variant
  of P2PT3-1 with `no addresses`.

Rate on `main`: 8 in 1200 in this block's runs (0.67 %, machine loaded by two other heavy jobs and a CI container)
and 17 in 300 in the integrator's (5.7 %): the rate depends on the scheduler, not on the code, and every failure is `no
addresses`. Pooled, 25 in 1500 (1.7 %). With identify's re-add kept (G1) or the pin (prototype), 0 in 1200 each, and
0 in 200 on 6fecd24f^.

Stress count: 1000 runs of `TestResumedLinkKeepsHybrid` (53 s measured under load, cap 300 s). The lowest rate
measured on `main` is the Opus reviewer's, about 0.3 % (this block's lowest, 0.5 %: 5 in 1000 at the stress criterion,
1 in 200). At 0.3 %, 1000 runs on `main` see at least one failure with probability 1 − 0.997^1000 ≈ 95 % (the
criterion's detection power for this regression); at 0.67 %, 99.9 %; at the pooled rate, about 1 − 4·10⁻⁸. The deterministic proof stays P2PT3-1; the count only keeps the test that found the regression as its
statistical guard. On the fix side, 0 in 2400 (G1 and prototype together) bounds the fix's own failure rate below 0.125 %
(95 %, rule of three).

## 7. Gate and freeze

`gates/P2PT3.toml`: named (P2PT3-1, direct and through a relay, under `-tags p2pt3spec`; P2PT3-2, the pin's life and
identify's record of a pin, under `-tags p2pt3pin`; the P2PT2 tests, `TestHangupKeepsWant`,
`TestResumedLinkKeepsHybrid` and `TestUpgradeLateLinkClosed` unchanged), stress (`TestResumedLinkKeepsHybrid` ×1000,
count from the rate above, and the four P2PT3 tests ×20 on 1, 2 and 4 CPUs), structure (one call site of the host's
`Connect`, the pin wired, the tags gone), go-p2p, go-mutants (`p2pt3.mutants.toml`, T1-T5), inventory, candidate,
simplify-report. Measurements before the freeze: `gates/P2PT3/FREEZE.md`.

Freeze keeps `main` green, as RDV1 did: `p2pt3_test.go` (build tag `p2pt3spec`) builds on `main` and fails there for
its own reason. `addrguard_p2pt3_internal_test.go` (build tag `p2pt3pin`) needs `addrGuard.pin`, which does not exist
yet. Neither is built by the default `go test`, `go vet` or lint, so `main` stays green. The implementation commit
removes both tags, and the structure criterion checks that.

## 8. Residuals

- The dial loop's variant (§ 1: the node's own `ClearAddrs` before identify's read at 1059) has no forced-order
  test of its own. It is the same read, closed by the same pin, and the structure criterion requires `Node.dial` to go
  through `Node.connect`. A forced-order test needs identify held at its read while the dial loop's schedule fires
  inside `synctest`, which the block can add if review asks for it → P2PT3.
- Upstream: #1992's `DialPeer(ctx, p, addrs)` would let the pin go. Note it in UP1's list rather than send anything
  now (owner's decision) → UP1.
