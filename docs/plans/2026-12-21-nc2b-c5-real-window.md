# NC2b — C5 judges the prober's real window (2026-12-21, revision 4)

**Superseded by NC2c (2026-12-21)**: `docs/plans/2026-12-21-nc2c-figure-check-instant.md`. Point 1's bracket could not
give `model` its 0 short steps; NC2c logs each figure's check instant. `gates/NC2b.toml` stays frozen and unrun.

Block NC2b (PROGRESS, with NC2). Tier: **standard**: a test oracle (`scripts/netsim/c5model.py`) and its tests; no
product code, no protocol message, no state machine (method v2 rule 4). Gate: `gates/NC2b.toml`. Companion: NC2m's
criteria are reused, not duplicated (« RULE.ks »). Base: branch NC2 at ff6a69cd (implemented, not merged). Revision 2
applies the Opus and Codex reviews of revision 1, revision 3 the Opus confirmation review, revision 4 the third round
(« Revision 2 » to « Revision 4 », at the end).

## Need

Two defects of one root, both in C5's judge.

1. **`main` fails an honest run on « no figure »** (arm A2 of NC2's preconditions, seed 2, 1 run in 13;
   fixture `scripts/netsim/testdata/5-s2-nofig-c5.json`, a copy of that run's verdict input). Bob's prober accepted
   no BA sample from about 81.3 s to 97.1 s. Thirty seconds later, an accepted sample's window lost the pre-gap
   sample, spanned less than W/2 = 15 s, and the figure went unknown for about a second. The sampler step at
   112.22 s read it, and R2 fails every unknown figure (`judge_run`: « no figure »).
2. **NC2's model refuses the honest prober under a host stall** (plan NC2, revision 6): 11 of 240 stalled runs.
   - In 7 runs, the window after a sample gap spans 25-27 s, outside the W − 2..W that `window_range` admits.
   - In 4 runs, a PROBE whose read was held over the stall counts the packets sent after it, a crossing of about
     rate × S packets, far above c = 22.

   Measured since (revision 3): the crossing term of point 6 alone removes all 11, the 7 included (the envelope plus
   the crossing term refuses 0 of 240). Those windows hold a sample read across the stall, and its excess PTO widens
   their tolerance. On this draw the largest figure gap is 5.24 s, under W/2, so the replayed windows change no
   verdict there. They matter after a long sample gap: defect 1, and the latent fault below.

   So NC2 keeps the stall out of the design runs, and the 1e-3 / 1e-7 contract is proved without the case that
   motivated NC2.

**Root cause.** The judge *assumes* the prober's window. `window_range` takes it to end 0-3 s before the read
(`READ_BACK`) and to span W − 2..W (C5S plan §3.2: « a lost or late probe moving the boundary 1 s »). It also
assumes an unknown figure is never legitimate. The product follows the spec: §8.5.5 step 5 makes the figure unknown
when « des sondes tardives ont rapproché les deux bornes ». ADR 0036 (Levels) chooses « unknown rather than wrong »
(line 168). Step 3.6 accepts an ECHO up to one PTO after its PROBE, and the PTO grows with a stall. The diagnosis
(`nofig-diagnosis.md`, integrator's scratch) proves the chain from the record:
- figure 64 at 81.571 s and figure 65 at 97.395 s;
- an accepted sample is possible only with its send time in (111.27, 112.09) s;
- figure 73 is known again at a span of 15.18 s.

It also names a latent fault of the same root. During the gap, the steps at 82-97 s were judged against windows
ending 0-3 s before them, while the prober's window ended up to 16 s earlier. They passed only because P1 and P2
share one loss profile.

**What is not in scope.** Why no BA echo was accepted for 15.8 s, and why P2 accepts only 62 % of its PROBEs. The
C5 model does not predict either, and the product records no PROBE or ECHO outcome. That needs product counters:
block **LPO1** (filed in PROGRESS, not drafted here).

## Research

- **Spec** (`docs/protocol/spec.md` §8.5.5):
  - step 2: a PROBE about every I = 1 s (± 10 %), at least E = 500 ms apart;
  - step 3.6: accepted iff `maintenant − t ≤ PTO`, `PTO = smoothed_rtt + max(4 × rttvar, kGranularity) +
    max_ack_delay`, 26 ms for quic-go, rounded up to the millisecond;
  - step 5: the figure is unknown with fewer than two samples, when `maintenant − t(s₁) > W`, when
    `t(s₁) − t(s₀) < W/2`, or when `ΔS < N`;
  - step 6: the level moves at each accepted ECHO whose figure is known;
  - « Exactitude »: a crossing packet was sent within the PTO after the hand-over, so the error is at most
    `(p₀ + p₁ + 2)/ΔS`, both signs.
- **The product, read for the facts the replay rests on.**
  - `Prober.window` (`protocol/linkprobe/machines.go:243-259`) is step 5 verbatim: the newest sample s₁, the oldest
    s₀ with `s₁.at − s₀.at ≤ W`, unknown when `now − s₁.at > W`, `s₁.at − s₀.at < MinSpan` or `ΔS < MinPackets`.
    `sample.at` is the PROBE's hand-over (`o.at`, line 233).
  - An ECHO is accepted iff `now − o.at ≤ pto` (line 226), then `advance(now)` counts a figure only when the window is
    known (`protocol/linkprobe/level.go`). A sample accepted while the window is unknown is therefore absent from the
    figure log.
  - The figure step is logged at `time.Now()` right after that check, in the same goroutine
    (`internal/transport/p2p/probe.go:329`, `figureStep`, `links.go:96-98`), as `linkfigure` with `t`, `seq`
    (`internal/app/linklog_server.go:68`). The sampler evaluates `Loss` in `readLinks` → `view()` (`probe.go:274-280`,
    the prober's monotonic clock), then stamps the step with `time.Now()` in `applyLinks` (`links.go:381`), so a step's
    logged `t` comes after its evaluation. Steps run one after the other in one goroutine (`sampleLinks`,
    `links.go:347-355`), so the previous step's logged `t` precedes this step's evaluation (review N3).
  - `MaxSamples` = 64 (`protocol/limits.go:470`) never cuts a window: PROBEs at least E = 0.5 s apart give at most 61
    samples within W.
- **PTO** (RFC 9002 §6.2.1, <https://www.rfc-editor.org/rfc/rfc9002#section-6.2.1>; the estimates of §5.3). The
  product computes it from quic-go's `ConnectionStats` (`internal/transport/p2p/probe.go:416`,
  `linkprobe.PTO(SmoothedRTT, MeanDeviation, −1)`). The test reads the same estimates from quic-go's qlog event
  `recovery:metrics_updated` (`smoothed_rtt`, `rtt_variance`, `min_rtt`, `latest_rtt`), as defined by the qlog QUIC
  event schema (<https://datatracker.ietf.org/doc/draft-ietf-quic-qlog-quic-events/>, « metrics_updated »).
  quic-go v0.64.1 writes the event on each change **with only the fields that changed**
  (`internal/ackhandler/sent_packet_handler.go:370-391`, `lastMetrics`; `qlog/event.go:548-575` omits zero fields), so
  the reader carries each field forward. The NC2 fixture `99c2d9ed…_client.sqlog` has 85 such events. The protocol's
  vectors `linkprobe-pto*` (`protocol/vectors/linkprobe.json`, 6 cases) pin the formula.
- **The model already bounds crossings this way.** `transition_lag` (c5model) reads « a sample whose ECHO is read
  at e carries at most rate × (e − t) crossing packets; step 3.6 accepts it while e − t ≤ PTO(e) » and adds the
  PTO's excess above the steady value at a change of profile (`pto_peak`). NC2b measures that excess instead of
  assuming it is zero outside a transition.
- **Prototype** (scratch `nc-scratch/nc2b/proto*.py` and `rev1/proto_short.py`, 2026-12-21; thresholds below were set
  from the spec, then the prototype checked them):
  - on the « no figure » fixture, the record's replay accepts the unknown at 112.22 s; the judge of NC2 refuses
    the fixture with exactly « P1>P2 BA t=112.22: no figure »;
  - on NC2's CI fixture (`5-s20807`), NC2's frozen replay anchors hold: H = 0 gives exactly the five R2 reasons,
    and the 999 ‰ step's windows and qdisc T* are those of `main`;
  - on revision 6's stalled draw (240 runs): the judge of NC2 refuses 11 runs; with the replayed windows and the
    unknown rule, 3 remain; with the crossing term too, 0. At the CI's magnitude (S 2.5-3 s, B ≤ 50): 4, 3, 0;
  - 1200 runs of the full draw (seeds 0-1199): 47, 9, 0;
  - in both 240-run draws, no step is short and no unknown is accepted (0 of 69 120 judged BA steps each).

## Designs compared

- **(A) Pure replay.** The judge's windows are only those the record allows. In steady state it is narrower than
  today's envelope, so the honest margin used grows. `RULE.ks` would have to be derived again, and NC2m freezes
  it. It would also change the qdisc T* that NC2's frozen `replay` pins to `main`'s. Set aside.
- **(B) Product logs the window.** The netsim build would add `s₀.t`, `s₁.t` and the sample's RTT to each
  `linkfigure` line. That is exact, but it is product code, and the judge would then trust the prober's own
  account of its window. Set aside. The outcome counters of LPO1 are the product's part.
- **(C) Retained: the frozen envelope widened by the replay.** The judge's windows for a step are the union of:
  - the frozen envelope (`window_range`: ends 0..`READ_BACK` s before the read, spans W − 2..W), which covers the
    prober's window whenever samples keep coming;
  - the windows the record proves the prober may have used.

  The union is never narrower than the envelope, so an honest margin used can only fall, and the power can fall: with
  a missed PROBE near s₀ (8 % in P1, 38 % live in P2) or any ρ > 0, the replayed brackets add windows at ordinary
  steps too. NC2's anchors stay reachable because, without a PTO series, x = 0 and the replayed windows at the 999 ‰
  step fall inside the envelope (prototype). The lost power is a residual (→ NC2b), measured by Statistics' power
  (thresholds unchanged) with the stalls drawn. A step inside a gap also accepts the envelope's recent truth, which
  no prober can know without samples; no catalogue mutant reaches it.

## Design C in detail

Inputs per direction: the figure log of the step's connection, `(f_k, seq k)`, and the sampler steps
`(r_t, figures seen, figure)`. From NC2's reducer, also the PTO series `pto_ms[i]`: the largest PTO in force in
`[zero + i − 1, zero + i]` s (the value in force at the start included), from the **sender's** `recovery:metrics_updated`
of the probed connection, each field carried forward, with the formula of step 3.6 and 26 ms; null until both
`smoothed_rtt` and `rtt_variance` are known. NC2's harness passes every field of the reducer's record into
`e2e_conn[dir]` (`netsim.spec.ts`, `...record`), so the harness does not change.

0. **Contracts the gate freezes** (names, results; the arguments stay free):
   - `pto_of(srtt, rttvar, max_ack_delay | None)` → seconds;
   - `replay_windows(...)` → a list of whole-second windows `(lo, hi)`; `[]` means the envelope alone;
   - `unknown_allowed(...)` → bool;
   - `crossing_excess(...)` → seconds, a float ≥ 0;
   - `judge_run(rule, rows, figures=None, notes=None)`: a dict `notes` receives `"short"` and `"unknown"`, lists of
     `[dir, t]`;
   - the verdict's JSON carries `"short"`, `"unknown"` and `"excess"` (`{class: largest x₀ + x₁ in seconds}`).
   - a known step refused for its newest figure older than W (point 5) has a reason naming « spec 8.5.5 step 5 ».
   - **Factoring (review N5).** `unknown_allowed` does not go through `replay_windows`: it decides from its own
     brackets and the hidden-sample arithmetic of points 1, 2 and 5, so an unknown it accepts stays accepted when
     `replay_windows` returns `[]`. `short` does go through `replay_windows`: a step is short only through its replayed
     windows, so with `[]` there are none. The gate's M3 check relies on both (the fixture's 112.22 unknown still
     accepted, every refusal R2's « outside »).

   `trace` and `cmd_verdict` call the three functions by their module-global names (the gate replaces them to build
   its mutants).
1. **Round-trip bound of a figure.** Sample k is handed over at t_k, its ECHO accepted at e_k with
   `e_k − t_k ≤ PTO(e_k)` (`machines.go:226`), and logged at f_k ≥ e_k (`probe.go:329`). ρ_k bounds `f_k − t_k`, so
   `t_k ∈ [f_k − ρ_k, f_k]`:
   - with a series, ρ_k is the largest `pto_ms` over the seconds that `[f_k − 1, f_k]` touches, which holds e_k
     whenever the log line follows the check within 1 s (residual below → NC2b);
   - without one (a fixture that predates NC2b; `artefact` requires the series on live runs), ρ_k is the **peak**
     element of `pto_peak(a, b)` for the class `a>b` of the instant f_k (the phases `[f_k − W − READ_BACK, f_k]`
     touches, as steps are labelled), `pto_peak(b, b)` for a steady class. That is the modelled bound of the PTO,
     between 0.118 and 0.797 s; the gate's own arithmetic brackets every result between these two.

   For a possibly hidden sample at x (point 2), ρ is the largest `pto_ms` over the seconds touching
   `[x, x + R]`, R the run's largest `pto_ms` (without a series: the peak of the class at x).
2. **Hidden samples.** Write A for the accepted samples of a connection and L ⊆ A for the logged ones. From the
   product facts above, a ∈ A is logged iff some accepted sample lies in `[t(a) − W, t(a) − W/2]` and the packets
   ΔS between the oldest one within W and a reach N. (At the acceptance s₁ = a; the oldest within W spans at least
   W/2 exactly when one sample lies in that interval.) The judge calls x **possibly hidden** when:
   - (i) no logged j has `[f_j − ρ_j, f_j] ⊆ [x − W, x − W/2]`, or
   - (ii) our packets over the whole seconds inside `[x − W/2, x]` (the e2e `sent` series) are fewer than N.

   *Lemma 1 (soundness: every hidden sample is possibly hidden), given valid brackets.* Let a ∈ A \ L, x = t(a). If no
   accepted sample lies in `[x − W, x − W/2]`, no logged j can have its whole bracket there, since t_j would lie
   inside: (i). Otherwise ΔS < N; s₀ ≤ x − W/2, so ΔS is at least our packets over `[x − W/2, x]`, hence over its
   inner whole seconds: (ii).

   *Lemma 2 (realisability, for (i)).* For x possibly hidden by (i), the record admits a history with a sample
   accepted at x and not logged: place each logged t_j in its bracket outside `[x − W, x − W/2]` where the bracket
   crosses an edge, which (i) allows. Adding an accepted sample never makes a logged sample's figure unknown: the
   oldest sample within W and ΔS only grow. What the record cannot rule out is step 2's PROBE schedule (I ± 10 %,
   E) and the PROBEs that gave no sample, which the product does not log (LPO1).

   So the judge's acceptance is a **superset** of the spec's (Lemma 1: no honest unknown refused while brackets hold),
   **exact relative to the record** for (i) up to the PROBE schedule (Lemma 2), and conservative for (ii), which only
   matters below N our packets in 14 s. That never happens at design rates (≥ 1600). The schedule is the residual
   « acceptance wider than the spec » → NC2b.
3. **Windows of a known step** (`replay_windows`). The step showing figure k gives s₁ = sample k, with
   `t₁ ∈ [f_k − ρ_k, f_k]`. s₀ is the oldest accepted sample at or after t₁ − W, logged or possibly hidden:
   - s₀ ≥ `s₀_lo = max(f_k − ρ_k − W, earliest bracket start of a logged or possibly hidden sample at or after it)`;
   - s₀ ≤ `s₀_hi = min(f_k − W/2, f_j for each logged j with f_j − ρ_j ≥ f_k − W)` (span ≥ W/2 since figure k is
     known; a sample certainly within W bounds the oldest).

   The windows are the whole-second pairs `(a, b)`, `a ∈ [⌊s₀_lo⌋, ⌈s₀_hi⌉]`, `b ∈ [⌊f_k − ρ_k⌋, ⌈f_k⌉]`, spans from
   W/2 − 1 to W + 1. They are added to the envelope's twelve.

   **Class.** The step's class stays the envelope's label: `trace` (`c5model.py:1003-1006`) and the harness's `phase`
   read by `cmd_verdict` (`c5model.py:1827-1830`), both unchanged. It selects `ks`, which NC2m's `scale` calibrates per
   label with the replay in place, so label and calibration agree. What a replayed window reaches beyond the label is
   judged by what that window touches:
   - its qdisc truth uses the phases it touches (`truth(lo, hi, names)` in `trace`; `series_truth` with that label in
     `cmd_verdict`);
   - the step's c is the largest over the phases any of its windows touches (`Rule.c` already takes the maximum over a
     label's phases);
   - a change of round trip it crosses that the label does not name is covered by point 6: ρ_i follows sample i's own
     class, so without a series `x_i = peak(a, b) − peak(label) = transition_lag(a, b)` when the label is b, steady.
4. **R2's packets.** n is the smallest over the step's windows. `n_min` still applies to the envelope, as the
   anti-vacuity check that netsim delivers its traffic. A step whose *replayed* windows can hold fewer than `n_min`
   packets is not judged by R2's tolerance. The spec gives that figure (N = 200), but RULE's calibration does not cover
   it. Such steps go to `notes["short"]` and the verdict's `short`, never silently dropped. After a gap they are the
   steps whose real window is shorter than about 23 s at design rates (on the fixture: BA 113.221 to 117.221). Point 5
   still applies to them.
5. **Unknown figures** (`unknown_allowed`). An unknown at a judged step is legitimate iff the replay allows one of
   step 5's conditions:
   - no figure yet on the connection;
   - `f_k − ρ_k < r_t − W`: the newest sample may be older than W;
   - a possibly hidden sample x with `t_k^lo < x ≤ r_t`: a newer sample may have made the window unknown.

   Any other unknown fails, as today (« no figure »). Accepted unknowns go to `notes["unknown"]` and the verdict's
   `unknown`.

   **The newest figure older than W, known.** Let r_p be the previous step's logged `t`, which precedes this step's
   evaluation (Research, N3). A judged step showing figure k ≥ 1 as **known** with `f_k < r_p − W` fails (« known,
   spec 8.5.5 step 5 makes it unknown »). Proof: the count k makes s₁ = sample k, since a newer accepted sample is
   either logged (count > k) or hidden (figure unknown). Then `t_k ≤ f_k < r_p − W ≤ r_eval − W`, and step 5 makes the
   figure unknown at the evaluation. Using r_p rather than r_t costs at most one step of power.

   **An unknown after W without a figure is accepted** (clause 2), even from a dead prober. Refusing it would need the
   record to prove that step 5 required a figure: within the window ending at the previous step, at least two
   accepted samples spanning at least W/2 and at least N packets sent between the oldest and the newest. The record
   cannot prove it (revision 4, measured on the code):
   - **the decisive point**: acceptance needs `e − t ≤ PTO(e)` with t the hand-over to the stream writer and e the
     ECHO's read (`machines.go:226`), two application instants no qlog records. A packet's send time only bounds t
     from above, and its receipt only bounds e from below, so `e − t` has a lower bound and never the upper bound
     acceptance needs (a host scheduling delay can push e past the PTO);
   - the judge reads the sender's and receiver's qlogs (`read_qlog`, `e2e_truth`: `packet_sent`, `packet_received`,
     connection start and close, the reference time). They carry packet numbers and frames (`stream_id`, offset,
     length), never stream payload. In a live run the probe's libp2p stream is its own QUIC stream, so its packets
     could probably be told apart by stream id (the 1.22 s reducer fixture, `testdata/qlog/99c2d9ed…`, holds stream 0
     only, so this is unchecked). That would not help: the bound above is still missing (review R4-1);
   - outcomes the product does not log (a stale or late ECHO, a violation, a PROBE skipped for want of a free writer)
     cannot be excluded, and ΔS counts `sent(C)` at the hand-over, an unknown instant.

   So a prober that stops logging figures shows unknown from W after its last one, and the judge accepts those steps.
   Measured on the prototype, the fixture's BA prober killed at T s:

   | T (s) | 20 | 45 | 60 | 80 | 100 | 120 | 140 | 160 | 200 | 260 |
   |-------|----|----|----|----|-----|-----|-----|-----|-----|-----|
   | verdict | refused | refused | refused | refused | passes | passes | passes | passes | passes | passes |
   | accepted unknowns | | | | | 190 | 171 | 151 | 131 | 91 | 31 |

   The counts include the fixture's own accepted unknown at 112.22 s. R3 (« P2 BA: no judged step ») refuses a death
   before P2's first judged step. A later one passes R2. The candidate run's `artefact` bounds the accepted unknowns
   at 34 per direction, so a prober dead there more than about W + 34 s before the end fails the gate: that is
   evidence of one run, not the judge's rule. The residual (below) → LPO1.

   A violation, which wipes the samples, is not in the record. Its unknowns stay refused, as they are today. The
   current judge has the same behaviour, and C3 fails such a run anyway.
6. **Crossings beyond the modelled PTO** (`crossing_excess`). *Derivation, per endpoint j ∈ {0, 1}* (held reads
   included):
   - Let t_j be the hand-over, r_j the responder's read of `received(C)`, e_j the acceptance, f_j the log. The crossing
     packets p_j are among ours sent in `(t_j, r_j]` (« Exactitude »), and `r_j < e_j ≤ f_j`.
   - Step 3.6 gives `e_j − t_j ≤ PTO(e_j) ≤ ρ_j`, so p_j is at most our packets sent in `(t_j, t_j + ρ_j]`.
   - A host stall changes none of these. A held read or ECHO only moves r_j and e_j later, and step 3.6 still bounds
     `e_j − t_j` by the PTO in force at e_j. That PTO includes the RTT samples the stall inflated if they came first;
     otherwise the ECHO is late and there is no sample.
   - The frozen terms cover our packets sent within `B = max(P, M)` of t_j:
     - P is the peak of the step's class: c for the steady PTO, `transition_lag` up to the peak.
     - M is the median of the run's `pto_ms` over the seconds whose class is the step's class. It is a premise, not a
       derivation: live steady crossings stay within what live runs pass today with x = 0 (12 of 13 arm A2 runs, every
       green CI run). It keeps a live steady PTO above the model's from widening every step (review F2).
   - The rest is our packets sent in `(t_j + B, t_j + ρ_j]`, an interval of `x_j = max(0, ρ_j − B)` s: at most
     `r_j · x_j`, with r_j the largest per-second count of ours (the e2e `sent` series) over the seconds touching
     `[f_j − ρ_j, f_j]`. This assumes pacing within a second; the model's own sending tests it.
   - The two endpoints add in the worst case (|error| ≤ (p₀ + p₁ + 2)/ΔS), and ΔS is at least S_min, ours over the
     step's shortest window.

   The tolerance's lag term becomes `(lag + Σ_j r_j x_j / r̄) / span_min`, inside the class's scale, with
   `r̄ = S_min / span_min`:
   - `span_min` is the shortest span of the step's windows, W − 2 for the envelope alone, so an envelope step's
     tolerance is NC2's;
   - for even traffic it reads `(lag + x₀ + x₁) / span_min`, the prototype's form;
   - for s₀, x is the largest over its candidates;
   - without a series, M is absent and x is the class difference of point 3; without a stall or a series and inside
     the label's phases, x = 0.

   The verdict prints the largest `x₀ + x₁` per class (`excess`).
7. **One implementation.** `trace()` emits what the product logs:
   - a figure step at each accepted ECHO whose window is known;
   - the figure count at each sampler step;
   - the PTO series from `RttStats.pto`.

   The model's rows then go through the same three functions as `verdict`'s, called by their module-global names.
8. **Stalls back in the design runs.** `Traffic.stall_p` is 0.5 in `design_traffic()`. `simulate_run` draws one
   `Stall` per stalled run and passes it as `stall=` to both directions' `trace` (`stall=None` in a run without one), as
   revision 5 of NC2 first intended:
   - start uniform over the plan, `[0, end]`;
   - S ~ U(0.5, 3) s;
   - B ~ U(0, `tr.rate` · S).

   `HostStall` keeps its CI-magnitude test. A new test judges every step of a stalled run, not only the « clear »
   ones. The docstrings that say the design runs draw no stall are updated with the code: `Stall`, the `HostStall`
   class, `Statistics.test_r2q_false_failure_rate`. `Rule.test_design_runs_draw_stalls` checks the law under a stub
   `trace`, as `structure` does, not with 400 full simulations.
9. **Frozen and kept.**
   - `RULE` (q, c, n_min, ks), `WINDOW`, `READ_BACK`, `LEVELS`, `PROFILES`, `PHASES`, `PLAN`, `ALPHA_RUN`,
     `MUTANTS`, `EXTRA_MUTANTS`, `ESTIMATORS` equal `main`'s. `READ_BACK` keeps its role in the envelope and the
     first judged instant (W + `READ_BACK`).
   - Statistics' fixture and thresholds are pinned: false failures ≤ 1e-3 per run at 95 %, power ≥ 0.999 per
     mutant (0.99 for `thresholds_half`).
   - The judge mutants below are not estimators. They live in the gate.

## RULE.ks: NC2m's criteria, reused

NC2m (frozen, not yet run) already proves what NC2b needs:
- `model` runs the whole `c5model_test.py` after pinning the frozen constants and Statistics against `main`;
- `scale` derives each class's scale from 3000 runs (seed 29) with `main`'s own module, for R2 and R2q. It requires
  every scale ≤ `RULE.ks` and no honest run refused.

« No honest run refused in 3000 » is empirical evidence. The 1e-7 tail rests on `derive_scale`'s extrapolation from the
upper tail (BK6), not on the 3000 runs alone.

Its manifest pins the hashes of `c5model.py` and `c5model_test.py`. Run once on the final tree (NC2 + NC2b code),
it proves `RULE.ks` on the merged judge, with the stalls drawn. A second companion would repeat the same 25 minutes.
NC2b's `companion` criterion checks NC2m's green manifest against this tree, as NC2's does.

Constraints on NC2b this choice imposes:
- the frozen names keep `main`'s values, and the judge mutants stay out of `MUTANTS`;
- NC2m's caps hold: `model` 900 s, its full suite measured at 584 s on NC2, and `scale` 700 s, about 445 s
  extrapolated. The replay must be linear in the steps, and the new tests light. Before NC2m runs, both are timed on
  the implemented tree alone on the machine (freeze precondition of the implementation, below).

## Order with NC2 and NC2m

The coordinator decided (2026-12-21) that NC2 and NC2b share one candidate run and merge together, with NC2m run
after NC2b's code. NC2's frozen gate then runs on this judge. Its `replay` anchors must hold, and the prototype says
they do; NC2b's `replay` criterion runs NC2's `replay` command verbatim as a guard.

- **Rule G-4.** `scripts/candidate_run.py` compares the working tree, untracked files included, with the run's head,
  and exempts only the lot's own gate files. NC2's evidence therefore fails NC2b's `candidate`, and the reverse also
  holds. Block **CG4** lands first: it exempts the other gates' evidence (`gates/L.json`, `gates/L/<name>.md`), never
  another gate's TOML, `gates/guard-overrides.json` or `gates/inventories/*.toml`.
- **Gate-guard overrides.** `c5model.py` and `c5model_test.py` are named by frozen gates. An override binds the
  exact old and new contents (`scripts/gate-guard.py:290-301`), so NC2's entries (`gates/guard-overrides.json`) do not
  match the merged files, and `pregate` (`gate.py --base-guard`) would fail. New entries for the merged files, with
  this plan as their decision, are committed with the code **before** the shared candidate run.
  `gates/guard-overrides.json` is in NC2b's `raw_results` (as in NC2's), so NC2b's manifest records them, and CG4 keeps
  it non-exempt.
- **NC2's revision 6** kept the stalls out of the design runs. NC2b reverses it, and NC2's plan records that once, at
  its « Revision 6 ».

## Exit criterion (`gates/NC2b.toml`)

- **structure**:
  - the fixture's SHA-256 (`31560448…070d07c`);
  - the frozen constants and Statistics equal `main`'s (as NC2);
  - `replay_windows`, `unknown_allowed`, `crossing_excess` and `pto_of` exist, and the first three are reached from
    both `trace` and `cmd_verdict`;
  - `design_traffic().stall_p == 0.5`, and the stall law: under a stub `trace`, 400 `simulate_run` draws give a
    stalled count in [167, 233], S, B and the start within their ranges with means within five standard deviations,
    one Stall shared by both directions;
  - the reducer reads `recovery:metrics_updated` into `pto_ms`;
  - the R2 row of the C5S plan names the replay and step 5;
  - lint and pregate.
- **reducer**:
  - `pto_of` equals the six `linkprobe-pto*` vectors;
  - on the real qlog pair, edited by inserting six `metrics_updated` events, `pto_ms` equals the gate's own
    recomputation `[null, 75, 5026, 8126, 166]`. The six events are:
    - one 0.3 ms after a second boundary, against the trace's sub-millisecond reference time;
    - one carrying `rtt_variance` alone;
    - one in the receiver's trace;
  - wrong readers give other series:
    - the second's end: `[null, 29, 166, 166, 166]`;
    - the partial event read as complete: 8026;
    - the partial event skipped: 166;
    - the receiver's trace: 9028;
    - the reference fraction dropped: 826.
- **replay**:
  - NC2's frozen `replay` command passes verbatim on this tree (H = 0 still gives exactly the CI's five reasons, and
    the 999 ‰ anchor holds);
  - the gate's own arithmetic (points 2, 3 and 5, every ρ at the smallest and the largest modelled peak, 0.118 and
    0.797 s) is the reference;
  - the « no figure » fixture (e2e series reconstructed by NC2's rule, H = 0, no PTO series) passes, with `unknown`
    exactly BA 112.22 and `short` exactly BA 113.221-117.221;
  - the judge of ff6a69cd refuses it with exactly « P1>P2 BA t=112.22: no figure », and M1 does the same;
  - the sweep: every known BA step in [96, 146] s turned unknown, one at a time, is refused alone « no figure » if
    forbidden at the largest ρ (all but 111.221, 113.221 and 114.221, which are free). The one unknown required at the
    smallest ρ, 112.22, is the fixture's own and is checked above (review N4);
  - M2 passes the step at 150.221 (`P2>P3`) turned unknown;
  - **the gap burst** (M3):
    - BA loses 500 of our packets end to end in (86, 90] s, inside its 15.8 s sample gap;
    - the figures whose window holds the burst (65 to 72: their oldest sample within W precedes it) and the steps
      showing them are raised by 1000 × 500 / (our packets over the window), and the levels are replayed;
    - the judge passes it;
    - M3 (`replay_windows` → `[]`) refuses it with R2's « outside » only, both inside the gap (90-98 s: steps judged
      on windows the prober never used, the latent fault of « Root cause ») and after it (113-118 s: s₀ after the gap,
      the short steps judged on the envelope);
  - BA's steps at 200-240 s showing the figure of 165 s as known are refused « spec 8.5.5 step 5 »;
  - **a dead prober** (clause 2, revision 4):
    - BA's figures after 200 s are removed;
    - its steps keep the last figure for W, then go unknown;
    - the judge passes it, and every BA step more than W after the last figure is an accepted unknown (90 on the
      fixture), with no « no figure » reason;
  - NC2's CI fixture at H = 48 passes with no short step and no accepted unknown.
- **model**: revision 6's stalled draw, 240 runs with design traffic and BA judged at every step, each job starting
  from the module's own functions.
  - The honest prober is refused 0 times, against 11 on NC2, and 0 times at the CI's magnitude, against 4. It leaves
    0 short steps and 0 accepted unknowns.
  - Mutant M4 (`crossing_excess` → 0.0) refuses at least one run on each draw, the design one and the CI's magnitude
    (prototype: 3 of 240 on each). Every reason of its refused runs is R2's « outside », and one lies within
    2W + `READ_BACK` + 1 s after the stall starts.
  - M3 is not judged here: once the crossing term is in, the replayed windows change no verdict on this draw
    (prototype: 0 of 240). `replay` kills it on the gap burst.
- **py**: `mise run test:py` and the named tests.
- **companion**: NC2m green, with hashes equal to this tree's.
- **candidate**: rule G-4.
- **artefact**: on the candidate run's `netsim-c5` files:
  - `pto_ms` holds one value per counter second for each direction, numbers ≥ 26 once the first one appears, at least
    30 of them;
  - the tree's judge passes each file, with at most 30 short steps per direction (10 per sample gap of 15 s or more
    at the design rate, so three such gaps) and at most 34 accepted unknowns (W/2 + 2 per sample gap of W/2 or more,
    two such gaps). This is the candidate run's evidence bound, not a rule of the judge: it also fails a prober dead
    more than about W + 34 s before the run's end, which the judge accepts (point 5);
  - the verdict prints its `short`, `unknown` and `excess`.

**Named tests** (in `c5model_test.py`, red at step 1, written then):
- `Rule.test_pto_series`: the reducer's series on the edited trace pair (partial event, second boundary, receiver
  side);
- `Rule.test_replay_windows`: hand-built figure logs, covering:
  - a continuous stream (the windows lie inside the envelope);
  - a 16 s gap (s₀ after the gap, span 15-16 s, reported short below `n_min`);
  - a figure held 3 s (bracket of 3 s);
- `Rule.test_unknown_allowed_by_spec`: the three legitimate cases, each on a log where it alone holds (a dead
  prober's unknowns among them), two refused unknowns, and the stale known figure bounded by the previous step's
  instant;
- `Rule.test_crossing_excess`:
  - x = 0 without a series and at the class's PTO;
  - x = ρ − max(P, M) above it;
  - the rate weighting;
  - an envelope step's tolerance equal to NC2's;
- `Rule.test_design_runs_draw_stalls`: the stall law under a stub `trace`;
- `HostStall.test_every_step_judged`: at the CI's magnitude, every step of 12 stalled runs is inside R2 with the
  end-to-end truth.

**Mutants.**
- M1 (refuse every unknown): `replay`, on the fixture.
- M2 (accept every unknown): `replay`, on a step turned unknown. A rule looser than step 5 is caught by the sweep
  (review F3: « unknown allowed when a figure gap ≥ W/2 ended within W » accepts 98-110 s).
- M3 (the old fixed window range): `replay`, on the gap burst. Measured on the prototype: the judge passes, and M3
  refuses 12 steps (91-97 s, 113-117 s).
- M4 (crossing term dropped): `model`, on both draws. Each job restores the module's own functions first (review F1),
  and the refusals must be of R2's kind after the stall.
- An over-broad « short » skip: the fixture's exact short set, 0 short steps in the model, the bound in `artefact`.
  M4's refusals sit after the stall, so a skip that hides them makes M4 survive.
- A silence rule refusing an unknown the spec allows: `replay`, the dead prober (it must pass; the revision 3
  prototype, which had the rule, refused it « silent »).
- Clause 2 dropped: `Rule.test_unknown_allowed_by_spec`, on a hand-built log where clause 2 alone holds (an earlier
  figure's bracket inside `[r_t − W, r_t − W/2]`, the newest's starting before `r_t − W`). The dead prober does not
  kill it: there, clause 3 (i) at `x = r_t` accepts the same steps (measured: the prototype without clause 2 passes
  `replay`). Clause 2 is implied by clause 3 except when `ρ_j < ρ_k − (f_k − f_j)`, which needs brackets of different
  sizes.
- Without the PTO series: caught by `artefact` (the series is required on live runs) and by
  `test_crossing_excess`.
- `pto_ms` misread (second's end, partial event, receiver side, reference time): `reducer`.
- A looser contract: the pins of `structure` and NC2m.

**Freeze preconditions** (thresholds written before any measurement; a miss sends the design back, never a margin):
- every criterion is timed on this tree and run verbatim once;
- the G-rules are checked;
- on the implemented tree alone on the machine, before NC2m runs:
  - `c5model_test.py` within 800 s and `scale` 3000 within 600 s, NC2m's frozen caps less 10 %;
  - NC2b's own `model` within 540 s, and `py`'s named tests within 270 s, its caps less 10 %.

## Residuals

- The envelope's extra windows during a gap, and the replayed windows at ordinary steps (design C) → NC2b: they cost
  power, never honesty; measured by Statistics' power and recorded here.
- Acceptance wider than the spec: the record holds no PROBE schedule (Lemma 2), so the judge accepts unknowns a
  schedule-aware replay would refuse → NC2b; LPO1's counters would let a later block narrow it.
- Live power: the premise M (point 6) and the live steady PTO, printed per class by the verdict (`excess`) on the
  candidate run; a later block bounds it if it shows → NC2b.
- A log line more than 1 s after its step 3.6 check (a host stall between the two in one goroutine): ρ_k then misses
  e_k's second, and an honest unknown or window can be refused, never a wrong one passed → NC2b.
- The P2 acceptance rate and the 15.8 s run of unaccepted PROBEs → LPO1.
- A dead or wedged prober passes C5 once P2 has a judged step: the record cannot prove that step 5 required a figure
  (point 5), so its unknowns are accepted. Measured: a death at 20-80 s is refused by R3, one at 100-260 s passes
  (90-190 accepted unknowns); `artefact` catches it on the candidate run unless it dies within about W + 34 s of the
  end. LPO1's counters (PROBEs sent, ECHOs accepted, stale, late) would let the judge require a figure → LPO1.
  - No other clause narrows this exposure (review R4-2, checked on the code and refuted). C4 reads `rttMs` at 20 and
    40 s into P1, P2 and P3 (`netsim.spec.ts:1122-1127`, t = 60-160 s), and `Prober.RTT` is unknown once the window
    is (`level.go:122-126`). But on a direct link `applyLinkLocked` then keeps QUIC's smoothed RTT
    (`links.go:297-303`, « the caller keeps another source »), so `rttMs` stays a number that follows the injected
    delay, and C4 does not see the dead prober. The exposure is therefore every death after P2's first judged step
    (about 100 s, measured), P2 to P5 → LPO1.
- Rule G-4 for two gates on one run → CG4, before either gate runs.

## Revision 2 (2026-12-21, reviews of revision 1)

Opus (`nc-scratch/nc2b-spec-review-claude.md`) and Codex (`nc-scratch/nc2b-spec-review-worker.md`), each verified on
the code before applying:
- F1: `model` restores the module's functions in every job (the shared `Pool` leaked M3's patch into M4).
- F2: the excess counts above max(P, M), M the run's median PTO of the class; the verdict prints `excess`; live power
  residual → NC2b.
- F3: the unknown sweep and the exact short set on the fixture, short and unknown 0 in the model and on the CI
  fixture, a bound live. The arithmetic shows 113.221 and 114.221 may also be accepted (ρ up to 0.797 s brackets f₇₃
  below 112.395 s), and the short set is 113-117 s, not 113-120 s.
- F4: gate-guard overrides before the candidate run, `gates/guard-overrides.json` in `raw_results`.
- F5: the class stays the envelope's label; per-window qdisc truth, the largest c, the change covered by x.
- F6: fields carried forward (quic-go's delta encoding, `sent_packet_handler.go:370-391`); a partial event in
  `reducer`, plus a boundary event and a receiver-side event (Codex).
- F7: the stall law under a stub `trace` in `structure`.
- F8: « an honest margin used can only fall, and the power can fall ».
- F9: CG4, not COH-G4; F10: 150.221 is `P2>P3`; F11: one value per second, temporary directories under `.task`.
- F12: the peak element; ρ follows f_k's class.
- F13: one line in NC2's plan; the docstrings in point 8.
- F14: return contracts (point 0); NC2b's own caps timed.
- Codex: lemmas 1-2 (soundness, realisability, what stays conservative); the crossing derivation per endpoint with
  held reads; `scale`'s evidence stated as empirical; M3 and M4 refusals tied to their cause; the reducer's
  boundaries and direction.

## Revision 3 (2026-12-21, Opus confirmation review)

Codex accepted revision 2 (`nc-scratch/nc2b-confirm-gpt-6-luna.md`). Opus (`nc-scratch/nc2b-confirm-opus.md`) asked for
these changes, each checked on the code or measured on the prototype first:
- N1: M3 survives the stalled draw (prototype: the envelope plus the crossing term refuses 0 of 240; the largest figure
  gap is 5.24 s). M3 moves to `replay`, on a loss burst inside the fixture's sample gap, and is killed there (12 steps).
  The « Need » text now says the crossing term alone covers the 11 model refusals.
- N2: a step whose newest figure is older than W at the previous step is refused « silent » when unknown, with the cost
  measured, plus the 34-unknown bound in `artefact` (the « silent » refusal is dropped in revision 4).
- N3: the stale-known proof uses the previous step's instant (`links.go:381`, `links.go:347-355`).
- N4: the sweep's vacuous « passed » branch is removed.

## Revision 4 (2026-12-21, third review round)

Opus accepted revision 3 (`nc-scratch/nc2b-confirm-opus.md`) with N5. Codex asked for a revision: refusing an unknown
« silent » from the figure log alone is not sound against step 5, which keeps an honest figure unknown, with nothing
logged for W, below two samples, a span under W/2 or fewer than N packets. The integrator's decision: make the refusal
sound from the qlog truth if the record can prove step 5's conditions, otherwise drop it. Each point below was checked
on the code or measured on the prototype:
- The silence rule is dropped. The qlogs the judge reads hold packets and frames, never stream payload or the
  application's hand-over and read times, so no record proves that step 5 required a figure (point 5). The stale-known
  refusal stays. A dead prober's cost is measured (point 5's table), residual → LPO1; `replay` now requires the
  dead prober to pass with its unknowns accepted, which kills a silence rule. A dropped clause 2 survives that check
  (clause 3 covers it there, measured), so the named test isolates each clause.
- N5: point 0 states that `unknown_allowed` does not go through `replay_windows` while `short` does.
- Round 4 (Opus and Codex accept), text only: R4-1, the stream-id bullet of point 5 rests on the decisive point
  (the missing upper bound), not on the reducer fixture; R4-2, C4 was checked and does not narrow the dead-prober
  exposure, since QUIC's RTT takes over (« Residuals », → LPO1); R4-3, LPO1's entry in `PROGRESS.md` names the deliverable;
  R4-4 (one M4 kill over both draws) not applied: it would loosen a requirement the gate already states per draw.
- M4 also runs at the CI's magnitude in `model` (prototype: 3 of 240 refused, all R2's « outside », within 63 s of the
  stall's start; the honest judge 0).
