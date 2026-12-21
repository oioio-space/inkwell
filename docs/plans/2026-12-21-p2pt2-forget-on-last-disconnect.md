# P2PT2: libp2p forgets a peer the node does not want once its last connection closes

Block P2PT2 (standard tier), `PROGRESS.md`. Found 2026-12-02 by P2PT1's full `-race` run: `TestHangupKeepsWant`
failed once at `reconnect_test.go:237` (the peerstore still held a stranger's address after `Hangup`), again on
2026-12-20 in qpush's `test:ci`; 700 stress runs stayed green. Gate: `gates/P2PT2.toml`.

## 1. Cause, proven

Module `github.com/libp2p/go-libp2p v0.52.0`, replaced by `github.com/oioio-space/go-libp2p
v0.51.1-0.20261124064146-306109ec5fa0` (LP1 fork). Line numbers are the fork's.

- `p2p/net/swarm/swarm_conn.go:74-110`: `doClose` removes the connection from the swarm synchronously, then runs
  `connectionEventsEmitter.RemoveConn` in a goroutine. `Network.ClosePeer`, hence `Node.Hangup` and `Node.Drop`,
  returns before any `Disconnected` handler ran.
- `p2p/net/swarm/connection_events_emitter.go` `RemoveConn`: it pushes the remove event to the run loop's channel
  **first** (the loop emits `EvtPeerConnectednessChanged{NotConnected}` on the bus from its own goroutine), **then**
  calls `onDisconnected`, i.e. `Swarm.notifyAll` → every `Notifiee.Disconnected`, identify's included. Nothing orders
  the event's delivery to a subscriber after identify's handler.
- Identify writes a disconnected peer's addresses with `RecentlyConnectedAddrTTL` (15 min) in two places:
  1. `p2p/protocol/identify/id.go:1039-1072`, `netNotifiee.Disconnected`: after its `Connectedness` check it reads
     `Peerstore().Addrs(p)` (1059) and re-adds what it read (1070-1072). A cleanup between the read and the write is
     undone: the address comes back.
  2. `id.go:782-817`, `consumeMessage`: an identify response read before the close and consumed after it takes
     `RecentlyConnectedAddrTTL` because the peer is no longer connected (783-787), and adds the announced addresses
     (814). Its first write is `SetProtocols` (738).
- Upstream `master` has the same `Disconnected` (checked 2026-12-21 with `scripts/ghx.sh api
  repos/libp2p/go-libp2p/contents/p2p/protocol/identify/id.go`).

So `Hangup` (base: close, then `forgetAddrs`) and `Drop` (same order) race both writes. The event draft of 2026-12-21
(forget on the `NotConnected` event in `watchPeerEvents`) races write 1 the same way, since the event is emitted
concurrently with the handler, and does not see write 2 at all.

Proof (deterministic, `TestP2PT2_1HangupForgetsAfterRestore`, § 4): red on base and red on the event draft, both with
`after the last disconnect the peerstore holds [/ip4/1.2.3.1/udp/8000/quic-v1] for a stranger`.

## 2. Prior art (searched 2026-12-21, `scripts/ghx.sh` search of libp2p/go-libp2p issues and PRs)

- No issue or PR reports identify restoring addresses removed by `ClearAddrs`/`RemovePeer` during a disconnect
  (queries: « identify Disconnected addresses peerstore race », « RecentlyConnectedAddrTTL », « ClearAddrs identify »,
  « identify re-adds addresses after disconnect », « RemovePeer addresses identify », « peerstore resurrect »).
- #1901 (closed, « identify: simplify TTL handling of existing addresses »): identify's TTL juggling, and the
  maintainers' note that it uses the TTL to tell which addresses identify owns; protecting an address by its TTL is
  « kind of crude ». The guard below relies on that same convention: `RecentlyConnectedAddrTTL` is identify's record of
  a recently connected peer.
- #2355 (open, « a radically simpler Peerstore »): the peerstore's retention after disconnect is ill-suited to
  applications, which should keep their own records. inkwell does (the address book of RC1).
- #3559 (open, « expire addrs downgraded from a connected TTL »): identify's move of a peer's addresses to
  `RecentlyConnectedAddrTTL` on every disconnect keeps the addresses of every peer a node ever met; a relay held 135k
  of them. Same mechanism, seen from memory use.
- #823 (closed, « The Identify/push/delta protocols are async and racy »): identify's writes are not ordered with the
  application's.

## 3. Rule and design

**P2PT2-1.** Once the last connection of a peer the node does not want is closed (by `Hangup`, `Drop`, or the peer),
and identify's handler has run, the peerstore holds no address of it, whatever the order of identify's read, the
node's cleanup, the guard's decision and identify's write. A guarded write (below) and the node's `ClearAddrs` are
atomic with respect to each other: the write, from its decision to the peerstore write, comes wholly before the clear
(which then removes it) or wholly after (and is judged on the state after the close). This holds for every
address-writing method that can insert an address (census below), not only for identify's `AddAddrs`.
Restated by P2PT3, which is now this rule's one place: « no address but those of a dial of the node to it still in
flight » (`docs/plans/2026-12-21-p2pt3-connect-addresses-survive-identify.md` § 3).
**P2PT2-2.** Likewise for an identify response consumed after the close.
**P2PT2-3.** The node's peerstore drops every write that can insert an address (`AddAddr`, `AddAddrs`, `SetAddr`,
`SetAddrs`, `ConsumePeerRecord`: every such method, census below) with `RecentlyConnectedAddrTTL` for a peer that the
node does not want (`Node.want`), that is not one of its relays and is not connected (`Connected` or `Limited`),
whoever calls it: the peerstore API carries no provenance, so the guard cannot tell identify's write from another
caller's. Every write with another TTL, every write for a wanted, relay or connected peer, and every other method pass
through untouched, except that `ClearAddrs` waits for a guarded write in progress (P2PT2-1). Identify is the only
writer of that TTL in the build (callers below), so in practice only identify's record of a disconnected peer the node
does not want is dropped: a stranger, but also a member held only through a circuit and then fully disconnected, or a
peer reached once by `Node.Connect` (`connecting`). No reader depends on that record: the node's own record of a peer
is `n.heard` (`upgrade.go:340`) and the dial loop dials from `known`; the only peerstore address reader of the package
(`dcutr.go:186`) runs while a circuit is up (`Limited`, kept).

A third order is covered without the guard's critical section: identify samples `Connected` at `id.go:783` (so the
response's TTL is `ConnectedAddrTTL`), the peer closes and `forgetAddrs` clears, then `AddAddrs` at 814 writes with
`ConnectedAddrTTL`, which the guard passes: the address is back for a moment. identify's own `Disconnected` for that
connection waits for the same `addrMu` (`id.go:1039-1072`), then re-times `ConnectedAddrTTL` to `TempAddrTTL` (1070),
has its re-add dropped by the guard (1071) and expires `TempAddrTTL` (1072): the peerstore ends empty once that
handler has run, which is what P2PT2-1 and -2 promise. This case rests on identify's `addrMu` serialization, not on
`mu`; the ordered tests do not force it. It also bounds `TestHangupKeepsWant`'s immediate check: an identify push in
flight at `Hangup` could show the address until that handler runs (the initial response is not the risk: PeerUp waits
for the first identify, `stream.go:815`).

Address-writing methods (the guard's method set is that of the embedded `peerstore.Peerstore` and
`peerstore.CertifiedAddrBook` interfaces plus its overrides, so a type assertion to anything else fails; read in the
pinned `pstoremem`, `p2p/host/peerstore/pstoremem/addr_book.go` and `peerstore.go`, 2026-12-21):
- `AddAddr`, `AddAddrs` (304-312 → `addAddrsUnlocked`, which inserts at 497): guarded.
- `SetAddr`, `SetAddrs` (518-575): an absent address with a positive TTL is inserted (569), so a `SetAddrs` after a
  clear brings one back: guarded. `SetAddr` is overridden too, since `pstoremem`'s calls its own `SetAddrs` (519), not
  the guard's.
- `ConsumePeerRecord` (331-388): inserts the record's addresses (`addAddrsUnlocked(rec.PeerID, ...)`, 387): guarded,
  decided for the peer the record names (an envelope that is not a peer record goes to the inner book, which rejects
  it and writes nothing); a dropped record is not accepted (`false, nil`, as a stale one).
- `UpdateAddrs` (578-601): loops over the addresses already stored for the peer (`mab.addrs.Addrs[p]`), re-times or
  deletes them; it cannot insert, so after a clear it has nothing to act on. Not guarded.
- `ClearAddrs` (649-658): removes, under `mu`. `RemovePeer` (`peerstore.go:101-112`) leaves addresses; the
  background `gc` (280-291) only removes expired ones.
- every other method reads (`Addrs`, `AddrStream`, `PeersWithAddrs`, `PeerInfo`, `Peers`, `GetPeerRecord`) or touches
  no address (key, protocol, metadata and metrics books, `Close`).
Callers in the build (`grep -n '\.SetAddrs\?(\|\.ConsumePeerRecord('` over every non-standard package of
`go list -deps ./...`): the host's own addresses only, `addrs_manager.go:353-354` (`SetAddrs`, `PermanentAddrTTL` and
0), 368 (`ConsumePeerRecord`, `PermanentAddrTTL`), `blank.go:106` (same); none with `RecentlyConnectedAddrTTL`, and no
`UpdateAddrs` with that TTL as its new TTL.

Callers of `RecentlyConnectedAddrTTL` (`grep -rn RecentlyConnectedAddrTTL` over every non-standard package of
`go list -deps ./...`, 2026-12-21, pinned fork):
- `p2p/protocol/identify/id.go:783` (`consumeMessage`, the TTL of a response consumed after the close, written at
  814) and `:791` (a `UpdateAddrs` source TTL, not a write of new addresses), `:1071` (`Disconnected`): the two writes
  P2PT2-1 and -2 are about, the purpose of the guard.
- `core/peerstore/peerstore.go:31` (the constant), `p2p/host/peerstore/pstoremem/addr_book.go:433` (a comment);
  `p2p/host/peerstore/test/benchmarks_suite.go` (`AddAddrs`/`SetAddrs`, peerstore benchmarks, not in the build).
- inkwell: none outside `addrguard.go`; inkwell writes addresses only through `Host.Connect` (`basic_host.go:547`,
  `TempAddrTTL`).
- Every other address writer of the build uses another TTL and passes untouched: `TempAddrTTL` (swarm
  `swarm_dial.go:312`, basic host `basic_host.go:547`, routed host, circuit v2 client `dial.go:123` and
  `reservation.go:65`, autonat and autonat v2 on their own dialer's peerstore), `PermanentAddrTTL` (the host's own
  addresses, `addrs_manager.go:353`, `ConsumePeerRecord` of its own record). Identify consumes a signed peer record by
  returning its addresses to the same `AddAddrs` (`id.go:847-872`, « Don't put the signed peer record into the peer
  store »); a `ConsumePeerRecord` with that TTL would be guarded all the same. A future caller with that TTL is dropped for an unwanted,
  disconnected, non-relay peer: that is the rule, and the grep above is repeated at each go-libp2p bump (LP1).

Design (option A, chosen by the integrator 2026-12-21): `internal/transport/p2p/addrguard.go`, `addrGuard`, the node's
peerstore, given to libp2p with `libp2p.Peerstore` (public option). It embeds the `pstoremem` peerstore (both
`peerstore.Peerstore` and `peerstore.CertifiedAddrBook`) and overrides every address-inserting method (`AddAddr` and
`SetAddr`, which delegate to the guard's `AddAddrs` and `SetAddrs`, as `pstoremem` does to its own; `AddAddrs`,
`SetAddrs`, `ConsumePeerRecord`) and `ClearAddrs`. All five go through one helper, `write`: a write with another TTL,
or for a relay (both decided from the arguments and the set fixed at `New`), goes straight to the inner peerstore. A
write with `RecentlyConnectedAddrTTL` takes the guard's `mu`, decides (wanted, then `Connectedness`), writes or drops,
and releases `mu`: one critical section. `ClearAddrs` takes the same `mu`, so the node's cleanups (`forgetAddrs` of `Hangup` and `Drop`, the clear
before a dial in `dial.go`), which all go through `Host().Peerstore()`, can never fall between a decision and its
write (the split guard, an earlier version of this design, released `mu` before `Connectedness` and the write: a check that saw the peer still connected, a
clear, then the write brought the address back; `TestP2PT2_1GuardWriteAtomicWithClear`). `UpdateAddrs` is
not overridden: it only changes the TTL of addresses already stored and so cannot bring one back (census above).
`Hangup` and `Drop` keep their immediate `forgetAddrs`. `Want` and `unwant`
mirror the keys of `Node.want` into the guard (`setWanted`) at the three places `Node.want` changes (`dial.go`).

Lock order (read in the pinned fork, 2026-12-21). Edges into `mu`: `Node.mu → mu` (`setWanted` in `Want` and
`unwant`; `ClearAddrs` before a dial, `dial.go:369`), identify's `addrMu → mu` (`AddAddrs` at 814 and 1071, under
`addrMu`). `forgetAddrs` holds no lock. Edges out of `mu`, the only calls made under it:
- `Swarm.Connectedness` (`swarm.go:669-694`): `conns` read lock, then for each connection `Conn.Stat`, which takes that
  connection's `streams` lock (`swarm_conn.go:205-209`), and `IsClosed` (the transport's, lock-free). It calls no
  notifiee and nothing of the node.
- the inner `pstoremem` address book: `AddAddrs`, `SetAddrs`, `ConsumePeerRecord` and `ClearAddrs` take its `mu`
  (`addr_book.go:452-459`, 524-526, 344-345, 649-658; `ConsumePeerRecord` decodes the envelope before, and the guard
  reads the record's peer before taking `mu`, from the envelope's cached decode); `addAddrsUnlocked` and `SetAddrs` call `AddrSubManager.BroadcastAddr` (its `mu` read lock), whose `pubAddr` sends to the
  subscription's forwarding goroutine (`addr_book.go:750-790`), which buffers and takes no lock.
No holder of any of those locks calls into the guard: every section under `conns` (`swarm.go:305-308`, 411-425,
786-807, and the read sections 585, 632, 670, 698, 742) only reads or edits the connection map; every section under
`streams` (`swarm_conn.go:78-81`, 114-117, 206-208, 250-276, 282-289) only edits the stream map and counters
(`removeStream` calls `scope.Done` after the unlock); the address book's locks are the inner peerstore's own, below
the guard. Nothing under `mu` takes `Node.mu` or `addrMu`. So the orders `Node.mu → mu`, `addrMu → mu`,
`mu → conns → streams` and `mu → addrbook.mu → subscriptions.mu` form no cycle, and no goroutine holding `conns` for
reading calls into the guard (the hazard of a nested read lock behind a waiting writer does not arise). The relay set
is fixed at `New` and read without a lock, as `Node.relays` is. The swarm is published to the guard through an atomic
pointer after `libp2p.New`; before that the peer counts as not connected (a write then concerns a connection made
during start, and dropping identify's 15-minute record of a peer the node does not want is the rule anyway). The test
wrappers (`orderedPeerstore`, `hideSync`) sit above the guard and never wait while holding `mu`.

## 4. Named tests

Ordered peerstore (`orderedPeerstore`, `reconnect_test.go`): a test wrapper around the node's peerstore
(`p2p.SetWrapPeerstore`, test-only option `wrapPeerstore`), above the guard, so it sees identify's calls as made. It
holds identify's restoring `AddAddrs(stranger, …, RecentlyConnectedAddrTTL)` or the response's first write
(`SetProtocols`), and makes the node's `ClearAddrs(stranger)` wait until the chosen identify step. This forces, every
run, an interleaving a real scheduler allows: identify read → node cleanup → identify write. Stale-order guards fail
the test if identify never reaches the step or the node's cleanup stopped waiting. These wrappers pause before the
guard; the interleaving inside it (decision → cleanup → write) is forced by `TestP2PT2_1GuardWriteAtomicWithClear`
and its siblings for `SetAddrs` and `ConsumePeerRecord`.

- `TestP2PT2_1HangupForgetsAfterRestore` (P2PT2-1, write 1, `Hangup`).
- `TestP2PT2_1DropForgetsAfterRestore` (P2PT2-1, write 1, `Drop`).
- `TestP2PT2_1GuardWriteAtomicWithClear` (P2PT2-1, atomicity; internal test): an inner peerstore under the guard holds
  the first `AddAddrs` after the guard's decision (the peer still `Connected`: the write passes) and before the write;
  the peer disconnects, the node's `ClearAddrs` runs; the test waits until the clear either completes (red: it fell
  between decision and write, the released write brings the address back) or is parked on `sync.Mutex.Lock` inside
  `(*addrGuard).ClearAddrs` (read from `runtime.Stack`, no timing), then releases and requires an empty peerstore.
- `TestP2PT2_1GuardSetAddrsAtomicWithClear`, `TestP2PT2_1GuardConsumePeerRecordAtomicWithClear` (P2PT2-1, atomicity;
  internal tests): the same, holding the inner `SetAddrs` or `ConsumePeerRecord` (a record signed by the peer).
- `TestP2PT2_2HangupForgetsAfterLateIdentify` (P2PT2-2, write 2: response held at `SetProtocols`, `Hangup`, node
  cleanup after write 1, then release).
- `TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites` (P2PT2-3, table over TTL, wanted, relay, connected, limited,
  `AddAddr` and `AddAddrs`; internal test).
- `TestP2PT2_3GuardPolicySetAddr`, `TestP2PT2_3GuardPolicySetAddrs`, `TestP2PT2_3GuardPolicyConsumePeerRecord`
  (P2PT2-3, the same table through each other address-inserting method; internal tests): red when the method is left
  promoted to the inner peerstore (mutants G10-G12), green when guarded.
- `TestP2PT2_3WantedPeerKeepsIdentifyRecord` (P2PT2-3 through the node: a wanted peer keeps identify's record, a peer
  `Want` no longer names or `Drop` un-wants does not).
- `TestHangupKeepsWant` (RC1, unchanged): wanted member reconnects after `Hangup`, stranger forgotten.

`negotiating` (`peerup_ack_test.go`, PU1's tests and `TestDeadlineBeforeReturnClosesNamedConnection`) gave libp2p a
second peerstore through `libp2p.Peerstore`, which libp2p refuses next to the node's (« cannot specify multiple
peerstore options »); it now wraps the node's peerstore through the same `SetWrapPeerstore` hook, so those tests run
over the guard as production does.

## 5. Mutants (`internal/transport/p2p/p2pt2.mutants.toml`, `scripts/go_mutants.py`)

G1 guard removed, every write kept (base behaviour) → P2PT2-1 ×2, P2PT2-2; G2 TTL check widened to every TTL, G3
relay exemption removed, G4 connectedness ignored → the four policy tests (`TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites`
and `TestP2PT2_3GuardPolicy*`); G5, G6, G7 `Want` add, `Want` removal, `unwant` not mirrored →
`TestP2PT2_3WantedPeerKeepsIdentifyRecord`; G8 critical section split again (decision released before the write, the
split guard's shape), G9 `ClearAddrs` outside the critical section → the three atomicity tests
(`TestP2PT2_1Guard*AtomicWithClear`); G10 `SetAddr`, G11 `SetAddrs`, G12 `ConsumePeerRecord` left promoted (override
renamed away) → that method's policy test, and its atomicity test for G11 and G12; G13 the wanted exemption removed,
G14 the `Limited` case removed → `TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites`.

## 6. Evidence (2026-12-21, worktree inkwell-P2PT2, development machine shared with other work)

Base = HEAD production code plus the test hook; split guard = the first guard (decision under `mu`, write after
release; the event draft of § 1 is not a column, it was red on `HangupForgetsAfterRestore` as base); fix = this design.
Logs: `(scratch)/p2pt2/` (base, event draft), `(scratch)/p2pt2b/` (split guard and fix,
criteria) and `(scratch)/p2pt2c/` (every address-inserting method, round 2); the gate run writes its own under `gates/P2PT2/`.

| Test (`-race -count=1`) | base | split guard | fix |
|---|---|---|---|
| `TestP2PT2_1HangupForgetsAfterRestore` | red (resurrected `/ip4/1.2.3.1/udp/8000/quic-v1`) | green | green |
| `TestP2PT2_1DropForgetsAfterRestore` | red (same) | green | green |
| `TestP2PT2_1GuardWriteAtomicWithClear` | does not build (no guard) | red (ClearAddrs ran between decision and write; peerstore holds `/ip4/1.2.3.4/udp/4001/quic-v1`) | green |
| `TestP2PT2_1GuardSetAddrsAtomicWithClear`, `…ConsumePeerRecordAtomicWithClear` | does not build | not overridden: the method left promoted (G11, G12 on the fix) is red, same message | green |
| `TestP2PT2_3GuardPolicySetAddr`, `…SetAddrs`, `…ConsumePeerRecord` | does not build | not overridden: the method left promoted (G10-G12) is red (`RecentlyConnectedAddrTTL write for an unwanted stranger (SetAddrs): kept = true, want false`) | green |
| `TestP2PT2_2HangupForgetsAfterLateIdentify` | red (late response re-adds) | green | green |
| `TestP2PT2_3GuardDropsOnlyRecentlyConnectedWrites` | does not build | green | green |
| `TestP2PT2_3WantedPeerKeepsIdentifyRecord` | red (record kept after unwant, `Drop`) | green | green |
| `TestHangupKeepsWant` | green (flaky, 2 in ~1000) | green | green |

Rules G-1 to G-4 (all `None`), from the worktree root:
`python3 -I -c 'import sys,tomllib,pathlib; sys.path.insert(0,"scripts"); import gate; c=tomllib.loads(pathlib.Path("gates/P2PT2.toml").read_text()); r=pathlib.Path(".").resolve(); print([f("P2PT2",c,r) for f in (gate.deadline_problem, gate.spec_tests_problem, gate.gate_pkgs_problem, gate.candidate_problem)])'`.
Criterion times and caps: in the gate's header (`gates/P2PT2.toml`).

## 7. Alternatives set aside

- **Forget on the `NotConnected` event** (draft): the event is emitted concurrently with identify's handler (§ 1);
  proven red.
- **Forget in a `Disconnected` notifiee**: `notifyAll` iterates a map, so identify's handler may run after it.
- **A timer, or waiting on the swarm's notifiee lock** (`Notify`/`StopNotify` take the write lock `notifyAll` holds
  for reading): timing or an undocumented locking detail; the second can deadlock against a nested `RLock` and blocks
  `synctest`.
- **B, patch identify in the LP1 fork** (TTL-only `UpdateAddrs` instead of read and re-add): removes write 1 only;
  write 2 is identify's intended behaviour; needs a fork commit and push.
- **A per-peer generation the write re-checks** (decision outside `mu`, write under it if no clear happened since):
  keeps `Connectedness` out of `mu` but needs a map of generations that grows with every peer ever forgotten, or a
  global one that drops unrelated writes; one critical section is simpler, and § 3 shows its lock order is acyclic.
- **C, drop the promise** (let identify's record expire after 15 min): removes a guarantee of `Hangup` and `Drop`,
  the owner's decision; not needed since A keeps it.
