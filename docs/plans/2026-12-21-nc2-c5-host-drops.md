# NC2 — C5's truth is the loss of the probed packets, measured end to end (2026-12-21, revision 6)

Block NC2 (PROGRESS, after NC1). Tier: **standard** (a test oracle and the harness that feeds it; no product code, no
protocol message, no state machine; method v2 rule 4), plus the plan review. Gate: `gates/NC2.toml`, with its companion
`gates/NC2m.toml`, run first. Revision 2 followed two blind pre-freeze reviews (Opus, Codex: REVISE). It set aside the
per-namespace ledger of revision 1 (below). Revision 3 follows two confirmation reviews, which confirm design C and
the earlier resolutions; it settles their new findings: R2q's contract, pairing, the CI artefact, the qlog cost, the
observation horizon and clocks, trace tails, the choice of connection, and two-sided injection bounds. Revision 4
follows the final-pass reviews: the connection rule accepts an honest starved sender, R2q has a behavioural replay
case, NC2m recomputes what `scale` prints and counts R2q's honest refusals, the frozen constants are pinned against
`main`'s module, `others` is a series, and the CI artefact is checked for horizon and clock.
Revision 5 follows the confirmation of revision 4: a saved run whose `honest_r2q` lacks a class is malformed,
the mutant tuples are pinned against `main`, and an idle keepalive connection is ruled out before the freeze.
Revision 6 follows the implementation: the stall model leaves the design runs (« Revision 6 », at the end).

## Need

GitHub run 50689858781 (candidate of WC1g) failed netsim scenario 5, seed 20807, clause C5, rule R2: five steps of P5
BA, t = 271-278 s, « figure 0.016 outside [-0.0012, 0.0160] (T* 0.0063..0.0085) ». R2 compares the prober's figure
(spec §8.5.5: packets the peer did not receive over packets sent, over 30 s) with T*, the path loss of the two netem
qdiscs (`c5model.truth_of`). The prober sees every loss on the path; T* sees netem's only.

## Evidence (inferred from the record; reproduced on purpose by the gate)

1. A host stall of about 3 s at 268-270 s: both directions' figure streams stop together (AB 267.32 → 270.36 s, BA
   267.69 → 270.76 s, one a second elsewhere); every qdisc's packet rate falls from about 200/s to 25-67/s.
2. BA packets vanished between the qdiscs: `gap = hop1.sent − hop2.sent − hop2.dropped` is 0 ± 2.3 a second in P5
   (238-267, 272-301 s), +38, +15, −5 at 269-271 s (≈ 48). Over the whole run its sd is 4.1 and its cumulative value
   drifts (+240 BA, +172 AB over 300 s, mostly P0-P4): the relay's cross traffic and netem's duplicates do not cross
   both qdiscs, so the gap is a diagnosis, not a measure.
3. The prober counted them: the BA figure rose from 6 ‰ to 16 ‰ at the first figure after the stall and fell back to
   6 ‰ at 298 s, when the window left 269-270 s: +10 ‰ × n ≈ 5360 = 54 ± 5 packets. Delayed packets would have
   arrived within a second.
4. Not quantization (the excess is twenty permille steps; the model's figure is rounded, `c5model.py:485`).

Where the packets died is not in the record (no kernel counter); the fix does not need to know: it measures, per packet,
whether each packet of the probed connection arrived. The 48 stay an inference (Codex) until the live check of the gate
reproduces a measured loss outside netem.

## Designs compared

**(A) Per-namespace nft ledger, every finding fixed.** Count the flow at the ingress and egress of bob, nat-b, wan,
nat-a, alice, plus veth `tx_dropped`, socket counters and checksum drops. Each part needs its own repair and none is
exact: the sender's netdev egress hook runs before `validate_xmit_skb`, so it counts GSO batches (Opus B1); the flow
match changes across two NATs (M1); ten readers in five namespaces skew by ± rate × spread (M2); corruption is caught
at different points (MAC, IP, UDP, AEAD) with no consistent counter (M3); drops before the sender's hook (M4) and
neighbour drops (`neigh_invalidate`, global statistics only) have no per-namespace packet counter; the egress hook
needs kernel 5.16 with `CONFIG_NETFILTER_EGRESS` on the runner (M9); the veth terms count every flow (m1). Eleven
moving parts, each a bias of the size of the effect. Set aside.

**(B) Two ends of the path, counts.** (B1) Kernel counters at the sender's last egress and the receiver's first
ingress: the sender's last post-segmentation point is a veth counter of every flow, and the receiver's ingress misses
its own socket drops, so neither end is exact. (B2) quic-go's `PacketsSent`/`PacketsReceived` (what the figure
uses), read by both apps at the qdisc instants: exact counters, but two processes read them at different instants and
packets in flight at the window's edges count as lost, ± √(2·rate·δ) ≈ 4-14 packets (δ = offset plus one-way delay,
up to 0.5 s between two 1 s samplers). Delay compensation and interpolation would make the truth an estimate again.
It would also need product code to expose and pair the counters. Set aside, in favour of its per-packet form.

**(C) Retained: per packet, from quic-go's own qlog.** With `QLOGDIR` set, go-libp2p's `quicreuse` installs
`qlog.DefaultConnectionTracer` (`connmgr.go:127` of the pinned fork). quic-go v0.64.1 then writes one trace per
connection and side, `<odcid>_client.sqlog` and `<odcid>_server.sqlog`: both sides name the trace by the client's
original destination connection ID (`server.go:819`, « the same connection ID that is passed to the client »).
Per packet, it records `transport:packet_sent` (number space, packet number, time) at the sender and
`transport:packet_received` at the receiver. `PacketsReceived` is incremented at the same point, after the duplicate
check (`connection.go:1229`, `sent_packet_handler.go:288`). A duplicate is logged as `packet_dropped`. The writer
blocks when its queue is full rather than dropping an event (`qlogwriter/writer.go`, `record`).

T* of a window = the probed connection's packets **sent** in the window (sender's time) that no `packet_received`
of the peer matched (same space and number) within the observation, over its packets sent in the window. It is exact by
construction:
- every loss between quic-go and quic-go counts, wherever it happened (sender socket, veth, bridge, NAT, neighbour,
  netem, corruption failing the checksum or the AEAD, the receiver's socket);
- there is no GSO, NAT, read-skew or in-flight term: membership is decided per packet, and send times come from the
  sender's trace, whose `wall_clock_time` and relative milliseconds are on the same host clock as the test's `tZero`.

**The key is unique.** RFC 9000 §12.3: « Packet numbers are divided into three spaces in QUIC », Initial, Handshake, and
application data (« All 0-RTT and 1-RTT packets »). It also says: « A QUIC endpoint MUST NOT reuse a packet number
within the same packet number space in one connection ». A key update does not restart the numbering. RFC 9001 §6
signals it with the Key Phase bit, and requires that « Packets with higher packet numbers MUST be protected with either
the same or newer packet protection keys than packets with lower packet numbers ».
So (space, number) names one packet of a connection across key phases. The reducer maps the qlog packet types
`initial`, `handshake`, `0RTT` and `1RTT` to the three spaces (0-RTT and 1-RTT share one) (Codex finding 1, rebutted;
<https://www.rfc-editor.org/rfc/rfc9000#section-12.3>, <https://www.rfc-editor.org/rfc/rfc9001#section-6>).

**Losses are only final over a bounded observation; reading it needs one clock** (Codex).
- *What counts as received.* A packet counts as received if the receiver's trace logs it before the observation
  settles. Its delivery time does not matter: the figure's `PacketsReceived` also counts a late packet when it arrives.
  The figure's transient in-flight term is already inside R2's tolerance (`c/n` and the lag).
- *When the observation settles.* The traces are read while the apps still run, because C5 is judged before
  `run.sh` stops them by SIGTERM. The observation of a direction settles at the earlier of two instants:
  - the receiver's last whole record minus `HORIZON_S` = 5 s, or never if the receiver's connection is closed (after
    `connection_closed` quic-go processes no packet on that connection);
  - the sender's last whole record, or never if the sender's connection is closed (only the close packets follow it).

  The reducer refuses a span that ends after the settled instant (« incomplete »). The spec waits, at most 15 s, until
  both directions settle past the last step. 5 s is above the stall of the CI failure (3 s) and above every profile's
  delay. A packet delayed more than that counts as lost, as it does for a figure taken during the delay.
- *One clock.* Senders, receivers and `tZero` read one kernel's `CLOCK_REALTIME`. Network and mount namespaces do not
  virtualize clocks. Time namespaces virtualize only « CLOCK_MONOTONIC … CLOCK_BOOTTIME » (time_namespaces(7),
  <https://man7.org/linux/man-pages/man7/time_namespaces.7.html>), and `run.sh` creates none (`unshare -Urnm`, no `-T`).
  Inside one trace, quic-go adds monotonic offsets to one wall-clock reference (`writer.go:186`).
- *The clock is also measured.* The reducer reports the smallest paired one-way delay. It refuses a reception that
  precedes its send by more than 1 ms (« clock »). The live run requires a non-negative delay.
- *Where a skew would matter.* Window membership uses only the sender's clock, and pairing uses numbers, not times.
  A skew between the two traces could move only the settled instant.

**Trace tails** (Codex).
- *Order.* One goroutine writes a trace, in the order of the events' channel (`qlogwriter/writer.go`, `Run` and
  `encodeEvent`). A record in the file therefore proves that every earlier record was written.
- *A cut record.* Every record ends with a newline (RFC 7464; quic-go's `jsontext` encoder writes one after each
  value). A last record without its newline is a write in progress: it is ignored, and the observation settles from
  the last whole record. A record that has its newline, or is followed by another, and does not read is corruption:
  the reducer refuses it (« corrupt »; code review 1, Codex: a whole last record is no write in progress).
- *A trace not written yet* (code review 1). quic-go creates each trace empty and writes through a 4 KB buffer
  (`qlog/qlog_dir.go`, `bufio.NewWriter`), so a young connection's file is empty or holds a header cut short. Such a
  trace has not started: in the sender's directory it is no candidate, and as the probed connection's receiver trace
  the observation is « incomplete » (retried), never « corrupt ».
- *A trace that ends early.* If writing stops early (`encodeErr`, a full tmpfs), the trace ends early. The observation
  then settles too soon, and the reducer refuses the span.
- *Events after `connection_closed`.* The sender logs its close packet after its own `connection_closed`; the
  fixture's client trace shows it. So closure is not taken as the end of a file. It only says that no further packet
  of the connection will be received (receiver) or sent, close packets aside (sender).

**Which connection** (Codex; Opus N8, N10, F1). The probed connection is the one direct connection that lives over
the judged span and sends in every judged window of it:
- `--peer` selects the direct connections (remote address = the peer's NAT), so relay connections are excluded, however
  large;
- *lifetime*: its `connection_started` is no later than one `WINDOW` (30 s) after the span's start, and neither side
  logs its `connection_closed` before the span's end;
- *coverage*: the longest gap between consecutive sends inside the span, its two edges included, is shorter than
  `WINDOW`. A window without any send of the connection has no figure of it to judge. A shorter silence does not
  disqualify it: revision 3 required a send in every second, which refused an honest sender starved for a second by
  its own congestion controller or by a host stall, exactly the case NC2 exists for (Opus F1);
- the reducer refuses when no connection qualifies (« no direct connection ») or more than one does (« ambiguous »);
- the other direct connections are counted per second (`others`: for each, a cumulative series of packets sent, like
  `sent`) and printed, and they never enter T*: the figure is per connection too;
- the judge refuses a direction whose steps carry more than one prober connection. C3 already fails such a run
  (zero PeerDown during the phases), so this adds no false failure.

The figure's connection and the traced one are the same by these two uniqueness checks, and by the live injection: the
packets dropped on the direct flow show in the figure (main's judge refuses) and in the chosen series (two-sided
bounds). The aggregate of several direct connections is set aside: the figure is not an aggregate.

There is no product code: the harness sets one environment variable, and the reducer is test code.
Sources: qlog main schema and QUIC events, <https://datatracker.ietf.org/doc/draft-ietf-quic-qlog-main-schema/>,
<https://datatracker.ietf.org/doc/draft-ietf-quic-qlog-quic-events/>; quic-go's qlog package,
<https://pkg.go.dev/github.com/quic-go/quic-go/qlog>; go-libp2p's `QLOGDIR` support
(<https://github.com/libp2p/go-libp2p/tree/master/p2p/transport/quicreuse>). The same per-packet accounting
appears in ns-3's FlowMonitor, which tracks each packet by flow and sequence number, counts drops by reason, and
counts packets still in flight separately (<https://www.nsnam.org/docs/models/html/flow-monitor.html>).

**Also considered:** a Mininet-HiFi style fidelity monitor that voids a run whose host fell behind
(<https://www.cs.princeton.edu/courses/archive/fall13/cos597E/papers/mininet.pdf>). Voiding samples is a contract
change (method v2 rule 9), and it would let a prober that miscounts during stalls pass. Instead, NC2 reports the
host's share per phase (T* − qdisc T*) in C5's measured text.

## Design C in detail

- **Harness** (`run.sh`, `netsim.spec.ts`, `.github/workflows/ci.yml`).
  - *Where the traces go.* For scenario 5, `run.sh` mounts a tmpfs of its own, `size=1g`, on `/run/netsim/qlog`
    (inside its mount namespace, beside the `/run` tmpfs it already mounts). It sets `QLOGDIR=/run/netsim/qlog/<who>`
    for alice and bob. A disk stall therefore cannot block quic-go's run loop through the qlog writer (Opus N4). The
    pages are charged to the `heavy.sh` cgroup. A full tmpfs stops the trace (`encodeErr`), the observation settles
    early, and C5 fails by name.
  - *The reducer call.* Before its C5 verdict, the spec waits, at most 15 s, until both directions' observations
    settle past the last step. It then runs:

    `c5model.py e2e --sender <bob qlog> --receiver <alice qlog> --peer <alice NAT wan> --zero tZero --from A --seconds N --horizon 5`

    for BA, and the mirror for AB. Here A is the first judged step's window start and N the last step's second.
  - *What the verdict input gains.*
    - `counters[dir][i].e2e = {sent, lost}`, cumulative at `tZero + i` s (the counters' instants are whole seconds);
    - `e2e_conn[dir]` = the reducer's record: `conn`, `others` (one cumulative series per other direct connection),
      `unmatched`, `min_owd_ms`, `settled`, `horizon_s`;
    - `zero_ms`;
    - `qlog_bytes = {alice, bob}`, also printed in C5's measured text.
  - *Keeping the traces.* They are copied, gzipped, to the results only when C5 fails.
  - *Injection.* `NETSIM_C5_INJECT='DIR T S'` (declared in `.env.reference`) inserts, at T, an nft netdev ingress drop
    rule for the direction's direct flow (NAT wan to NAT wan, UDP) on the wan bridge port, with a named counter. It
    deletes the rule S seconds later, then reads the counter, so D is exact for the interval. The spec records
    `injected = {dir, on_ms, off_ms, dropped}`, the instants being those of the insertion and the deletion.
  - *CI.* `ci.yml` gains a step `if: always()` that uploads `.task/netsim/results/*-c5.json` as the artefact
    `netsim-c5` (small; the traces stay in the failure-only `netsim-traces`). This adds evidence and weakens nothing
    that gate-guard watches (Opus N3).
- **Reducer** (`c5model.py e2e`, interface frozen in the gate).
  - *Input.* It pairs files by ODCID. A sender file is direct if its `connection_started` remote is `--peer`. The
    probed connection is the one direct connection that lives over `[A, N]` and never stays silent for a `WINDOW`
    inside it, edges included (« Which connection » above).
  - *Key.* (space, packet number), with the types mapped to their spaces.
  - *Output.* `{sent, lost, conn, others, unmatched, min_owd_ms, settled}`.
    - Unmatched receptions (of packets the sender's trace does not hold) are counted and ignored. They are normal
      when the sender's tail is not yet written.
    - A reception counts once. Duplicates and decrypt failures are `packet_dropped`, never receptions.
  - *Refusals*, each with its reason:
    - no direct connection qualifies (« no direct connection »), or more than one does (« ambiguous »);
    - « incomplete »: the observation settles before N;
    - « corrupt »: an unreadable record before the last;
    - « clock »: a reception more than 1 ms before its send.
- **Judge.**
  - **R2**: `window_range` reads T* from `e2e`. `tolerance` keeps its formula, with its noise term on the qdisc truth of
    the same windows, so the measured loss shifts the range and never widens it. `RULE`, `k`, `ks`, `q` and `c` are
    unchanged. The R2 message prints `(T* a..b, qdisc T* c..d, n N)`; `c..d` is the T* the judge of `main` prints.
  - **What `verdict` refuses**:
    - an input without `e2e` (« no end-to-end truth »);
    - a connection record whose `horizon_s` < `HORIZON_S` = 5;
    - a direction whose judged steps carry more than one prober connection.
  - **R2q** (new, one-sided): the end-to-end T* range is not below the qdisc T* range by more than the same tolerance.
    This keeps an anchor independent of the stack, « the level follows the injected loss ». A stack or a trace that
    hid loss fails it, for example one that counts duplicates as receptions. A loss above netem's does not.
  - **R2q's false-failure rate.** Under an honest stack, e2e T* − qdisc T* has three parts:
    - the probed connection's share of the realized netem drops against all flows' share: hypergeometric, variance
      p(1 − f)/(f n), with f ≈ 0.9 the connection's share of the qdisc packets;
    - the realized corruption against its expected value: variance ≈ 0.002/(f n);
    - a host loss (≥ 0) and duplicate rescues (≈ 2e-5).

    At n_min = 3000 and at n = 5360, the tolerance is at least 8.5 standard deviations in every class with loss (P1
    at n = 5360 is the lowest). The classes without loss have no variance. Over 640 windows a run, the union bound under
    the normal approximation is ≤ 4.4e-15, far below `ALPHA_RUN` = 1e-7. This is a cross-check only: the derivation
    that counts is the model's, in NC2m (below), because bursts and foreign traffic are modelled there, not assumed
    normal (Opus N1).
  - **R3** is unchanged (qdisc truth).
- **Model** (`c5model.py`).
  - `trace` records the per-packet e2e series it already has (`ours`, `arrival`), and the truth switches to it.
  - A host stall is modelled (`Stall`): every packet of [ts, ts + S] is held, and B of them are lost (Opus m6).
    Revision 6 keeps it out of the design runs, in HostStall only, at the CI's magnitude (« Revision 6 »).
  - `_scale_chunk` also records R2q's margin used per class, and `derive_scales` derives R2q's per-class scale at
    `ALPHA_RUN`, as it does R2's. `cmd_scale` prints both (`derived_ks`, `derived_ks_r2q`).
  - *Saved runs* (`scale --save`, format frozen in NC2m): one object per run, `{estimator: [rejected by a clause
    independent of k, {class: share of R2's margin used at k = 1}], …, "honest_r2q": {class: share of R2q's margin
    used at k = 1}}`.
  - *Degenerate tail.* `tail_quantile` fits the excesses over the 0.9 quantile; with fewer than two excesses, or
    excesses of zero variance, there is no tail to fit (`main` divides by zero; the 40-run probe of 2026-12-21 hit
    it). The class's honest runs then never come near the margin, and its scale is 1 (« no excursion »), as for the
    classes without loss. This matters for R2q, whose honest margin use is mostly ≤ 0.
  - *`rejected`.* `cmd_scale`'s `rejected[rules][estimator]` counts the runs refused by R2 or by a clause independent
    of k. It does not count R2q's refusals, so NC2m counts them itself from the saved runs, per class (Codex).
  - The Statistics thresholds (false failures ≤ 1e-3, power ≥ 0.999 per mutant) and `RULE.ks` are kept.
  - The honest error term loses the binomial part (a per-packet truth against an all-flows rate), so R2's false-failure
    rate can only fall. Power is unchanged, since the margin is unchanged.
- **Companion gate NC2m, run first** (rule G-1: the proof does not fit NC2's 45 min). Its criteria:
  - the whole `c5model_test.py` (Statistics and HostStall under the e2e truth), after a check that the frozen
    constants (`RULE` with q, c per class, n_min and ks; `WINDOW`, `READ_BACK`, `LEVELS`, `PROFILES`, `PHASES`, `PLAN`,
    `ALPHA_RUN`) equal those of `main`'s module and that `RUNS` and Statistics' fixture and thresholds equal `main`'s
    test file by syntax tree (Opus F4; NC2's `structure` checks the same);
  - `c5model.py scale --runs 3000 --seed 29 --save`. Nothing printed is trusted (Opus F5): `main`'s module recomputes
    both derivations from the saved runs, with the degenerate tail above; the printed `derived_ks` and
    `derived_ks_r2q` must equal them, and every class's scale must be ≤ `RULE.ks`, for R2 and for R2q. Under `RULE.ks`,
    no honest run is refused, counted per class for R2 and for R2q, and for the clauses independent of k.

  Its `raw_results` list `scripts/netsim/c5model.py` and `scripts/netsim/c5model_test.py`. NC2's `companion` criterion
  requires NC2m's manifest to be green with those two hashes equal to the tree's. So R2q's 1e-7 contract is derived on
  the judge that merges, before it merges.

  **Order.** Rule G-4 checks each gate's candidate run against its exact tree, and `scripts/candidate_run.py` exempts
  only the lot's own gate files. So another lot's manifest makes the trees differ. The sequence is:
  1. candidate run R1 of the tree;
  2. NC2m, whose `GITHUB.md` names R1;
  3. NC2m's manifest and evidence committed on the block's branch;
  4. candidate run R2 of that tree;
  5. NC2, whose `GITHUB.md` names R2.

  The cost is one more CI run. Exempting every lot's gate evidence in G-4 would remove that run. But it would mean a
  change to `scripts/gate.py`, under a base-guard override, outside this block; it is filed in the report, not
  here.
  NC2m's own named test is `Statistics.test_r2q_false_failure_rate`: over the class's 3000 honest runs, R2q
  refuses none.

  **Gate-guard overrides** (Opus F3). Frozen gates name three files NC2 changes, so gate-guard reports them and each
  needs an entry in `gates/guard-overrides.json`, listed in both gates' `raw_results`:
  - `scripts/netsim/run.sh` (the netsim gates): the qlog tmpfs, `QLOGDIR` and the injection rule, which leave the
    paths of the earlier scenarios unchanged;
  - `scripts/netsim/c5model.py` (C5S, NC1, NC1m): the end-to-end truth, R2q and the reducer, with `RULE` and every
    frozen constant pinned to `main`'s by both gates;
  - `scripts/netsim/c5model_test.py` (C5S, NC1, NC1m): new tests and the e2e series in two existing ones, every
    assertion kept, Statistics' fixture and thresholds pinned to `main`'s.

## Exit criterion (`gates/NC2.toml`)

- **Live** (`netsim`). Scenario 5, seed 20807, with 0.5 s of BA injected at 270 s, reproduces the CI's loss outside
  netem on purpose (not the stall's held packets and paused timers: HostStall proves those in the model). Requirements:
  - the injection drops D ≥ 50 packets over 0.4-0.6 s, by its own counter;
  - W = the whole send seconds from one before the insertion to one after the deletion, and the e2e BA loss over W lies
    in two-sided bounds:
    - at least D − (⌈0.005 D⌉ + 5 netem duplicates) − (packets of the other direct connections sent in W, from their
      `others` series: only those could have been dropped by the rule in place of the probed ones, Opus F6);
    - at most D + (the qdiscs' drops over W) + (0.2 % of hop-1 packets, twice the expected corruption) + 10;
  - the new judge passes;
  - the judge of `main` (a40360d2) refuses the run by R2 on P5 BA;
  - the new judge refuses the run once its e2e series is removed;
  - every run records a horizon ≥ 5 s, a non-negative one-way delay and its qlog bytes;
  - seeds 1 and 2 pass strictly, and scenarios 1 and 2 are green.
- **GitHub.** Rule G-4's criterion (`candidate`, `scripts/candidate_run.py NC2`): the candidate run of ci.yml is green
  at the first try on this exact tree, every job included. Its `netsim-c5` artefact carries the e2e series, the
  connection records with a horizon ≥ 5 s and a non-negative one-way delay (the runner's horizon and clock, Opus F7)
  and the qlog bytes (`artefact`). The same run serves NC2m's own G-4 criterion.
- **Companion.** NC2m is green on this tree's `c5model.py` and `c5model_test.py` (`companion`).
- **Reducer.** On a real quic-go v0.64.1 trace pair, edited by the gate (expected numbers are in the gate):
  - pairing per packet holds against receptions moved across one and two second boundaries: a counting reducer gives
    lost [0, 5, 4] instead of [0, 3, 5];
  - the space is part of the key: an Initial 53 colliding with the removed 1-RTT 53 gives [0, 3, 4] without it;
  - receptions of packets never sent are counted as unmatched and ignored;
  - duplicate and decrypt-failure drops are not receptions;
  - a larger relay decoy and a short direct decoy (closed before the span's end) are not chosen, and the short one is
    counted as a series;
  - the probed connection silent for 1.5 s inside the span is still chosen (the rule of revision 3 refused it);
    silent for 31 s, longer than a window, it is refused;
  - refused: two direct connections over the span, a receiver clock 50 ms early, an unreadable inner record, and an
    open trace that settles before the span's end;
  - an open trace cut inside its last record settles from its last whole record.

  A scratch prototype of the reducer passed the criterion on 2026-12-21 (revision 4). Its counting and number-only
  variants failed it, and so did the rule of revision 3, the rule without the lifetime test and the one without the
  coverage test.
- **Regression replay** of the exact c5.json of the CI failure, on a series RECONSTRUCTED from its qdisc counters (H
  host losses).
  - H = 48, 43 and 53 pass.
  - H = 0 gives exactly the CI's five reasons; H = 96 is refused.
  - The file alone is refused.
  - The level mutants a record can replay (always good, always poor, always fair, swapped, no hysteresis, sticky,
    entry against up, thresholds ×2 and ×½) are refused by R1.
  - The figure mutants (+8 ‰, ×2, ½, zero) are refused by R2.
  - A hidden loss is refused by R2q alone (Opus F2): from 40 s on, the e2e series carries half the netem loss and half
    the host loss (H = 24), and the figures are halved with their levels replayed. The figures then agree with the e2e
    truth, and only the qdisc counters show the missing loss. Every reason names R2q, none is an R2 « figure …
    outside ». The e2e series at 0.97 of the netem loss, with H = 48 and the recorded figures, passes: R2q is
    one-sided, within its tolerance. A scratch prototype of R2q gave 28 R2q reasons and no other for the first, and
    a pass for the second (2026-12-21).
  - The printed bounds of a step pinned at 999 ‰ match RULE's frozen constants on the qdisc truth, and that qdisc
    truth equals the T* that the judge of `main` prints for the same step.
- **Named tests** (gate header).
- **Docs.** The R2 and R2q rows of `docs/plans/2026-11-09-c5-sound.md`.
- **Mutants.**
  - The harness drops `e2e`: refused, by `netsim` and by the replay.
  - The judge keeps the qdisc truth: refused, by the judge of `main` on the injected run.
  - The noise term on the e2e truth: caught by the printed-bounds pin.
  - The reducer counts by receive time, ignores the space, counts duplicates, picks the largest connection, trusts a
    closed-looking or cut trace, or skips the clock check: each caught by `reducer`.
  - The injection check is lazy on either side: caught by the two-sided bounds.
  - R2q removed: caught by the hidden-loss replay case. R2q turned two-sided: caught by H = 48 and 53, whose host
    loss lies above netem's beyond the tolerance (prototype: 10 and 23 R2q reasons; H = 43 alone would pass it).
  - The reducer chooses by « a send in every second », or drops the lifetime or the coverage test: caught by
    `reducer`.
  - A looser contract (a constant, `RUNS` or a Statistics threshold changed): caught by the pins against `main`.
  - `scale` prints a derivation that is not its runs', or R2q refuses honest runs that `rejected` does not count:
    caught by NC2m's recomputation.
- **Freeze preconditions** (thresholds written before any measurement; if one is missed, the design is reconsidered,
  never a margin).
  - Every criterion is timed on this worktree.
  - The qlog cost is measured with seeds 1, 2 and 3, with and without `QLOGDIR`, at least 3 runs per arm, on the
    exclusive machine. With qlog, the run must stay within these bounds of the run without it:
    - median figure-step interval per direction: within 2 %;
    - longest figure-step gap: at most 0.5 s more;
    - C4's RTT medians per phase: within 5 ms;
    - scenario-5 duration: at most 5 % more.

    Trace bytes per app and run must stay ≤ 400 MB, under the 1 GiB tmpfs for both apps.
  - N/N trace pairs settle past the last step over all the smoke runs (Opus N7). The CI candidate run prints the trace
    bytes in C5's measured text.
  - No idle direct connection makes the connection rule « ambiguous » (Opus, revision-4 confirmation). The rule admits
    any direct connection that lives over the span and sends once per 30 s window, so a second connection kept alive
    by keepalives after hole punching would refuse an honest run. Over every measured run with qlog (the arm with
    `QLOGDIR` of the qlog-cost measurement, the injection smoke and the CI candidate run's `netsim-c5` artefact), in
    both directions: the reducer is never refused « ambiguous » (C5 passes and `e2e_conn[dir].conn` is set), and
    `others` holds no connection, or only ones whose series stay flat over the judged span (last minus first value
    ≤ 2 % of the probed connection's packets). The traces of that arm are kept for this check and the number of
    direct connections per direction is written in the report. A miss sends the rule back for review (for example,
    choosing by the prober's connection identifier), never to a margin.
- **Inventory.** The gate-guard defect worked around in the replay (`SCRIPT_REF` reads `scripts/<dir>/x.json` as a
  script `x.js`) becomes block GG1 in PROGRESS before the freeze (Opus N11); filed as GG1b, since GG1 names a finished block (the frozen gate's comments keep « GG1 »).

## Revision 6 (2026-12-21, implementation): the host stall leaves the design runs

**Finding (measured).** Revision 5 drew a host stall in one design run in two: S ~ U(0.5, 3) s, every packet arriving in
[ts, ts + S] held until the stall ends, PROBE hand-overs, reads and echoes paused, B ~ U(0, rate·S) held packets lost
outside netem. Under the end-to-end truth the honest prober then fails R2 in 11 of 240 stalled runs (BA, design
traffic, `c5model.py` of the implementation; scratch `nc-scratch/impl/stall_probe.py 240`). Statistics requires 0 of
3000, so it could not pass. The truth is right in every case; two mechanisms of the judge's window model fail:
- *No sample during the stall* (7 cases). About 30 s after the stall, the figure's window starts after it and spans
  25-27 s, below the spans W − 2 to W that `window_range` admits, while every judged window still holds part of the
  lost burst.
- *A sample read across the stall* (4 cases). A PROBE handed over just before ts, its read held to ts + S, counts the
  held packets sent after it: a crossing of about rate·S packets, far above c = 22.

At the CI's magnitude (S ~ U(2.5, 3) s, B ~ U(0, 50); `stall_probe.py 240 2.5 3.0 50`) 4 of 240 runs still fail, by the
second mechanism mostly: it does not depend on B. With B = 50, no step whose two samples lie clear of the stall (handed
over after it or read before it, at least W − 2 apart) is refused, in 40 runs (`nc-scratch/impl/stall_clear.py`).

Each packet delayed by S, as revision 5 worded it, is worse: the packets sent after the stall overtake the held ones
by S, beyond the ACK loop, and quic-go discards the held ones (`_discard_late`), a loss B already stands for. The model
holds them until the stall ends instead.

**Decision (coordinator, 2026-12-21; option A).** The stall stays out of `design_traffic`: Statistics and `scale` keep
`main`'s contract without stalls, and nothing is weakened against `main` (the frozen gates pin the Statistics tests,
not the draw). `HostStall.test_host_stall_counted` keeps the stall at the CI's magnitude: in P5's windows, S of 2.5 to
3 s, B = 50. It checks two things. With the end-to-end truth, no step whose figure the stall did not displace is
refused. The qdisc truth refuses the run, B/n (about 1.3 %) being above P5's margin (about 1 %).

**Set aside.** (B) Changing the judge now: spans shorter than W − 2 after a figure gap, and a crossing term under a
stall. That is a contract change, with its own spec, mutants and gate. (C) Keeping the draw and letting Statistics fail
as evidence: it would block NC2 without changing what the merge proves.

**Residual** → NC2b. Block NC2b: the judge's windows and crossings under a host stall (both mechanisms above), its own
plan and gate.

**Reversed by NC2b** (2026-12-21, merged with NC2): with the judge's replayed windows and crossing term, the stall
returns to the design runs (`stall_p` 0.5); `docs/plans/2026-12-21-nc2b-c5-real-window.md`, point 8.

## Revision 7 (2026-12-21): the qlog-cost precondition, measured

The freeze-precondition measurements ran on the machine alone: two series of three scenario-5 runs per arm, A = main
without qlog, B = this tree with qlog, plus the injection smoke, scenarios 1-2, `scale` 3000 and the model suite. Every
row passed except two qlog-cost marks, which were missed as written: the longest figure-step gap (≤ +0.5 s) and C4's
RTT medians per phase (within 5 ms), both compared run by run.

Those two marks are invalid instruments, not evidence of a cost. The same comparison with no qlog at all (A against
A2, identical code) fails both: −4.1 to +9.5 s and −93.5 to +16 ms. The four C4 readings of P2 fall on the 60 → 300 ms
transition and swing with phase alignment.

Replaced, keeping the tolerances, by pooled comparisons (Opus, preconditions review). Each arm has 12 direction-runs:
- longest gap: the median of the per-direction-run longest gaps with qlog is at most that without qlog + 0.5 s:
  4.52 s against 4.63 s, met;
- gaps over 3 s: their count with qlog is not above that without it: 30 against 34, met;
- C4: the means of the graded readings per phase (the last two of each phase) are within 5 ms:
  - P1 61.2 against 61.9 ms;
  - P2 314.4 against 314.1 ms;
  - P3 60.9 against 60.5 ms;

  met.

Per-run marks set above the noise (about +10 s and 120 ms) were set aside: they would hide a real cost.

The other marks were met as written:
- median interval: 1.10 % at most;
- duration: −0.8 % to +1.2 %;
- trace bytes: 72 MB per app;
- no « ambiguous » connection, and every trace pair settled.

Raw data and the review are kept outside the repository (integrator's scratch); the numbers above are the record.

A main defect found by these runs is filed in NC2b. Arm A2, seed 2, failed C5 on « no figure » after a 15.8 s BA
figure gap at the P1>P2 transition: about 1 run in 13 here. It is not NC2's, but it puts NC2's three-run `netsim`
criterion at about 22 % risk. Its cause is diagnosed and fixed before NC2's full gate, never by a retry or by
excluding seeds. The candidate run R1 and NC2m proceed meanwhile: NC2m runs no C5, and R1 runs C5 once on GitHub (about 8 % risk; a red R1 is diagnosed, never retried on the same tree).
