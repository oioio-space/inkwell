# NC2c — C5 brackets each sample by its figure's check instant and compared PTO (2026-12-21, draft, revision 1)

Block NC2c (PROGRESS, with NC2), on NC2b's branch and worktree. NC2c **supersedes NC2b**, the way WC1gr superseded WC1g:
`gates/NC2b.toml` (frozen at c76d7221) stays untouched, and its manifest `gates/NC2b.json` is never written.
- Tier: **standard**. NC2c changes a test oracle (`scripts/netsim/c5model.py`) and two display-only log paths of the
  product (the `linkfigure` line of the netsim build, and the figure step that feeds it). It changes no protocol message
  and no state machine (method v2 rule 4).
- Gate: `gates/NC2c.toml`. Companion: NC2m, as for NC2b.
- Design: everything in NC2b's plan (`docs/plans/2026-12-21-nc2b-c5-real-window.md`, revision 4) holds, except its
  point 1 (the round-trip bound of a figure), which this plan replaces for records that carry check instants.

## Need

NC2b's `model` criterion cannot pass with a correct implementation of NC2b's plan. It requires 0 short steps on both
stalled draws of 240 runs (honest prober). The implementation (report `nc-scratch/nc2b-impl-report.md`, « Open » and
« Option 2b ») measured the following:

| ρ_k of figure k | design draw | CI's magnitude |
|---|---|---|
| per-second `pto_ms` over the seconds `[f_k − 1, f_k]` touches (NC2b point 1, as frozen) | 2 short steps | 18 |
| the exact PTO updates over `[f_k − 1, f_k]` (option 2b) | 1 | 14 |
| the exact PTO over `[f_k − δ, f_k]`, δ = 1 / 0.5 / 0.25 / 0.1 / 0 s (CI's magnitude) | | 14 / 8 / 7 / 3 / 0 |

So the per-second series' granularity explains only part of it, 18 → 14. The rest is the 1 s log-delay bound itself.
After a host stall, held ACKs push the PTO to 4-6 s, and it decays within about a second. A figure read just after the
decay still holds the spike in its bracket `[f_k − 1, f_k]`. ρ_k is then the spike, the step's replayed windows reach
seconds back, and the shortest holds fewer than n_min packets.

NC2b's prototype gave 0 / 0 only because its ρ included the PTO at f itself, with f equal to the read in the model: in
effect, a log delay of about 0 s.

## Root cause

The figure log does not record **when the figure was evaluated, nor the PTO it was evaluated with**. NC2b point 1 has
to bound the check instant e_k by the log line, `e_k ∈ [f_k − 1, f_k]`, a bound sized for a host stall between the
check and the log, and ρ_k is taken over that whole second. Spec §8.5.5 step 3.6 accepts sample k iff
`e_k − t_k ≤ p_k`, with p_k the PTO the Host compared. With c_k (e_k to the ms) and p_k on record, the bracket is
`[c_k − p_k, c_k + ε]`, exactly what the check used. No bound on the log delay is needed, and no PTO is reconstructed.

Logging the instant alone is not enough (review « NC2c », Opus, finding 1). `readOut` reads `ConnectionStats` and
derives p_k **before** taking `pc.mu`, and takes e_k after it. The PTO in force at e_k can then differ from p_k, by a
lock wait or a stall, and that happens in the post-stall decay NC2c targets. A PTO looked up from the qlog around e_k
would miss it.

Alternatives considered:
- **A tighter δ by a measured figure** (revision of point 1): a premise on scheduling, still wrong under the stall the
  bound was sized for.
- **Bounding short steps in `model`**: lowers a frozen requirement to fit, forbidden by the golden rule.
- **The check instant alone, ρ the qlog PTO around it** (NC2c's draft): misses a PTO change between the stats read and
  the lock (above).
- **Reading `ConnectionStats` under `pc.mu`, just before `now`**: moves spec step 3's read of `PacketsSent` too, a
  product-semantics change beyond a display-only log.
- **Logging the check instant and the PTO it compared**: removes the cause, display-only. Kept.

## Research

**Product, read on the code.**
- `readOut` (`internal/transport/p2p/probe.go:409-421`) reads the outbound stream. Right after the read (spec §8.5.5
  step 3) it reads `ConnectionStats()` and derives `pto = linkprobe.PTO(…)` (rounded up to the ms,
  `protocol/linkprobe/machines.go:52-61`). Then it takes `pc.mu`, and calls `host.OutboundData(pc.ps.now(), …, pto)`.
  `pc.mu` is shared with `serve`, `tick`, the sampler's `view` and `negotiated`, so the stats read and `now` can be
  apart by a lock wait or a stall.
- The Host accepts an ECHO iff `now − o.at ≤ pto` (`protocol/linkprobe/machines.go:226`). It returns a `Figure` action
  when the figure changes (`host.go:301`).
- `do` logs that action with `time.Now()` under `pc.mu` (`probe.go:326-330`), so the Host's `now` is not kept.
- `figureStep` (`links.go:96`) builds the `LinkStep`. `linkStepSink` (`internal/app/linklog_server.go`, build tag
  `server`) writes `linkfigure peer= conn= t=<Unix ms> seq= quality= lossPermille=`.
- `netsim.spec.ts` (`linkFigures`, `figuresFor`) parses the line into the verdict's `figures` as `t = (t − tZero)/1000`.
- The Host's clock is `ps.now() = time.Since(ps.t0)`, so the check instant on the log's clock is `ps.t0.Add(now)`.

**Clocks.**
- Go's `time.Now` carries a wall reading and a monotonic reading. `t.Add(d)` adds d to both, and `Sub` and `Since` use
  the monotonic one ([pkg.go.dev/time, « Monotonic Clocks »](https://pkg.go.dev/time#hdr-Monotonic_Clocks)).
  `ps.t0.Add(now)` is therefore t0's wall reading plus the monotonic time elapsed.
- quic-go's qlog does the same, which NC2's reducer already reads: a `reference_time.wall_clock_time` taken once, with
  each event at a monotonic offset (`clock_type: monotonic` in the fixture's header).
- On Linux, `CLOCK_REALTIME` and `CLOCK_MONOTONIC` share NTP's frequency adjustments. Only a discontinuous jump moves
  one and not the other ([clock_gettime(2)](https://man7.org/linux/man-pages/man2/clock_gettime.2.html)).
- So e_k and the PTO updates share one construction: a wall reading at a start plus monotonic time. The sampler's step
  instants are plain wall readings, as NC2 already assumes for its per-second series. The netsim run has one host
  kernel and no clock step (a premise, checked live: no figure checked after its log line, `artefact`).

**Resolution.** The line logs Unix milliseconds, so the true check instant lies in `[c, c + 1 ms)` for a logged c.
ε = 1 ms. The PTO is whole ms by construction, so `pto=` is exact. The qlog's reference time carries nanoseconds, and
its events carry microseconds.

## Design

1. **Product.**
   - `probeConn.do` takes the instant its actions were returned for and the PTO their check compared:
     `do(now, pto, acts)`. `readOut` gives `OutboundData` and `do` the same `now` and the same `pto`. The other nine
     call sites pass 0, since only `OutboundData` returns a figure (`protocol/linkprobe/host.go:268-302`).
   - The `Figure` case passes `pc.ps.t0.Add(now)` and `pto` to `figureStep`. That is the instant the Host accepted the
     ECHO and the PTO it compared.
   - `LinkStep` gains `Checked time.Time` and `CheckedPTO time.Duration`: zero for a sampler step.
   - The `linkfigure` line ends with `check=<Unix ms> pto=<ms>`. The fields are appended, so older parsers still read
     the line.
   - Display-only, like the rest of the step. `TestLinkProbeOnlyBridgeReads` is unchanged: neither field is a level
     nor a figure.
2. **Harness** (`netsim.spec.ts`): `linkFigures` reads the optional `check=(\d+) pto=(\d+)` (both or neither), and
   `figuresFor` adds `e = (check − tZero)/1000` and `pto = pto/1000` to each figure, in s, on the steps' clock. Older
   logs give neither.
3. **Reducer.** Beside `pto_ms`, which is unchanged, the record carries `pto_updates`: `[[s after zero, PTO in whole
   ms]]` at each change of the sender's PTO in force, fields carried forward as for `pto_ms`, from the first event with
   both estimates. Instants are rounded to the µs and non-decreasing: two changes within one µs keep both entries, in
   event order. These are the instants `pto_ms` folds into seconds (option 2b, which breaks no frozen criterion: report,
   « (a) »). The harness spreads the record into `e2e_conn`, so the key flows through unchanged.
4. **Judge** (replaces NC2b point 1 when every figure of a connection carries `e` and `pto`).
   - Sample k is handed over in `[c_k − p_k, c_k + ε]`. With c_k the logged check instant, the true one lies in
     `[c_k, c_k + ε)`, and `t_k ≥ e_k − p_k ≥ c_k − p_k`. The judge anchors it at `a_k = c_k + ε` with
     `ρ_k = p_k + ε`, so `a_k − ρ_k = c_k − p_k`. This is the one definition; the gate's arithmetic and the
     prototype use it.
   - Every use of NC2b's bracket `[f_k − ρ_k, f_k]` (points 2, 3, 5 and 6: hidden samples, windows, unknowns, crossing
     excess, the stale-known refusal) takes this one. Sample k is accepted at e_k and logged at f_k ≥ e_k, so
     `t_k ≤ e_k < a_k` and every proof of NC2b goes through with a_k in place of f_k.
   - The possibly hidden samples (point 2) have no log line, so their ρ stays the PTO from `pto_updates` over their
     interval, as in NC2b. Their reach R, the largest PTO the record shows, also counts the logged PTOs, so a logged
     PTO above every qlog update (Go's stats and the qlog disagreeing) still widens it.
   - **All or none.** A log where some figure lacks `e` or `pto` keeps NC2b's bracket for all of them, so mixed anchors
     never break the order the replay bisects on.
   - **Fallback.** Without them (the A2 fixture, NC2's fixtures, any record before NC2c), NC2b's bracket holds: ρ over
     `[f − 1, f]` from `pto_updates` when present, else from `pto_ms`, else the class's modelled peak. NC2b's frozen
     `replay` runs on those fixtures.
5. **Model.** `trace` logs, beside each figure's log instant, its check instant (the read of its accepted ECHO) and the
   PTO its check compared (`RttStats.pto` at that read, the value `ProbePath.attempt` compared). The instants are equal
   in the model, as the product logs right after the check.
6. **Unchanged:** RULE, every frozen constant, Statistics, the stall law, and NC2b's points 2-9 with their contracts.

## Exit criterion (`gates/NC2c.toml`)

Strength is kept by running NC2b's frozen criteria verbatim, as NC2b ran NC2's `replay`.

- **structure**:
  - NC2b's `structure` (lint and pregate included);
  - this plan says it supersedes NC2b, and `gates/NC2b.json` is absent;
  - the product chain: `do` takes the Host's instant and PTO, `readOut` gives `OutboundData` and `do` the same two,
    the `Figure` case passes `pc.ps.t0.Add(<instant>), <pto>` to `figureStep`, the `linkfigure` line ends with
    `"check", s.Checked.UnixMilli(), "pto", s.CheckedPTO.Milliseconds()` (the fields named, so the log's own `At`
    cannot stand in), and the harness reads `check= pto=` and emits `e` and `pto`.
- **reducer**: NC2b's `reducer`. Then, on its edited qlog pair, `e2e`'s `pto_updates` equal the gate's own reading
  (each change of the PTO in force, instants within 2 µs). There are 31 changes, the first `[0.002264, 30]`, and from
  1.4 s on `[[1.5, 5026], [1.6, 166], [2.4, 8126], [2.7, 166]]`. The four wrong readers (receiver's trace, partial event
  skipped or read as complete, reference fraction dropped) give other lists.
- **replay**: NC2b's `replay`, with NC2's inside it.
- **model**: NC2b's `model`: 0 refused, 0 short and 0 accepted unknowns on both draws, M4 killed in each. Measured on
  the prototype: 0/0/0 on both draws, M4 2/240 and 4/240, in 61 s (revision 1, with the logged PTO: the same, in 79 s
  under load). With the check instants removed: 1 and 14 short.
- **py**: NC2b's `py`, then `Rule.test_pto_updates` and `Rule.test_check_instant`. NC2b's command has `set -o
  pipefail` without `-e`, and `gate.py` runs commands with `shell=True`, so its exit was its last line's: a red
  `mise run test:py` passed whenever the six named tests passed (seen on the prototype: 19 errors, exit 0). NC2c runs
  it under `bash -e`, so a red `test:py` fails the criterion. It also runs inside one heavy slot taken first
  (`heavy.sh --timeout`, whose cap starts once the slot is held, block CA1a). The `heavy.sh` calls inside `test:py`
  then reuse that slot at once, so NC2b's outer `timeout 130 mise run test:py` no longer counts a wait behind other
  jobs (revision 1's prototype run exited 124 that way). NC2c's own heavy calls use the same `--timeout` form.
- **checkinstant**: the check instant and its PTO, logged and used.
  - Logged: `TestLinkFigureCarriesCheckInstant` (p2p) and `TestLinkFigureLogLine` (app, `-tags server`), each
    required to have run and passed. The app test passes on a tree that logs the old line, so `checkinstant` also
    greps its expected line for `check=<Unix ms> pto=<ms>`.
  - Used: the « no figure » fixture, reconstructed as NC2b's `replay` does, with exact PTO updates on BA and, per case,
    each BA figure's `e` and `pto`:
    1. pulses of 5000 ms for 0.1 s between consecutive figures (100-140 s), figures checked 2 ms before their log
       line with 100 ms: every bracket misses the pulses, and the short steps are the fixture's own (113.221-117.221);
    2. the same pulses without check instants: every 1 s bracket holds one, and 120.221 and 121.221 are short too;
    3. updates a flat 100 ms, the figures at 118-120 s logged with 5000 ms (the PTO fell before the check): 119.221
       and 120.221 are short, from the logged PTO alone;
    4. a logged PTO of 1500 ms at 100-125 s, figures checked 0.5 s before their log line: 118.221 is short, anchored
       at c;
    5. a logged PTO of 2500 ms at 100-110 s, figures checked on the whole second before their log line (whole ms, as
       a real check instant): 109.221, 110.221 and 111.221 are short, a set that ε = 0, the anchor at the log line
       and ρ from the updates each change.
  - Each verdict passes, and its BA short set equals the gate's own arithmetic (NC2b's, per figure: a_j = c_j + ε and
    ρ_j = p_j + ε when every figure carries both, else a_j = f_j and ρ_j = PTO over `[f_j − 1, f_j]`). The five sets
    are pinned.
- **companion**: NC2m green, with hashes equal to this tree's.
- **candidate**: rule G-4, `candidate_run.py NC2c`.
- **artefact**: NC2b's `artefact` checks, on the candidate run's `netsim-c5` files. Per direction, in addition:
  - `pto_updates` has at least 30 changes, with non-decreasing instants and whole ms ≥ 26;
  - every figure carries `e` and a whole-ms `pto` ≥ 27 ms, and none is checked after its log line;
  - printed: the largest log delay, and how many figures compared a PTO other than the updates' value at `e` (the gap
    of finding 1, measured live).

**Named tests** (red at step 1, written then):
- `Rule.test_pto_updates`: the reducer's exact updates on the edited qlog pair.
- `Rule.test_check_instant`, all on one log with figures checked 0.2 s before their log line, in literal values:
  - a checked figure is anchored at c + ε (40.301, not the log line 40.5) with ρ = p + ε (0.101);
  - a pulse between figures widens every unchecked bracket (ρ = 5 s), and the checked windows end at 40-41 s, against
    35-41 s unchecked;
  - a logged PTO above the updates' value at c gives ρ = 3.001, and one below a pulse at c gives 0.101: the logged one;
  - R, the reach of the possibly hidden samples, counts a logged PTO above every update (9 s);
  - one figure without `e` or without `pto`, or no `pto` at all, sends the whole log back to the 1 s brackets.
- `TestLinkFigureCarriesCheckInstant` (p2p, synctest): every figure step carries `Checked`, equal to `At` (time does
  not move inside the critical section) and after the start, and `CheckedPTO`, whole ms and at least 27 ms
  (kGranularity + max_ack_delay).
- `TestLinkFigureLogLine` (app): the line ends with `check=<Unix ms> pto=<ms>`.

**Mutants** (each run on the prototype, report « NC2c revision 1 »).
- The model's log without check instants: killed by `model` (1 and 14 short steps, measured).
- The verdict ignoring `e` and `pto`: killed by `checkinstant` (case 1 gives case 2's set) and `Rule.test_check_instant`.
- ρ read from the updates around c instead of the logged PTO (the draft's design): killed by `checkinstant` case 3 and
  the test.
- ρ the larger of the logged PTO and the updates' value: killed by `Rule.test_check_instant` (the pulse at c).
- ρ = p without ε: killed by `Rule.test_check_instant` (literal 0.101).
- R without the logged PTOs: killed by `Rule.test_check_instant` (R = 9.0 from a logged 9 s).
- The anchor at the log line instead of c: killed by `checkinstant` cases 4 and 5, and the test.
- ε dropped (0): killed by `checkinstant` case 5 and the test (literal 40.301 and 0.101).
- In the product, the check instant a constant (`pc.ps.t0`) or the PTO zero: killed by
  `TestLinkFigureCarriesCheckInstant`.
- The check instant taken at the log's `time.Now()` instead of the Host's `now`: equivalent under synctest, since time
  does not move between them, so it is pinned by `structure`.
- `pto_updates` misread (receiver, partial event, reference fraction): killed by `reducer`.
- The log line without `check` or `pto`, or writing another field (`s.At` for `s.Checked`): killed by `structure`
  (the fields named) and by `TestLinkFigureLogLine`, whose expected line `checkinstant` greps.

**Freeze preconditions.**
- Every criterion is run verbatim once on the implementation's tree, without check instants, and on the prototype
  (report « NC2c draft »).
- The G-rules are checked. Caps sum to 2660 s of 3000 s.
- On the implemented tree alone, before NC2m, as in NC2b: `c5model_test.py` within 800 s, `scale` within 600 s, `model`
  within 540 s.

## Order with NC2 and NC2m

As NC2b's, with NC2c in its place: NC2 and NC2c share one candidate run and merge together, and NC2m runs after NC2c's
code. Before the candidate run, the integrator commits gate-guard overrides for every changed file a frozen gate names:
- `c5model.py`, named by NC1, NC2, NC2b and NC2m;
- `c5model_test.py`, named by the same and by C5S and NC1m;
- `netsim.spec.ts`, named by NC2 and twelve others;
- `linklog_server.go`, named by NC1.

## Residuals

- NC2b's residual « a log line more than 1 s after its step 3.6 check » is **removed** for records with check instants
  and PTOs. It stays for records without them (fallback) → NC2c.
- A wall-clock jump during a netsim run would misalign c_k with the steps' clock. That is a premise of scenario 5 (one
  host kernel); `artefact` checks that no figure is checked after its log line → NC2c. The qlog clock no longer enters a
  logged figure's bracket, only the hidden samples' and the fallback's.
- NC2b's other residuals carry over unchanged, each with its block tag in NC2b's plan (« Residuals ») → NC2c.
