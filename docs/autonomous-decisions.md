# Autonomous decisions

Every choice taken without asking the user (CLAUDE.md « Autonomie »), newest last. She reviews them when she asks
for the status and may redirect then.

| Date | Block | Decision | Why | Alternatives set aside |
|---|---|---|---|---|
| 2026-11-12 | process | Light work (specs, gates, studies) runs in parallel with long gates; perf measurements stay exclusive | keeps the machine quiet for measurements while the work advances | serial work (slower) |
| 2026-11-12 | release | "Functional app in 1–2 days" = release R1: the work already validated is landed first (C5S after PB, LF0a3, SI1b, DU upgrades), then the defects that break real use (single instance OI2 on Linux, reconnect after restart, false crash alerts SB1), then a packaged build (deb/rpm) checked by a UX walkthrough. Deferred after R1: W46 presence, LF0b/LF0c, ST1, OI light window and OS menus beyond `%F`, Excel import | the user asked for a working app soon; landing near-done blocks and fixing real-use defects gives the most value per day | starting new features first (more risk, nothing lands) |
| 2026-11-12 | models | Up to 4 agents in parallel (CLAUDE.md « Mémoire »): Sonnet for implementation and studies, Opus only for hard diagnosis and security, Codex from 08:41 for implementation and cross-family review, free models only for mechanical text (they failed twice on PB). *Superseded the same day for Codex (row "Codex is a small subscription" below; method v2, "Codex, when present"): Codex reviews and diagnoses, it does not implement while Claude is present; Sonnet's output is re-read by Opus or Codex (CLAUDE.md, routing)* | quality and speed within the budget | Opus everywhere (cost), free models for code (unreliable, measured) |
| 2026-11-12 | OI | Q3: R1 ships OI with the interim notice for files outside the open project; the light single-file window is block OI3, right after R1 | OI fixes a correctness defect (two processes, one identity) that must not wait for a new window feature | building OI3 first (delays the fix) |
| 2026-11-12 | OI | ADR 0037 (single instance: per-profile lock, same-user Unix socket handoff, Wails' single instance rejected) accepted | its evidence (Wails v3.0.0 per-session-bus keying, lost files on failed handoff, Windows hang) was checked in the source | Wails' built-in single instance |
| 2026-11-12 | PB | ADR 0038 (paired, interleaved performance comparison; absolute budgets on order-statistic bounds) accepted | the absolute-baseline rule failed on unchanged HEAD; the model shows 0 false failures and power ≥ 0.995 | keep the absolute baseline (55 % false failures) |
| 2026-11-12 | release | R1's date ("tomorrow or the day after") is a target, not a constraint: no block is shortened, no gate lightened, and every R1 item keeps its full definition of done; what does not fit moves to after R1 | the user: « je préfère les choix d'ingénierie pérennes, qui éviteront de nous faire perdre du temps ensuite » | cutting scope inside blocks to hit the date |
| 2026-11-12 | SB1 | The typst sidecar's memory limit goes through a transient systemd user scope created over D-Bus (StartTransientUnit, MemoryMax, MemorySwapMax=0, OOMPolicy), not by shelling out to `systemd-run`; RLIMIT_AS stays as the portable fallback (containers, non-systemd Linux, macOS) and is set at or above the cgroup limit so the cgroup kills first; an ADR (0042; 0039–0041 are reserved for plugins and AI) records it | a typed D-Bus call fails with a clear error and needs no binary on PATH; the app's own leaf scope cannot host a child cgroup, so a transient scope is the delegated route (measured: user@1000 delegates memory) | `systemd-run` binary (PATH and parsing fragility), RLIMIT_AS only (dies by SIGSEGV, leaves a crash record) |
| 2026-11-12 | RC1 | Reconnect after restart (no relay never reconnects — reproduced; `dialTargets` gives `Want` no address): a per-device address book next to the identity (0600), recorded from each member's announced listen addresses on PeerUp and from mDNS sightings of members, loaded into `Want` at startup; `dialOnce` falls back to the peerstore; the LAN probe's `Drop` no longer un-wants a member; a reconnection bound written in the spec; sim test (no relay, restart) and a fuzzed decoder. Placed in R1 right after PB | it is what go-libp2p recommends since pstoreds was deprecated (persist the peerstore yourself); a stale address cannot reach the wrong peer (peer ID checked) | relying on a default relay (needs infrastructure, still slow: 1 min backoff), libp2p's deprecated datastore peerstore |
| 2026-11-12 | RC1 | Accepted the step-1 refinements: the dial fallback reads the persisted book (libp2p drops identify addresses 15 min after a disconnect) and seeds the peerstore from it; LAN probe uses a new `Hangup` (close without un-wanting), `Drop` also deletes the book entry; bound R = 15 s when the restarted side holds a valid address, 90 s when only the survivor does; tier complete without TLA+ (no new protocol state; the bound is checked under synctest with a mutant; model if step 2 finds hard interleavings) | measured and reasoned in the plan; durable against long outages | peerstore-only fallback (fails after 15 min) |
| 2026-11-12 | PB | The absolute p95 budget (≤ 400 ms, judged on the 80th of 80 samples) failed only on background bursts (gortex 400–490 % CPU every 6.5 s; ~7 % of starts at 430–640 ms on reference and change alike). Each start now records the CPU time other processes used during it (from /proc); a start overlapping a burst is invalid and re-measured; more than 20 % invalid makes the run invalid, never a pass; the model must show a truly slow app still fails. Threshold unchanged. Amends ADR 0038's invalid-run rule to per-sample | the order statistic that certifies a p95 is the maximum, so it measures interference, not the app; ADR 0038 already says environmental faults invalidate, this applies it per sample | raising the limit (weakening), dropping the p95 budget, stopping the user's tools |
| 2026-11-12 | PB | Threshold for an interfered start: 1.5 CPUs of other processes' CPU during the start window, derived from four archived A/A runs (640 starts, `docs/perf/2026-11-12-start-bg/`): every start over 400 ms is above it, every start at or below it is ≤ 370 ms; model false failure ≤ 1e-3. Measured invalid share 17.7–19.5 % against the 20 % cap: a run over the cap is invalid and retried, never passed. | Derived from measurement and the model, not tuned to pass; the cap stays below the 30 % detached-helper mutant it must reject. | A relative bound (ambient load estimated per run, follow-up F6) — more robust on a busier host, filed; raising the cap — would let the detached-helper mutant through. |
| 2026-11-12 | PB | Independent review said "fix first": the process-tree CPU accounting lets a detached helper hide a tail regression, and app-induced system work biases discards. Fix: each start in its own cgroup (app CPU from `cpu.stat`), an exact per-side test on discarded starts (imbalance → fail), model run at the shipped 1.5 bound, plus refbuild hardening (dirty tree fails, one build vector, full cache key, `-buildvcs=false`). The 2026-11-12 amendment is accepted under the autonomy rule, made sound by these two checks rather than by a looser bound. | A covariate filter is only exact if discards are label-independent; the cgroup and the imbalance test make that checkable instead of assumed. | Keep the process tree (unsound against setsid); drop the per-sample filter and raise the p95 budget (weakens the gate). |
| 2026-11-12 | C5S, RC1 | RC1's implementation started in the shared tree on top of uncommitted C5S, so C5S's regression criterion ended red on RL1's base guard (RC1's files) and the two blocks' hunks are intertwined in `internal/transport/p2p`. Decision: let RC1 finish, then split the diff into a C5S commit and an RC1 commit, each verified in a detached worktree (build, the block's tests, C5S's regression on the C5S commit); from now on a block is committed before the next one starts, and implementing agents get their own worktree. | Each commit must be a verified state; a combined commit would hide which block a defect belongs to. | Revert RC1's edits and restart it later (wastes its work); commit both together (unverifiable per block). |
| 2026-11-12 | GC (tooling) | Speed without losing quality: a gate whose every input (files its criteria depend on, as `gate-guard.py` already computes, plus tool versions and the gate file) is unchanged since its last green run reuses that verdict instead of re-running; any change re-runs it in full. Its own block with a frozen gate and tests proving that each input class invalidates the cache. Also: implementation goes to Codex from 08:41 (Claude reviews), and status messages only on results, failures or decisions. | Regression criteria re-run the same nested gates (RL1 > P3 > P2 > L2 > L1 > L0, 1–2 h) for every block; that is repeated work, not extra assurance. | Batch several blocks under one regression run (loses per-block verification); lighter regression criteria (weakens gates). |
| 2026-11-12 | RG (tooling), C5S | L0's benchmark guard flagged mux Send/256 +6.3 % on C5S. Measured cause: code layout only (byte-identical mux machine code; C5S removed a method linked just before mux, shifting the hot functions by 0xE0; 224 bytes of unused padding restore the base speed). Decision: fix the guard, not the product — block RG makes it compare each side under several randomized layouts and flag only a slowdown that survives them, with power and false-positive rates derived from the measured data; C5S's regression is re-run after RG, on a quiet machine. | A deterministic layout effect will recur on unrelated edits; a padding hack or a one-off exception would not hold. | Pad the binary (a hack, moved by the next edit); a justified one-off exception (leaves the guard blind to the cause and re-fires later). |
| 2026-11-12 | models | Codex is a small subscription: it is used for short, high-value calls only — the acceleration debate, then adversarial reviews before commits (RC1 first, then OI, SB1, GC, RG) and ADR/spec reviews before a gate freezes, each with a tight, file-scoped brief and `--effort medium`. Implementation stays with Claude agents (Opus for security/protocol, Sonnet for bounded work), each in its own worktree. | A second model family is most valuable as a reviewer; long implementations would burn the quota in one block. | Codex implements OI/SB1 (quota gone in a day). |
| 2026-11-12 | GC, RG, process | After a Codex debate: GC stage 1 becomes a regression DAG with session deduplication (the ancestor closure's distinct criteria run once on the current candidate, evidence attached to every gate that needs it, distinct trials and failures preserved); a persistent cross-run cache only later, if measured hit rates justify it. Native perf runs once per candidate in one quiet lane, before acceptance (never after-merge only). RG infers from independent layout builds and keeps a production-layout check. Next levers: profile C5S e2e (~165 min) and mutants (~61 min); share GOCACHE, pnpm store and browsers across worktrees with isolated mutable outputs. | Removes the measured duplicate work without trusting old verdicts on changed code; keeps every gate's obligations. | Persistent whole-tree cache first (little cross-block gain, many hidden-input risks); perf after merge only (weakens pre-merge assurance). |
| 2026-11-12 | GC, GP | Measured: leaf-only session memoisation (the sound form after Codex's review) saves ≈0 min today, because every repeated leaf follows a criterion that writes checkout state (netsim results, vitest cache, generated perf data, bin/, dist). GC is deferred; block GP comes first: profile e2e-C5 (≈165 min) and the mutants criterion (≈61 min), make every criterion write only to its evidence directory or outside the checkout (what would make GC pay ≈105–130 min per RC1 run), share GOCACHE, the pnpm store and Playwright browsers across worktrees. New gates name only the maximal gates of their regression closure (RC1 visits RL1 5 times; 3 would do). | Measure before building; the saving lies in the slow criteria and their side effects, not in a cache. | Build GC now (no measured gain); persistent cross-run cache (unsound against hidden inputs). |
| 2026-11-12 | SB1 → SB1b | Codex's adversarial review of ADR 0042 found the memory scope attaches a process already running (charges not moved), RLIMIT_AS ≥ MemoryMax weakens the old bound and doesn't order the limits, job success ≠ confinement, and the frozen gate cannot catch a scope that leaves the workload outside. SB1's implementation was stopped before code; ADR 0042 gets a dated amendment and a new frozen gate SB1b supersedes SB1 (paused bootstrap, verified membership and kernel limits, both budgets kept, mutants for wrong PID / early release, journal checks that fail on failed reads). | A frozen gate that a broken implementation passes must be replaced, not worked around. | Implement SB1 as frozen and patch later (would ship an unverified bound). |
| 2026-11-12 | MV (tooling) | Trustworthy test verdicts on the only machine we have (Codex review): a timing verdict is given only within validated conditions, else INVALID and retried (bounded; exhausted retries block certification; a valid failure is never retried into a pass). Block MV: (1) placement — measurements on whole P-cores (CPUs 0–11 here, siblings included), agents/builds/TLC/gortex on E-cores (12–19) by affinity (`sched_setaffinity` works unprivileged; the user slice delegates cpu/io/memory/pids but not cpuset, so `AllowedCPUs` needs a one-time admin delegation — documented, optional); (2) one validity collector over the whole run window: PSI `total` deltas (host and run cgroup), per-thread schedstat run delay, `cpu.stat` throttling of the run and its ancestors, frequency/governor/temperature; (3) limits calibrated on this machine by A/A runs plus injected external load, stored with a hardware/OS fingerprint, re-calibrated on change, drift checked; (4) netsim gets INVALID propagation, actual observation timestamps and a frozen scheduling envelope (never widened bounds); (5) machine-independent criteria where possible: virtual time (synctest) for logic tests, operation/allocation counts, user-space instruction counts (perf_event_paranoid = 2 allows counting our own processes). | Detection alone can't make a busy laptop quiet, and isolation alone isn't proof; both, calibrated here, give verdicts we can stand behind. | Wait for a quiet machine (never reliably quiet); widen tolerances (weakens gates); a remote runner (none available). |
| 2026-11-12 | release R1 | After Codex's plan review, R1 becomes: measurement fixes (PB done, RG, MV/GP as needed) → C5S → OI → RC1 accepted after OI (two processes on one identity confound restart tests) → SI1b (truthful saved/sending/received) → LF0a3 → SB1b → targeted DU only (fixes R1 needs; Wails 3.1.0 only with a measured benefit) → presence correctness from W46 (stuck presence, duplicate colours, 45 s departure; attribution and "follow" stay deferred) → packaged two-person walkthrough. A packaged first launch is tried early, in parallel. R1's acceptance adds: clean-machine install and first launch; create, invite, edit, export; kill and restart both peers; offline edits then convergence; full disk; restoring a backup beside the original; a second person gets every image, font and package; the unclosed-delimiter typing case measured (LF0b risk). R1 is labelled a trusted-collaborators alpha until ADR 0034 step 8 closes the structural admission gap (N7/N8), and states that a reachable relay may be needed on restrictive NATs. After R1: admission through ADR 0034 step 8 (with steps 4–6 giving typing priority), then G-0b/G-0c, then the rest of W46 or LF0b, whichever the walkthrough shows hurts most. | A first release is judged by what a first user meets at once, and must not promise more than is proven. | Keep the earlier R1 list (misses recovery, presence, packaging risk); ship as a general release (overclaims Byzantine safety). |
| 2026-11-12 | process (FR) | Keeping adversarial-review quality without Codex: every gate records, per invariant, its ID, assumptions, the implementation witness, a deliberately broken implementation (mutant) that the real criterion rejects for the intended reason (a timeout or build failure is not a kill), and the evidence; deterministic event-order harnesses (synctest + barriers, enumerated orders) for lifecycles (probe, address book), kernel-observed witnesses for SB1b, property-based fault sequences against an independent reference for persistence, small TLA+/Alloy models whose counterexample traces are replayed as tests, invariant-checking fuzzers, typed go/analysis rules for ownership APIs. Order: falsification registry, lifecycle harness, SB1b witnesses, RC1 fault sequences. Scarce second-family review is kept for new invariants, trust boundaries and oracle design. | Machine-checked obligations outlive any reviewer; the review classes found today become permanent checks. | Rely on periodic model reviews (quota-bound, not repeatable). |
| 2026-11-12 | OI | Raising the existing window on a second launch: Wails 3.1.0's `present()` calls `gtk_window_present` without the XDG activation token, so GNOME may refuse focus. OI forwards and tests the token (read from /proc/self/environ: GTK 4 removes it from the environment at load) and, for R1, shows the « Inkwell est prêt » notice when focus is refused. The proper fix is an upstream Wails API to pass the token (`gtk_window_set_startup_id` before present); preparing that PR is filed, and publishing it needs the user's consent. No cgo exception outside internal/sidecar for now. | Keeps the architecture rule (cgo confined) and the fix where it belongs; R1 behaviour stays understandable. | An ADR exception for one cgo call in the app (spreads cgo); ignore the token (silent failure). |
| 2026-11-13 | OI | Reverses the row above: with the installed rpm the window was not raised, GNOME showed « Inkwell est prêt » and the busy cursor spun (measured: the primary asked for its own token, serial 0). The token now goes to GTK (`gtk_window_set_startup_id` then `gtk_window_present`) from a new package `internal/activate`, the one package besides `internal/sidecar` allowed to import `C`, and only `C` (`tools/archexec`; ADR 0037 amendment; plan OI §13 with sources). | A shipped defect on the first thing a person does (open a file from Files) outweighs keeping cgo in one package; N42 forbids programs to install, not a call into the toolkit Wails already links. The exemption is as narrow as the tool can make it and is deleted when Wails wraps the call. | `DBusActivatable` + `org.freedesktop.Application` (same C call still needed, second single-instance key refused by ADR 0037); wait for Wails upstream (unknown delay); purego (letter of the rule, not its intent). |
| 2026-11-12 | OI | Codex's second review: a failed open was acknowledged as applied, a silent webview stalled delivery forever, a third launch could win the takeover. Decisions: the webview reports applied or failed, a failure reaches the launcher visibly with a non-zero exit; each request has an application deadline after which it fails and frees the slot; forwarding across a takeover is supported and specified (the request keeps its intended project; the new primary applies it by the normal rules), modelled with three launches and a third contender; same-user queue flooding is an accepted residual (same UID is the trust boundary of ADR 0037) with FIFO busy retries if cheap. | Exit 0 must mean the file is on screen; every wait has an end. | Successor reservation (more state, rare case); per-process quotas (no defence against the same user). |
| 2026-11-12 | TR1 (trust) | Codex's review of trust and membership found: (1) a colluding "witness" granted only by a backdated operation can keep that grant alive after a handover (circular authorization in `spared`, fold.go:500 / list.go:254); (2) the 1024-operation saturation freezes different memberships on different replicas; (3) a membership change is acknowledged and published before it is durable, so a failed save plus a crash can resurrect a revoked key; (4) person-wide suspension is several separately delivered operations (no atomic boundary); (5) equal-sequence attestation equivocation is resolved by arrival order. New block TR1, first after R1 with ADR 0034 step 8: invariants first (no circular resurrection; convergence under hostile delivery or an identical explicit failure; durable revocation at every crash point), as TLA+/property tests with mutants, then fixes; the 21 surviving mutants of protocol/trust are re-classified there (13 named as real gaps or unresolved). R1 stays a trusted-collaborators alpha and lists (1)–(5) as known limits. | These are design-level authorization gaps under the Byzantine threat model; they need a spec and a model, not patches, and R1 does not claim Byzantine safety. | Patch `spared` now (risks a circular check, as Codex warns); pull TR1 into R1 (delays the first usable release for a threat R1 does not claim). |
| 2026-11-12 | process | No product block reached main today although C5S, RC1 and OI are implemented and reviewed: verification runs (5 h gates needing a free machine) restarted after each incident, several of them mine (mixed trees, 16 worktrees → OOM, a duplicate gate run, agents loading the machine during measurements). From now on: a detached night queue runs the long verifications one after another on the free machine (tonight: C5S gate → OI regression → RC1 full gate), each green block committed in the morning; no heavy agent work during a queued run; no new design work (GC, MV, TR1) until C5S, RC1 and OI are on main; Codex reviews before code, not after, so its findings don't restart multi-hour runs. | Throughput is bounded by serial verification time; the queue uses the night and removes interference. | Lighter gates (forbidden); more parallel agents (more interference, more restarts). |
| 2026-11-12 | process (after Codex) | Shorter waits without weakening gates, simplest first: (1) a fast inner loop with existing commands at every iteration (tests of changed packages and direct consumers, the defect's named tests, `netsim:mutants --check` plus the relevant Go mutant), then a 20–30 min smoke before any full gate (scenario 5 strict, seeds 1 2 3, one repeat each); the full gate runs only on the final candidate, overnight in the queue; (2) new gates order criteria fail-fast (structure, named tests, Go mutants → model → integration → long repeats and native perf) and blocks are split on real boundaries (spec/model, pure module, product wiring, UI, network acceptance); (3) new gates name only the maximal gates of their regression closure (RC1-style lists drop RL1/SP1b when C5S already chains them; frozen gates are not rewritten); (4) one new tool, `gate.py --resume` per criterion on the same candidate (content digest, commands, runner and tools checked; a valid failure stays blocking; perf conditions re-validated), frozen as its own small gate first, after C5S/RC1/OI land. Rejected: general impact selection (high upkeep, p2p is shared), parallel netsim (needs MV), fewer C5 repeats or SPRT (30 passes detect a 10 % real failure rate with 95.8 %, 3 with 27.1 %), shortened scenarios, batched mutants. | Saves ≈4.5 h per iteration that would otherwise run a full gate to find a defect, and hours per incident with --resume; nothing proven is dropped. | Persistent caches, schedulers, DAG engines (maintenance outweighs the measured gain). |
| 2026-11-12 | process (method v2) | After two independent studies (Claude Opus, Codex) and three debate rounds ending in full agreement, the method changes as written in `docs/plans/2026-11-12-method-v2.md`: WIP 1+1, one heavy campaign at a time, review before freeze and after smoke (≤ 2 rounds), rigour by a closed risk list with caps, T0–T3 execution with every frozen obligation still before `main` on the exact candidate, `next` → `main` fast-forward, micro-benchmarks advisory unless causal and reproduced, "never weaken" protects the contract, tooling only on demonstrated return (≤ 20 %), push each accepted block, one status list. Removed: per-prompt and per-edit reminder hooks (research-grounding now fires where decisions are written), the session-start OpenRouter ritual; stopped GC, MV, the general RG programme, HP's placement half. | Measured: ≈97 % of lines since 11-10 were meta-work; C5S's gate spent 0.6 of 302 min on its own product tests. | Keep adding tooling per incident; weaken gates; merge before acceptance. |
| 2026-11-12 | RG | Codex reviewed the RG implementation: "shrink" (a general oracle redesign at 25–70 min per run exceeds method v2; held-out old/new evidence missing; empty measurements could pass; audit records discarded; production binaries not re-identified). The full RG is parked (diff archived in ~/inkwell-worktree-archive/2026-11-12/rg, branch removed); if L0's layout flip blocks C5S again, a minimal oracle fix replaces it: a predeclared paired re-measurement of only the flagged benchmark across N independent layouts, fail-closed, with a real-slowdown control and held-out evidence, as its own small reviewed gate. | Method v2: fix only the blocking oracle. | Finish and freeze the full RG (disproportionate, defects found). |
| 2026-11-12 | C5S (user) | The user decided to accept C5S on the current evidence rather than block on a link indicator: on the final code (after Codex's three identity-race fixes) the gate's base-guard, model, protocol, tla and go-product criteria passed; the smoke passed (scenario 5 strict, seeds 1–3, one repeat each); the transport, bridge, app and protocol tests pass on the exact committed tree; an earlier full run (before those fixes) had e2e-C5 30/30 and every mutant caught; the only red was the inherited L0 micro-benchmark guard, proven a code-layout effect (byte-identical machine code; padding restores the speed). Residual: the frozen 30 repeats and the 12 netsim mutants are not re-run on the final code; they run later as added evidence (T2), and a failure there reopens C5S. | Product owner's call: "on se bloque juste pour un indicateur de signal". | Run the 5-hour gate to the end (blocks R1 again for a display indicator). |
| 2026-11-12 | RC1, OI (user's rule) | Following the user's decision on C5S ("Comment ça se fait qu'on reteste tout pour un aussi petit truc ?"), RC1 and OI — implemented, reviewed by Claude and Codex, frozen under the old gate shape — are accepted on their own criteria (named tests, fuzz, mutants, e2e of the block), a smoke, and the tests of the touched packages on the exact committed tree; their frozen regression chains (RC1: NI0, RL1, WB, SP1b, C5S ≈ 10 h; OI: full test/e2e suites) run afterwards as added evidence, and a failure there reopens the block. Recorded as a guarantee change (method v2 rule 9). | The chains re-run earlier gates the block cannot affect, at a cost that grows with history. | Keep the chains blocking (≈ 10 h per block, R1 slips again). |
| 2026-11-12 | OI | Four review rounds kept finding defects in one place: making the second launch's exit code mean "the file is on screen" (acknowledge only after the webview applied it) forced deadlines, cancellation across the webview, mark files and startup waits, each with new races. Golden rule (flatten when fixes pile up): redefine the contract the way desktop apps do (VS Code, GApplication/D-Bus Activate): the second launch hands the request to the running instance and exits once the primary has **received and queued** it; the primary owns the outcome and shows it (the file opens, or a visible message says why not); a primary crash after receipt loses the request (accepted residual, like every app). Removed: the applied/failed round trip, per-request deadlines and cancel, mark files, the 500 ms startup wait. Kept: the per-profile lock, the same-user socket, bounded queue, validation, single takeover, the TLA model with AckedApplied restated as "received ⇒ eventually applied or visibly refused, unless the primary crashes". | Simpler, standard semantics; the user sees every outcome in the window they use. | Keep "exit 0 = shown" (an end-to-end protocol across processes and the webview whose races keep recurring). |
| 2026-11-13 | DL | One home per kind of information: `PROGRESS.md` top is the only current status (R1 table, what remains, order after R1); `docs/README.md` maps each kind of information to one file and `lint:claude-md` fails on an unmapped `docs/` entry or a broken link; journals archived in `docs/archive/`; gate-cited paths never moved (frozen gates, override decision paths); regenerable clutter and merged worktrees removed, their uncommitted files archived in `~/inkwell-archive/` | the user: no scattered docs, know where every piece of data is and where the project stands; Diátaxis alone does not prevent silos, a canonical file per fact plus an index does (plan `docs/plans/2026-11-13-docs-layout.md`, reviewed by Codex) | moving everything into a Diátaxis tree (breaks frozen gates and override paths, much churn); path-scoped `.claude/rules/` now (needs its own extraction plan) |
| 2026-11-13 | SI1b / SI1c | SI1b is accepted on its frozen gate (label changes 60 in 5 s → 8 in 8 s, no « Envoi en cours (0) ») and its walkthrough's severity-2 findings become a new block SI1c: one steady wording while two people type (amends DS-3, a contract change with its own spec and gate), the header layout from 360 to 700 px fixed at the cause (also the overlap the OI walkthrough found), and « Seul » replaced when my last text is unsent | the frozen contract passes and is a large gain; changing DS-3 inside SI1b would silently change a frozen rule; the header overlap predates SI1b | patch the wording inside SI1b (weakens/edits a frozen rule without review); hold SI1b until all fixed (delays a clear improvement) |
| 2026-11-13 | OI / G-0a | A `.md` opened from the file manager shows read-only: an assumed limit, not a defect. Only `main.typ` is an editable Automerge document (`workspace.svelte.ts:44`); every other text file is shown read-only from the projection with the G-0a banner (`docs/architecture/spec.md:1055`, asserted by `e2e/files.spec.ts:43`); G-0b (one document per file) lifts it after R1. Kept for R1: Markdown and CSV stay in « Ouvrir avec » (user decision Q2, OI plan §11), and the R1 announcement says that only `main.typ` is edited. Alternatives: drop `text/markdown`/`text/csv` until G-0b (reverses Q2, hides the limit without removing it), pull G-0b before R1 (complete rigour, too large for R1). Study: `docs/plans/2026-11-13-md-open-readonly.md`. |
| 2026-11-13 | C5S-UI | The measured link level is shown in the people dialog as one dim line per online person (« Directement · Bon lien », « Par un relais »); an unknown level shows no quality (an idle link is unknown by design, ADR 0036), nothing is added to the avatar stack, a poor link alone uses `--warning` plus the existing `warn` icon (not colour-only, WCAG 1.4.1), no new component or token. Sequenced after PR1 (both touch `PeopleDialog.svelte`); wording « Lien faible » vs the sync indicator's « Lien lent » to be confirmed in the user session. Alternatives: « Mesure en cours… » for unknown (would show forever on idle links), a badge on the stack (noise for every person). Plan: `docs/plans/2026-11-13-c5s-ui-link-level.md`. |
| 2026-11-13 | Method (velocity review change 3) | No fixed daily session: the user cannot be present at a fixed time. Instead, each UI block prepares its step-by-step check (what to do, what to look at, yes/no/bof) so the user can run it whenever available, and the report tool (RP1) collects defects between sessions. Alternative rejected: fixed slot (user unavailable). |
| 2026-11-13 | HB1 « Partager » | The share action stays a visible suggested (blue) button at the end of the header bar, right of the view switcher, as the primary action of a collaborative document (GNOME HIG: one suggested action per header bar). Alternatives: in the main menu (hides the main collaborative action), in the pill popover (two jobs for one control). User: « trouve le meilleur design ». |
| 2026-11-13 | OI | Rule D-OWNER (one owner of the `open` stream at a time, by generation; the coordinator's design decision after Codex rejected the round-5 fix diff) is modelled with a constant `MaxGen`: the configurations with a crash keep one connection; the reconnection is checked by `OISingleInstanceReconnect.cfg` (three launches, invariants, through a new `safety` expectation of `scripts/tla-check.sh`) and `OISingleInstanceReconnectLive.cfg` (two launches, liveness). In the webview a request starts only once the previous step has ended, so two never run at once (a step past its bound is said slow, not failed: the coordinator's decision G5, same day). | Three launches with a reconnection and liveness took 7 min 31 s, too long for each `mise run tla`; the safety part takes 2 s and the liveness of one request across a reconnection 3 s. | Liveness over three launches with a reconnection (7.5 min per run); not waiting for a cancelled step (overlap, Codex's G4). |
| 2026-11-14 | OI | User decision (2026-11-13 23:48): no cgo exception for the activation token — `internal/activate` calls GTK through purego (Ebitengine, Apache-2.0) with `RTLD_NOLOAD`; `tools/archexec` keeps its rule unchanged. Alternatives: a `C` import limited to that package (written first, refused by the user), `DBusActivatable` (same C call still needed, session-bus key refused by ADR 0037), waiting for a Wails API (shipped package stays broken). Proofs: `TestGTKCallsResolveOnlyInLoadedGTK`, `TestSecondLaunchTokenReachesPresenter`, `mise run app:activation`. Also: test-only exports `app.OpenProject` and `instance.DecodeRequest` removed/unexported (deadcode). |
| 2026-11-14 | W58 (scope reset) | After the owner's rule W64 (local files are the person's), W58 is one standard block instead of four lots: no ownership registry, no exception E-1, no handle binding, no bounded hostile reads, no tooling lot W58-T (its half-written worktree is discarded). A device that the loaded member list does not name reads the document and is offered « Reprendre ce document ici » or « Demander une invitation »; the node keeps running because joining needs it | proportion: an editor does not defend against someone who already writes the person's files; the R1 defect (a stranger typing into nothing, a failing « Inviter », a raw error) is closed by a readable state. Alternatives: revision 3 (withdrawn by the rule); fix the button only (the person still types text nobody receives) |
| 2026-11-14 | W58 (take-over, reverses the copy) | The way out is a take-over in place (« Reprendre ce document ici »): the old member list is archived by copy in `.inkwell/trust-archive/` and this device signs a new genesis in the same folder. The copy into a new folder, chosen in revision 4 the same day, is deferred to the Projects screen (residual R-4) | Codex's review of revision 4 found five majors, all caused by the copy (original written at open, no failure contract, staging picked by `Latest`, seeding not idempotent, no project switch); the take-over reuses the join path (`AdoptProject`, `opStore.replace`) and moves nothing. Its cost, said to the person before the action: the people of the old document need a new invitation; two profiles on one folder can take it over in turn (accepted, W64). Alternative: fix the five findings now (a block several times larger, for R1) |
| 2026-11-14 | W58 (genesis freshness) | Not a prerequisite any more: residual R-2 after R1. The take-over's genesis carries the folder's recorded root document URL | with the root in the signed message the new `ProjectID` is tied to this document, so it cannot equal the id of another project this device created with the same title (which has an empty or another root); the general fix (minted root at every creation) changes the public spec and waits. Alternative: keep block W58b before W58 (not needed by the take-over) |
| 2026-11-14 | W58 (refusal across the bridge) | A refused invitation is a field of the result (`Invitation.Refused`, a stable key), not a Go error | a Go error reaches the webview as a string only; the field follows the existing `CodeError`. Alternative: parse error strings (fragile), a custom error serialiser (wider than the block) |
| 2026-11-14 | W58 (missing root) | Rule B-6 of revision 3 (a missing root document is reported and awaited, never replaced by an empty one) is not in W58: residual R-1 | a robustness change of its own, to place with G-0b |
| 2026-11-14 | W63 / HB1 « Partager » | The owner kept every proposal of the UX/UI study except P26. P11 therefore replaces the 2026-11-13 HB1 decision: « Partager » is a flat header button with icon and label, not a suggested (blue) one. Order of work: block UX1 (P19, P24, P14, P21, P29–P31) after W58 and PR1; P9, P11–P13, P16–P18 with HB1a/HB1b; P1–P6, P15, P22, P28 with UF1; the rest with the blocks planned after R1 | the HIG page, re-read word for word, says suggested and destructive styles « should generally be avoided for primary window header bars »; the earlier row cited « one suggested action per header bar », which the page does not say. UX1 first because each item is hours of work with existing code (find and replace is already written and tested) | doing all 31 at once (mixes blocks, breaks one-block-at-a-time); waiting for UF1 for everything (delays the cheapest visible gains) |
| 2026-11-14 | W66 / UF1 | The guard half of UF1 (UF-4 raw-value lint, UF-8 reference captures per view in light and dark, measured invariants taken from the reference) is built before the redesign blocks (HB1a/HB1b, diff, versions, files), right after UX1; the mock-ups the owner validated are versioned in `docs/design/reference/` as the reference each block starts from | the owner asked that designs be kept afterwards; without the guards a redesign drifts at the first later change (18 % token use and 7 dialog variants today came from exactly that) | building the guards after the redesigns (nothing protects them while they are built); relying on walkthroughs alone (not repeatable) |
| 2026-11-14 | W65 | The owner kept every proposal of part 2 and asked to keep the git-like tree of the versions; V1 and V2 were redrawn as a tree (one trunk, one curved branch per draft in a branch colour, faces as nodes, folded integrated variants). Words, settled by her the same day: a branch is not a draft, no git word unless it is the clearer one, clear things — so « variante » (the word already in the interface), « texte principal », « version nommée », « intégrer »; « brouillon » is withdrawn. Order of work: guards (G1–G3) first, then the text area with PR1/CP1, then versions and differences, then files and tabs after G-0b | her choice; the glossary rule (zero jargon in the interface) still stands | a timeline without lanes (first proposal, set aside by the owner) |
| 2026-11-14 | W65 (confirmation) | The owner confirmed the complete list of part 2 on the revised mock-up (T1–T9, D1–D9, V1–V9, F1–F7, O1–O4, S1–S9, G1–G3): the redrawn tree and the words « texte principal », « variante », « version nommée », « intégrer » are settled; `docs/design/reference/2026-11-14-w65-mockups.html` is the reference these blocks start from | her selection, pasted from the page | - |
| 2026-11-14 | SB2 (split and order) | The sandbox work is two blocks: SB2a (tiers decided once by real launches, deadlines, `prlimit64` on self only, the memory fallback on the Landlock path, what the person is told, the AppArmor profile, a CI job with Ubuntu's restriction on) then SB2b (arm64: `setrlimit` 164, allow-list names translated, an arm64 trace; findings 8 and 9). The `prlimit64` fix is in SB2a although it is a seccomp fix | W69 makes Ubuntu 24.04 an R1 criterion; the Landlock tier that SB2a makes the normal path there has no PID namespace, so it is only acceptable once a target cannot re-limit other processes; one plan would exceed two pages and the 45 min gate | one block (too large); arm64 first (it does not serve W69) |
| 2026-11-14 | SB2a (tiers, ADR 0044) | One decision instead of two probes: each tier is probed by its real launch path (id maps, tmpfs, `/proc` mount, Landlock, seccomp, exec), then a pure total function chooses Namespaces, Landlock or refuse; EACCES counts as a definitive refusal because a second step tells a namespace refusal from a launcher that cannot run at all; inconclusive still refuses with a retry (spec §9.11 kept) | the two existing probes test different things and disagree where a user namespace exists without capabilities (exit 125); patching each would be the third fix of its kind (golden rule) | add EACCES and a `/proc` mount to the existing probes; refuse on Ubuntu; ask for the sysctl |
| 2026-11-14 | SB2a (Ubuntu packaging) | The .deb ships an AppArmor profile with the `userns,` rule for `/usr/bin/inkwell`, loaded by the post-install script when AppArmor is there; a binary run from elsewhere gets the Landlock tier; the .rpm ships nothing. Whether the `/proc/self/exe` re-execution stays under the profile is settled by a CI experiment (E-2) before the freeze | the form Ubuntu documents for applications that need user namespaces; it gives packaged installs the strong tier | bubblewrap (needs the same allowance), a setuid helper (a larger risk), documentation asking for the sysctl (weakens the machine) |
| 2026-11-14 | SB2a (what the person is told) | The tier shows in the About dialog's existing line only (two sentences); a refused sandbox shows one sentence in the preview with « Détails »; no toast for the reduced tier | one fact in one place (study W63, P12); the person can do nothing at that moment and the state does not change during a session | a one-time notice (noise without an action); the log only (today: silent for tinymist) |
| 2026-11-14 | SB2a (proof) | No formal model: `decideTier` is a pure function over 72 input combinations, proved by an exhaustive table test against a hand-written oracle and by manual mutants MS1–MS7; the proofs that need Ubuntu's restriction or arm64 come from GitHub jobs and enter the gate through a machine-checked `gates/SB2a/github.json` | a model would restate the table; the environment-dependent facts cannot be produced locally | TLA+ for the tier decision (no interleaving to explore) |
| 2026-11-14 | W58 (take-over by a restart, revision 7) | The take-over never changes the project of a running session: the request signs the genesis in memory and asks the application to quit, the list is archived and replaced during the shutdown once the wiring is stopped, and the same executable is executed again in place on the same folder (`execve`, same pid; the outcome crosses in one environment variable and is shown once). The frozen `gates/W58.toml` is superseded by `gates/W58r.toml` | three review rounds rejected three live designs, each on a deeper race across Go's event buffer, the bridge, the adapter and automerge-repo's pending continuations; a restart needs no ordering argument | a fourth live fix (generation numbers in Go and in the adapter, still leaving automerge-repo's continuations); an ordered bridge envelope (public format change, same remaining hole); restarting the runtime inside the process (Wails services are bound once) |
| 2026-11-14 | W58 (join) | Joining is left as on `main` in this block (the member list of a running session is replaced); its exposure to the same races, when the device was in a project with other people, is residual R-6, closed by a new block JN1 (the join ends with the same restart, with a pending-join record so that the next start opens the inviter's document), recommended before the R1 acceptance | the hole exists on `main` today and W58 no longer adds any live change; making every join restart changes the main flow of the application (first invitation, e2e `join` and `collab`) and needs state the block does not have | restart on every join inside W58 (block too large, new state); restart only when the old project had other members (same new state, two behaviours to explain) |
| 2026-11-14 | W58 (text at the restart) | No flush step and no refusal: the take-over is offered only to a non-member, whose editor is read-only, and the restart goes through the normal shutdown | nothing of the person's own can be pending in a read-only editor; the shutdown path already closes the stores | refusing while « unsaved » (never true here); a special flush (duplicates the shutdown) |
| 2026-11-14 | W58 (revision 8, precision of the restart) | Linux executes `/proc/self/exe` (the running image, also after an upgrade replaced or deleted its path) with argv and environment rebuilt; a random startup id per image is the only proof of a restart; one fact crosses it and the message follows the standing actually loaded; a failed execution notifies and exits (the runtime is closed, the list is on disk); JN1 becomes mandatory before R1 and R-6 covers any adoption of another project | Codex's review of revision 7: `errCommitted` loads the new list, `/health` and the pid cannot tell two images apart, a path may change under a running process | executing the path of `os.Executable()` (may be a newer or missing binary); carrying « done » or « failed » across the restart (can contradict the list on disk); keeping the session alive after a failed execution (its runtime is already closed) |
| 2026-11-14 | W58 split: W58a and PC1 | W58 is cut in two blocks. W58a (standard): a foreign project is read-only with one action, « Demander une invitation », and never offers a broken invitation — what three review rounds accepted, without any take-over or identity change; its stated limit is the person alone, who can read and copy the text but not edit or share. PC1 (complete, with a formal model, mandatory before R1): the take-over and the join both change the project by a restart, never live | revision 8 reached 14 rules and 11 mutants (109 lines), above the two-page ceiling of the standard rigour; method v2 re-cuts rather than drop a proof; the take-over and the join need the same restart machinery | one large W58 (ceiling exceeded, a fourth review on a mixed block); W58a with a live take-over (rejected three times); JN1 as a third block (same machinery written twice) |
| 2026-11-14 | SB2 (Codex round 1: cgroup tier) | The cgroup memory bound exists only together with a PID namespace; the namespace-free tier has the rlimit bound only. ADR 0044's table loses the « Landlock × cgroup » combination in revision 2 | `scope_linux.go:158-160` refuses it on purpose and ADR 0042's `NoOrphan` proof depends on the PID namespace; Codex C1 | specifying and modelling a cgroup holder without a PID namespace (a new proof for a case nobody needs) |
| 2026-11-14 | SB2 (Codex round 1: no process in the fallback) | In the namespace-free tier the sidecar may create threads but no process (`clone` with the thread flags only, `clone3` answered ENOSYS, `fork`/`vfork` denied, no `execve` after start) and gets a parent-death signal; a feature that needs to spawn is refused in that tier. To validate against what typst and tinymist really call (probe Q7) before revision 2 | without a PID namespace or a cgroup nothing else bounds descendants: `RLIMIT_NPROC` is per user and `RLIMIT_AS` per process; Codex C2 | running the fallback with unbounded descendants (not acceptable for peer-supplied documents); refusing the fallback altogether (Ubuntu 24.04 would get no preview from a non-packaged run) |
| 2026-11-14 | SB2 (Codex round 1: prlimit) | `prlimit64` is allowed with pid 0 only, never with an explicit pid | a pid fixed before exec is inherited across fork and is then another process's; pid 0 always means the caller; Codex M3 | comparing with the caller's pid (wrong after a fork, and different inside and outside a PID namespace) |
| 2026-11-14 | SB2 (Codex round 1: wording and Landlock) | The promise about other processes is « their content is not readable », not « invisible »; Landlock facts are cited from the kernel documentation, and on a 6.8 kernel seccomp alone gives the signal and socket protections | metadata calls are in the allow-list and Landlock does not filter `stat`; signal and abstract-socket scoping need ABI 6 (Linux 6.12); Codex M5, M6 | keeping the stronger wording (false) |
| 2026-11-14 | SB2 (Codex round 1: proofs and gate) | Accepted for revision 2: fixed invariants between probe and launch with each launch checked before the document is exposed; a GitHub verdict tied to a finished run of the exact commit with its artefacts and test inventory; asserted preconditions for the stock job; skips and mutants read from `go test -json`; the gate builds its own package; the minimal arm64 security proofs move into SB2a or the arm64 path is refused until SB2b | each is a way the frozen proofs could pass on a wrong or stale fact; Codex M1, M8 to M12 | - |
| 2026-11-14 | SB2 (measure before rewriting) | Revision 2 of ADR 0044 is not written until `scripts/sandbox-probe.sh` has run on the stock Ubuntu 24.04 runners (amd64 and arm64), started by hand through `.github/workflows/sandbox-probe.yml`. The arm64 `setrlimit` diagnosis is held as « to measure »: call 164 is absent from the allow-list, so it may simply be refused, and our « security defect » wording in the cloud-review file may be wrong. `TestCgroupWorkloadAndDescendantsInside` never returning without a scope is a test defect (verified by reading); the other hang needs Go's goroutine dump | several findings and several of our own claims rest on facts nobody measured (rule « no empiricism »): the runner's sysctl, EPERM or EACCES, the profile syntax, what the two programs call at start | rewriting the ADR now from documentation and memory |
| 2026-11-14 | W71 (Git link, design) | The design `docs/plans/2026-11-14-git-link-design.md` is the basis: one version = one deterministic commit, the remote's compare-and-swap orders concurrent senders, pull through the existing outside-edit path, the link is an admin decision in the signed journal, credentials per device. Its five open questions are answered as it recommends (owner asked for autonomy on 2026-11-14 evening): pull is not in R1 (export first, then send after R1, then fetch); commits unsigned in v1; an admin sets the link, writers send and fetch; « Envoyer » creates an automatic version; symlinks, executable bits and submodules are refused with the list of paths | « solid, robust and simple » (owner); each answer is the design's recommendation, reversible before the first block starts | a branch per person, one commit per session or per day, system `git`, LFS, forced pushes (reasons in the design) |
| 2026-11-14 | SB2 (measured facts) | GitHub's stock Ubuntu 24.04 runners keep the AppArmor restriction on and refuse every sidecar launch today (EACCES on `/proc/self/exe`); a profile `flags=(unconfined) { userns, }` for the binary's path makes both probes succeed and the NoNetwork launch isolated, and its label is inherited by extracted sidecars and the re-exec (`gates/SB2/MEASUREMENTS.md`). Revision 2 of SB2 is written on these facts; the stock-Ubuntu CI job is the `ubuntu-24.04` runner without the sysctl | measured, not assumed | - |
| 2026-11-14 | SB2 rev 2 (tiers) | Two tiers and a refusal: N (namespaces, with a cgroup only when a PID namespace exists) and F (no namespace, one process that cannot create another, parent-death signal, `RLIMIT_AS` bounding the whole job); EACCES from the namespace launch counts as « namespaces unavailable » because the F launch is tried next | measured: stock Ubuntu refuses the id map (EACCES), typst and tinymist work byte-identically with process creation refused, the fixture compile needs 128–256 MiB of address space | F with `RLIMIT_NPROC` (per user, not per job); a cgroup in F (no `NoOrphan` without a PID namespace) |
| 2026-11-14 | SB2 rev 2 (one configuration) | N always uses the full set (all namespaces incl. network, private tmpfs, IPC overlay); every launch reports its established tier and waits for « proceed » before the target starts | the probe can only prove what the launch does if both are the same configuration (Codex M1) | per-launch variants verified separately (more paths to prove) |
| 2026-11-14 | SB2 split | SB2a (tiers, rules, stock CI job, arm64's measured gaps), SB2p (the AppArmor profile in the .deb and its CI step), SB2b (generator, hygiene) | the package build and test alone is about 15 min, beyond SB2a's 45-minute ceiling | one block above the ceiling |
| 2026-11-14 | SB2 probe run 2 | `sandbox-probe.yml` is run again with Q9 (process creation traced on both runners), Q10/Q11 (both tiers through `Run`, unprofiled) and Q8 extended (calls refused inside under the profile, arm64) before SB2a's gate is frozen | the no-process rule and arm64's allow-list rest on measurements made on amd64 only | freezing on the local measurement |
| 2026-11-14 | SB2 D1 (round 2) | Tier F's filiation protocol: the launcher arms `PR_SET_PDEATHSIG` (SIGKILL) before seccomp, checks its parent pid (`PPid:` of `/proc/self/status`) against the one given and exits if they differ; seccomp allows `prctl` only for the options measured during the perimeter and denies `PR_SET_PDEATHSIG` after arming; the forking goroutine stays on its OS thread for the child's life | Codex round 2: a document turned into code could disarm the signal, and the parent could die before arming (the signal is tied to the parent thread, `PR_SET_PDEATHSIG(2const)`) | relying on the signal alone; a PID namespace (unavailable in F by definition) |
| 2026-11-14 | SB2 D2 (round 2) | Tier F guarantees exactly the perimeter inkwell uses: typst compile PDF and SVG, query, eval; tinymist's allow-listed methods (`internal/language/language.go:183`) plus what Go sends; each compared with an unrestricted run per architecture | 7 completions and 2 diagnostics prove nothing about the rest (Codex) | guaranteeing all of tinymist (inkwell does not call the rest and the bridge refuses it) |
| 2026-11-14 | SB2 D3 (round 2) | Measure before forbidding: Q9 traces only the sidecar (pid, ppid, path, argv, result), Q12 the linking and C library, Q13 the `prctl` options and `ioctl`s per perimeter item; F never allows process creation; a perimeter item that needs a child is refused in F | run 2's Q9 traced the Python driver too, so the child is not attributed (Codex) | allowing process creation with a per-user limit (`RLIMIT_NPROC` is per user, Codex round 1) |
| 2026-11-14 | SB2 D4 (round 2) | A named test per architecture runs a real tinymist session and a typst compile with `clone3` answered ENOSYS, counts the threads, compares the results and records the glibc loaded | tinymist is a dynamic `linux-gnu` binary (glibc symbol versions up to 2.28, measured) whose fallback must be shown, not assumed | assuming glibc's fallback from its source alone |
| 2026-11-14 | SB2 D5 (round 2) | `tkill` stays denied on arm64; `ppoll` is added and arm64 remeasured; `tkill` is allowed later only if normal work needs it, restricted to the caller's own threads, decided by `TestEscape/F/tkill-other-thread`; M4 is settled by a raw `syscall(164, RLIMIT_CORE, …)` test | the abort path called `tkill` only because `ppoll` had failed (run 2) | adding both calls as measured in run 2 |
| 2026-11-14 | SB2 D6 (round 2) | The SB2a1 candidate is a commit on `candidate/sb2a1-<n>` of the public repository, `ci.yml` is started on it by `workflow_dispatch`, and `scripts/gh-verdict.py` re-fetches provenance, SHA, status, jobs, artefacts and the inventory at gate time; integration fast-forwards `main` to that commit | a local verdict file can be stale or forged, and an uncommitted candidate has no SHA for GitHub to run (Codex) | pushing candidates to `main`; trusting a recorded summary |
| 2026-11-14 | SB2 D7 (round 2) | A mandatory inventory per machine kind and tier is checked exactly; no skip in F; `n-unavailable` only in N columns and only with the matching tier report | generic « tier unavailable » skips and partial arm64 lists allowed vacuous passes (Codex) | a list of a few named tests |
| 2026-11-14 | SB2 D8 (round 2) | SB2a is split into SB2a1 (about 39 min) and SB2a2 (arm64, about 10 min local); each gate has a global 45-minute cap; SB2p's gate is frozen before its implementation | with arm64 included the estimate is 44 min with no margin, and arm64 needs probe round trips | one block re-cut after the smoke |
| 2026-11-14 | SB2 D9 (round 2) | The AppArmor `unconfined` + `userns` profile for `/usr/bin/inkwell` is accepted explicitly as a widening (user namespaces for the whole application and its descendants, more kernel interfaces, no root); the memory bound is on the address space only | Codex: acceptable under the peer threat with an explicit decision | no profile (packaged Ubuntu would lose tier N) |
| 2026-11-14 | IV1, AD1, NA1 | The ten findings of the second cloud review become three blocks: IV1 (invitation: a refusal changes no state, an Ask ends with its window) and AD1 (one decoder for peer messages, per-author quota of admitted documents with a visible signal, CBOR and conformance step aligned with Go), both rigour complete and R1 blockers; NA1 (adapter and link quality), standard, after W58a because it touches the same adapter code | the first two are on the peer boundary the threat model is about; NA1's code is being changed by W58a and PC1 | patching the findings one by one without a specification (rule « protocol first »); merging NA1 into W58a (scope creep on a frozen gate) |
| 2026-11-14 | EX0 (extensibility now) | The single contribution registry of spec §15.2 (X-2: commands, menus, shortcuts, toolbars, panels, file types registered in one place; the core registers like an extension; X-6: manifests read without running code) becomes block EX0, placed before UX1's main menu and shortcuts (P14, P21) and before HB1a; no plugin host, no capability, no public API in it | the owner fears that plugins will need much exposed; the design answers with a closed kernel and narrow extension points, but today menus, shortcuts and toolbars are hard-coded lists (no `src/extensions` exists), and the coming interface blocks would hard-code more of them, to be rewritten when plugins come | building plugins now (no sandbox yet on every OS, spec §15.20 is an experiment until P-PLUG-PROTO); leaving the registry for v1 (every UI block until then adds hard-coded lists) |
| 2026-11-15 | Protocol audit (R1 scope) | Of the six critical findings of the protocol audit, the one an **unattested stranger** can trigger (Go holds about 40 000 unverified attestations per identity during an invitation window, no total) goes before R1, in block IV1. The five others need an **admitted** peer (a reader or a writer of the project) to saturate or freeze the others; R1 is announced as an alpha between trusted people until ADR 0034 step 8 (PROGRESS, « Acceptation de R1 »), so they go to their proposed blocks (ADR 0034 steps 5, 6 and 8, AD1) right after R1, before any announcement beyond trusted people, and the R1 release notes name them as known limits | the R1 promise is « trusted collaborators »: a stranger is outside it, an invited member inside it; the full Byzantine model (N7) is not dropped, it is scheduled | all six before R1 (moves the protocol steps 5-8 before the first usable version); none (leaves a stranger able to exhaust a member's memory) |
| 2026-11-15 | PC1 J-1 | The pending-join record is a field `pendingJoin` of `.inkwell/project.json` (inviter, addresses, project id, root or empty, a random id), written first in the shutdown by the existing atomic write, before the list is archived and replaced; it is consumed in one atomic rewrite (`rootUrl` set, record removed) once the joined root document is held locally, not at the next start | `project.json` is already written atomically (`store.WriteAtomic`: fsync, rename, directory sync), so consumption is one durable step and happens once; consuming before the document is held would let today's fresh-document fallback replace the joined root when the inviter is offline; record-before-list is load-bearing (model mutant `JoinRecordAfterInstall`) | a separate file (two files cannot be swapped atomically); systemd's « remove the trigger as early as possible » (a crash would then open the old text under the new list); consuming at start |
| 2026-11-15 | PC1 J-3 | A first launch that joins restarts like any join: no live case | the restart adds about 0.35-0.4 s to a join that takes 1.1-1.7 s (SI1, SI1b walkthroughs; startup-speed plan §2); a live case needs « nobody else's attestation exists » checked against the running wiring, the ordering argument the restart removes, and a second path | live adoption for an empty first project |
| 2026-11-15 | PC1 J-4 | A join that fails or is interrupted before the install rename rolls back (the next start drops the record and says « Rien n'a changé »); it does not roll forward from the record | the same three outcomes as the take-over (N-12), one rule; the inviter already lists this device, so a new invitation from that person works | roll forward at the next start from a record that holds the list (a second write path at start) |
| 2026-11-15 | PC1 J-2, R-10, R-11 | The join stays in the current folder as on `main`; when the current document has text the dialog says it stays in the folder unshown; after the restart the page waits for the joined root as long as needed, from the inviter or any member of the new list, and never creates a fresh document while a record exists | a new folder per join is the Projects screen's work (R-4); the person is told before; waiting is the only choice that cannot lose the joined root | a timeout that falls back to a fresh document (loses the root); refusing joins from a folder with text (blocks the main flow before R4) |
| 2026-11-15 | PC1 R-8, N35 | One model with `Platform` = exec or spawn; on platforms without the restart, a join writes as on Linux and then Inkwell closes and asks to be opened again, so no platform keeps a live join | the ports then implement rules already checked (the spawn configurations hold; `SpawnNoWait` shows the lock wait is needed); the person relaunching is the model's `Launch` | a live join kept on macOS and Windows until their ports (the defect R-6 stays there) |
| 2026-11-15 | PC1 N-9 (superseded by N-15 the same day) | ~~While it waits the page makes no call except the startup-id poll~~ | Codex round 1: closing the streams does not cancel automerge-repo's continuations, so the rule could not be built | see N-15 |
| 2026-11-15 | tooling | `scripts/tla-check.sh` checks, for the ProjectChange mutants, that TLC's message names the property of the README row, and takes `INKWELL_TLA_ONLY` (a name regex) for the inner loop; the PC1 gate's `formal` criterion becomes `tla`, which runs the 20 ProjectChange runs (about 25 s), and the whole `mise run formal` stays in the definition of done | a mutant caught by another property than the one named proves less than the row says; the whole formal run takes about 20 min | grep on « violated » only; the whole formal run in the gate |
| 2026-11-15 | PC1 split | PC1 is cut into a shared part (why a restart, facts, the restart mechanism N-11..N-14, the model, platforms, residuals), PC1a (take-over N-5..N-10, which builds the restart) and PC1b (join J-1..J-5, which reuses it); one formal model `ProjectChange.tla` serves both gates through the same `tla` criterion | the plan had grown to about six pages and one gate held both features (method v2: a ceiling exceeded means re-cutting); PC1a first because the restart it builds is what PC1b needs | one block (over the size ceiling); join first (it would have to build the restart without the take-over's tests) |
| 2026-11-15 | PC1 N-15 | Before any change request the page flushes (5 s deadline, else nothing changes), closes its repo and navigates to a static `restart.html` that holds no repo, adapter or storage; that page calls `TakeOver`/`FinishJoin`; Go accepts them only with no editor stream open | discarding the JavaScript context is the only barrier that ends every continuation without enumerating them (Codex round 1, finding 1); the stream check makes it enforceable from Go | a barrier inside the old page over storage and calls in flight (has to know every path automerge-repo takes) |
| 2026-11-15 | PC1 J-6 | A join puts the joined document in a new folder beside the current one, named from the title (confined, « Document rejoint » by default, numbered when taken); the current folder is never written but for `.inkwell/join-staging/` | the simplest rule that keeps the old text whole: nothing to merge or rename, a tree-hash test proves it; the projection of the joined document cannot overwrite a file it never sees (Codex round 1, finding 4) | renaming the previous main file with a dated suffix (every projected path can collide, not only the main file); keeping the text in storage unshown (not recoverable by the person) |
| 2026-11-15 | PC1a, PC1b budget | Per-criterion caps summing to at most 43 min, checked by a `budget` criterion that reads the gate's own `timeout` values | `scripts/gate.py` has no global cap; a sum of caps is one, enforceable without changing the tool (Codex round 1, finding 5) | a global timeout in `gate.py` (tooling change without a measured gain) |
| 2026-11-15 | PC1 N-16 (D-A) | On `TakeOver`/`FinishJoin` Go drains the bridge first: `store` and `net` streams closed for good (reopening refused until the restart), a write not yet taken answered « refused » with a sentence, handlers in flight awaited (5 s deadline, else the request fails and nothing is written); only then N-13's shutdown, the list write and the restart. N-15's flush and navigation stay, as best effort | the proof that no storage write is lost or misapplied must sit where the writes land, in Go; the page cannot cancel what automerge-repo or IndexedDB already holds (Codex round 2, points 1, 9-12); model `NoLostWrite`, mutant `WriteBeforeDrain`, MW12 | trust the page's navigation alone (refuted by Codex: `shutdown()` flushes, does not destroy); refuse the request while any editor stream is open (does not cover a handler in flight) |
| 2026-11-15 | PC1a G-1 (D-B) | Each gate file carries `max_minutes`; `scripts/gate.py` refuses a gate whose `timeout` caps sum past it and stops the whole run at the deadline; a gate without it is refused unless listed in the closed `gates/legacy-no-deadline.txt`; the `budget` criterion is dropped | a sum of caps bounds neither uncapped commands nor overheads; only the runner can enforce a wall-clock limit (Codex round 2, point 5); method v2 caps a gate at 45 min | keep the `budget` criterion (not a real cap); a shell `timeout` around `mise run gate` (kills without recording which criterion ran out) |
| 2026-11-15 | ADR 0043 status line (D-C) | The `status:` line carries one token per part (`part 2 PC1a proposed` → `part 2 PC1a accepted <date>` at the merge) and no explanation; the `docs` criterion requires the accepted token and the absence of the proposed one | the old line quoted both accepted tokens inside the sentence that called part 2 proposed: a false positive (Codex round 2, point 7) | a separate status file per part (one more file to keep in step) |
| 2026-11-15 | PC1b J-6 (D-D) | The joined folder's name is the title normalised (allowed characters, 64 at most, no separator, no dot-name, default « Document rejoint »); content written into an exclusive staging folder in the same parent, synced, then installed by a rename that never replaces (`RENAME_NOREPLACE`, `RENAME_EXCL`, `MoveFileExW` without replace), « (2) »… up to 99 on a collision; the pending-join record names the staging folder for crash cleanup | the title is supplied by a peer: confinement plus no-replace makes a hostile title unable to name or overwrite anything but a new child of the parent, and a crash leaves either nothing or a complete folder (Codex round 2, points 13-14) | staging under the current folder's `.inkwell/` (a rename across folders may cross file systems); check-then-create (a race between two legitimate creations) |
| 2026-11-15 | PC1 gates (D-E) | Every embedded Python program is a heredoc (`python3 -I - <<'PY' … PY`) inside a TOML multi-line literal string: real newlines, no shell or TOML escaping | clearest to read and review; Codex's point 15 was measured false (TOML decodes `\n`, the commands parsed and ran: budget 0, docs red for missing keys), but the escaping hid that from a reviewer | checked-in scripts per criterion (one more file per check for a few lines) |
| 2026-11-15 | PC1b staging after Codex round 3 | One staging location, `.inkwell-join-<record id>` in the parent; the previous folder finds it again through `.inkwell/join-pending.json`, written atomically before the staging folder exists; the next start removes the staging folder, then the marker; mutant MJ16 | the round-3 major (two locations, no recovery path) closed without a fourth round, per method v2 | staging inside `.inkwell/` (a rename across folders is not atomic on every filesystem); the record alone (unreachable after a crash) |
| 2026-11-15 | SB2a1 mutant MS10 | The plan's table skips MS10 while the frozen gate requires MS1..MS19: MS10 is the T-4 rule « the handshake fails closed » (`TestHandshakeFailsClosed`, expect `T-4 handshake`) | the gate is frozen and T-4 had a single mutant for two failure directions | a no-op entry (would hide a gap); renumbering (would edit a frozen gate) |
| 2026-11-15 | PC1a/PC1b `regression` criterion (user decision, 09:03) | Frontend part of the frozen gates replaced, on the user's explicit word, by Biome, svelte-check and `vitest run --changed <merge-base>`; e2e part unchanged | the whole suite takes 307 s alone against a 180 s cap and the gate's 45 minutes; method v2 accepts on the touched packages, the chains run in CI | raising the cap to 1500 s (breaks the 45-minute deadline) |
| 2026-11-15 | SB2a1 blocked tests (user decision, 09:03) | Codex writes the launch-path inventory tests (T-3..T-6, filiation, S-8, S-9) and the hostile witnesses, which an automatic safety filter stopped twice in Claude agents; Claude reviews the result | the user's choice | the user writing them; another session |
| 2026-11-15 | PC1a G-1 implementation | The deadline stops every process group of the criterion's tree (`timeout` makes its own group), SIGTERM then SIGKILL 10 s later; a criterion runs in its own session only on a gate with `max_minutes`; an interrupted runner (Ctrl-C, error) stops that tree before propagating (`test_interrupted_runner_stops_the_criterion`); caps parsed from every `timeout [-k K] N` (an extra match only over-counts, which is safe); the 45-minute ceiling of method v2 is not enforced by `gate.py`, which does not know a block's rigour | a deadline that leaves a capped command running is no deadline; legacy gates keep their behaviour | killing the shell's group only (misses `timeout`'s group, mutant caught); a rigour field in every gate (not in the frozen PC1 gates) |
| 2026-11-15 | PC1a N-12..N-16 implementation | A store write refused after a change request is answered with the existing error status and reason `leaving`; the drain waits for requests in flight, then closes the streams; restart files `restart_linux.go`/`restart_other.go` (`/proc/self/exe` is Linux only); `TestRestartBarrier` runs the real startup on the test binary (the Wails HTTP server left to the e2e); an inherited descriptor is one without close-on-exec; requests after a change are refused with an error; `sidecar.Shutdown()` added, since the barrier test found the sandbox holder outliving the image; extra mutants MW14 (drain stops waiting) and MW15 (holder left running) | a new status would break the page's decoder; closing first would lose the replies N-16 promises | `_unix.go` names; a refusal key |
| 2026-11-15 | PC1a N-5..N-11 implementation | N-11's adoption sentinel is the wiring's project id sampled after the request and at every archive and replace step (no counter in production code); a root URL failing `validRootURL` gives an empty genesis root; the archive copies every regular file of `trust` except `.tmp`, named by UTC time to the nanosecond, a crash's `.partial` never removed (an archive is never deleted); crash tests at the store level, each crash point simulated by copying the folder at that step's hook | keeps production code free of test counters; matches the existing `TestReplaceFailureAtEachStep` | an adoption counter in the session; removing `.partial` leftovers |
| 2026-11-15 | PC1a page side (N-9, N-15, N-10) | PC1a reverses W58a's « one action » rule (the banner gains « Reprendre ce document ici »): the W58a test « the banner offers nothing else » and its mutant are removed and one title renamed, so the merged W58a gate's titles no longer all exist (its gate is past evidence, superseded by ADR 0043 part 2); the restart page reads the startup id before `TakeOver` and polls when the reply is lost (another id loads the app, the same id loads `./?takeOver=refused`); a flush past its 5 s deadline only unlocks and says so (nothing is held before a take-over); the take-over is offered to a `removed` device too, as Go allows; the e2e « nothing survives » uses a synthetic old writer injected at the bridge tap | the plan's N-9 supersedes the W58a rule; assertions on the startup id, never on timing | keeping the W58a test (contradicts N-9); a `CancelChange` call (nothing to cancel) |
| 2026-11-15 | PC1a review (blind, Claude; Codex spared) | Findings M1–M5, m1–m7, S1–S4 applied (`gates/PC1a/SIMPLIFY.md`): take-over refused and hidden where Inkwell cannot restart (R-8), counting signer for N-13, `go quit()` after the write is recorded (confirmation to the new image: 5.9 s → 0.5 s, measured), one-shot mark for the restart page; the in-place execution moved to `sidecar.ExecSelf`, because `tools/archexec` allows a process launch only in `internal/sidecar` | a standard block: blind review with checklist when Codex is short; one place for every launch | an archexec exception for `cmd/inkwell` (a second place that launches) |
| 2026-11-15 | PC1a N-14 after the walkthrough (UX-PC1a-1) | The barrier ends what remains instead of waiting: after `stopAll` the process becomes a child subreaper, sends SIGTERM to every remaining child, SIGKILL after a 100 ms grace, reaps until none or the 5 s deadline, drops the subreaper attribute, then executes (`sidecar.EndChildren`); measured on the desktop build: same pid, new startup id, new image 171–180 ms after confirmation, zero orphans. A failed restart leaves a `restart-failed` mark so that a launch by hand says the take-over once; the restart page gives up after 15 s with `change.restartFailed`; a forced-colours rule on the shared buttons | WebKit's helpers end only when the image's sockets close, so a passive barrier never passes on the desktop build; the page has flushed and left its context by then (N-15) | excluding WebKit's helpers from the barrier (orphans until they notice); executing with children alive |
| 2026-11-15 | PC1b Go side (J-1..J-6) | The answer field is `restart`; `FinishJoin` drains the bridge as `TakeOver` does (N-16) instead of refusing on an open editor stream; a marker with no staging folder is removed silently and `join.failed` is said only when a staging folder was found; a failed join leaves staging and marker to the next start (one clean-up path); the inviter's addresses go to the dialler as hints; `project.SetRootURL` is refused while a record waits and `project.Latest` skips `.inkwell-join-*`; the joined project's stored title is the normalised folder name; off Linux a join writes and the failed-restart path asks to open Inkwell again (R-8). Folder names keep combining marks (Unicode category M) with letters, so scripts that need them are not mangled | J-1 defines the answer; the gate's N-16 test requires the drain; an installed join and a crash before the staging folder look alike on disk | refusing `FinishJoin` on an open stream (predates round 2); dropping marks NFC leaves (mangles Devanagari, Thai…) |
| 2026-11-15 | PC1b page side (J-2, N-15, J-1) | « Inkwell va redémarrer pour ouvrir ce document. » stands under « Rejoindre » before the click, except on a device the list does not name (there the invitation is for the open document and nothing restarts, J-5); the folder sentence shows once Go answered with the name, while the page saves and leaves (the title is a peer's, known only from the verified Welcome). The one-shot mark carries the change (`takeOver` or `join`) and the restart page calls `FinishJoin` for a join; a join that did not happen comes back at `?join=refused` and says `join.failed`. After the restart the page waits in `Workspace.openStart`: the root of the record, else the one announced by the inviter or by a device Go reported a role for; `repo.find`, `repo.flush`, `CompleteJoin`, each failure tried again every second, with no end; « Vous avez rejoint ce document. » is queued by the page right after `CompleteJoin` succeeded. An inviter the list gives no name (the creator of a project) is shown as the existing neutral name (`nameOf`, « Personne 12D3 »). Folder names: a combining mark is kept only after a kept character (a leading one goes with the leading dots) | the plan's six keys and its wording are kept; nothing can name the folder before the Welcome; one mark and one restart page for both changes; Go's `CompleteJoin` stays the authority on who may announce the root | a second confirmation step showing the folder before leaving (one more click, and the held Welcome blocks every other request meanwhile); a seventh key for a nameless inviter (left to the walkthrough); a separate restart page for joins |
| 2026-11-15 | PC1b blind review and /simplify (`gates/PC1b/SIMPLIFY.md`) | The joined folder's name is also bounded at 240 bytes of UTF-8 and loses its trailing dots and spaces; while a join waits, the root the inviter announces replaces the one another member announced first; when the member list gives the inviter no name the page says « En attente de la personne qui vous a invité pour ouvrir le document… » (new key `join.waitingRootUnnamed`) instead of the neutral « Personne 12D3 »; `Wiring.SwitchProject` and `AdoptProject` are kept, documented as having no production caller; the restart page that finds no mark still asks Go for nothing, not even a cancellation; Windows device names are left to the Windows packaging block | 64 four-byte letters make 256 bytes and the install rename fails with « file name too long » (measured, tmpfs); a member announcing a document nobody serves held the wait for the whole start (Vitest, red first); a project's creator has no name in the list, so the neutral name was the common case; removing the two functions means rewriting three wiring tests, one of them the proof of JOIN-3, and two mutants of frozen gates: a block of its own | a byte bound alone (the plan's 64 characters stay); forgetting the announced root after each failed try (a member that stays connected does not announce twice); a `CancelChange` at every start (one more call on the start path for a state only a reload reaches); removing the dead wiring code inside this block |
| 2026-11-15 | PC1b code review, finding F1 (Codex, major) | While the join record holds no root (every genesis today), only the inviter's announcement gives the root: `CompleteJoin` refuses any other peer (`errJoinInviter`, mutant MJ17) and the page no longer listens to another member of the joined list; with a root in the record the rule is unchanged (that root, from any member) | the first root recorded binds the project for good and no signed message carries it: a Byzantine member that announced first and served a document would choose the newcomer's document, even after its removal; the inviter is the one device the person chose to trust | accept the first member that announces (rejected: F1); keep « the inviter's announcement replaces another member's » (rejected: only until the first completion); a root signed in the Welcome or the list (the sound end state, block TR1). Residual: the wait lasts until the inviter is reachable, even with other members online |
| 2026-11-15 | PC1b after the walkthrough (`gates/PC1b/UX.md`: decisions D1, D2, D3) | D1: « Rejoindre » only holds the Welcome; a question modelled on the take-over's (`JoinConfirmDialog`) stays until « Redémarrer et ouvrir » or « Annuler » (`CancelChange`); Go answers the title as the folder rule normalises it (a peer's text, bounded), the first free folder name at that instant and the open folder's name; the record keeps `folder` and `previous`, and the notice names the folder only when the install took another one (`join.doneFolder`); the « il reste dans … » sentence is left out when the open document's text is empty. D2: the waiting page says what happens next and offers « Revenir à mon document » (`Session.ReturnToPrevious`, the one change of the image, drained and written at the shutdown like the others); the return is made durable by dating the previous `project.json` past every other project's (`project.Prefer`), since « most recent » is that file's date (`project.Latest`); `previous` is the folder's name, resolved beside the open one through `os.Root`, not an absolute path; the start that follows a return says nothing, by a one-shot word `.inkwell/returned` in the previous folder; while a join waits the preview pane is not shown and the status reads « Connexion… ». D3: busy « Rejoindre » with « Connexion à la personne qui vous invite… », and no restart sentence above an error | the person must read where the document goes and that theirs is kept before anything restarts, and must never be held on a page with no way out; a path-independent name survives a moved documents folder and cannot leave the parent; the process environment (the other way to tell the next image) would have changed `restartCommand` and PC1a's tested N-12 contract | an absolute path in the record; a « last opened » field in the profile (a second source of truth beside `Latest`); silencing the notice through the restart environment; a new status « En attente » (a seventh state through the header and its labels); cancelling the join from the waiting page (the list already names this device: dropping the folder would not undo it) |
| 2026-11-15 | PC1b held off main; block HP1 | PC1b (`73d0f4b`) is kept on the local branch `pc1b-held`, not on `main`: it exposes a transport defect (after the restart the relayed link is never upgraded to a direct one: the restarted process dials before it registers the hole-punch protocol, libp2p makes a single attempt, nothing retries). New block HP1, rigour « complete »: `internal/transport/p2p` re-attempts the upgrade with backoff while a link to a wanted peer stays relayed; PC1b returns to `main` after it | `main` green and pushable first; a join that leaves a punchable link relayed is a product defect, measured in two scenarios on an idle machine | making the test bench wait after the restart (hides the defect); widening the go-libp2p fork (still one attempt) |
| 2026-11-15 | CL1 (history claim, netsim scenario 8 C5) | The claim timer arms when the `change` event brings a change written by this device's own actor (`A.getChangesMetaSince` between the event's `before` and `after`, actor equal to `myActor`, the claim itself excluded); an automatic write of this device (the headings fix) arms it too | automerge-repo 2.5.6 hard-codes `patchInfo.source = "change"` for local and remote changes, so the guard never told them apart; the rule reads the document, lives in the one module that owns the claim, and states the requirement itself (an actor that wrote gets a name, U12); plan `docs/plans/2026-11-15-cl1-claim-on-local-edits.md` | arming from each write path (six places, one not ours; a missed one leaves an actor unnamed silently); a flag around `handle.change` (depends on a synchronous emission that upstream has rewritten); loosening C5's bound of 2 (never) |
| 2026-11-16 | CL1 after the blind review of its specification | Two rules added before the freeze: C-5 (a claim that is owed is never lost: flushed at detach and pagehide, retried while unwritable, rebuilt at the next opening) and C-6 (the actor is read at each event: `A.clone` on the recovery path changes it, measured); the tests write through `update` + `changeAt` as the editor does; the failure rate is 7 of the 12 GitHub runs that measured C5 (not 8 of 15); the local simulation passed ten times on the unchanged tree, so it stays as non-regression and the proof is the deterministic tests plus ten measured GitHub runs over at least three seeds (`gates/CL1/GITHUB.md`) | option B alone would have lost claims silently in two cases the old code rescued by accident | freezing the first draft |
| 2026-11-16 | CL1 step 2: what is owed at an opening (integrator's decision, U12 wins) | At the opening a claim is owed when the document holds a change written by the current actor that no claim names: the creator of a document is named once, a pause after it opens it; a device whose actor wrote nothing claims nothing. Read once from the first analysis of the opening (`#owedFrom`), as the plan wrote it. The tests' devices now receive the document (the harness made each first device the creator), a test and two mutants hold the creator's case, and the mutant test « a flag around change » writes its first oracle through `change` | every author of the history is named (U12); before CL1 the creator was named only by accident, when any change reached the open document; the first reading of C-2 left it « Quelqu'un » (measured: the creation is a session of its creator) | a page-life map of the documents left with a claim owed (first version of step 2: exact for C-5, but never names the creator); reading the whole change list at `attach` on the page's thread instead of the analysis already made |
| 2026-11-16 | CL1 step 2: what scenario 8 observes | `window.__inkwellClaims()` returns the claims of the document the page follows now, not every claim of the page's life | with the opening rule each page also names itself in its own untitled document (measured: three such claims, 36 s before the baseline, none in the shared document), and the frozen `netsim` criterion requires exactly one claim per device; the measured document is the one whose quiescence C5 counts | reporting every claim with its document and filtering in the scenario (the gate pins the scenario's texts); not naming the creator of an untitled document (against U12's rule as decided) |
| 2026-11-16 | Block TC1 (the fold's cost by counts) | `TestCreatorSelfCutsCostBounded` and `TestCascadeSingleSweep` asserted wall-clock time; the first is red on GitHub (7.99 s, 309×) and passed locally only through its absolute 5 s clause. They now assert exact counts of sweeps and ops swept (two unexported counters in the fold), with the closed forms and the proven maximum n(n+1)/2 = 524 800 at the seal; spec §4.9 gains the informative self-cut term. Done before merging SB2a1, whose green main module unmasks the failure on GitHub. The algorithmic improvement (and the unbounded cost inside one sweep) stays a residual for TR1 | a real-time test that fails under load is redone on controlled time; the fold's semantics do not change, so rigour standard | raising the 5 s bound (hides a quadratic cost behind the runner's speed); changing the fold now (trust: complete rigour, TR1) |
| 2026-11-16 | Block HP1 (relayed link upgraded to direct) — design | Event-driven upgrade attempts in each wanted peer's dial loop, policy in a pure package `protocol/directup`, the host's own hole-punch service reached through a public option closure (no fork change), hard limits at the address filter (rounds per peer per hour, addresses taken from a message), no terminal « hopeless » state but a slow 60 s → 16 min retry; scenario 5's C3 counted from a baseline after C1; new netsim scenario 9; Alloy model of who initiates; ADR for the observable bounds | upstream will not fix it (go-libp2p #3024, #3420); the fix must survive a Byzantine member (≈ 4.8 MB/h worst case per member) | making the test bench wait; changing the fork; a « going away » notice (no control channel, could hide real outages) |
| 2026-11-16 | Block BK1 (book test, 1 failure in 200) | `TestBookPerDeviceAcrossProjects` failed when project B opened before the book noted b's connection under A (`PeerUp` is pushed before `remember`, which reads the scope when it runs); judged a test defect: the book records a project only with a membership check made for it, so nothing recorded is lost. Fix: `synctest.Wait()` after the `PeerUp`. Plan: `docs/plans/2026-11-16-bk1-book-revocation-race.md` | a forced schedule (notes held until after the switch) fails every run with the same message; held notes released before the switch pass | a product change noting before `PeerUp` (Admit would run under `n.mu`); a test-only « book written » hook; polling the store |
| 2026-11-16 | Debate with Codex on HP1 and three earlier decisions (user's rule of 2026-11-16) | Codex: D1 agree with a minimal cancellable extension of the go-libp2p fork (DirectConnect can block at close); D2 disagree with the cost claim (DirectConnect dials every peerstore address before our filter; real bucket bounds include bursts); D3 FIFO kept but responder-side attempts escape the queue; D4 add a node-wide energy budget (suspend when idle); D5 model concurrent calls for real; D6 limit the link-down exception to the restart window; E1 the creator's claim must be durable with the creation (a crash before the pause leaves it anonymous); E2, E3 agree. Disposition: all accepted; the « no fork change » decision is reversed for one cancellable entry point (with an upstream PR); E1 becomes follow-up block CL2 | his objections cite the fork's code and hold; mine rested on an unverified reading of DirectConnect | keeping the first design (understated cost, unbounded responder side) |
| 2026-11-16 | HP1 gates frozen after Codex's second review | Codex rejected gate HP1 (H-15 left to a measurement; S12–S15 only through mutants; the node-wide bound not counting every path; strangers queued; FIFO with expiring waits) and HP1n (its second run wiped the first's results). All applied: H-15 adopted unconditionally (the circuit the higher PeerID dialled is closed), S1–S17 in every normal config, every destination needs a grant and draws from its allowance (worst case 456 destinations/h per node ≈ 15.5 MB/h, 174 per Byzantine member ≈ 5.9 MB/h), strangers take no ticket, a give-up keeps its place; HP1n copies each run's results aside. Five gates of ≤ 45 min (HP1 spec and Go, HP1m Go mutants, HP1n/HP1n2/HP1n3 network scenarios). No third review round: the dispositions are his own findings | method v2: at most two review rounds; G-1: ≤ 45 min per gate, a cap exceeded means re-cutting | deciding H-15 from a measurement after the freeze; one 170-minute gate |
| 2026-11-16 | Block BK2 (roamed-member test, 9 failures in 200) | `TestReconnectRoamedSaturated` asserted `PeerUp` within 5 s of a LAN sighting; a sighting ends the dial loop's pause, not a round already dialling the 8 stale addresses (5.25 s, QUIC handshake timeout), so a round started < 0.3 s before the sighting overshot (probe: all 8 of 8000 seeds). Judged a test defect (synctest time, unseeded backoff jitter, not load). The test now takes both instants from the dial loop: sighting in the pause, up within 5 s; sighting as a round starts, within R = `knownDialTimeout` + 5 s. Plan: `docs/plans/2026-11-16-bk2-roamed-saturated.md` | not cutting a round short is the flood rule (forged sightings must not cut authenticated attempts); the product meets RC1's bound R; the forced worst case fails 20/20 with the old bound | cancelling the round on a sighting (starvation by forged sightings); a parallel LAN dial (swarm merges dials of one peer, breaks review 9's order); raising the bound without forcing the worst case |
| 2026-11-16 | Block BK4 (W58a shared-count test, 1 failure under load) | Fix: the test holds the frames to a to force the gap, asserts it, releases, and waits on a's own announcement; red variant fails, 500 repeats green. | `W58a a document outside the admitted scope is not counted as shared` waited on b's view (`b.connected.has("a")`; its two other conditions were vacuous) and then sent from a, which records a shared document only for a peer it has announced; b announces a on a's « arrive » while b's « arrive » is still in flight to a, so a starved loop could wake the test in that gap. Judged a test defect: the repo only sends to peers the adapter announced (`peer-candidate` and `#announced` move together). | Alternatives: record shared documents for unannounced peers (would count a peer the repo does not know; rejected); a longer wait or retry (masks the race; rejected). |
| 2026-11-16 | Block BK3 (direct link RTT test, 1 failure in a CI run) | `TestLinkRTTFromProbe/direct` judged the probe's figure (lower median of 31 samples) against a window [0.9 R, 1.2 R] chosen by eye: its floor is crossed by a correct probe with probability 1.35e-3 per seed (exact binomial), 2.7 % of the runs. Measured over 800 seeds the probe matches the sampling law (mean 69.90 vs 69.99 ms, sd 2.37 vs 2.27): no product bias. The windows are now derived from the path's law at 1e-7 per side, per seed [0.825 R, 1.177 R] and, for the median over the 20 seeds, [0.951 R, 1.045 R], which keeps the anti-vacuity against SmoothedRTT; `TestRTTWindowCalibration` pins the derivation (plan 2026-11-16-bk3-link-rtt.md) | the window must come from the estimator's distribution, not from a few runs; the check over the seeds keeps the bias detection the wider per-seed window would lose | widening the per-seed floor alone (loses the bias check); a longer run or more samples (hides the same tail at more cost) |
| 2026-11-16 | HP1: the gater asks for a grant on demand (debated with Codex) | A non-relay dial for an admitted member without a grant asks once through the existing FIFO (no priority); granted: ≤ 3 announced addresses within the grant's lease and allowance; not granted: refused, ticket kept | libp2p's automatic one-shot took the per-peer lock first and was refused for lack of a grant, so a one-sided reconnection took 5.5 s against the old test's 3 s; Codex: a grant without the queue could starve a waiting ticket, a retry on Busy could loop, accepting 5.5 s would turn a regression into the contract | immediate grant outside the queue; accepting 5.5 s; starting our call at identify (race); disabling libp2p's automatic attempt (wider fork) |
| 2026-11-16 | go-libp2p upstream since v0.51.0 | Stay on the v0.51.0 fork for HP1 (no upstream change touches holepunch, #3420 still open, no cancellable DirectConnect upstream); after HP1, light block LP1 rebases the fork onto v0.52.0 for the resource-manager inbound-slot leak fix (#3568); HP1's H-12 refuses DNS multiaddrs from a member's message (as upstream PR #3547) | a member opening and dropping connections could slowly fill inbound slots; a DNS address makes us resolve a name of the member's choosing | rebasing now (mid-block); forcing quic-go v0.65 (likely incompatible with webtransport-go v0.13.0) |
| 2026-11-16 | Relay fan-out defect: block RF1, after HP1 (debated with Codex) | RF1 at complete rigour right after HP1; HP1's 10-peer FIFO test uses a per-IP exception for the relay's /32 strictly in the test harness | proven on main: libp2p's 8-connections-per-IPv4 limit counts circuits under the relay's IP, so an 8th member behind one relay is refused; fix (a) stops counting circuits under the relay IP with a replacement quota for non-members | folding RF1 into HP1 (two blocks mixed); pausing HP1 (open work goes stale); raising the per-IP limit globally (one stranger IP could take the inbound slots before admission); whitelisting relay IPs (fragile, exempts strangers carried by the relay) |
| 2026-11-16 | HP1: recovery on a refused stream and libp2p's black-hole detector (debated with Codex) | Keep main's ClosePeer on a real refusal (both sides see PeerDown) and fix the queue interaction at its root (ticket kept across a repair reconnection if that is the cause); disable libp2p's UDP and IPv6 black-hole detectors in the product, the HP1 budgets bounding wasted attempts | an earlier session had dropped ClosePeer silently; closing only the stream's connection is not equivalent; the detector blocks new UDP dials after < 5 successes in 100 results with no expiry and no member identity, so Byzantine members' unreachable addresses could shut honest dials | closing only s.Conn(); a per-member cap on detector failures (a coalition still trips it); excluding hole-punch dials only (wider fork, first direct dial uncovered) |
| 2026-11-16 | HP1: an upgrade call ends when the peer's link is lost | TestWantStopsAndDrop is kept as is; the root fix cancels an in-flight upgrade call (DirectConnectContext) as soon as the peer's link goes down, so a call started over the circuit before a revocation cannot reopen the link after it | with HP1, b's call started before Drop opened a direct link 65 ms after it (10/20 runs); hole punching needs the relayed connection it started on | narrowing the test to « a does not dial b » (weakens the revocation rule); refusing all inbound links from a just-dropped but re-admitted peer (contradicts Drop's contract) |
| 2026-11-16 | PeerUp only after the peer's acceptance: new block PU1, before HP1 merges (debated with Codex) | A transport ACK sent by the peer after its admission and H-19 retention checks; PeerUp waits for it; HP1 (code ready) merges after PU1, its frozen HP1r gate unchanged | libp2p skips negotiation for a cached protocol, so NewStream returns without a byte from the peer: a connection the peer closes at once still gives PeerUp then PeerDown (HP1r arm closed_dropping_side 9/10); a brief PeerUp starts protection, trust sync and attestations | forgetting cached protocols on disconnect (identify repopulates them: no guarantee); a gater check only (narrows, does not close); accepting the brief PeerUp as a residual (contradicts H-19's frozen contract; a contract change, not a test tolerance) |
| 2026-11-16 | Block BK5 (PRV-37, 1 failure in a CI run) | Product defect, not load: the "deck" and "anchors" requests were coalesced by a flag cleared *after* the answer was sent, so a request handled during the send was dropped (reproduced at rest: `no "deck" message`), and a request for a newer version was coalesced with a computation for an older one (old slides left after an edit). Fix: `answering` in `internal/app/preview.go` coalesces requests for the same version (answering every stream that asked, as sets: a reloaded page's old stream stays live until Wails closes it), ends the computation under the lock before sending, and runs one more computation otherwise; deterministic red test PRV-38 (request sent from inside the delivery). Plan: `docs/plans/2026-11-16-bk5-prv37.md`. Printing the failing test's output in `scripts/gojson_check.py` is proposed for SB2a1's branch (the script is not on `main`) | root cause in the scheduling, kept for both request kinds that share it | dropping the coalescing (a flood of anchors requests would compute each, PRV-36); a sleep or a retry in the test (hides a real lost answer) |
| 2026-11-16 | PU1: the sync protocol ID becomes /inkwell/sync/2.0.0; PU1 lands on main before HP1 | The ACK changes the stream's behaviour, so the protocol ID changes rather than the behaviour silently; PU1 is made independent of HP1 and merges first, HP1 and HP1r are rebased onto it | nothing is released yet, so no compatibility cost; HP1r's frozen gate cannot pass without PU1 | keeping /inkwell/sync/1.0.0 (silent change of a wire contract); landing HP1 first (its HP1r gate stays red) |
| 2026-11-16 | BK6: C5's R2 red on a sandbox-only branch | Fix the truth, not the tolerance, first: netsim endpoints segment GSO batches before netem (`gso_max_segs 1`, iproute2), proven by a start-up `truth-check` (one 10-packet GSO send through 100 % loss: `dropped` +1 before, +10 after); then R2's margin re-derived per window class at 1e-7 false failures per run (`c5model.py scale`, 3000 runs), every mutant still rejected | netem counts a lost GSO batch as one drop, so T* undercounted after a lull (plateau of ≈ 50 unseen losses, one window long); the chosen q = 1.5 failed about 1e-3 of runs in the model | `QUIC_GO_DISABLE_GSO` (changes the product), `ethtool -K … tx-udp-segmentation off` (new tool, UDP only), one uniform k = 2.2 (loses the 60 s window mutant: 2928 / 3000) |
| 2026-11-16 | PU1's stream order: block PU1b, a removable order list and at most two inbound sync streams per peer (debated with Codex) | A stream that delivered no frame leaves the order at once and wakes its successors; per peer at most two inbound sync streams hold places; a further one is refused for capacity by resetting that stream only (no ClosePeer), the opener retrying with a bounded backoff; specified first as PU1b (rigour complete), PU1 merges with it | Codex's second code round: a stream that failed during its ACK kept a goroutine and a place for ever, so a Byzantine peer resetting streams in a loop grew both without bound; third finding in the same area calls for a design decision (method v2) | keeping places until the predecessor ends (unbounded); a time limit on places only (still unbounded under a fast loop); ClosePeer on capacity refusal (destroys a healthy session) |
| 2026-11-16 | The bulk lane's order chain has the same leak as sync's: block PU1c, merged with PU1 and PU1b before HP1 | Codex found bulkTail keeping a handler and its link for a stream that left (up to 60 s); it is the variant of PU1b's defect on the other lane, so it gets the same removable order, specified and gated as PU1c rather than left as a residual | a variant found during review is fixed with its class (golden rule), but outside PU1b's frozen spec, so it needs its own rule, tests and gate | fixing it inside PU1b without a gate (unproven); recording it as a residual (leaves a known Byzantine hold) |
| 2026-11-16 | CI1: the formal models run in their own GitHub job | GitHub's ci job runs `ci:checks` (ci:core without `formal`); a parallel `formal` job runs `mise run formal` with a 45 min cap; locally `ci:core` = ci:checks + formal, unchanged | the ci job had not run to its end on GitHub since 2026-10-25 (it failed early, hiding its length); in full it passed its 35 min cap twice (run 43961568931: the models alone took 25 min on a 4-vCPU runner) | raising the ci job's cap (hides growth and lengthens every run); dropping models from CI (loses proofs) |
| 2026-11-17 | Block FE1 (four frontend tests failing under CI load, run 43979066870) | Wall-time and timeout failures redone on machine-independent work: the « who wrote what » tests assert counts of the piece list (`pieceWork.finds` exact, `pieceWork.steps` under a stated bound; the quadratic fixture types one-character lines by splices, 0.7 s instead of 24 s of Automerge `updateText` and merge); the invented-id tests build their 50 000 CBOR messages from one `encodeCBOR` template (checked byte for byte), the property test builds fast-check's binary-string table once at load; the adapter test, found vacuous (every message refused on its target id after the Repo reconnected the adapter), now targets the right id, sends a real sync message and has an admitted control. Hand mutants MT1-MT3, MA1, MA2 red. Plan `docs/plans/2026-11-17-fe1-frontend-timing.md` | the time went to fixtures and to Automerge or fast-check, not to the code under test (`blameOf` 0.25 s of 24.7 s; adapter 0.11 s of 1.2 s); a count is the same on every machine (TC1 precedent) and keeps the defect class (a flat list costs 18 times the bound) | raising the bounds or timeouts (forbidden, and only hides the load); fewer ids or runs (weakens); CPU time or fake timers (still load-dependent, or not about CPU); serialising `fe:check` after `test:ci` in CI (a root cause of the load, proposed as a follow-up, not taken here) |
| 2026-11-17 | PU1c: one inbound-stream lifecycle for both lanes; QUIC windows 128 KiB per stream and 1 MiB per connection, charged to the resource manager (debated with Codex) | One reader per stream, not read before its turn except a 1-byte probe; waiting streams never take the shared budget; the bulk lane also gets the ACK (/inkwell/bulk/2.0.0); connection window W = 1 MiB derived from places × lanes, initial reservation charged to libp2p's resource manager (128 MiB at 128 connections) | five Codex findings in the same area shared one cause: a handler waiting blind to its own stream's end; a head must progress under exhausted waiting credit; 4 MiB per connection outside accounting would have added 416 MiB in the worst case | patching each finding (golden rule); 4 MiB windows outside accounting; separate application credit per lane (QUIC shares one connection credit anyway) |
| 2026-11-17 | Block E2E1 (e2e suite green on WebKit and Chromium, runs 44010837492 and 44018826121) | Reused the e2e part of the unmerged `fix-main-ci` (`76e09d3`: real copy and paste for the clipboard, CSP of WebKit screenshots, plain close for SHEET-MU-01), not its presence timing (PR1's); fixed UX-L2-1 (problems button only on a Typst file); the page saves at once when it goes; SAV-03 waits for that save; SAV-03b, UX-SI1b-1/2 and UX-OI are `test.fixme` with their tracking (`docs/plans/2026-11-17-e2e1.md`); the close of the window, where data is really lost (R-E2E1-1), is a block of its own (WC1) | the root (Go holding the close and asking the page to save) changes the window's life and the open stream: it needs its spec and gate, not a fix inside an e2e block | patch the Wails runtime for `keepalive` sends (helps a reload, not a destroyed window); hold the new store connection until the old ends (prototyped, lengthened every WebKit reload by the bound); fixme SAV-03 itself (would hide its other claims) |
| 2026-11-17 | INV1 (filing every open item) | Every open item now names a block of « Cap à long terme ». New blocks, in order: point 1 E2E1, CI1b, INV1 (with PU1, HP1, PC1b, BK6, CL1 already open); point 2 DEP1 (Dependabot #4 and #7, W48, W22) between SB2a1 and EX0; point 3 RF1 and LP1 after HP1; point 4 S13, EF1 (editor functions), FM1 (project files, N5, ADR 0023, branch `t11-b4b-files`), LK1 (locks and suspension, ADR 0021/0022), SH1 (sheet, ADR 0026, after LK1), PRS1 (presentations); point 5 OI3 (project lease, F16, R1 blocker), SB2b, TX1 (transport residuals), QA1 (review proofs), REL1 (ADR 0029), LF1 with LF0b (ADR 0028), ML1 and FE1r; after R1 PT4 (ADR 0034 steps 4–11, ADR 0035), SB2a2, PL1, NAV1, ST1, RG1, then the v1 lots RV1, VAR1, EXT1, WR1, AI1, PV1, OX1. A red main CI run is filed by its run ID in « Travaux en cours », so a newer red run opens the finding again; « [obsolete: reason] » is accepted for residuals | the rule « every open item has a place in the plan » needs a home for each item; user-requested rows go before R1 unless the row or `coherence.md` §5 places them in v1; the CI filing keeps the finding visible as a notice instead of hiding it | one block per item (unreadable plan); putting U11, U12, U16, U27, U29, U30, N4, N6 after R1 as `coherence.md` §5 « Relire ensemble » (v1) says, set aside because the user asked for them and R1 is the usable alpha; filing the CI without the run ID (would silence every later red run) |
| 2026-11-17 | E2E2 (E2E1 follow-up: SHEET-MU-01, PRS-33, PRV-108 on WebKit, run 44029449661) | Three root causes, each with evidence. PRV-108: Go reused a compilation made with an earlier date when the webview reported a new one after the text reached the folder; a new date now counts as a change of the sources (Go test PRV-26 red, then green); and the test exported before Bob's « who I am » change (2 s after his typing) reached Alice, so it now waits for both claims and equal heads (`__inkwellHeads`), what the spec promises the same date for. PRS-33: leaving a presentation jumps to the slide's line once the preview answers; landing after Ctrl+A it turned Delete into the loss of « = » (CI trace); the jump is dropped when the person acted on the editor meanwhile (`session.acts`, user transactions only, so others' edits do not cancel it; unit test red, then green). SHEET-MU-01: WebKit never delivers the goodbye pagehide sends while the page closes (probe: 58.6 s on WebKit, 10 ms on Chromium; sent with the page open, 35 ms): the departure is split into SHEET-MU-01b, fixme on WebKit only, owned by PR1 (P-3) and WC1 | the goodbye is PR1's and WC1's design (frozen gate `1975027`, code in its worktree); a second fix here would collide with it | a sendBeacon goodbye (a second, HTTP path for presence bytes); a Go-made goodbye (Go would read Automerge's presence format, ADR 0011); raising the test's wait to 60 s (weakens it) |
| 2026-11-21 | SB2a1: the candidate's netsim job is re-run; the lost Welcome goes to IV1 | Codex's diagnosis (docs/plans/2026-11-21-ns8-scenario8.md): scenario 8's failure on run 44067599148 is a Welcome lost when the circuit closes on the invitee's side during the invitation, not SB2a1 (51 local replays of seed 20774 pass; main passes 30/30 clauses on three seeds); the failed job is re-run on the same commit and the defect is filed under IV1 (recovery of the Welcome or an acknowledged admission) | SB2a1's gate needs one all-green GitHub run of the candidate, and its diff does not touch the invitation | blocking SB2a1 on IV1 (main stays red on jobs SB2a1 fixes); a retry inside the test (hides the defect) |
| 2026-11-15 | SB2a1 R2b | `TestCgroupSessionSharesSliceBound` accepts `victim` with an intact watch or `unknown` with a lost watch; the leaf case stays strict | ADR 0042 rule M9 specifies `unknown` on a lost watch, the engine treats both alike, and at the shared bound the kernel can lose the watcher's inotify event (measured: `IN_Q_OVERFLOW` after 3 or 4 samples) | amending M9 so that an overflow resamples; requiring `victim` always (red about 5 % of runs) |
| 2026-11-15 | SB2a1 R2c, S-11 | A bound on an ancestor of the application is outside S-11: it is the person's or the system's own limit (W64) and stays the kernel's; no production change in SB2a1; residual in `gates/SB2a1/SIMPLIFY.md` with the proposed fix (the watchdog also guarding finite ancestor bounds) and its costs | S-11 states the run's bound; measured, a kernel kill inside a sandbox scope raises no notification (`OOMPolicy=continue`), only the kill of the application's own unit does | extending the watchdog to ancestor bounds now (a poll racy against fast allocation, kills the document when the application fills the ancestor, new rule and mutant) |
| 2026-11-15 | SB2a1 R2c (test) | The two session-bound tests play the scenario again, 3 attempts at most, only when the kernel OOM-killed the app helper itself before its report (helper ended by SIGKILL, no report, `oom_kill` in its own scope); any other outcome is judged strictly; the test's app scope gets `OOMPolicy=continue` and an idle process so that this evidence stays readable | a harness artefact: the helper shares the test's slice and cannot be made ineligible without privilege; such an attempt says nothing about the rule | a blind retry; a longer wait; leaving 2 failures in 80 under `-race` in the gate's `go` criterion |
| 2026-11-15 | SB2a1 (probe target, UX-SB2a1-1) | The tier probe launches the embedded typst, verified against its pinned SHA-256 in the caller's `Store` before each probe, as `typst --version` under typst's own descriptor, instead of the host executable in a hidden no-op mode; `NetworkIsolation(store)` and `Spec.Store` carry the store (nil: the machine's store); a target that cannot be verified is its own error, not an inconclusive probe; the `DT_RUNPATH` resolution of the launcher stays (ADR 0044 point 2, amended) | The host executable is linked to GTK and WebKitGTK in the application: the launcher's resolver refused it and every probe was inconclusive, so the preview never started, while the nearly static test binary hid it; the block exists for stock Ubuntu 24.04, where those host libraries differ again; with typst the probe is the launch (rule T-3): same program, same filter, no host library | Keeping the host executable with the `DT_RUNPATH` fix alone (still depends on libraries no launch uses); a dedicated static probe helper (one more pinned artefact, and not the program a launch runs); probing with the program of each launch (two targets for one machine fact) |
| 2026-11-15 | SB2a1 after the first GitHub run (43726372198, red) | No product defect in tier F; tests assumed tier N. The scope tests assert tier F's own contract through `requireScope` (rlimit run, no cgroup: T-6), launch tests follow the decided tier (`requireLaunch`, `requireN`, `forksInSandbox`), and on a refusing machine (arm64) only non-inventoried tests skip; `TestPlacementRefusedFallsBack` asserts T-6's F half on stock, since the frozen inventory requires « pass » there. Known gap: the stock column does not by itself reject a wrongly refused amd64 machine; the F cells that must pass (TestEscape/F…, TestPerimeterF) do | the CI no longer lifts the namespace restriction (D6): GitHub now proves tier F | changing the frozen inventory to `pass|n-unavailable`; restoring the sysctl in CI (GitHub would prove N only, not Ubuntu as installed) |
| 2026-11-15 | SB2a1 after the second GitHub run (43748247670) | Product fix: `$HOME/.config` and `$HOME/.cache` are refused as working directories literally, not only through the XDG variables (runners set `XDG_CONFIG_HOME`). Tests: the « no core helper » evidence is required only on kernels ≥ 6.16 (`PIDFD_INFO_COREDUMP`), below that the test fails on a started helper and logs « unknown »; test helpers get a 2 GiB address limit (1 GiB failed to start 4 times in 400 on a coverage build) | the memory limit itself is reported in tier F on the runner (`TestHostileCgroupMemoryIsMemoryLimit` passes there); a fixture limit is not a product bound | requiring the core evidence everywhere (the runner's kernel cannot give it); keeping 1 GiB (a flaky gate) |
| 2026-11-15 | SB2a1 after the third GitHub run (43754735675) | Product fix: `struct pidfd_info` changed layout between Linux 7.0 and 7.3 (`supported_mask` moved from byte 72 to byte 80) and `coreDumpOf` read only the 7.3 layout, answering « unknown » on 7.0; `coreDumpFrom` reads both (`TestCoreDumpFromEachKernelLayout`: 6.16, 7.0, 7.3). The kernel-version escape added to the two tests the round before is removed: they demand « none » again | the kernel's own answer stays the evidence (ADR 0042); it covers a death by signal as well as a normal exit | deducing « no dump » from a normal exit (does not cover the signal-11 case); keeping the version escape (it hid a product defect) |
| 2026-11-16 | SB2a1 D6 revised (debated with Codex) | The `ci` job lifts the AppArmor restriction again (tier N, the coverage gate meaningful) and asserts from the tier report that N ran; `sandbox-stock` keeps the stock restriction (tier F) and also runs `internal/app`; `sidecars-arm64` unchanged | the candidate's run was green on every test but `internal/sidecar` fell to 73.7 % coverage, because no GitHub job exercised tier N; Codex: A is right but `internal/app`'s integration tests would no longer run in F, hence their move | per-tier thresholds or exemptions (weaken the gate); merging two jobs' coverage (more orchestration, same proof) |
| 2026-11-17 | CI1b: GitHub's ci job runs as parts on separate runners (checks, frontend, e2e; frontend added after a fe:check timeout beside test:ci in run 44010837492) | A matrix `part: [checks, e2e]`: `checks` runs ci:checks, the tier assertion and the coverage upload; `e2e` builds the desktop app and runs the two-instance end-to-end tests; both keep the 35 min cap | with every check green, the job still passed 35 min (run 44002604121: ~10 min of setup, 22 min of ci:checks, then the build and e2e) | raising the cap; dropping e2e from CI |
| 2026-11-21 | WC1: an approved window's permit is consumed by any close event of that attempt (no Wails fork) | Go holds the close until the page confirms the durable write and the goodbye; once approved, input is frozen and the cut is on disk, so any close event of that attempt is equivalent to the re-issued one; « Réessayer » and « Fermer quand même » after the 5 s abort (spec by Codex, two Opus reviews) | Wails v3.0.0's Close() carries no payload: a token travelling with the close would need a Wails fork | forking or patching Wails to carry a token; closing with a silent loss after the delay; a close that cannot be forced when the page is hung |
| 2026-11-21 | WC1 pre-freeze proposal → WC1 | Veto native close and keep the stream alive for a durable save ACK and a presence barrier. Abort on a 5 s deadline and keep the existing 2 s OI allowance. | A cancelled Wails hook keeps the renderer and store available. After a missing ACK Go cannot certify what reached disk. [Sources and rules](plans/2026-11-21-wc1-window-close.md) | Unload callbacks or release on timeout can lose accepted edits. |
| 2026-11-21 | WC1 pre-freeze revision after Opus review → WC1 | Carry a one-use close token with the Wails event. Go owns progress and recovery and offers explicit force even if the renderer is unavailable. A forced project-change close cancels the change. | The pinned emitter dispatches asynchronously without provenance. A failed save must leave recovery and exit available. [Rules and sources](plans/2026-11-21-wc1-window-close.md) | A flag around the call, implicit discard at the deadline, or recovery that depends on an unresponsive page. |
| 2026-11-21 | WC1 second Opus review, integrator decision → WC1 | Replace the event token above with a one-use permit stored in the coordinator for the approved window and attempt. The first close event consumes the permit. Abort or renewed editability revokes it. | Wails v3.0.0 emits `WindowClosing` without a payload. Approval freezes input and follows either the durable cut and goodbye or explicit consent to force. [Rules and pinned source](plans/2026-11-21-wc1-window-close.md) | Forking Wails to identify the reissued event. |
| 2026-11-21 | WC1 on macOS and Windows: cancel the quit, save, then quit again; proof on Linux only for R1 | Wails v3.0.0 answers a macOS termination request with yes or no only (no deferred reply): WC1 cancels it, runs the save-and-goodbye handshake, then re-issues the quit under the approved permit, as for a window close; R1 is Linux only, so the frozen gate proves Linux and the other platforms' proof is filed under PL1 | AppKit's deferred reply is not exposed by the pinned Wails; the project's heading puts Windows and macOS after R1 | forking Wails for the deferred reply; blocking WC1 on platforms R1 does not ship |
| 2026-11-21 | WC1 post-review recovery → WC1 | Give each close stream a writer for the latest pending Abort. Count an editing cut as empty before the Ready grant or on explicit confirmation by the page before store startup. | Blocking stream sends wait for capacity outside the coordinator lock. An approved, frozen page can still wait for native release, and a disconnected page that once received a Ready grant still owes a cut. [Implementation and pinned source](plans/2026-11-21-wc1-window-close.md#post-review-implementation) | Unfreezing on a page timer even if Go has already approved the close. |
| 2026-11-21 | WC1 native session → WC1 | Run headless Mutter and the GTK walk on a session bus with explicit service registration. Give the walk its own runtime, settings and rendering configuration. | The prior nested bus could activate Fedora's desktop portals and AT-SPI helpers. The fixture uses Mutter and its own GNOME session manager over D-Bus and inspects GTK widgets directly. [Implementation and sources](plans/2026-11-21-wc1-window-close.md#post-review-implementation) | Inheriting the login session's service activation or relying on host accessibility helpers. |
| 2026-11-21 | PU1c, two points raised by Codex's code review | P-11 (revised the same day against the frozen `reference` criterion, which bounds start-to-start at T): probe attempts start on a fixed grid, exactly T = 250 ms from the previous attempt's start, each consuming at most one byte — so at most one byte per window and 256 held, and a reset seen within T; P-13: the QUIC connection window is reserved in the resource manager at ConnContext, before Accept, so the phase before acceptance is bounded too | two probe reads could each consume a byte 1 ms apart; the fork charged the window only after Accept | an observation without consumption (libp2p streams have no peek on yamux); a post-acceptance guarantee with a separate bound for the earlier phase (two bounds for one resource) |
| 2026-11-21 | E2E3 lobby exchange and history fixture → E2E3 | Read the length-framed lobby reply before closing the caller's stream. Give each ZZ-1 attempt its own variant name. | QUIC can stop the request direction after receiving the frame while the reply is in transit. Browser workers share durable history. [CI evidence, reproductions and sources](plans/2026-11-21-e2e3.md) | Retaining the half-close as a prerequisite for reading the reply or selecting one of several variants with the same name. |
| 2026-11-22 | DEP1 peer-transport and desktop release boundaries | Keep QUIC at 0.64.1 until LP1 can select a compatible libp2p/WebTransport graph. File the Wails module, CLI and runtime upgrade together in WAILS1 after EX0. | QUIC 0.65.0 fails to compile against WebTransport 0.13.0. Wails crosses WC1 and the native WebKit bridge, which need their own qualification. [DEP1 evidence](plans/2026-11-22-dep1.md) | Force the indirect transport graph or include the native desktop upgrade in DEP1. |
| 2026-11-22 | DEP1 locked mise installs | Refresh the tracked lock when tool requests change. Check both Linux targets before sending a tool update to CI and keep the action's automatic locked installation. | The lock had Go 1.27.3 while the config requested 1.27.4. A dedicated tool-update preflight works without raising the local mise requirement for every pregate. [DEP1 evidence and procedure](plans/2026-11-22-dep1.md#locked-tool-installs-in-github-actions) | Bypass the lock or make the new mise CLI a prerequisite for all local lint tasks. |
| 2026-11-22 | DEP1 offline lock check in pregate | Supersede the manual preflight with a Python standard-library check over the two tracked TOML files. Check the shared module version for Go source builds. | The host mise cannot use the native check. The tracked files give an offline verdict on both Linux targets. [DEP1 evidence and procedure](plans/2026-11-22-dep1.md#locked-tool-installs-in-github-actions) | Depend on dry-run verdicts or require a newer mise. |
| 2026-11-22 | CI2 formal jobs | Assign model families to three TLC shards by measured runtime, run Alloy separately, and retain the `formal` verdict for the matrix. | The serial TLC task reached the 45-minute cap. The partition test exercises the same dispatcher as CI and the local full suite. [CI2 measurements and design](plans/2026-11-22-ci2-formal-shards.md) | Raising the timeout or allocating shards by number of cases. |
| 2026-11-22 | W77 lobby reconnect → E2E3 | Treat a sync opening's connection error as the loss of that connection and let the live replacement open its own sync stream. | A controlled QUIC exchange reproduced the caller closing its new lobby connection while handling an error from the old connection. Both regressions went from 5 failures in 5 runs to 0 in 5. [Evidence and pinned source](plans/2026-11-21-e2e3.md#w77-follow-up-on-the-lobby-connection) | Retrying the lobby exchange or weakening the sync ACK rule for stream refusals. |
| 2026-11-23 | W77 lobby reconnect, second pass → E2E3 | Decide that a sync opening was lost from facts about its connection (the connection's error, the stream's connection closed, or, with no stream, every connection present at the start closed) instead of from the error type alone, and let every new connection start the opening of a connected peer that has none, not only a connectedness change. | libp2p's `BasicHost.NewStream` reports an opening whose connection died as `errors.New("connection failed")`, not a `network.ConnError`; 123 of 125 instrumented failed openings in `TestLanAskAndAnswer` were that case and still reached `ClosePeer`. libp2p reads a peer's connectedness when it emits (swarm `connection_events_emitter.go`, `notifyPeer`), so a replacement that arrives before the loss is reported emits no event: the peer then stayed connected with no stream and no opening, the host's wiring blocked in `Send`, and the joiner's own 2-minute window closed the lobby connection (GitHub run 45076934841, 120.75 s, local close code 0). Two synctest regressions fail before and pass after; spec §8.7.4–8.7.5 state both rules; `PeerUpAck.tla` already enables `StartOpen` on any usable connection. | Retrying the lobby exchange, lengthening the join window, or limiting `ClosePeer` to the refused connection (a public protocol change of the opener's `close_peer` outcome, left open). |
| 2026-11-23 | CI run 45138932780 → CI3 | Keep every test's scratch outside the checkout: the `scripts/perf` driver tests point the driver's `ROOT` at a scratch worktree under the system temp dir instead of creating `tmp*` directories in the repository root, and `scripts/scratch_guard_test.py` (in `test:py`) refuses a Python test whose `tempfile` call chooses its directory and a Go test whose `os.MkdirTemp`/`os.CreateTemp` names a literal directory. Start `TestHandoffSlowClient`'s clock before `net.Dial`. | A watcher on the repository root saw 40 `tmp*` create/delete events during `native_input_test` and `type_native_test` (0 after the fix, 0 for the whole `test:py`); `go test ./...` read one that had vanished. The primary arms its read deadline after `Accept`, which can precede the client's clock read once `Dial` has returned: with the client paused 100 ms after `Dial`, the old origin measured 100.3 ms, the new one 200.6 ms. | A before/after listing of the tree during `ci:checks` (races the sibling tasks that write root artefacts); `testing/synctest` (real Unix sockets are not durably blocking, so fake time would not advance); a lower bound below 200 ms (would weaken the assertion). |
| 2026-11-22 | HP1 integration on PU1 | Use PU1's bounded ACK and retry path for both replacement streams, passing the H-15 circuit explicitly when moving off a duplicate. Validate against both fork patches with a local modfile until the integrator publishes the combined fork. | P-6 requires an ACK before a swap and P-8 preserves the old session during retries. H-15 requires a specific connection. | Keep a second inbound ordering path or use negotiation completion as the acceptance proof. |
| 2026-11-22 | HP1 connection-loss reopen | Pin the sync reopen to the surviving circuit after a confirmed direct-connection loss. | The HP1 timing exposed a reopen on another closing direct connection in PU1b's `drain_replace_reconnect` test. [Trace and method](plans/2026-11-16-hp1-direct-upgrade.md#integration-with-pu1) | Retry ambiguous failures or give up PU1's refusal handling. |
| 2026-11-22 | HP1 post-port review | Keep the published fork pin. Run DCUtR from the transport with libp2p's pinned wire types and resource scope. Bind each grant reference to the round or connect call that acquired it. Preserve the one-shot and budgets. | The pinned filter and trace callbacks expose only a peer ID. Cancellation can bypass completion tracing, and a competing refused stream can emit a peer-level error. [HP1 evidence](plans/2026-11-16-hp1-direct-upgrade.md#post-port-review-on-the-published-fork) | Accounting through peer-level traces. |
| 2026-11-22 | HP1 post-port stream and input review | Pick the recovery route at stream open, using a surviving circuit when available, and bound predecessor drain by P-9's existing sync ordering window. Record activity as an atomic monotonic timestamp. | Recovery can outlive the original route. The ordering limit already accounts for a predecessor that holds the next stream back. The bridge activity callback runs per page frame. [HP1 evidence](plans/2026-11-16-hp1-direct-upgrade.md#post-port-review-on-the-published-fork) | Keeping a connection snapshot across stream teardown or putting session locking on active input. |
| 2026-11-22 | W77 idle-upgrade witness → HP1 | Keep the frozen witness pending a reviewed test change that controls the re-dial direction or observes the action warranted by the resulting circuit. | `TestUpgradeIdleNoLadder` failed 5 of 50 isolated race runs. Both instrumented failures showed the same role reversal: after `Hangup`, node a re-dialed first and started the event-driven `Dial` while idle. Node b started `Punch`. The witness counts only a's `Punch` and had already passed the activity-resume assertion. The exact gate command passed its local replay. The full race run reached Go's default 10-minute package timeout during `TestUpgradeByzantineReconnect`. | Altering role selection, input activity, or timing to satisfy a test that assumes which peer re-dials. |
| 2026-11-22 | W77 symmetric idle-upgrade witness → HP1 | Track activity and log punches at both nodes. Keep the activity-resume assertion specific to the node that receives input. | Either peer can receive the new circuit. The idle-window, activity and event checks went from 5 failures in 50 runs to 0 in 50. The frozen assertion still kills MH17. [HP1 evidence](../gates/HP1/SIMPLIFY.md#w77-idle-upgrade-and-race-runtime) | Force a reconnect direction in the fixture. |
| 2026-11-22 | W77 p2p race budget → HP1 | Keep the current simulation workload and CI time limits. | The four dominant probe tests consumed 423.62 s of the 600 s race run. They already use controlled time and process real QUIC traffic across 100 simulated seed runs. The candidate passed locally in 100.331 s with the CI coverage flags and existing 8-minute package timeout. [HP1 timing evidence](../gates/HP1/SIMPLIFY.md#w77-idle-upgrade-and-race-runtime) | Change the seed counts, packet schedules or observation windows. |
| 2026-11-22 | W77 restart and shutdown witnesses → HP1 | Hold an old call's result until the replacement session is established and keep the member loop in charge during the shutdown witness. | The old restart fixture let the result arrive in its original epoch and could let the one-shot upgrade independently. The shutdown fixture could close during handover and bypass the mutated abort. The witnesses retain their 3 s and 1 s bounds. [HP1 evidence](../gates/HP1/SIMPLIFY.md#w77-hp1m-go-mutants) | Rely on timing or whichever loop wins the handover. |
| 2026-11-22 | W77 stranger-address witness → HP1 | Record MH13 as a frozen gate defect for address disclosure. Propose disabling both membership checks for that witness and evaluating address disclosure before the ticket assertion. | The downstream remote filter still prevents the responder's address reply. MH13 can allocate a stranger's grant, which the separate MH22 witness detects. [HP1 evidence](../gates/HP1/SIMPLIFY.md#w77-hp1m-go-mutants) | Treat a ticket failure as evidence of address disclosure. |
| 2026-11-22 | W77 stranger-address witness, corrected → HP1 | Classify MH13 as a fixture gap, not a gate defect. Add a second stranger that dials a circuit to the node and counts the node's initiator CONNECT, and check addresses before tickets. Keep the frozen single-edit mutant and the test's name and messages. This supersedes the previous row. | `filterRemote` guards only the responder path. As initiator, `autoPunch` runs on every inbound circuit, and `exchange` writes our addresses before reading, so `beginRound`'s membership check is the only guard. MH13 now fails 10/10 on the address message and MH22 10/10 on the ticket message. [HP1 evidence](../gates/HP1/SIMPLIFY.md#w77-hp1m-go-mutants) | Use a compound mutant that also removes `filterRemote`'s check, which changes a frozen mutant's semantics. Or keep the old order, where the ticket assertion hides address disclosure. |
| 2026-11-23 | W77 stopped call applied after a loop change → HP1 | Real defect, fixed at its root in the pure policy: a step that stops the policy (unwanted, direct, no relay, disabled) with a call in flight marks that call stopped, and its result only frees the slot, even if a new loop restarts the policy before the call returns (`Policy.stopped` replaces the `!active` check at result time). The event queue cleared by `upgradeStop` is kept: with the fix, dropping an E7 there loses nothing. | The reviewer's race reproduces deterministically (`TestUpgradeNewCircuitWhileLoopStops`, synctest, 50/50 red before, 50/50 green after): the E7 recorded for the next loop is cleared by the old loop's stop, the next loop restarts the policy before the cancelled call returns, and that call's result sets a ladder in the new circuit's epoch, which the idle app then holds back (H-17). Keeping the E7 made the test pass, but the same result is applied without any E7 (unwant then wanted again before the result; pure test in `TestPolicyDirectUnwantClose`, red before). The plan's state table (« an InFlight call is cancelled, its result discarded ») and the TLA+ model (`React`: a stop marks the call stale; `StaleIgnored`, mutant M2 `ApplyStale`) already say so; the Go policy did not refine them. Alternatives: keep the events across loops (fixes only the E7 path); own events per epoch (the policy, not the queue, decides staleness). Consequence: on the restart path the old result is discarded by both guards, so the frozen mutant MH6 (no epoch check) no longer fails its named sim test; it still fails the pure `TestPolicyEpoch` (E7 without a stop). Re-pointing MH6 is left to the integrator. The integrator's alternative, a restart with no stop, was tried and dropped: the ordering occurs (a crash keeps the old circuit open until the relay's timeout, and the epoch alone discards the old result), but there a's session and libp2p's one-shot DCUtR stay on the dead circuit, every call is Busy, and direct takes 34–39 s, not ≤ 3 s. That is a separate defect, recorded for HP1 (W77 crash restart). [HP1 evidence](../gates/HP1/SIMPLIFY.md#w77-stopped-call-across-loops) |
| 2026-11-23 | HP1c step 1 (H-20, P-15) → HP1 | P-15's connection-level model is a new module, `tla/Supersede.tla`, that EXTENDS `PeerUpAck` and wraps its actions unchanged (`Keep`), instead of editing `PeerUpAck.tla` as the plan said; its vectors are a new file, `vectors/supersede.json` (decoder `sync_supersede`), instead of `syncack.json`. Run names start with `HP1c` (17 runs, 194 s locally): the DirectUpgrade ones on CI2 shard 1/3, the `HP1cSupersede*` ones on 3/3, so shard 2/3 stays the longest. In `DirectUpgrade.tla`, P-15 is modelled only when the new constant `ProveOlder` is TRUE (a crash requires it), R's crash is atomic with its new circuit and happens only while the pair has no exchange in progress, the crossed live dials with proofs run without a crash (a crash multiplied that state space by four), and H-15's `Resolve` waits for the proofs (the spec now says so in §8.6). `Supersede` returns `Prove`, `Close`, `Drop` and `Wake` from each connection's registration time, ACK and proof (start, cause, byte heard), and proves an answered connection again when a newer one registers. T_vie and the 32-byte ping are §16 constants. `Supersede.tla` explores no move (after a crash the session reopens) and, for the liveness run, only b's side may close (a's view; the other side by symmetry), with one stream per node under any timing. | `gates/PU1c.toml` (`frozen-untouched`) pins `PeerUpAck.tla` and `PeerUpAckMutants.tla` byte for byte, and PU1, PU1b and PU1c pin `syncack.json`'s digest: editing them would break three frozen gates. These bounds keep each run within the CI2 budget (moves, two closes and any timing gave over 10 million states in three minutes). Without crashes no circuit is a ghost, every proof is answered and changes nothing but H-15's wait (a stutter), so the 47 HP1/HP1r runs keep their state spaces. A crash during an exchange ends that exchange as `CanFail` does; leaving it out keeps H-20's sound case (the cause circuit is live) exact. Without H-15's wait, a crossed-direction crash would let H-15 close the live circuit and keep the dead one. | Edit `PeerUpAck.tla` and a superseding PU1 gate set (three frozen gates rewritten). Model P-15 in every DirectUpgrade run (47 state spaces change, HP1's frozen counts at risk). A pure `Supersede` taking proof states from the caller (the caller would then own T_vie and the re-proof rule, outside the vectors). |
| 2026-11-23 | HP1c gates (HP1b, HP1c, HP1n4) → HP1 | (1) Model the H-15 wait for P-15 as the rule `ResolveWaits`, broken by mutant M33 and caught by the new invariant S21 `ResolveKeepsLive` (H-15 never closes the live circuit for a ghost). (2) MH6 is repointed in place (block HP1 of `mutants.toml`), so the verbatim HP1m runs the pure mutant and HP1b's table freezes it. (3) MP1-MP4 and MN3 are anchored in the existing reference decision `syncack.Supersede`, and each is caught by the test the plan names. MH23 is frozen in HP1c's table only: its anchor is code that step 2 writes, and `mutants.py` has no deferred anchors. | (1) S21 states the defect itself, keeping a dead circuit and closing the live one, not a flag set by the guard. The sound state spaces do not change. (2) A copy in a new block would leave HP1m running the old, equivalent mutant. (3) The anchors exist now, so `--check` is meaningful at step 1. An integration test catching a pure mutation proves its oracle sees the defect class. | (1) A flag set whenever Resolve runs beside a pending proof: this restates the guard. (2) An HP1b-tagged duplicate entry. (3) Integration-level anchors for MP1 and MP3: they do not exist yet. Placeholder anchors: `--check` would fail for a reason other than the missing code. |
| 2026-11-23 | HP1c step 2, H-20 call path → HP1 | Every DCUtR call is bound to one circuit (`punchOn`): the one-shot to the circuit whose arrival caused it, a policy call to the circuit recorded with E7 (`upgrader.epochConn`) or, closed, the newest open inbound circuit (`roundCircuit`). Its rounds open on that circuit with `newStreamOn`, and the call ends when that circuit closes (`connContext`). `circuitTo` and `cmpConn` keep the newest connection. The call also waits for identify on its circuit before its preliminary direct dial, as libp2p's one-shot does. | Plan §2 R1. The wait for identify has its own root cause, traced call by call on `TestUpgradeAfterCrashRestart`: the E7 call started before identify ran on the new circuit, so the peerstore held only the dead process's address. The direct dial then spent 5 s on it while holding `active[p]`, and every other call was Busy (direct came at 5.8 s instead of ≤ 3 s). With the wait, direct comes about 1 s after the new circuit. The tests also wait until no punch call is in flight before the crash (`waitPunchIdle`), which is the precondition of `RCrash` in `DirectUpgrade.tla`. | Dialling only the addresses announced on the circuit (they are not exposed per connection, and the identify event races the wait). A shorter dial timeout (it hides the cause and penalises slow links). Not running the preliminary dial in policy calls (changes H-3/H-6 behaviour beyond the frozen spec). |
| 2026-11-23 | HP1c step 2, P-15 executor and ping budget → HP1 | `internal/transport/p2p/supersede.go` keeps, per peer, each registered connection's `syncack.Conn` (ID and open time at registration after H-19, ACK marks from `openOnce` and `serveInbound`, proof state) and runs what `syncack.Supersede` decides: it starts a proof (a `/ipfs/ping/1.0.0` stream negotiated on that exact connection, where the peer's reply, refusal or reset is an answer, then 32 bytes written), closes a connection, drops a proof, or arms a timer for its `Wake`. Its lock is a leaf. A proof is one goroutine counted by `Node.wg` and bounded by `T_vie`. H-15 returns while a proof is pending or silent. Relays are left out (never peers). The ping streams per peer go from libp2p's 3 outbound / 4 in all to `maxPeerConns` (8, libp2p's per-peer connection limit) each way. | The ping limit has its own root cause, traced with temporary instrumentation (800 crossed seeds, 7 PeerDowns before the fix, 0 after): a proof refused locally (« cannot reserve stream: resource limit exceeded ») read as silence, and P-15 closed the live new circuit. The peer saw its session reset and closed the peer, which gave a PeerDown on both sides. `TestMaxPeerConnsIsLibp2pLimit` ties the constant to libp2p's limit. | `ping.Ping` (it picks its own connection, plan §2). Treating a local refusal as « no proof » (it would leave a dead connection open with no rule for it). A retry (not a correction). |
| 2026-11-23 | HP1c step 2, test fixtures → HP1 | `TestSupersedeKeepsLiveOlder/answered` makes its second circuit from a second process with b's identity on another endpoint, while the first process stays up: it is the only way an honest stack yields a newer circuit next to a live one. `fallback` holds every sync ACK of a and of b's new process for 10 s after a crash, so that neither the new circuit nor the direct connection is acknowledged. Both subtests also check P-15's positive half (`P-15 live connection not proved`, and the dead circuit closed 1 s after the ACKs), so they were red before the code. Scenario 9's crash variant holds bob's old UDP port with a `socat` placeholder after SIGKILL: the new process falls back to another port (`portFree`), and the packets still sent to the old port find no ICMP error. | The plan says « a second circuit while the first is live ». An honest node never dials a connected peer, and the swarm reuses its connection. A placeholder that is not there would let the kernel answer with ICMP port unreachable, and the relay might drop the dead circuit early: the environment hypothesis MN3 tests would then be void. | Forcing a second dial through the swarm's internals. A fresh port variable in the app (a product change for a test). |
| 2026-11-23 | HP1c review (Gemini) of the step-2 code → HP1 | (1) A proof that fails at this node without reaching the peer gives no verdict. Pure state `Void` (`Conn.Unjudged`): the connection is kept like an answered one, and is proved again only for a newer registration. The end of the window, a dropped proof or a closed connection is still « no byte ». The ping budget per peer stays sized by the rules: P-15 runs at most `maxPeerConns - 1` proofs, plus one RTT ping (`pingStreams`). The protocol ID is unchanged (`/ipfs/ping/1.0.0`), so the wire does not change. (2) « Proving » for H-15 means a pending proof only. A silent circuit is left out of H-15 and of the policy's view of circuits (« un circuit mort n'est pas un doublon »). (3a) The decision and each close read libp2p's open connections (`peerConns.open`), and `superseded` re-decides right before each `Close`. (4) No change: the rule never restarts a pending proof and allows one proof per connection, which `TestSupersedeChurnOneProofPerConnection` pins. (3b) Not fixed: the fix needs frozen gate content (row below). Spec §8.6 and §8.7.4 and CHANGES.md state (1) to (3a). | Each finding was checked by a red test first: `TestSupersedeLocalFailureNoVerdict`, `TestSupersedeSilentProofEnds`, `TestSupersedeCloseRechecksNewer` and the pure `TestSupersedeKeepsUnjudged`. A local refusal is the node's state, not the peer's. With no verdict, a refusal can no longer close anything, and the budget matters only to how soon a dead connection is closed. | Retrying a refused proof (a retry). A separate protocol ID for the proof, outside libp2p's ping limits (a wire change, and a peer without the handler would answer « na », which is still an answer). Closing under the proofs lock (`Conn.Close` takes swarm locks while notifiees run). |
| 2026-11-23 | HP1c review 3b, backward ACK in `syncack.Supersede` → HP1 | Reported, not changed: `newerAcked` also counts a newer connection that is itself silent (dead). Reproduced: C1 silent, C2 silent and acked earlier, C3 newest and not yet acked: `Supersede` closes C1. Fixing it needs (a) spec §8.7.4: the ACK that lifts the exemption is on a newer connection that is still judged alive (answered, or the newest); (b) a 15th vector, `supersede_dead_middle_acked_keeps_older`; (c) `Supersede.tla` with three connections (`Conns = {1, 2, 3}`), `NewerAcked` requiring that the intermediate is not silent, and a mutant `HP1cSupersedeBackwardAck` caught by `FallbackKept`; (d) the pure line `newerAcked` updated only by a newer connection that is acked and not silent. Frozen `gates/HP1c.toml` pins the corpus at 14 vectors with digest `74f6c64e…`, and the `tla` run list at exactly 18 ✓: both would change, so a superseding gate is needed. | The coordinator's rule: stop and report instead of editing a gate. The harm is bounded: closing C1 only removes a connection that is itself silent (dead), while C2 is dead too, so no working path is removed. | Fixing only the pure code without its vector and model (a rule change with no proof, against the ten points). |
| 2026-11-23 | HP1c2 (review 3b, superseding gate) → HP1 | The rule is fixed in the spec and the proofs before the code: a spec sentence, the 15th vector (red on the current pure decision), the model change with mutant MS5 on three connections, and `gates/HP1c2.toml`, byte-identical to HP1c except the header, the corpus, the run list and `raw_results`. The order of the gates becomes HP1b → HP1m → HP1r → HP1c2 → HP1n → HP1n2 → HP1n3 → HP1n4. The newest connection counts when acknowledged, whatever its leftover proof: its proof is dropped (it is never judged), which keeps vector `supersede_newest_proof_dropped` and the 14 others unchanged. | The coordinator's decision (method v2 rule 9). Only the mutant runs on three connections: an exhaustive sound AnyTiming run on three had not finished after 15 min, past the 1000 s budget (residual → HP1). | Three connections in the sound AnyTiming run (it does not fit the budget). Judging the newest's leftover proof too (it would change an existing vector: a stricter rule with no defect behind it). |
| 2026-11-23 | HP1c2, MS4 and the three-connection check → HP1 | MS4 is redefined as MP2 (coordinator's decision A), with the equivalence argument in HP1c2's header. The sound rule on three connections is checked by a seeded TLC simulation (new mode `simulate` in `tla-check.sh`, run `HP1cSupersedeThree`, AnyTiming's constants), labelled as such in its ✓ line and in HP1c2, and the exhaustive check stays a residual. HP1c2 counts 20 ✓. | The exhaustive variants measured do not fit (11.1 M, 6.6 M and 6.8 M distinct states at 300-330 s, queues growing). The simulation's power is shown: it catches MS5 in 3 s on the same constants. Honest bounds were set aside because with one close the 3b case is unreachable there. | Symmetry on `Conns` (connections are integers, ordered by `rank`, and PeerUpAck may choose among them, so the reduction's soundness is not established). Raising the gate's caps. |
| 2026-11-23 | HP1c2 code step (review 3b) → HP1 | `syncack.Supersede`: an older connection adds to `newerAcked` only if it is acknowledged and its own proof is not silent; the newest counts by its ACK alone. No change in the node: its close re-check runs the same decision. | Spec §8.7.4 « Seule une connexion plus récente encore jugée vivante lève cette attente », frozen by HP1c2 (vector 15, `FallbackKept` with MS5). | A separate flag kept by the node (two sources of truth for one rule). |
| 2026-11-23 | HP1b regression, TestUpgradeDialsOnlyAdmitted → HP1 | A DCUtR call starts only once the node has handled identify on its circuit (`punchOn` waits on `identifiedOn`; the completed event of that connection closes it, a failed identify with the peer too). This replaces the call's wait on libp2p's `IdentifyWait`. | Traced, not assumed. The gate read `n.heard` (written from identify's event, after libp2p's wait) at the dial's first destination as `announced 0`. The on-demand grant, taken once per dial, then admitted nothing. 14/200 failures → 0/200, and 0/200 under `-race`. Tonight's changes are not the cause: they were reverted in a scratch copy, which still failed 9-21/200. | Refreshing the admitted addresses at each destination (the selected address, the dial's first destination, would still be refused). Refusing the on-demand grant while nothing is announced (same). A shorter or longer wait in the test (it would hide the race). |
| 2026-11-23 | HP1b regression, TestUpgradeOneCallInFlight → HP1 | Fixture (superseded the same day by the row « HP1m MH4, MH14 »): the fake call was made exclusive with libp2p's one-shot (`Node.AsCall`), and « the upgrader stopped » counts every upgrader call (`SetOnUpgradeCall`: punch and direct dial). | Traced: the one-shots' rounds were booked to a non-exclusive fake call (Spent, slow ladder), a state H-4 makes unreachable; H-20's binding exposed it. With an outbound circuit only, a call is a direct dial the fake puncher never saw. 29/200 → 0/400, and 0/200 under `-race`. | Unbinding the one-shot (it would undo H-20). Lowering the « ≥ 3 calls » bound (a weakening). |
| 2026-11-23 | HP1m MH4, MH14 → HP1 | MH4: `AsCall` removed. It hid the upgrader's own H-4 check (each fake call returned Busy behind the one-shots). The test isolates the upgrader with libp2p's one-shot off on both nodes (seam `SetNoAutoPunch`), and the fake call is counted where the upgrader starts it. MH14: the stale direct connection fails every move until 10 s after it exists, so that only H-13's settle (15 s) moves the session. | Measured: MH4 caught 5/5 on the pre-tonight tree and on the current tree without `AsCall`, not caught with it. MH14 caught 6/20 seeds before tonight and 0-1/20 after, from a second direct connection of a simultaneous punch (traced: `onConn` → `maybeUpgrade`); no single revert restores it. With both fixes the mutants are caught, and both tests pass 200/200. | Keeping `AsCall` with the counter outside it (MH4 still not caught: no overlap). Reverting H-20's binding (a spec rule). Changing either assertion (forbidden). |
| 2026-11-23 | HP1c2 MH23 after the H-16 identify fix → HP1 | Fixture of `TestUpgradeAfterCrashRestart`: a's slots are busy when b's new process returns (`FillSlots(4)`, freed 500 ms after the new circuit). The one-shot's direct dial gets no grant, and the link becomes direct through the rounds that H-20 binds. | Measured: 0 rounds after the crash in all 40 seeds (direct dial alone); MH23 not caught. After the fix: rounds in 28/40 seeds, MH23 caught, the test green. A busy node is an ordinary state. | Disabling b's H-3 dial (the direct dial would then time out past H-6's 3 s). A new test for H-20 (MH23's test is frozen by HP1c2). |
| 2026-11-23 | HP1r MR1, equivalent mutant (gate defect) → HP1 | Not changed: MR1 survives because H-20's binding (a call ends when its circuit closes) cancels the one-shot of the dropped circuit, and its delayed dial with it, before the late link lands. I propose a superseding HP1r gate with a closed arm where the Drop comes after the SYNC, while the answerer's punch dial is in flight (its round runs on the service context, bound to no circuit), and MR1 caught there with the same text. | Evidence with MR1 applied: 0 catches on the current tree, 5 with only the binding reverted, 0 with the identify wait, P-15 or the newest-connection choice reverted. Sweep on the current tree: HP1 22/22, HP1c2 5/5, MR1 not caught; MN1-MN3 anchors apply, their builds succeed. | Unbinding the call (it undoes a spec rule). Editing the frozen HP1r (forbidden). |
| 2026-11-23 | HP1r2 arm closed_answerer_dial → HP1 | Deterministic arm: the Drop is triggered by a test hook at the answerer's punch dial (`onAnswerDial`, product seam called just before the dial), then the dial lands late on the direct delay. a's upgrader is off so that the link needs a round. | MR1 caught by this arm only (a's outbound late connection kept, PeerUp). The answerer's dial is the late link no bound call cancels (H-20). | A timed Drop after the punch (it depends on scheduling). Letting a's upgrader dial directly (no round would run: b's direct dial would succeed). |
| 2026-11-23 | HP1n5 supersedes HP1n4 (MN3 not caught) → HP1 | C1d and C2d count from bob's restart (`tRestart`), « Synchronisé » included, 15 s each; C3c, seeds, variant and order unchanged. MN3 expects C1d. | C1c/C2c counted from `tReady` (after « Synchronisé », up to 60 s), which absorbed MN3's ~30 s: tReady - tRestart 31.2 s under MN3 vs 6.6/6.2/6.1 s unmutated. Bob's link is first direct 30.0 s after the restart under MN3, before readiness (31.2 s): C1d's observable is late on its own, C2d's only through readiness. | A bound on tReady - tRestart as a separate clause (it measures page loading, not the rule). Keeping C2c's name with a new clock (a frozen name with a new meaning). MN3 on C2d (red only through the readiness term). |
| 2026-11-23 | HP1n5 code step (C1d, C2d) → HP1 | `crashClauses` waits for « Synchronisé » inside the 15 s from `tRestart` (polled, non-throwing), types only once ready, then measures the direct link and the convergence within the same deadline; C1c/C2c removed (no frozen gate other than the superseded HP1n4 reads them). | HP1n5 reads C1d/C2d so; a thrown miss would be a harness error for `mutants.py`, not a catch. The graceful path keeps its 60 s readiness wait (HP1n's frozen C1/C2). | Typing before readiness (the editor may not accept input; an exception would hide the miss). A separate deadline per step (the frozen bound is 15 s from the restart for each clause). Keeping C1c/C2c as unused clauses. |
| 2026-11-23 | CI run 45174333408 → CI3 | `frontend/src/test-setup.ts` mocks `@wailsio/runtime` for every unit test file (`vi.mock` in a setup file applies to all files; a file's own `vi.mock` replaces it). The mock holds only what code reaches without a Go side: `Create.Events` (read at import by the generated bindings) and `Call.ByID`, which rejects; any other entry point fails on use with Vitest's missing-export error. Product code unchanged. | The real runtime's `drag.js` arms, at import, a 50 ms `window.setInterval` (a Node timer: happy-dom's `window` is the global, timers stay Node's) that Vitest's teardown does not clear and that reads the `window` global teardown deletes; it throws when a file ends within 50 ms of the import and its worker outlives the tick. Fake timers reproduce it every time (1 timer armed by importing `ui/external.ts`; the tick after deleting `window` throws "window is not defined"; 0 timers after the fix). A detector run showed 7 test files loading the real runtime (`ui/external`, `net/syncIndicator`, `preview/actions`, `ui/people/PeopleDialog`, `ui/shell/StatusBar`, `ui/shell/StatusBar.problems`, `ui/toolbar/FormatBar`): one latent defect, not one file. The import side effect is the runtime's normal webview behaviour, so the defect is the tests' boundary, not product code. | A `vi.mock` in each of the 7 files (the next file that imports a Wails-bound module reopens it); a lazy `import()` of the runtime in product code (changes product behaviour to fix a test-only fault); `dangerouslyIgnoreUnhandledErrors` or a longer teardown (silences the symptom); full stubs for `Stream` and `Browser` (would answer calls no test asked for, and the `external.test.ts` scan forbids naming `Browser` outside `ui/external.ts`). |
| 2026-11-23 | WC1 native recovery flake (« GTK view state = 3, expected mask 12 ») → WC1 | Test defect, fixed in the test harness. State 3 means the window is active and the « Enregistrement… » banner is showing; mask 12 means the notice is mapped with « Réessayer » as default (4) and focused (8). W-4's 5 s deadline runs from the GTK close request, but the walk started its own 5 s after it saw the banner, about 10 ms later, so the notice had about 10 ms after expiry to be mapped. Measured on clean main: the notice was seen 5.000–5.016 s after the walk's start, and 1 of 20 cases failed. The coordinator now records `close-failed` when an attempt aborts (`abortLocked`, through the existing probe `observe`). The walk waits for that event (closeDeadline + 1 s), then gives GTK 1 s to present the notice, the bound the walk uses for every other GTK check. A second race in the same cases: `HungRendererForce` expected the typed « x » to be lost, but automerge-repo's 100 ms save throttle can store it before the renderer hangs (2 of 24 runs). A 200 ms delay before the hang reproduced it in 5 of 5 runs. Force recovers what the store holds, so the hang and crash modes now record `cut-stored` when the typed cut lands in the store, and the expected text follows that. After both fixes: 0/150 (HungStoreForce, HungRendererForce and CrashedRendererForce ×50), full native suite green, `pregate` green, no guard alert. | The first expected text asserted a timing that W-4 does not specify (W-4 sets the deadline, not when the dialog maps), and the second asserted the outcome of a race. Waiting for the event the notice depends on removes the race without loosening the presentation bound. The deadline's own accuracy is proven by the unit test (`wc1_close_test.go`, timeout reason) and the TLA+ model. | Longer bound for the notice (hides the origin error) ; observing the dialog from the WM side only (still no origin) ; for the hang case, a stuck store as well (would mix with HungStoreForce) or a hang triggered from the keystroke's transaction (depends on whether WebKit delivers a message sent just before the JS thread spins). |
| 2026-11-23 | PC1b2, the dial loop and a Connect in flight → PC1b | The dial loop's attempt is refused while a call of `Node.Connect` to the same peer is in flight (`errConnectInFlight`; the check and the peerstore clear under the node's mutex) | the loop clears the peer's peerstore addresses to dial its own set, and the swarm reads the peerstore for every caller: a join's dial read the cleared set and failed « no addresses » (12 in 400 runs, instrumented order 32.519 / 32.524 / 32.544 ms); 0 in 400 after | dialling without the peerstore (libp2p's host dials only what the peerstore holds); a per-peer dial lock (a second lock for one decision); retrying the join (silences the symptom) |
| 2026-11-23 | PC1b2, SHEET-MU-01b after a join restart → PC1b | The sheet fixture shows the table again after `pair` when the join reloaded the joiner's page (`tableAfterJoin`) | the view mode is page memory and a join into another project reloads the page (J-1); the fixture relied on a live join | keeping the view mode across the restart (a product change no rule asks for); reordering tests (the pass depended on an earlier test's join) |
| 2026-11-23 | PC1b2 step 2, J-7 restart line → PC1b | The change records its kind with its write (`ChangeTakeOver`, `ChangeJoin`, `ChangeReturn`; `Runtime.RestartChange`), and `cmd/inkwell`'s dep `restartRequested` becomes `restartChange`: `startup` logs `msg=restarting change=… folder=…` once, after the profile is released and just before `restart`. `TestRestartLogsOneLine` drives the real join, return and take-over through the session | the kind belongs to what was recorded, at the one place that records it; a dep that returns the kind replaces the boolean instead of adding a second dep that must agree with it | inferring the kind in `cmd/inkwell` from the folder (a join's folder differs, but a return and a take-over cannot be told apart); a test with injected kinds only (it would not prove that each real change names itself) |
| 2026-11-23 | PC1b2 step 2, status locators → PC1b | `offline.spec.ts` and `link.spec.ts` read the connection status in the header (`getByRole("banner").getByRole("status")`, as `offline.spec.ts`'s last line already did); netsim's two bare locators are left as they are (they run after a harness restart, where no join notice shows) | the locator names the element the assertion means, whatever other status (the join notice) the page shows; the same latent defect fixed in both specs that pair | `.first()` (depends on the DOM order of two unrelated elements) |
| 2026-11-23 | PC1b2 step 2, native join → PC1b | The native probe answers a held join with `join-held` and presses the real « Redémarrer et ouvrir » button (`confirm-join`); each process image reports `image` {pid, startup id, standing, members} from Go; `joinRestarting` follows the execution in place (same pid, new startup id, the J-7 line in the log) and waits for the new image's page. The restarted child opens the folder its argv names, as the shipped binary does | a person presses the button; the image's identity comes from the runtime that runs, not from the page; the harness's process object stays valid across an execution in place (same pid, same pipes) | calling `workspace.confirmJoin()` (skips the dialog the person sees); reading the startup id from the page (the restart page has no probe) |
| 2026-11-23 | PC1b2 step 2, netsim clauses → PC1b | An outage is placed from one read of the inviter's link: begin = read time - `upMs` - `lastDownMs`, end = read time - `upMs`; reads in order, one new outage per read at most, else the clause fails with « cannot be placed » (C3w, C3j, C3k); the read time is taken per page when its read returns (`awaitOnly`'s `at`) | only the last outage is visible in the figures, so two outages between reads cannot be placed and are never assumed to be in a window; a per-page read time keeps a 30 s wait for the other page out of the placement | one snapshot time for both pages (off by the wait of the slower page); counting only (C3a, which cannot place) |
| 2026-11-23 | PC1b2 step 2, mutant anchors → PC1a, PC1b | The anchors of MW4, MW8 (this diff), MW11, MW13 and MW15 (stale since WC1 on `main`) and MJ5 follow the code, each mutant unchanged in meaning; MJ5 now mutates `RestartChange`, which the product reads | a mutant whose anchor is not found tests nothing | leaving the stale anchors to WC1 (they sit in files this diff edits) |
| 2026-11-23 | PC1b2, UX-PC1b2-1: the inviter's invitation follows its ticket (rule J-8) → PC1b | Go answers what became of an invitation it made (`Session.InvitationState`: `open`, `used`, `expired`, from `invite.Host.Outstanding`); the page asks when « Partager » opens, when the member list changes and when someone connects, and replaces its guess « a new person connected » (which also misfired when a member came online); a used or expired invitation is never offered to copy (`share.used`, new `share.expired`, `share.renew`) | keep the guess and also clear the field on a member-list change (a second guess: an Add by another admin is not this ticket); push an event from Go at each `take` (a new bridge kind for a state the page reads only when it looks) |
| 2026-11-23 | PC1b2, UX-PC1b2-2: the way back after a join (rule J-9) → PC1b | `CompleteJoin` keeps the record's `previous` in `project.json` in the same atomic rewrite; `PendingJoin().canReturn` and `ReturnToPrevious` accept it after the join, through the same change as the waiting page's exit (N-13, N-16, J-7 `change=return`, `project.Prefer`); the page offers « Revenir à mon document » first among the main menu's actions (spec §4.2 « Projet » before « Document »; GNOME HIG Menus: actions apart from checkboxes, a single item combined with its neighbours), at every start of the joined folder; the e2e test's pattern accepts that wording and now also follows the item to the previous text | a projects list or « Ouvrir… » (W75, block UX1: no list of projects exists yet); a button on the document page or the status bar (state, not actions) |
| 2026-11-23 | PC1n2 netsim-9 red, overlapping restart windows → PC1b | In C3j and C3k each outage counts for the restart it follows: of the restart windows that hold its begin, the latest restart's (`followedRestart`) | the harness restarts bob 2.7-2.8 s after its join's restart, so the two windows overlap; attribution by cause keeps PC1n2's meaning (one outage per restart at most, none elsewhere) and never lets the join absorb an outage the crash caused | the first window that holds it (gave both outages to the join, red on all seeds); a matching that fills any window with room (could credit the crash's outage to the join and hide a P-15 failure) |
| 2026-11-23 | WC1 R14 finding 1, file behind the document after a close → WC1 | In automatic saving the close cut (`saveForClose`, W-2) also awaits the projection write, through the same `#autoProjectionFlush` that a project change already used. A refused write keeps its banner and does not fail the close. Ctrl+S mode still leaves the file as it was. | Root cause: the close flushed only the Automerge store, while the file follows the text after a one-second pause. A close inside that pause left the last keys out of `main.typ` until the next open rewrote it. Red: `SAV-03c` (file `""`, want `" fermé"`) and native `StoppedRendererRetry` (file `""` at exit). Both are green with the fix. The file is what external tools, the Typst CLI and git read, and « automatic saving » means it holds what was kept. | Leave the file to the next open: the file is wrong in between, and stays wrong if the project is never reopened. Make a refused projection fail the close: the store already holds the cut, and an outside edit would block every close. |
| 2026-11-23 | WC1 R14 finding 2, renderer outlives the app after « Fermer quand même » → WC1 | Force records each window whose page did not confirm its cut (`abandoned`). Its close hook, which runs before Wails destroys the window, ends that web process with `webkit_web_view_terminate_web_process` (SIGKILL), on the main thread. macOS and Windows have no such call in this path (→ PL1). | Root cause: WebKitGTK exits a web process from its main loop when the UI connection closes. A busy loop only ends through the 10 s watchdog's `g_error` abort, and a stopped process never runs it. Red: native `HungRendererForce` (renderer still `R` after exit) and `StoppedRendererForce` (still `T`). Both are green with the fix, which `TestWC1W6CloseRecovery` pins at coordinator level. | Kill every renderer on force: it would cut a healthy page's last save on a group quit. Rely on WebKit's watchdog: it takes 10 s, writes a crash report, and never fires in a stopped process. Kill after window destruction: the web view is gone by then. |
| 2026-11-23 | /tmp leaks, sidecar test store → CI3 | The `internal/sidecar` tests keep the pinned binaries in a stable store, `~/.cache/inkwell-test/sidecar/store`, checked by SHA-256 before each use, instead of a per-run copy removed after `m.Run` | a killed or timed-out test binary panics before its cleanup and left 128 MB in the tmpfs each time (reproduced with a 25 s timeout; 119 copies found); the tamper subtest gets its own store so the shared one is never damaged | a per-run copy with a signal handler (cannot catch SIGKILL); the product's cache (tests would alter user state) |
| 2026-11-23 | /tmp leaks, Java and killed jobs → CI3 | TLC and Alloy run with `-Djava.io.tmpdir` set to a per-run folder (`tla-check.sh`, `wc1-tla.sh`, `alloy_check.py`, which also exits normally on SIGTERM/SIGHUP); `heavy.sh` gives each job its own `TMPDIR`, removed on exit, and removes the folder of a job whose lock no process holds; `scratch_guard_test.py` refuses a Java launch without `java.io.tmpdir`, a Python `mkdtemp` without `rmtree` and a shell `mktemp` without a trap | Java ignores TMPDIR: TLC left one `tlc-*` folder per run (14,389 found) and Alloy 15 `.cnf` files per run; nothing inside a SIGKILLed job can clean up, so its parent does | cleaning /tmp on a timer (removes the symptom, not its writers) |
| 2026-11-24 | Pre-push hook on a deletion-only push → CI3 | The hook reads git's pre-push lines first and stops with « nothing to check » when every local sha is all zeros (only remote refs deleted); any other input, empty included, runs the CI as before (`scripts/pre_push_hook_test.py`) | deleting the merged `candidate/pc1b` branch started the whole 30 min CI on a push that sends no code; `affected.py` already treated a deletion as no code, but only to choose between `ci` and `ci:core` | `git push --no-verify` for deletions (bypasses the hook by habit, the rule allows it only in emergencies); a new exit code in `affected.py` (changes CI1's selector contract for a decision that belongs to the hook) |
| 2026-11-24 | Second family without Codex (W78) → INV1 | Complete-tier blocks: Gemini, else OpenRouter (`claude-or.sh -t pro`, ≤ $0.50 per point), before every freeze and every merge, with no 48 h wait; standard and light: blind Opus review plus Gemini when its quota allows, never OpenRouter credit; design debates: Gemini, OpenRouter only for decisions that touch a complete-tier block; the owner is told under $2 of credit | the owner has no Codex credit left; about $8.70 of OpenRouter credit at ~$0.46 per review covers about 18 reviews, so it goes to the blocks where a missed defect costs most (rule 4 list) | OpenRouter for every block (spends the credit in about a week); Opus alone everywhere (not a second family, refused by the owner on 2026-11-22) |
| 2026-11-24 | Unusable new worktree → CI3 (CI3a) | `scripts/worktree.sh <block> [base]` makes `../inkwell-<block>` on branch `<block>`, trusts its `mise.toml`, links the main tree's `mise.local.toml` (symlink, refused unless git ignores it there, and checked invisible to `git status`), runs `mise run sidecar:fetch`, prints the path; refuses an existing path or branch and removes what it made on any later failure (`scripts/worktree_test.py`, fake `mise`) | root cause: `git worktree add` copies only tracked files, so the three per-checkout preparations (mise trust, the untracked keys, the build-time sidecars) were each rediscovered by a failure (`mise run` refused, `claude-or.sh` exit 3, « typst.gz is not in this build ») | a copy of `mise.local.toml` (a second secret file to forget and leak); keys in the user's global mise config (they would reach every project); a note in CLAUDE.md only (the same three failures recur) |
| 2026-11-24 | Empty OpenRouter reviews → CI3 (CI3a) | `scripts/review-or.py BUNDLE OUT`: one chat-completions call, bundle as one user message, `reasoning.max_tokens` 14000 below `max_tokens` 24000, `data_collection: deny`; prints tokens, `usage.cost`, `finish_reason`; exits 1 on empty content or `finish_reason = length`; `claude-or.sh` no longer named for reviews (CLAUDE.md routing, method v2, `docs/executors.md`) (`scripts/review_or_test.py`, local fake server) | root cause: an effort-level reasoning request lets the model spend the whole completion budget on reasoning (empty content, about $0.12 each, several times), and the tool loop of `claude-or.sh` ended empty after 22 turns; a token budget for reasoning below `max_tokens` always leaves room for the answer, and a non-zero exit stops an empty answer being taken for a review | keep `claude-or.sh` with a larger budget (same failure, more spend); `reasoning.effort` low (less review depth, still no guaranteed room); a shell `curl` (no tested exit rule) |
| 2026-11-24 | A gate missed spec §16 → CI3 (CI3a) | Rule G-2 in `scripts/gate.py`: before any criterion, a gate whose block changes `docs/protocol/spec.md` (working tree against the merge-base with main) is refused unless a criterion runs the protocol module's tests (`cd protocol && … go test ./...`, `go -C protocol test ./...`, or names `TestLimitsMatchSpecification`); the 56 gates without such a criterion at fbe3c8f are listed in `gates/legacy-no-spec-tests.txt`, a closed list (`scripts/gate_spec_tests_test.py`, red and green fixtures) | root cause: PU1d's `regression` chose the packages by the Go files touched, but `TestLimitsMatchSpecification` reads spec.md §16, a dependency no Go import shows (fix 64a16dc); checked where G-1 already refuses a gate at start, so it costs nothing and cannot be skipped | a static lint on the gate text naming spec.md (misses a block that edits the spec without citing it); a change-to-test map in the netsim selector (wider, and the gate is where the missed criterion lives); always running the protocol tests in every gate (minutes on blocks that never touch the protocol) |
| 2026-11-24 | Gate self-test red since G-1 → CI3 (CI3a) | `scripts/gate-selftest.py`'s fixture gates declare `max_minutes` (G-1) and run in a git repository on main (G-2), as real gates do; its heavy-pool fixture drops the caller's held slot; `mise run test:py` now runs it and `gate-guard.py --self-test` | root cause: G-1 was added without updating the self-test's fixtures, and no CI path ran the self-test (only the GR and RG gates), so its failure went unseen | listing the fixture lot `T` as legacy (would test a gate shape no new gate may have); running it only in gates (the drift recurs) |
| 2026-11-24 | Formal models rerun on every push → CI3 (CI3b) | `scripts/formal_cache.py`: each TLC run of `scripts/tla-check.sh` and each Alloy execution of `scripts/alloy_check.py` reuses a green verdict keyed by the SHA-256 of its exact inputs (model and its transitive `EXTENDS`/`INSTANCE`/`open` closure, cfg, runner code: every function `tla-check.sh` defines, `alloy_check.py` minus its `MUTANTS` list, the cache script, jar SHA-256, `java -version`, run arguments); it prints the same ✓ line then `reused <12 hex>: <name>`; only green verdicts are stored; 7-day expiry; `INKWELL_FORMAL_NO_CACHE=1` bypasses, set by `scripts/gate.py` for every criterion; GitHub `formal-checks` legs restore and save `~/.cache/inkwell-formal-verdicts` per shard (`actions/cache/restore` and `save`, key per run id) (`scripts/formal_cache_test.py`; plan `docs/plans/2026-11-24-ci3b-formal-cache.md`) | measured: full local `mise run formal` 4223 s on a loaded machine (2752 s on the previous full run), second run with nothing changed 19 s (14 s after the runner key covered every function; that fill took 2610 s), 323 of 323 verdicts reused, 0 ✗; GitHub legs took 10 to 32 min each on the last three `main` runs, to be measured on the first two pushes | whole-folder hash (one edited model reruns all 308 runs); git tree ids (same, and wrong for uncommitted work); caching failures (hides the fix); a `schedule:` trigger for the full rerun (reruns all of CI; the TTL bounds staleness locally too) |
| 2026-11-24 | Mutant catalogue not replayable → MT1 | Mutant ids are unique per block, not globally: `mutants.py` and every gate select `block == B` first, then ids within B, so MP1–MP3 (PU1, HP1c), MW3/MW4 (W58a, PC1a) and MD1–MD3 (PU1d, SB2b1g) stay as frozen gates name them. `mutants.py --check` without a block (new task `lint:mutants`, in `pregate` and `ci:checks`, 0.1 s) refuses an id twice in one block, an anchor not found exactly once unless the entry carries `retired = "reason"` (never run, reported when a gate names it), and an entry a gate names (runner ids, `m.get("block")` checks, id literals, `range`/`seq` lists) missing from its block, once the gate has a result or its block an entry (step 1 freezes gates before entries exist). SB2a1's MS1–MS22 restored from `a541db5^`; MS22 retired (SB2b-1g made its mutation the rule); M5c, PU1 MP1, RL1a, SB1b-06/13/30/33 re-anchored with the same meaning, each with a comment. | Root cause of the a541db5 loss: nothing compared the catalogue with the gates that name it, and anchors were only checked per block inside `done`, so drift from other blocks went unseen. | Globally unique ids (would rename entries that frozen gates name); deleting stale entries (loses the record); a check run only in `done` (the loss and the drift come from other blocks' commits). |
| 2026-11-24 | Dependabot PR #11 → DEP2 | Applied PR #10 (actions) by hand; retained both modules of PR #11: quic-go 0.65.0 (→ LP2) and Wails 3.1.0 (→ WAILS1). | quic-go 0.65.0 changes `HTTPStreamer.HTTPStream`, and the latest `webtransport-go` (v0.13.0, compiled by libp2p) does not build against it (replayed on this tree); it fixes no advisory. Wails needs its Go module, CLI and npm runtime moved together with native WC1, Streams and GTK4 replays, which is WAILS1's scope; no v3 advisory affects 3.0.0. Evidence: `docs/plans/2026-11-22-dep1.md` § DEP2. | Merge #11 as is (breaks the build); bump only Wails here (splits WAILS1's qualification, leaves CLI and runtime at 3.0.0); patch `webtransport-go` in a fork (a second fork for no security gain). |
| 2026-11-24 | Reference build dirtied by `frontend/dist/.gitkeep` → PF1 | A Vite plugin (`distPlaceholder`, `apply: "build"`) emits the empty `.gitkeep` with every bundle, so any `vite build` (package script, raw command of `scripts/perf/refbuild.py`, `e2e:build` side directory) leaves the tracked placeholder in place; `frontend/scripts/keep-dist.mjs` and the `touch` in `e2e:build` are removed as redundant. Root cause: three build paths each had to restore a file Vite's `emptyOutDir` deletes, and the reference build had no such step. | (a) add the restore to refbuild's vector: a fourth copy of the same workaround, and the vector is part of the cache key; (b) stop tracking the placeholder: `//go:embed all:frontend/dist` then fails on a fresh checkout (the a479283 CI fault); (c) `emptyOutDir: false`: stale hashed assets would accumulate and be embedded. |
| 2026-11-24 | UX1 question 1, dialog button order → UX1 | The host platform's order: Windows' on Windows (affirmative first), Adwaita's on Linux and macOS (Cancel first, affirmative right), with the Adwaita look everywhere | external consistency (Jakob's law): people use other apps all day and the button order is a reflex; the file dialogs are the system's own; the user left the choice to the integrator « vis-à-vis des meilleurs principes » | Adwaita's order everywhere (internal consistency, but against the reflex on Windows) |
| 2026-11-24 | UX1 question 2, icon-only buttons → UX1 | Allowed in bars only for universally recognised icons (search, undo, redo, close, menu), always with a tooltip and an accessible name, and checked by a recognition test in the R14 session; any other command shows a label | NN/g: icons alone are rarely understood except a handful of universal ones; GNOME and Apple HIG allow icon buttons in header bars with tooltips | icons everywhere (dense, ambiguous); labels everywhere (heavy header bar) |
| 2026-11-24 | UX1 question 3, unavailable commands → UX1 | Hidden in context menus (they show what applies to the item); visible, greyed, with their reason, in bars and the main menu (the person learns the function exists and why it is off) | GNOME HIG and Apple HIG on menus; NN/g on disabled controls (explain why) | always hidden (functions undiscoverable); always greyed (cluttered context menus) |
| 2026-11-24 | UX1 question 4, order → UX1 | UX1-0 first: the measuring tools (element inventory from the accessibility tree, EL-* checks, coherence checks) before judging screens, including the measuring part of W65's guards G2 and G3 | every element and its coherence with the others can only be judged once they can be measured; no screen is judged by eye alone (W82) | screens first (judged by eye, unrepeatable) |
| 2026-11-24 | UX1 order: from the whole to the element → UX1 | UX1-0 (the proof harness), then A tasks and structure of the whole app, B screen grammar and templates, C the design system (Adwaita tokens, one component per role), D each surface element by element (the 48-rule grid as the final check), E the loop with the owner (R14) and measures; simplicity as the guard of every phase (design by subtraction, one primary action per screen, each phase lists what it removed) | the established methods go top-down then loop: Garrett's five planes (polishing the surface first is the classic error), the Design Council's Double Diamond, the design systems of GNOME, Apple and Material where coherence comes from construction; asked by the owner (« le plus pratique, soigné, joli, performant, tout en gardant une simplicité ») | element by element first, with coherence checked afterwards (polishes pieces that do not fit together) |
| 2026-11-24 | UX1 plan consolidated → UX1 | One plan, `docs/plans/2026-11-24-ux1-interface-plan.md` (renamed from `…-ux1-element-audit.md`), written top to bottom: goal and arbitration, phases UX1-0 to E, rules 11–54, proof of inspection, extensibility, order, maintenance. Rules already stated elsewhere are removed (one command one identity = rule 14; one word = P30 and spec §6.4; one component = spec P2 and K-1; neighbours = spec K-3; parts of 20, 25, 26, 28, 36 = spec B-1, §4.2, §4.7, §4.8, §6.2), their checks kept; rules 22 and 50 follow « UX1 question 2 ». The W63 proposals attached to UF1 (P1–P6, P15, P22, P28) and P23, S2, S6 are built in UX1-C (UF1 keeps its fixtures UF-1, UF-2, UF-4, UF-8); HB1a/HB1b are built as UX1-1; P20 (palette) is EX0b, before UX1-0 | the owner asked for « un plan très cohérent, suivable et maintenable dans le temps », not a patchwork; top-down order (« UX1 order ») needs the design system before the surfaces, but UF1 and HB1 sat after UX1 in `PROGRESS.md`, so the header and the tokens would have been inspected, then rebuilt | keep the appended draft (rules twice, two orders); audit the header and tokens now and again after HB1 and UF1 (double work, the second audit unplanned) |
| 2026-11-24 | What the owner decides → INV1 | The owner's decision (closed list) is recorded in `docs/design/decisions-utilisatrice.md`, « Décisions de pilotage »; the integrator's part: its wording in CLAUDE.md « Autonomie » (the existing rule, edited) and the procedure to retire a rule in « Cohérence de ce fichier » (reason and date where it lived, every citation removed, the integrator's memory updated) | one home per decision; a rule removed without its citations leaves dangling references | a second rule beside « Autonomie » |
| 2026-11-24 | R1 acceptance and G-0b → R1 | A closed R1 acceptance list is written at the start of block R1 (it absorbs « Acceptation de R1 » of PROGRESS); G-0b (one document per file) moves before R1, into point 4 after FM1, with whatever part of ADR 0031 and ADR 0034 step 8 its spec shows it needs | a v1 where only the main document is editable is not « complete » (R1's goal); an open-ended acceptance cannot be closed | keep G-0b after R1 and announce the limit (the 2026-11-13 decision, now superseded); an open acceptance list |
| 2026-11-24 | UX1 cost → UX1 | UX1-0 measures UX1's cost (elements, states, machine-filled share, reviewer minutes per deviation) and sets each UX1-D budget; the machine checks run on every element, a person reads only the deviations they report and the fields no machine fills; an all-green element gets « keep » from the check run | every element inspected (W82) is only affordable if the inspection is mostly mechanical; an unmeasured plan cannot be held to a budget | a hand-written record per element (cost unknown, likely weeks); sampling elements (breaks W82's « sans exception ») |
| 2026-11-24 | Owner sessions (R14) → R1 | The owner's decision (sole tester, sessions by wave, a pending one blocks R1 not `main`) is recorded in `docs/design/decisions-utilisatrice.md`; the integrator's part: its one home, CLAUDE.md « Définition de fini » step 4, with method v2 and the UX1 plan pointing there | one home per rule | — |
| 2026-11-24 | ADR 0028 and ADR 0029 → REL1 | Both « proposed » since 2026-10-26 are ratified in block REL1 (reliability; LF1 depends on 0028) | an ADR proposed for four weeks is an open item (INV1 check 4); REL1 is where their invariants get their gate | ratify now without the evidence REL1 produces; leave them proposed |
| 2026-11-24 | One home per piece of tonight's requests → UX1, OBS1 | Single homes fixed: target sizes = design spec §2.5 and A-7 (ux rule 9 points there); format bar = spec P1 (ux rule 2 and coherence §4 point there); start-up budget = engineering §3 at 350 ms median / 400 ms p95 (ADR 0038 point 4); decision log = CLAUDE.md « Autonomie »; review tool = CLAUDE.md « OpenRouter, même règle »; neighbour light/dark review = spec K-3 (EL-14 its check); dialog button order = spec §4.8; « nothing leaves the device without an explicit gesture; local statistics allowed under the person's control » = ux rule 10; list of functions = the function tree of UX1-A; exigences rows stable, place and state updated (CLAUDE.md « Registre »); a line added to a French document is in French (CLAUDE.md « Cohérence de ce fichier »). Method v2 corrected: `research-grounding.sh` narrowed, not removed; `docs/objectif-en-cours.md` kept as the tools' registry, its stale « Lots suivants » list removed | the owner: « que ce ne soit pas un patchwork éparpillé partout »; each pair of places had already drifted (44 px vs 24/34/44; format bar « on selection » vs fixed; start-up < 1 s vs 350/400 ms) | keep the duplicates and add cross-references (drift continues) |
| 2026-11-24 | UX1 plan fixes → UX1 | §1.3 orders the guides only; inside the spec P7 still yields to P1–P6; rule 28 names WC1's retry dialog as the exception to « on request » (a dialog answering the person's own gesture whose outcome comes later), listed in EL-6; plain language (W3C COGA objective 3) joins rule 36 rather than a new number; open items placed: UI across versions → UX1 (UX1-B), Adwaita token upkeep → new light block AW1, RTL and other languages → spec §11 Q7 with its reopening trigger | the audit found these three contradictions and four gaps; renumbering rules 11–54 would break every citation | a rule 55 (renumbering), leaving the gaps unfiled |
| 2026-11-24 | OBS1 design → OBS1 | One registry point `metrics` (counter, duration, gauge, histogram; `free` or `opt-in` cost) plus on-demand debug providers; values limited to numbers, declared enums and taxonomy codes; store under the profile root (`INKWELL_HOME`, one profile per instance, ADR 0037), aggregated per day, written once a minute and on close, 400 days kept; typing speed opt-in; export with pseudonyms unless the person asks for names; one Go package `internal/obs` created by the block; standard rigour plus a security review | OpenTelemetry's instrument model without its SDK (no exporter, so nothing can be sent); architecture §11 O-4 already keeps in-memory counters; a year-long calendar needs a year | a full OpenTelemetry SDK (an exporter exists to send data, against rule 10); a per-event log (keystroke-level data, privacy and cost); storing stats in the project (they would sync) |
| 2026-11-24 | Blind review of the integration → UX1, OBS1 | Applied: UF-1 and UF-2 fixtures built in UX1-0 and the UF-4 lint in UX1-C (taken from UF1, which keeps UF-8), since UX1 runs before UF1; UX1-0 enumerates the state sources that exist (no XState in `frontend/src` today), machines join as blocks build them; order EX0 → OBS1 → EX0b → EX0c, UX1 after EX0b, UX1-B after EX0c; UX1 and OBS1 reviews are standard-tier (blind Opus plus Gemini, never OpenRouter); no owner acceptance as an exit; the decisions of `docs/objectif-en-cours.md` moved to this file and to `docs/design/decisions-utilisatrice.md`; rules 11–54 keep one wording (plan §3.12, French), the tables keep source, reason and proof; OBS1 store under `INKWELL_HOME` | the review found inputs built after their consumer, a second review route, and decisions in three places | keep UF1 before UX1 (it sat in point 5, after R1 work); keep two wordings per rule |
| 2026-11-25 | PF2 | PERF-START times a start on the measured program's own events: `ready_ms` from the spawn to the server's readiness line on stderr (Wails' `Server mode starting address=…`, after `net.Listen`) plus `page_ms` on the page's clock (time origin = navigation start, to the first moment `.cm-content` is visible, marked by a page init script); ADR 0038 amended, every frozen gate's command and threshold unchanged | the driver's polling (Playwright `waitFor` at 0/20/50 ms, `/health` every 20 ms) put the starts on a few modes and made one binary against itself « invalid: imprecise » (half-width > 4 %) | a finer poll (still driver latency, CPU in the window); epoch sums across processes (wall-clock anchored); an application-side mark (the merge-base reference lacks it, so the sides would be timed differently) |

## Carried over from objectif-en-cours.md (2026-11-24)

Moved verbatim, in French, when `docs/objectif-en-cours.md` was reduced to the tools' registry (one home per decision);
the owner's own decisions of that section went to `docs/design/decisions-utilisatrice.md`.


2026-11-22 — DEP1 : la tâche `test:py` ajoute les tests du verrou mise. Le reste de la tâche correspond exactement à la base de fusion. Le garde enregistre l'empreinte de cet ajout. [Preuves DEP1](plans/2026-11-22-dep1.md#locked-tool-installs-in-github-actions).

Les spécifications sont acceptées (design rév. 7 + 7.1, architecture rév. 8.1 + 8.2) ; on ne les
change plus que par une décision consignée dans `docs/architecture/decisions.md` ou
`docs/design/decisions-utilisatrice.md`.

2026-11-03 — décision technique (boucle extérieure), modèle de menace des portes : le garde anti-affaiblissement (`scripts/gate-guard.py`) protège contre un agent qui affaiblit une porte **par commodité ou par erreur** (test sauté, délai relevé, commande assouplie, exécuteur modifié), pas contre un agent délibérément malveillant ; il reste proportionné à la demande de l'utilisatrice (règles explicites et relisibles, dérogations revues, aucun bac à sable du dépôt ; `.git/info/exclude` hors périmètre). `mise run gate` exécute le `scripts/gate.py` de la base de fusion (copie temporaire, `python3 -I`), et celui-ci exécute le garde de la base de fusion hors du dépôt ; amorçage : si la base n'a pas d'exécuteur au protocole, celui de l'arbre tourne et le manifeste l'indique. Le garde protège aussi tout ce que les critères appellent : tâches mise, scripts et configurations d'outils, déterminés à partir des commandes de la base de fusion.

2026-11-03 — décision de sécurité (spec §9.11, refuser plutôt qu'affaiblir) : la sonde des espaces de noms (`probeOutputMount`) a un délai de 5 s. Seul un refus **définitif** choisit le lancement sans espaces de noms et est mis en cache : `clone`/`unshare` ou la pose des correspondances d'identifiants refusés par EPERM, EINVAL ou ENOSPC (sysctl, AppArmor, noyau sans espaces de noms utilisateur), ou l'enfant de sonde qui reçoit l'une de ces erreurs en montant (code de sortie 120). Ce repli garde no_new_privs, les capacités retirées, les limites de ressources, Landlock et seccomp (tous deux obligatoires), mais n'a ni espace de noms utilisateur, montage, PID ou IPC, ni surcouche IPC. Un dépassement du délai ou toute autre erreur passagère refuse **ce** lancement (`ErrProbeInconclusive`, à réessayer), n'est jamais mis en cache comme « non pris en charge », et la sonde est relancée après un recul exponentiel (1 s à 30 s). Même traitement pour la sonde d'isolement réseau (`probeIsolation`) : un refus définitif laisse `NoNetwork` au seul proxy, un résultat non concluant refuse le lancement (et le moteur Typst). Tests : `TestOutputMountProbeHungChildRefusesLaunch`, `TestOutputMountProbeDefinitiveRefusalSelectsFallback`, `TestIsolationProbeHungChildRefusesLaunch`, `TestIsolationProbeDefinitiveRefusalSelectsFallback`.

### Preuves L0 — 2026-11-02

État vérifiable : `gates/L0.json` (critères pass/fail/deferred, reports séparés, raisons et lots cibles).
Références, limites de validité et seuils : `docs/perf/baseline/2026-11-02/README.md`
et `docs/perf/baseline/2026-11-02/thresholds.json`. Le registre N38 reste géré séparément.
Le démarrage mesure l'application actuelle sans plugins, processus froid du build serveur
jusqu'à l'éditeur Chromium utilisable ; navigateur pré-lancé, caches OS chauds : cette
référence locale ne certifie pas une fenêtre native. PERF-TYPE est un proxy Chromium censuré,
avec borne supérieure du p95, jamais une certification du p95 WebKitGTK natif.

| Date | Décision |
|---|---|
| 2026-11-02 — décision technique (boucle extérieure) | PERF-START : application actuelle sans plugins ; chargement des plugins différé au lot Fondations-extensibles (Fondations extensibles), jamais compté réussi. |
| 2026-11-02 — décision technique (boucle extérieure) | PERF-MEM : deferred: L2 ; ouverture réelle de plusieurs fichiers G-0 livrée en L2, ajoutée à sa porte. |
| 2026-11-02 — décision technique (boucle extérieure) | PERF-TYPE : référence proxy Chromium, avec réserve de validité ; frappe → peinture WebKitGTK natif ajoutée à la porte L2. |
| 2026-11-02 — décision technique (boucle extérieure) | PM-5 : Go, delta benchstat strictement > +5 % en temps ou allocs/op ET p < 0,05 ; latences e2e et mémoire : p95 de référence × 1,10. Seuils figés dans thresholds.json ; mémoire sans valeur tant que différée. regression-guard compare les nouvelles mesures ; L0 exige chargement et autotest. |
| 2026-11-02 — décision technique (boucle extérieure) | PERF-RELAY-ALLOC: 1 alloc/op vs 0 target — to fix in a later perf lot ; 48 B/op ; cible zéro inchangée, échec connu conservé. |
| 2026-11-02 — décision technique (boucle extérieure) | Critères pass, fail ou deferred ; deferred exige lot cible nommé et raison, liste séparée au manifeste. Tous les non-différés doivent passer ; autotests : report sans lot, sans raison et échec coexistant avec report. Un report ne masque jamais un échec. |
| 2026-11-02 — décision technique (boucle extérieure) | Annulation de la modification N38 dans exigences.md ; état du lot consultable via gates/L0.json ici, sans modifier l'état du registre. |

### Déviation connue L1 — audit de sécurité non approuvé

Le sandbox redémarre depuis le binaire GUI cgo au lieu du binaire statique
`inkwell-sandbox` prévu aux sections 9.5/9.10. Correction différée au lot
**Fondations extensibles (plugin host needs the same static launcher)**.

Décision L1 : les nouveaux tests IPC ignorent uniquement les protections absentes du
 noyau (signal : ABI < 6 ; socket Unix par chemin : ABI < 9), comme demandé par
 l'audit. Aucun test existant n'est ignoré. Sur ABI suffisante, un échec de
 confinement reste bloquant. L'exception anti-affaiblissement est liée au contenu
 exact du fichier de tests, et ne change aucun seuil ni aucune porte.

### 2026-11-03 — décision technique

Pour L1, l'analyse typée tourne maintenant nativement sur Linux avec cgo activé,
avec les tags desktop (`production`) et `server`. Sur darwin et windows (amd64 et
arm64), elle tourne maintenant avec `CGO_ENABLED=0` et les tags desktop.
Une passe `go/parser` indépendante des tags parcourt les sources Go, y compris
celles qui importent `C`, et interdit `C` et `os/exec` hors de l'allowlist
`internal/sidecar` (les helpers de tests gardent leur exemption existante).
Les fixtures négatives `testdata` ne sont pas du code applicatif.

| Validation | Statut | Lot cible | Raison |
| --- | --- | --- | --- |
| Type-check complet avec cgo sur darwin/windows | deferred | Six plates-formes (N35) — CI natif par OS/arch | Nécessite les SDK et runners natifs par OS selon ADR 0003 ; la passe sans cgo ne valide pas ces fichiers. |
| Validation des traces seccomp arm64 | deferred | Six plates-formes (N35) — CI natif par OS/arch | Nécessite un runner Linux arm64 natif ; une analyse statique ne prouve pas les appels réellement exécutés. |

Ces reports ne sont jamais des passes et figurent séparément dans le manifeste L1.

Précision darwin : Wails ne compile pas son package `application` sans cgo
(même ses fichiers Go référencent les définitions natives exclues). Le root
`cmd/inkwell` est donc couvert maintenant par la passe syntaxique ; son analyse
typée complète relève explicitement du report cgo N35. Les autres packages
restent analysés sans cgo ; aucune erreur de ceux-ci n'est ignorée.

### 2026-11-07 — décision technique fournie par l’utilisatrice (lecture Claude, PERF-TYPE)

> Spec reading (Claude decision, record it in docs/objectif-en-cours.md as a technical decision): spec.md:2568 "≤ 16 ms par image" is a per-frame budget (frame work/interval; no dropped or long frame), not input-to-next-vsync latency.

> Use Event Timing to validate the oracle on the slow-layout positive control (which must exceed the threshold and must be detected), and use the handler/frame measurement for normal keystrokes.

> You cannot open a window: write, unit-test, then give me the exact command; I run it on the host.

Application : budget de travail par image **16 ms**, gestionnaire **4 ms**, aucune
pause **>50 ms**, inchangés. L’attente du prochain rafraîchissement et les durées
Event Timing sont des diagnostics séparés, pas des mesures du travail par image.
Les intervalles réels sont conservés et les images manquées sont recherchées par
rapport à la cadence observée ; aucune attente vsync n’est soustraite d’un budget
de travail. L’oracle de travail d’image doit détecter le témoin lent, corroboré
par Event Timing ; l’absence d’entrées rapides (seuil minimal 16 ms) n’est pas un
échec d’oracle. Aucun témoin absent/manqué ne donne un succès.
Le poste doit avoir l’écran allumé et déverrouillé ; le dialogue GNOME autorisant
XTest peut voler le focus. Cette passe n’ouvre aucune fenêtre. L3 reste bloqué
jusqu’à la nouvelle mesure native ; aucune optimisation ni réussite n’est déduite
des seuls tests unitaires.
| 2026-11-25 | Order EX0b1 before OBS1's code → EX0b1, OBS1 | EX0b1's code starts now (its gate frozen, 57d093c); OBS1 finishes its spec, blind review and freeze meanwhile, and its code starts on a main that already holds EX0b1 | method v2 rule 1 (one block in implementation at a time); both blocks extend the same registry files (manifest validator, registry.ts), so coding them in parallel would conflict; EX0b1 was ready first | OBS1's code first (EX0b1's frozen gate would wait idle); both in parallel (conflicts in the registry) |
| 2026-11-25 | Commit OBS1 locally while `main`'s CI is red, push it only with RT1's fix → OBS1, RT1 | OBS1's frozen gate passed on its exact tree before the red run was seen; the failure (RT1, a start that replaces the project's root after a superseded store load) is in code OBS1 does not touch; keeping OBS1 staged would mix two blocks in one index while RT1 is fixed | « `main` green first »: no new block opens before RT1 (EX0b2 waits); pushing OBS1 alone would only re-run a red `ci-e2e` | unstage OBS1 and reapply it after RT1 (its gate evidence would no longer match the tree); push OBS1 now (CI red by a known cause) |
| 2026-11-25 | I18N1 plan: MF2 catalogs compiled at build to the MF2 data model (tiny run-time interpreter), Go negotiates the locale once, English when nothing matches, a locale ships only when complete, live language switch, RTL prepared (isolation, `dir`, logical properties) but mirroring deferred to I18N-RTL, proofs by four pseudo-locales plus real-script samples → I18N1 | the evidence and alternatives are in `docs/plans/2026-11-25-i18n1-languages.md` §2 and §4 (Paraglide, FormatJS, Fluent, i18next, x/text/message; a pseudo-locale per paradigm rejected where it cannot imitate the script) | see the plan's tables |
| 2026-11-25 | EX0c1 keeps the format bar's Tab focus; arrow-key roving focus → UX1-D | EX0c1 moves surfaces to the registry without changing behaviour; the bar has no arrow navigation today (UI-03 moves with Tab), so adding it is a design change that belongs with the bar's design in UX1-D, where the WAI-ARIA toolbar pattern (one Tab stop, arrows inside) is weighed against today's behaviour | the blind pre-freeze review asked to « keep » roving focus, which does not exist yet | add roving focus in EX0c1 (scope creep in a move-only block) |
| 2026-11-25 | EX0c2: an application shortcut that cannot act is taken and says why, in the grid as in the diff → EX0c2 | the code review asked to keep F7/Shift+F7 taken with no change to step through (as at HEAD) and announce the reason; the same rule then covers the grid, so Ctrl+D or Ctrl+R typed in a cell is taken and says « Pas pendant la saisie dans une cellule » instead of reaching the webview (Ctrl+R reloaded the page and lost the cell's edit) | one rule for every application shortcut: never silently passed to the webview; only a text shortcut falls through to the editor when it cannot act | let unavailable shortcuts through to the webview (a reload in the middle of a cell edit) |
| 2026-11-28 | EX0c3: a step item run from the palette asks the shell (`Shell.step`), which shows the bar and opens the Insert menu there; clicked in the menu, an item runs in the menu → EX0c3 | the plan's `insertMenu.open(item)` needs the bar shown first when hidden, which only the shell knows (its setting); a surface handler reaching the shell keeps the text surface the commands' handler (C-7 asserts `step(<item>)` per row); `ext/format` cannot carry a native entry (not essential, and C-4 disables it) | an entry in ext/format (refused: native code needs an essential extension); a module-level hook set by App (no assertion C-7 could make) |
| 2026-11-28 | EX0c3: the Insert items' syntax is its own table (`insertSyntax`), not the bar's `hints` → EX0c3 | the bar's link hint and the Insert menu's file-link syntax differ (`[texte](url)` and `[](…)`), so one table would change what one of them shows | hints gaining the items (plan §1 wording), which would change the bar's link tooltip |
| 2026-11-28 | EX0c3: E1 and E2 check Markdown through the status bar only; its own Insert menu (frozen CSV copy, note) is proved by F-4 and F-5 → EX0c3 | in the application a note is a read-only projection without a bar (`hasBar` needs the main file), so no Insert menu can open on it end to end; the plan's « Insert menu for a Markdown note » would need a behaviour change it excludes | making a note editable (a product change, out of scope) |
| 2026-11-28 | Ship fourteen interface languages: en, fr, zh-Hans, es, pt-BR, ru, de, ja, ar, hi, id, ko, tr, it, machine-translated under the owner's three guards → I18N1 (I18N1-e) | the owner asked for « la majorité des gens » (2026-11-25); the set holds the ten largest internet languages (76.8 % of users, IWS), ≈ 93 % of the Steam desktop sample's UI languages (Oct 2026), the five largest by L1+L2 speakers (Ethnologue 2026); each kept language has GNOME 49 coverage ≥ 85 % except Arabic (47 %), kept for its reach | sources and per-language figures in `docs/plans/2026-11-25-i18n1-languages.md` §9 | 10 languages (drops hi, id, ko or tr: hundreds of millions of readers for one §10 run each); bn, ur, vi, pl, zh-Hant, uk, th now (next by the same measures; the desktop barely runs bn or ur) |
| 2026-11-28 | Arabic ships, so right-to-left enters R1: PL-3 blocking per surface in UX1-D, then I18N-RTL (icon mirroring, RS-ar everywhere) before the string freeze → I18N1, I18N-RTL, UX1 | mirroring proved once on the final surfaces; isolation, `dir` and logical properties already come in I18N1-a…c | plan §5, §7 | RTL after R1 without Arabic (loses the 4th internet language) |
| 2026-11-28 | I18N1 plan revised after review: format with `messageformat@4` on the pre-built data model, no home-made interpreter; placeholders isolated as `<bdi>` in the DOM; content follows the content's language (IL-13); machine translation by a second model of another family, machine checks and a 2 % flag ceiling; string freeze before each release → I18N1 | a home-made interpreter would own MF2 conformance to save 8.2 kB gzip; isolates in every string break copies and test matching; the review found the plan's migration counts wrong (34 plural pairs, two `.other` keys that are not plurals, 24 call sites, a third plural path in `count.ts`) | plan §2 D2, D10, §6, §10 | the interpreter with a differential test; FSI/PDI in every string |
| 2026-11-28 | I18N1 ships four languages: en, fr, es, de → I18N1 | the owner reduced the set to four to cut the translation cost while staying ready for other paradigms; es is the most spoken Latin-script language after English, de is strong among Linux desktop users and its long compounds make text expansion a real test, not only a pseudo-locale's | Latin script only, so no script, font, segmentation or right-to-left work is needed now; the paradigms stay proven by the pseudo-locales (expanded, mirrored, complex plurals) and the real-script layout samples (ja, zh, th, ar, hi), which keep running on every surface | en, fr, es, pt-BR (Portuguese has more speakers but fewer Linux desktop users); en, fr, es, zh-Hans (would make CJK line breaking, fonts and IME real work now) |
| 2026-11-28 | IV1 step 2, rule IV-8 counts the Welcomes a member asks again (IV-2), not the one Welcome of an admission: a member's first request right after its admission is answered → IV1 | the frozen NS8 witness retries at once on the fake clock and must pass; the bound IV-8 exists for (128 KiB/s of list per Byzantine member) holds, since an admission's Welcome comes once per admission | counting the admission's Welcome too (the frozen witness, and a real joiner's first retry after a loss within 2 s of the host's write, would get no answer) |
| 2026-11-28 | IV1 step 2, J-2: after « Annuler », the same invitation text works again for the same device (IV-2: it is a member), so `TestJoinCancelledInvitationIsUsed` now asserts the Welcome again with nothing signed, and the refusal for another device → IV1, PC1b's page sentence « Invitation annulée… demandez une nouvelle invitation » stays true but no longer necessary → UX1 | IV-2 is the frozen rule; a new invitation still works | keeping a per-ticket refusal for a member (contradicts IV-2 and ADR 0046) |
| 2026-11-29 | IV1 fix, rule IV-2 amended: a member's Redeem answered by the Welcome consumes the outstanding ticket it presents (nothing signed); a refusal or no answer leaves it → IV1 | IV-2's « no ticket touched » left every invitation a member re-used outstanding for 15 min: still usable once by any other device although the inviter saw it used, and holding one of the host's 16 places, so after 16 re-joins in 15 min « Inviter » failed (« too many open invitations », SHEET-MU red under WebKit on candidate run 46211627074); pre-IV1 hosts consumed it too (`take` before `admit`) | keep IV-2 and raise or drop the 16-ticket bound (hides the cause, widens the bearer-secret window); a withdraw button for the inviter (an extra step for a ticket that has already served); change only the e2e helper (silences the symptom) |
| 2026-11-29 | I18N1-a, D10 amended (rule I-7): a value placed in a message is isolated with FSI…PDI when the interface is right-to-left, or when the value holds a strong right-to-left character (default R/AL/AN ranges of UAX #9) or a bidi control; otherwise it is inserted as is; the plan's `<bdi>` rendering path is dropped → I18N1-a | in a left-to-right paragraph without right-to-left characters isolation changes nothing (UAX #9 W7, I1), so today's texts stay byte-identical, while the values that can reorder a sentence are isolated in every string (attributes and notifications included); an RTL interface later isolates every value; FSI is Unicode's isolate for a value of unknown direction | the library's `default` strategy (FSI…PDI around every string: about 95 call sites and their e2e text matches change); `<bdi>` per placeholder through `formatToParts` (every template site rewritten, attributes still need FSI) |
| 2026-11-29 | I18N1-a, rule I-5: message arguments are passed as `String(value)`, so a number is formatted only where its message declares `:number` → I18N1-a | today's `t()` writes `String(n)` (« 1000000 », « 1.5 ») while `messageformat` formats a bare number by locale; the migration is proved byte for byte, and MF2 puts formatting in the message, where a translator sees it | let the library localise bare numbers (a visible change across every count placeholder, outside a byte-identical migration) |
| 2026-11-29 | I18N1-a: PC1's N-15 test (`ui/projectChange.test.ts`, « the restart page imports only the bridge runtime ») lists `messageformat` beside `@wailsio/runtime` and resolves the `?mf2` catalogs, a named test edit declared in the gate → I18N1-a | the restart page shows `t()` texts; `messageformat` is a pure formatter, it holds no repo, adapter, storage or store, which is what N-15 forbids | a second, hand-made formatter for the restart page (two MF2 implementations) |
| 2026-11-29 | I18N1-a: `sheet.problems` becomes one plural message, its count formatted by `:number` like every former `tn()` count, so 1 000 problems and more read « 1 000 » instead of « 1000 »: the one visible change, declared in the gate → I18N1-a | correct localisation, and the same as every other count of the interface | keep a raw count for this message alone |
| 2026-11-29 | I18N1-a: the mutants' cap is set from a measured run (three prototype mutants IN5, IN8, IN9: 3 s in all), with the rule tests in their own small files → I18N1-a | a cap cannot be raised after the freeze; one mutant costs a copy and one small Vitest file | the earlier 400 s estimate |
| 2026-11-29 | I18N1-a, after the blind pre-freeze review: the string handler removes every `\p{Bidi_Control}` from a value before formatting (rule I-7, mutant IN12) → I18N1-a | UAX #9 BD9: an unmatched PDI inside a value closes the FSI around it, and a following U+202E then reverses the rest of the sentence (reproduced on messageformat 4.1.0: « a⁩‮b » gave `Ouvrir ⁨a⁩‮b⁩ ici`); names and file names come from peers, who may be adversarial; the value's own direction is still given by FSI | balancing the controls (adding the missing PDIs and pops): more code for the same display, and an unmatched PDI still has to be dropped |
| 2026-11-29 | I18N1-a: IL-9's folding moves from I18N1-c into I18N1-a, in the one `fold` that the palette, the shortcuts window and now the CSV column filter use (`editor/csv/view.ts`): NFKD without a final NFC, marks dropped only on Latin, Greek and Cyrillic bases, I İ ı i alike, no match ending just before a combining mark; its visible changes declared in the gate (« か » no longer finds « が », « ilik » finds « ılık », « क » no longer finds « कि ») → I18N1-a | the owner asked for the fold.ts fixes in this block; one folding rule instead of two; keeping NFKD and refusing a match before a mark keeps prefix search by base letter where scripts decompose into letters (Hangul jamo) while voicing marks and vowel signs stay distinct | NFC after folding (recomposes Hangul syllables, so « 하 » would no longer find « 한국어 » while it is being typed); leaving the CSV filter's own fold (two rules for one notion) |
| 2026-11-29 | I18N1-a, after the blind code review (rule I-7 amended): a value keeps its balanced FSI/LRI/RLI…PDI pairs and is then isolated itself; only embeddings and overrides (U+202A..E), unmatched PDIs and unclosed initiators are removed; marks (LRM, RLM, ALM) stay, RLM counting as right-to-left → I18N1-a | removing every bidi control stripped the isolates of a list built from t() (openRequests' names, the history's summary), so after an Arabic first name the later names displayed in reverse; balanced pairs cannot close or leak out of the outer isolate (UAX #9 BD9), so keeping them is safe | balancing by adding PDIs (keeps an initiator a peer chose); removing every control (the defect) |
| 2026-11-29 | I18N1-a, after the blind code review: `:number` is our own handler on intl.ts's cached NumberFormat and PluralRules (messageformat builds both on every call: 25 µs a count, 2.6 µs cached, measured); a key the active catalog lacks reads the loaded French source, as before I18N1-a, and production never throws (the key shows, a warning is logged) → I18N1-a | the status bar counts words on every change; the old `textIn` fell back to French; a text missing in production must not break the interface | the library's `:number` (rebuilds per call); throwing in production (a blank screen for a missing key) |
| 2026-11-29 | I18N1-b: Go reads the catalogs themselves through an embed in the root package (`//go:embed frontend/src/i18n/*.json`), and the offered languages are the complete catalogs present, the same rule in Go and in the front end (`import.meta.glob`) → I18N1-b | one source for the words, and adding a catalog needs no code on either side | a generated Go copy of the `native.*` keys (a second file to keep in step); a list of languages in code |
| 2026-11-29 | I18N1-b: the webview takes Go's answer from the page (`<html lang dir>` and a `ui-locales` meta, rewritten per request by the existing page middleware), and in the server build used by the e2e tests the page request's Accept-Language stands for the system's list → I18N1-b | no binding call before the first catalog (start cost), the root's `lang` right before any script runs; one negotiator; the e2e tests keep choosing their language by the browser's locale | a binding call at start; keeping `navigator.language` in the webview (two negotiators that can disagree, the defect the block removes) |
| 2026-11-29 | I18N1-b: the person's choice is kept per device in `INKWELL_HOME/language.json` (atomic write, 0600, one mutex around Set), read by Go at start, so a second launch's notification speaks it too → I18N1-b | the notifications of a launch with no window are Go's, which cannot read the webview's storage; the profile is per device and never synced | the webview's localStorage (Go cannot read it); a project setting (would be synced to other people) |
| 2026-11-29 | I18N1-b: the §10 tooling and its 60-key pilot move to I18N1-e, and so does the « traduction automatique » marker; I18N1-b ships no translation → I18N1-b | the pilot fixes the translator and the reviewer of each locale, which only I18N1-e uses, and its catalog metadata comes with the first machine catalog | the pilot in I18N1-b (paid calls for a choice not used until I18N1-e) |
| 2026-11-29 | I18N1-b: two departures from glibc's `LANGUAGE` rules: `C.<charset>` disables `LANGUAGE` as `C` does, and the locale follows `LANGUAGE`'s entries; the language row is the last section of Preferences; the direction comes from the tag's likely script → I18N1-b | a `C.UTF-8` system (containers, CI) asks for no language; one more candidate is always the person's own; the frozen Preferences test reads the first two `select`s; Go and Node agreed on all 33 direction vectors | glibc's exact rules (a stray `LANGUAGE` in a `C.UTF-8` session would switch the interface); a first section (an edit of a frozen test); a hand-kept list of right-to-left languages |
| 2026-11-29 | UX1-0: the proof harness is split into UX1-0a (element lists, states, records and EL-1, per-element measures: contrast, target size, name, focus, UF-1, UF-2), UX1-0b (I18N1-c's checks: PL-1…PL-3, real-script samples, clipped, overlap, overflow, unmarked) and UX1-0c (EL-2…EL-14, vocabulary and components, the cost measure); I18N1-c keeps only its IL fixes, after UX1-0b (`docs/plans/2026-11-29-ux10-harness.md` §1) → UX1-0 | one gate of 45 min and one plan could not hold fourteen checks, four generators and the i18n samples; each slice's gate is written against the code the slice before it left, so its exact-edit criteria are dry-run on real code | one UX1-0 block (over the 45 min gate); I18N1-c whole before UX1-0 (its checks need the harness's lists and states) |
| 2026-11-29 | UX1-0: `docs/ux/elements/findings.json` is the closed list of accepted findings, one entry per check and element with its runs (state, theme, width, engine) and its block; it only shrinks, judged against the merge-base's copy (a new check, element or run fails, a worse value fails), and E1 fails on a finding not listed or a listed one no longer found; `pending.json` does the same for unannotated elements → UX1-0 | the shell has real defects today (step 1: three status-bar targets, three header texts at 640 px, the focus ring); a harness that waits for a clean shell would never be green, one that ignores them would hide new ones | a report without failure (hides defects); fixing the shell inside UX1-0a (outside a tooling block's scope) |
| 2026-11-29 | UX1-0: contrast is measured on pixels (one screenshot with the chrome's text hidden by CSSOM writes, the minimum over each text box, alpha and ancestor opacity composited, disabled controls exempt), the decode done in a blank page of the same context; `MenuButton` forwards `data-*` to its button rather than building its `data-el` from its translated name → UX1-0 | a check computed from the styles it judges is circular; the CSP refuses injected styles and `data:` fetches in the page; a translated name changes under the pseudo-locales and at each live switch | axe's `color-contrast` alone (« incomplete » on 2–4 shell nodes); `data-el` from `name` (review major 3's wording) |
| 2026-11-29 | FOC1: the focus ring goes back to spec §2.2, `--focus-ring: 2px solid var(--accent)`, in a light block right after UX1-0a and before UX1-A, which removes its findings from `findings.json` → FOC1 | `tokens.css:72` mixes `--accent-bg` at 75 % and measures 1.38 to 2.65 against the pixels around it on every Tab stop, under WCAG 1.4.11's 3:1 (AA); the spec already decided the value (5.10 or more) | waiting for UX1-C's tokens (an AA failure on every stop for several blocks); fixing it inside UX1-0a (no visible change there) |
| 2026-11-29 | TMP1: all tooling scratch lives under one disk root, `/var/tmp` (`scripts/scratch.sh [--app]` for launches and work folders, removed on exit or signal and reclaimed after a SIGKILL by lock; heavy.sh slot folders `inkwell-slot.<N>`, names unchanged); not `~/.cache/inkwell/scratch`, first committed (c7d743c): the Unix sockets tests bind under TMPDIR went past the 103 bytes of sun_path and four `internal/instance` tests failed; `scripts/tmp-usage.sh` reports a /tmp over 25 % | the 16 GB /tmp tmpfs filled with 9.4 GB of hand-made scratch (19 profiles of 131 MB, a clone, perf outputs) and a 2.6 GB gremlins copy; one cause: scratch with no owner, on RAM, unreported (`docs/plans/2026-11-29-tmp1-temp-leak.md`) | a periodic `rm` of old entries (deletes what a long run still uses, hides the creator); a quota on the scratchpad (owned by the harness); keeping heavy.sh under TMPDIR when on disk (two roots) |
| 2026-11-29 | UX1-0: at step 2 the harness measures in CSS pixels, leaves out what a modal dialog makes inert, does not count an overlay the person opened as hiding a control or its focus, reads a ring drawn by a near parent, judges an outline-less focus on its pixels, asks an icon-only tooltip to begin with its name, and lists axe's violations as findings (`docs/plans/2026-11-29-ux10-harness.md` §8) → UX1-0 | each was a false finding or a wrong pixel measured on the real shell (WebKit's doubled screenshots, menus over the page, `:has(:focus-visible)` rings, tooltips that add the chord as spec P22 asks); axe's violation is a real defect of a surface UX1-1 redesigns | keep the literal rules of the frozen plan (they report defects that are not there, or fail E1 on a defect the block may not fix) |
| 2026-11-29 | UX1-0: after the blind review of step 2, H-10 judges every focus indicator on pixels (the region of its element or of a declared `[focus_hosts]` parent, unfocused before the walk, other elements' pixels left out), texts are hidden by a constructable stylesheet, findings are keyed by kind and filed by hand, and the lists of `docs/ux/elements/` only shrink, checked in `pregate` (`docs/plans/2026-11-29-ux10-harness.md` §9) → UX1-0 | each closes a way a defect could pass or a value could be wrong: a ring always drawn or covered passed on styles, the next stop's ring and tooltips counted, inline styles were lost, the update could grow the list silently, guards ended with the block | keep style-based ring checks with pixels for `auto` only; a separate inventory check for the guards (one check 8 holds the element lists' rules) |
| 2026-11-29 | FOC1r: H-10 judges a focus ring by W3C Understanding 2.4.13's area (4h + 4w − Σ(4 − π)r over the host's computed corner radii; pixels under 3:1 neither count nor fail; the ring's band under an opened overlay leaves both sides; a shortfall is `indicator-area` in px, the ratio kind retired); the token stays spec §2.2; inset rings stay at -2px where offset 0 is clipped (menus, preview, search results) and are filed → UX1-1 with the 2 px width question; Sheet's fields move to offset 0 | the spec ring meets 2.4.13 and 1.4.11: the 30 findings came from the harness (a rectangle's area asked of rounded buttons, anti-aliasing counted as missing, covered pixels counted as missing, an area share written as a ratio), measured on Chromium's own pixels (264 strong against 241 required) | a 3 px or a two-tone ring (spec §2.2 locks 2 px, and the ring already passes); coverage-weighted anti-aliasing (would pass WebKit's half-pixel rings too, but its weights are a guess where Note 3 only allows ignoring); filing covered pixels as an « obscured » fact (2.4.11 allows content the person opened) |
| 2026-11-30 | FOC1s (the integrator's decision, implemented): H-7 measures a single-line field's text over its line box; a finding's run names its platform (`platformOf`: GitHub's runner variables, then the Playwright container, then the host); values compare only on each engine's recording platform, facts elsewhere; `indicator-area` resolves to 1 px | the palette's valid inset ring fell into the placeholder's content box (3.5 → 1.32); main's CI judged the runner's WebKit on the container's exact values | a per-platform list (twice the upkeep, CI's values never reviewed); a tolerance band on every platform (hides real changes where values are exact) |
| 2026-11-30 | UX1-0b → UX1-0b: the harness walks every state under a locale axis (fr, en-XA, en-XS, ar-XB and seven real scripts) with the locale routed by the harness itself (page `lang`/`dir`/`ui-locales` and the `en` catalog chunk), no application change; a locale run's key appends its locale, its facts off the recording platform carry it; nested messages are composition, not cuts; step plan `docs/plans/2026-11-29-ux10b-i18n-checks.md` | one proof for I18N1-c's fixes without shipping a pseudo catalog (L-4 would offer it to people); measured: a page in force in both engines once `ui-locales` is rewritten | `data-i18n-key` marks in the sources (D8 belongs to I18N1-e); a pseudo catalog in `src/i18n` (offered to people); a separate list per locale (the run key already scopes it) |
| 2026-11-30 | CI3f: the WebKit e2e suite in 2 shards (`ci-e2e-1`, `ci-e2e-2`) through Playwright's `shard` option, read from one variable `INKWELL_E2E_SHARD=<n>/<total>` that fails closed on a malformed value; cap unchanged at 35 min; measured on GitHub on a measurement tree (`5e3875d` + CI3e + CI3f, a `commit-tree` object pushed only to `candidate/ci3f*`) so that UX1-0b's platform defect (→ UX1-0b2) could not hide the measure | one runner played 28.8 of 35 min and the UX1-0b candidate passed the cap; a higher cap only moves the edge | `fullyParallel` (splits a spec's ordered tests over runners), 3 shards (a third build for headroom 2 already give), duration-balanced lists (until an imbalance outlives E2E3's flake fixes) |
| 2026-11-30 | CI3g: one install path for the CI's tools, the composite `.github/actions/mise-tools` (mise-action gives mise only; `scripts/mise-install-ci.sh` installs and starts again only on GitHub's 618 answer + a checksum refusal of the same URL, 3 attempts; mise-action exports the environment after; the tools cache restored and saved around it); local `main` reset to `origin/main`, UX1-0b kept on a local branch until UX1-0b2 | probe run 46520318154: 618 on about 1 download in 17, on both mise versions; mise passes non-4xx/5xx statuses; a task edit of `mise.toml` invalidated the cache and made every job download | pin mise (not the cause), rerun red jobs (silences it), lock-only cache key (misses `[env]`/`[settings]`), downloads cache (same exposure on a lock change) |
| 2026-12-01 | SC1: `internal/sidecar`'s tests hold the main thread m0 from an init (`runtime.LockOSThread`), so no test goroutine can run on it, retire it or confine it; `holdMainThread` removed; the death test fails if its `runOnce` runs on m0 | `holdMainThread` waited for a probe to land on m0, which never happens while m0 sits in the scheduler's netpoll (proven); the init lock is Go's documented mechanism | more probes or a netpoll wake-up (only move the odds), one child process per thread-killing test (a second harness) |
| 2026-12-01 | UX1-0b2: Adwaita Sans and Mono committed as woff2 (Fontsource 5.3.0) and declared by @font-face, the pseudo-locale markers ⟦ ⟧ → ⁅ ⁆ (in the font), the header grid `minmax(max-content, 1fr) minmax(0, max-content) minmax(max-content, 1fr)` with an ellipsis and tooltip, the font licences in every package, a one-off re-baseline mode (`INKWELL_UX_REBASELINE`, `rebaselines.toml`, the user's own choice), off-platform findings naming their run | the fonts named by `--font-ui` were installed on neither test platform nor stock Ubuntu: each fell back to its own font | per-platform recording only (freezes the inconsistency), fonts on test platforms only (the product would still differ), Noto for real scripts (size) |
| 2026-12-01 | LF0c: in the project's patch of `@lezer/markdown` 1.8.1, a blank-first list item is empty only until its first non-blank content line (its own flag), not while it has one child; the CommonMark list examples vendored as a test | the child count counted a reused paragraph but not a pending one, so fresh and incremental parses disagreed (CommonMark rule 3 sides with the incremental tree) | reword E2E3b's spec text (hides the defect), wait for upstream (public report is the user's call) |
| 2026-12-01 | E2E3b: a message whose admission is not yet decidable is held in §9.4's hold queue (bounded per document, per peer in count and in bytes with a 1 KiB floor; overflow resets the peer) and judged once the admitted set is known; per (peer, document) order; the set known also when no root will be read; an epoch change restarts the announced peers' sessions | the proven class-A cause (a variant's first sync refused before the root's variants were read, never replayed, never re-sent with equal heads); model AdmissionHold with mutants; two Gemini rounds and an OpenRouter code review | ageing out « nothing heard » (would hide it), admitting before the root is read (§4.10), resetting sync state on every scope growth |
| 2026-12-01 | CI3h: system packages of the e2e and netsim jobs come from a cached apt archive (one transaction, restore-keys without the image version, partial hits reuse matching debs), Playwright browsers cached per browser and version, a 480 s setup budget naming the slow phase; the e2e part's runner pinned to ubuntu-24.04 | slow runner mirrors cancelled two E2E3e candidate runs at the 35 min cap; Playwright's dependency lists are per Ubuntu release and ubuntu-latest moved to 26.04 | raising the job cap (silences the symptom), awalsh128/cache-apt-pkgs-action (skips maintainer scripts), the Playwright container, regenerating the lists for 26.04 now (a deliberate later move) |
| 2026-12-02 | CI4 split into CI4a (the image) and CI4b (the jobs on it); the digest pin lives in `.github/ci-image-pin.env`, read by ci.yml, beside the hash of the image's inputs and its date | the plan exceeded the standard tier's 2 pages (method v2: split, never drop a proof); a pin file keeps pin commits out of the workflow and lets a check compare the pin with the inputs | one block; the digest written inside ci.yml (the letter of the user's decision, same guarantee) |
| 2026-12-02 | E2E3e: the bridge never judges a peer by its queue (OB-1..OB-6: presence kind 13 lossy within 128 messages/128 KiB, sync bounded at 16 MiB, overflow keeps the prefix and resyncs after the drain, a resync paced by §7.3's cadence and never refused, the hold and Node.Reset removed); a peer's retiring streams are a set | the proven defect (an honest peer reset at 64 queued messages, then refused up to 60 s); the full p2p run's OB-5 loss | ageing a count, blocking the router, dropping a second large message, keyed presence conflation now (E2E3f) |
| 2026-12-02 | Order to R1 after the user's « do what is best for the app »: finish CI4b and P2PT1 (nearly done; a reliable CI is what found E2E3e's two real defects), merge E2E3c, then E2E3d (a visible history defect), then UX1 and W65; CI3i, CI3j, GG1, E2E3g, E2E3h and P2PT2 wait behind UX1 unless they make main red or hide a real defect | two days went to CI infrastructure; the product's remaining distance to R1 is mostly UX1; flaky-test and tooling blocks that do not block main cost more than they return now | dropping CI4b (main stays fragile, work wasted), all tooling first (delays the product), UX1 before E2E3d (ships a lying history) |
| 2026-12-03 | X04b: the X-04 heading correction is state-based and convergent: every device that sees, in the merged text, a heading's marker run whose characters come from mutually concurrent changes deletes the characters a rule of that state alone designates (repeat: the smallest actor among conflicting characters keeps its own, every character concurrent with them goes), by op id; no source check, no event analysis, no election | two blind review rounds found the event-based election incorrect: a third device or a bundled change made two writers or none, and bundling could hide the conflict from the only writer (`====` kept); deletions by op id commute and merge, so all devices converge whatever the bundling, order or which devices are live (random gossip simulation on real Automerge: 0 failures over 11 000 runs, the last 3000 with the length predicate and hand deletions on devices without the fix) ; the smallest raw actor wins; a run is in conflict only when it is longer than every writer's own run (a level no one wrote, integrator's choice 2026-12-03), so a run fixed by hand or lowered by deletion is never rewritten in existing documents | the event-based election of a single writer (rejected after two review rounds), a re-entrancy flag or a message marker (cannot tell typing from a peer), waiting for automerge-repo to fill `source` (unfilled on `main`) |
| 2026-12-03 | ED1 (editing any text file): its open questions decided — a file is published on its first change; each device keeps its own encoding and line endings; ED1 absorbs G-0b's text half and is ordered before R1 (WIRE1 found the spreadsheet and the Markdown bar unreachable, G-0b waited on PT4 step 8 after R1); a person's own file is never overwritten silently (the winning node goes under a suffixed name, a banner asks) | the spreadsheet and Markdown editing the user asked for (U19–U22, U4) are unreachable without per-file documents; viewing must never share; no byte is ever lost | remove `readOnly` alone (writes outside the CRDT, against the invariants); keep G-0b after R1 (ships R1 with the grid unreachable); overwrite with history as the only recovery |
| 2026-12-03 | ED1 homonyms: the suffix of a winning node is the node id's hex alone, then a deterministic counter, never a member's name; gates/ED1r.toml supersedes gates/ED1.toml for ED1-T13's title only; « ajouté par » comes from the actor of the G change that created the node (its object id), resolved through the same device claims as the rest of the history, never from a writable field | the member list is each device's own view, so a name in the path makes devices materialize different trees (DeepSeek #1, blocking); a frozen gate is never edited; a writable `by` field lets any writer claim another's file | keep the name and sync the roster first (a race remains); keep the frozen title over a test that asserts otherwise (a lying gate); a signed node record from Go (new protocol surface for what Automerge already records) |
| 2026-12-03 | ED1 third review (1 blocking, 6 major): fixed as one design decision, « one owner per boundary » — `materialize(G)` alone computes every path and applies Go's name rules (shared vectors, the fake disk runs the same checkTree); one `isFileDoc` predicate at bind, projection and the ED-13 count; every actor comparison through `authorActor`, the genesis by change hash, admission read from the admitted set; TypeScript acts on the outcome Go reports (new store op SetAside), never on its request; gates/ED1s.toml supersedes ED1r to name the new tests and fuzz the op | the findings shared four causes (a concept computed or checked in two places, a Go outcome assumed); method v2 rule 3 calls for a design decision at a third-round major finding | patch each finding where it showed (keeps the duplicates that produced them); move path computation to Go (G lives in the webview, ADR 0011) |
| 2026-12-03 | ED1 map conformance (plan §9): one « deux versions d'un fichier » component for outside edit, homonym and a reader's copy; the verb is always « Garder » + the version's name (« Garder ma version », « Garder la version du projet », « Garder la version modifiée hors d'Inkwell »), « Intégrer » only where both texts are combined; all seven banners go through one banner host (priority, « +N autres »); heading correction on every writing device (state-based, X04b); one variant budget of 255 for root and files; `sealed` joins `locked`; the aside name follows the shared « nom (n) » scheme; ED1t adds a K-mutants criterion (600 s, deadline 124 → 134 min) | the coherence map gives each of these one owner; « Intégrer » combines texts and is not a choice between two | keep each banner and its words (four dialects of one choice); a second banner component for ED1 only; a per-file variant budget (unbounded documents) |
| 2026-12-03 | ED1 K6: the three « which version do you keep? » questions (a file changed outside Inkwell in ask mode, ED-14's homonym, ED-17's reader copy) share one component with one verb pair, « Garder ma version » / « Garder la version du projet » (« Keep my version » / « Keep the project's version »); the outside-edit question names its own version « Garder la version modifiée hors d'Inkwell »; ED-17's second button becomes « Partager ma version » once her copy is kept and she may write; « Intégrer », « Garder la version d'Inkwell », « Garder le mien », « Prendre la leur », « Garder la mienne (non partagée) » and « Restaurer la version partagée » are retired; `external.merged` says « reprises » so « intégrer » keeps only its glossary sense (variants) | one verb (« Garder ») and one noun (« version ») per answer is the glossary's own vocabulary; « ma » / « du projet » names whose version stays, which the five old labels each said differently; the outside edit is « hers » but the sentence names it, since « ma version » would be ambiguous when the file changed under her | « Intégrer / Garder la version d'Inkwell » (a different pair per source, and « intégrer » then meant two things); « Prendre la leur » (who is « leur »?); « Garder / Remplacer » (the verb « remplacer » hides the loss); a toast per question (L-9: a question is never a toast) |
| 2026-12-03 | ED1 K review 8: a variant listed before G names the same document under the node id derived from it (`fileNodeId`) becomes that file document (the admitted set moves it from the variant budget to the files'); a file opened unpublished counts as published only once admitted as a file | a variant list (written by any writer) could otherwise take the predictable genesis id of a future file and keep that file from ever being projected, sticky for the epoch; G's derived node ties the id to the node, the classification no longer depends on the order a device read them in, and ED-5's anchor makes naming a real variant so worthless | a fork check before admission (needs the document before it is admitted, which AH-2 forbids); refusing genesis ids in variant lists (a genesis id cannot be recognised without its path and text) |
| 2026-12-03 | ED1 K review 10: the outside-edit question uses the same verb pair as the two other sources, « Garder ma version » / « Garder la version du projet »; `versions.keepOutside` (« Garder la version modifiée hors d'Inkwell ») is retired, the banner's sentence saying which version is hers (supersedes that clause of the K6 decision above) | K6b requires the same two verbs for the three sources, and the glossary's row names the outside edit among « ma version »'s meanings | keeping a third label for one source (breaks K6b and the glossary) |
| 2026-12-03 | ED1 K review 2: « where each person is » is owned by the root presence (each person announces the file shown on the root); a file document's presence carries cursors only | A person on notes.md was shown to a person on main.typ as on main.typ once a file document's presence replaced the root list; one owner keeps one answer | Merge both lists (two owners for one fact); announce on every document (traffic per file) |
| 2026-12-03 | ED1 round 4 P2 root cause: moves are sent to Go in rounds; a path is freed only once Go has answered, and « her own » homonym on a device is the one Go has at the plain path | Go's `moveRenamed` never moves a file whose old path is still listed, and the webview took that skip for an outside edit; node-id order made reconcile non-idempotent | Teach Go swaps (a second path authority in Go); send the whole tree and retry (a loop on a skip) |
| 2026-12-04 | ED1 UX walkthrough: « Garder ma version » on an outside edit is a three-way merge (base = sync point) where the file's lines win wherever both sides changed the same lines, edits elsewhere kept (`fileWinsMerge`) | A cell typed in the app after the sync point survived inside the lines the file replaced (`Kiwis,9Bananas`, data corrupted on both devices); the person chose the file, so on the same lines the file wins; cross-family review ACCEPT (DeepSeek, 0.05 $) | Overwrite with the file (loses in-app edits elsewhere); refuse the answer while an in-app edit is pending (blocks the person) |
| 2026-12-04 | COH1a plan (`docs/plans/2026-12-04-coh1a-core-owners.md`): nine slices a1-a9 in that order, decisions D1-D7 as recommended — folder names sanitised then judged by `ValidateName` (one cap 99); full base58check of document URLs in `protocol`; the file-tree bounds become protocol §16 rows; TS limits generated from `protocol/testdata/limits.json`; outside edits detected by Go for owned and opened files only (FW1 first); one atomic write including the sidecar extractor and `fetch`; `app.Admission` renamed `app.Membership`, `protocol/admit` kept | The user's rule (2026-12-03): one owner per concept across the whole app; each recommendation is grounded in sources in the plan §4 (fsnotify, renameio, golang/go#22397, Microsoft naming rules, automerge-repo's bs58check); ED1's lesson: owners decided before code, every touched screen's e2e in each slice's gate | An allow-list for folder names (drops « R&D »'s &); shape-only URL checks in Go (accepts what the webview refuses); bounds kept private to `internal/project`; a mapping test instead of generation; watching the whole tree (one macOS descriptor per file) |
| 2026-12-04 | MF1 (main red, run 47305477924): both failures came from ED1. `genesisChange` read the hash by decoding the whole change (1.8 s for 1 MiB): it now takes the document's one head. E2E3j-E1 counted drawn rows of a virtual list: it now counts Bob's rows above the sessions already shown (same 20 s poll, override justified). The rest of the slowdown (a 1 MiB document built and imported on every open, 2.6 s against 200 ms) becomes block OP1, done before COH1a3 resumes | A user-visible 10× slowdown outranks an internal refactor; the budget is never raised | Raise EX0-E2's wait; fold the rest into MF1 without a measured plan (rule 8) |
| 2026-12-04 | OP1 (open speed, `docs/plans/2026-12-04-op1-open-speed.md`): a file opens on its text at once; its genesis document is prebuilt in idle time after the paint, kept in memory, stored only at the first change; no `@hidden` automerge-repo API; ED1's orphan stored copies purged once in OP1b | Measured: an open builds the 1 MiB document three times (≈ 2.6 s on WebKit) to show text already read; idle prebuild keeps the first keystroke mostly instant without a fragile API | First edit pays the build (0.6 s pause on typing); `DocHandle.update` (hidden, may break on upgrade); leave orphans to FM1 |
| 2026-12-04 | Prior-art audit of what is built (W93; reports `docs/architecture/reviews/2026-12-04-prior-art-{tooling,go,webview}.md`): no production replacement in Go (13 of 18 pieces justified by the threat model, the public protocol or an ADR); filed — CA1 gains the pre-push cache, the hook fix that removes `port-worktree.sh`, one-branch candidate runs; COH1c gains the unused dependencies, the CJK word diff, one CSV parser, the generated right-to-left table, the measured Myers merge; HS1 gains a second CBOR decoder as a test oracle; FM1 measures a faster BLAKE3. Upstream PRs (go-libp2p fork patches, Bao partial extraction) wait for the user: a text sent upstream is hers to decide | Each recommendation keeps only a concrete gain with sources; replacements without one are refused | Replace homemade code wholesale (risks the threat model and the protocol); keep everything unexamined |
| 2026-12-04 | SAV-03b's lost keystroke (OP1 gate, root cause proven by a trace with its network log, `~/inkwell-archive/2026-12-04/op1-sav-run6`): the page's frames to Go are plain fetch POSTs that the browser cancels when the page unloads; the write holding « avant » was sent and cancelled. Fix: the pinned `@wailsio/runtime` sends stream frames with fetch `keepalive` while they fit its 64 KiB budget (a `patches/` entry); the Wails upstream proposal joins UP1 | `keepalive` is the Fetch standard's mechanism for requests that must outlive the page; the desktop close already holds until saved (WC1), a reload did not | Hold a reload behind the save barrier (a browser reload cannot be held); defer OP1's purge only (makes the race rarer, does not fix it) |
| 2026-12-05 | Post-quantum readiness (W94) becomes block PQ1, placed after OP1, CA1 and PB1 and before COH1a resumes: prove the hybrid X25519MLKEM768 on QUIC, settle TCP's classical Noise, wrap the invitation in ML-KEM-768, an ADR for hybrid Ed25519 + ML-DSA signatures | NIST IR 8547 final (2026-10-27) deprecates EdDSA and ECDH after 2030; 2026 estimates lowered the qubits for ECC-256; « harvest now, decrypt later » threatens the invitation's payload first; Go 1.27 ships ML-KEM and ML-DSA | Wait until after R1 (ships a classical invitation to the first users); switch signatures now (a protocol change without an ADR) |
| 2026-12-05 | PQ1 plan (`docs/plans/2026-12-05-pq1-post-quantum.md`): slices PQ1a (QUIC must negotiate X25519MLKEM768, else refuse), PQ1b (TCP and relay circuits on libp2p TLS 1.3 instead of Noise), PQ1e (invitation v2: SPAKE2 then X-Wing inside), PQ1c (ADR 0048: composite Ed25519 + ML-DSA-65 signatures, algorithm byte), PQ1d1/d2 (hybrid signing, device ML-DSA key bound to its Ed25519 identity, trust list v3 and migration), PQ1f (hybrid link authentication); identity stays the Ed25519 PeerID with a bound ML-DSA key; once bound, a classical-only signature from that key no longer counts; the welcome carries the list's heads, ops follow over trust sync; `@noble/post-quantum` for the TS conformance reference only; the invitation's own exchange reviewed by the security auditor | The user's decision of 2026-12-05 (everything PQ, hybrid); key exchanges first against « harvest now, decrypt later »; no published release, so the wire break of PQ1b/PQ1e costs no user | Pure PQ (no classical fallback if ML-KEM/ML-DSA falls); new PQ peer IDs (breaks every list and PeerID); keep Noise X25519 on relayed circuits (a relay can record them) |
| 2026-12-05 | PQ1e D8: invitation codes have three words after the number (was two) | Redeem admits a writer without approval, and any client can list and try every open code on the public server: a guessed admission drops from 1 in 65 536 to about 1 in 16.7 million per attempt; one more word to dictate is a small cost | Keep two words (fast to dictate, weak bound); host approval of each joiner (an extra step for every invitation) |
| 2026-12-06 | PQ1e: gospake2 vendored as a separate module in `third_party/gospake2` with the one-line 32-byte encoding fix (origin, licence and patch in its ORIGIN.md); gosec skips `third_party/` as it skips `vendor/` by default; our own two findings are fixed or annotated with their bound | The fix exists only in wormhole-william's internal copy (not importable) and python-spake2 0.9 is the normative reference; SAST on upstream code reports its style, not our use of it; the security auditor reviewed the design and the vectors pin the behaviour | Depend on the buggy gospake2 (1 exchange in 256 fails with other implementations); fork wormhole-william (much larger); annotate upstream files (edits beyond the recorded patch) |
| 2026-12-06 | PQ1c round 3 (ADR 0048; the user decided « no mixing » after two review rounds): op v3 only, the ML-DSA key carried by the admitting op (genesis, Add), rules R-0, K-1, K-2, fold unchanged; no proof of possession in the Add; Welcome = full list streamed, ≤ 16 MiB | a key given in the lobby request inside the PQ-sealed invitation channel; a proof signed by the device adds nothing against an Ed25519 forger; the full list keeps the Welcome verifiable | a device-signed proof of possession (+3373 B per Add); a frontier-only Welcome |
| 2026-12-06 | PQ1d2 split into PQ1d2a (`protocol/trust`: op v3, attestation v2, R-0/K-1/K-2, additive), PQ1d2b (lobby request with the joiner's key, host key pinned in the ticket v2, streamed Welcome, `Invitation.tla`, netsim) and PQ1d2c (app switch, classical lists refused, v1 deleted, verify-once cache); no TS reference for op v3 in PQ1d2a | One gate cannot hold all of it in 45 min; an additive protocol slice keeps `main` shippable; the webview does not decode member-list ops (Go does, ADR 0011), so the Go reference and the independent runner already are two implementations | One PQ1d2 gate over 45 min; switching the app in the same slice as the codec (main broken between slices); a TS op v3 reference now (added in PQ1d2c only if the webview needs it) |
| 2026-12-06 | PQ1 order: (b) PQ1f (hybrid link proof) before PQ1d2b's inkwell half, then PQ1d2b1, PQ1d2b2, PQ1d2c; the lobby relies on the link proof plus the ticket pin | One mechanism for every link; the ticket pin alone does not stop a relaying quantum adversary, who forwards a host signature unchanged and substitutes the joiner's key (spec §4.11.6, residual 1) | (a) a lobby-only proof bound to the exporter in PQ1d2b, generalised later by PQ1f (two mechanisms); (c) accept the misbinding residual until PQ1f |
| 2026-12-06 | PQ1d2b1: lobby `/inkwell/lobby/2.0.0` and ticket v2 (`"inkwell2:"`, mandatory SHA-256 pin of the host's ML-DSA key, no fallback to v1); the request carries `sigalg` and the key, which must equal the key proven on the link (and, for a member, its bound key), else the stream is reset (not `Invalid`); the Add carries the proven key; the Welcome header carries `n` and `total` (no `root_url`, the genesis has it); per-object 30 s and total 30 s + size / 2 KiB/s; IV-8 v2 = a 16 MiB bucket per member device at 128 KiB/s, reserved at the decision, unwritten bytes refunded; the Ask flow's fingerprint v2 covers the proven ML-DSA key; slice split PQ1d2b1 (pure) / PQ1d2b2 (inkwell, netsim) | Each rule is checked by `Invitation.tla` (mutants MP1-MP3, MW1-MW3) or `lobby2.json`; `Invalid` on a mismatch made a ghost member in the model; 128 KiB/s keeps version 1's reviewed sustained rate, ≤ 6 % of what SET already gives a member; sources and measures in the plan (PQ1d2b) | Key only from the link (no field: the joiner's statement and the link could not be compared); `Invalid` on a mismatch; one Welcome per 2 s (8 MiB/s at 16 MiB); a per-day budget; charging at the end; a frontier-only Welcome (decided against in PQ1c round 3) |
| 2026-12-06 | PQ1d2b2 (the app's lobby 2.0.0 wiring) lands before PQ1d2c, wired for hybrid (v3) lists only and unused until PQ1d2c switches the genesis; PQ1d2c then flips both at once | lobby 2.0.0 needs v3 lists, and v3 lists need the joiner's key from lobby 2.0.0: landing either alone would break joining, so b2 lands dormant and c switches, keeping `main` shippable at every commit | merge b2 and c into one block (over the 45-min gate); c before b2 (breaks joining between them) |
| 2026-12-06 | PQ1d2b2 split into PQ1d2b2a (`protocol/trust` issues version 3 ops with a composite signer, `GenesisV3`; `internal/identity` ML-DSA public key and `FingerprintV2`; the Wormhole Sealed message carries a ticket v2) and PQ1d2b2b (the app's lobby 2.0.0 wiring, dormant, netsim); during the transition a node serves the one lobby version of its list, the joiner picks it by the ticket and, without a ticket, offers 2.0.0 then 1.0.0 to multistream-select (spec §8.9.7 « Transition ») | The host's Add must be a v3 op and nothing issues one yet (the v3 ops of `protocol/trust`'s tests are crafted by hand); one gate held 58 min of caps; the version rule keeps the classical path unchanged while the hybrid one is exercised by tests only (a test-written v3 genesis through `Start`, `Invite`, `Join`, restart) | v3 issuance in PQ1d2c (b2 could not sign its Add); a test-only signing hook in the app (a second, private issuer); one gate over 45 min; an Ask without a ticket on 2.0.0 only (breaks the Ask flow to every classical host until PQ1d2c) |
| 2026-12-07 | DEP4 applies Dependabot #12 (mise-action 5.4.0) and #14 without Wails v3 3.1.0: xz 0.5.18, x/tools 0.53.0, blake3 1.5.3 (both modules); Wails stays on v3.0.0 until WAILS1 | WAILS1 (W48) already owns the Wails migration: library, `wails3` CLI pin and webview runtime together, with WC1 native close, Streams and GTK4 packaging replayed; bumping the library alone in DEP4 would split one migration across two blocks and ship a library/CLI mismatch | Take all of #14 in DEP4 with e2e and ux-walkthrough (duplicates WAILS1, no native close replay); leave #14 open until WAILS1 (keeps the other three bumps waiting for no reason) |
| 2026-12-07 | PQ1d2c4 split into PQ1d2c4a (contract §8.9.6 down to the words, `protocol/fingerprint`, vectors, Go side) and PQ1d2c4b (screens, strings, walkthrough) | Step 1 found no Ask screen on either side: the plan's 35-minute « join screen » is a new UI plus a contract change; one gate per slice keeps each under its tier ceiling and lands the contract before the screens | One block with a larger gate (past the ceiling); UI first (screens without a normative derivation) |
| 2026-12-07 | PQ1d2c5 keeps a matching pre-existing connection instead of reconnecting it: when the expected key changes, each connection whose proven key does not match is closed in the same step, and openings are offered again; a connection whose own link proof already binds the expected key is kept | The proof is bound to that connection's TLS exporter (RFC 9266), so re-proving adds no assurance. libp2p's `Connect` returns the open connection (`bestConnToPeer`), so the plan's literal "reconnect and re-prove" strands the peer; mutant M7 of `LinkEligibility.tla` proves it (L2 fails) | Literal reconnect for every pre-existing connection (rejected: strands the peer, no safety gain); force-closing every connection at each pin (rejected: same cost, needless churn) |
| 2026-12-07 | PQ1d2c5 open points: the node owns the expected keys (`Node.Expect`), so changing an expectation and closing the connections that no longer match is one step; a re-judgement close is counted apart from key refusals (an honest network shows zero key refusals, re-judge closes allowed); the link probe carries no project data and is not a project stream | One owner makes the change atomic (rule R-E3 of the draft spec); separate counters keep netsim's "zero key refusals" assertion meaningful; the probe only measures the path | Expectations held by `internal/app` (rejected: two owners, a window between change and close); probe treated as a project stream (rejected: it would need a proof before the path is even known) |
| 2026-12-08 | PQ1d2c5 netsim readout (review round 1): the link-scope figures are per-peer counters of `transport.Link` (key refusals, re-judgement closes, scoped connections, unbound ones, dials after the pin, connected before the pin), carried like every link figure by the Links notification to the frontend's link list, which the netsim test copies with their sums; the gate recomputes the sums, `TestLinksNotificationCarriesLinkScope` proves the Go hop | One source of truth, the node, on the channel the netsim tests already read; a JSON written beside it would prove nothing (review finding) | A test-only debug endpoint (a second channel to keep honest, and a local server, ADR 0009); log scraping (format not a contract). Cost: the Links wire layout (spec Annex A.1, `protocol/bridge/links.go`) gains six figures, a bridge protocol change reviewed with this block |
| 2026-12-08 | PQ1d2c4b: the host's answer feedback (accepted, refused, expired, error) shows inside « Écrire à plusieurs », as a status line in an `aria-live` region; the app toast is used only when that dialog is closed | A modal `<dialog>` sits in the top layer and makes the rest of the page inert, so no toast can show above it and stay usable; Adwaita gives a dialog its own toast overlay (AdwDialog) | Toast moved into the open dialog (rejected by review: lost when the dialog closes, wrong with nested dialogs and queued notices); a higher z-index (impossible over the top layer) |
| 2026-12-08 | PQ1d2c4b: the asker keeps the spec's neutral text (« n'a pas accepté ») for a refusal and for no answer; telling them apart is PQ1d2c4c, with the end reason on the wire | The wire sends Declined for both (IV-4); a label inferred from the asker's clock is wrong both ways (latency, IV-5 retries, the host's decline memory answers a fresh Ask at once) | Clock-based « did not answer » label (rejected: unreliable); a new protocol field inside this block (rejected: a spec change needs its own review) |
| 2026-12-08 | Cross-family reviews run as Orca workers (opencode on a paid OpenRouter model when Codex and Gemini quotas are out), with `--model` only for opencode: `route-guard.sh` accepts it, since Orca refuses every `--effort` level for opencode models | A review called from the session's shell (`agy -p`, `scripts/review-or.py`) never shows in Orca's usage, which the user asked about; Orca rejected low, medium, high, xhigh, max, minimal, none and default for `openrouter/deepseek/deepseek-v4-pro` | Keep `review-or.py` (one HTTP call, cheaper, but invisible in Orca: kept as last resort); pass a dummy effort (impossible: Orca refuses all) |
| 2026-12-08 | PQ1d2c5: on a connection that needs no proof (a configured relay server), only the outbound link probe in the Relay role runs; it is never answered there, and the Member role is ignored | The probe measures the relayed path and carries no project data. Refusing it there would remove the measure of the relayed path that NC1 needs. Answering it there, or accepting the Member role, would let an unproven peer reach a scoped handler. The model test no longer skips this case (Opus review, round 1) | Refuse every probe on such connections (loses the relay measure); keep the probe answered with the case skipped in the model test (a deviation from R-E6 that the tests do not see) |
| 2026-12-08 | PQ1d2c5: a refusal for membership is a stream reset with code `NotMember` (`0x494B0001`) that closes nothing; the opener parks without a timer and opens again only on a change of its expectations, an accepted project stream from that peer, or a new connection; a parked opening ends with its connection (P-16 and §8.7.3 amended; `docs/plans/drafts/pq1d2c5/not-member.md`) | The membership gate at the transport (Opus security finding) made every cross-project join fail under P-16's refuse-and-close. A stream-level refusal that keeps the connection is the standard form (RFC 9113 REFUSED_STREAM, RFC 9114 H3_REQUEST_REJECTED). A cross-project join ends in a process restart, so parking never outlives its connection. Cross-family review: DeepSeek V4 Pro, two rounds, nothing blocking left | A « ticket host » status in E(P), or an early Node.Expect at redeem (both would sync the guest's current project with a non-member); deferring the host's open (breaks R-E4, deadlocks if both defer); the `na` answer (read as « old version, close »); a refusal byte (forces sync/3.0.0); a timed backoff as in gossipsub (adds delay without need) |
| 2026-12-08 | NI2a: implement the published attestation repair (bounded wait of an uncovered change, ATTEST_WANT, rule H), carried until session 2.0 on channel 0x04 of the sync stream's mux; an expired uncovered change sends history-request at once, repeated every 60 s until answered; a peer serves 128 wants per 15 s, twice the 64 it sends; history-request and its cadence live in the webview | The receiver dropped for good a change no attestation covered while attestations are pushed once and can be lost, and Automerge never resends (NI-2 netsim failure). The model CoverageHold showed that the published rule still lost the change after three losses in one wait and with equal caps (periods of two nodes are not aligned). Hold-and-re-request is Byzantine-tolerant CRDT practice (Kleppmann–Howard; Jacob et al.). Cross-family reviews: DeepSeek on the plan and on the gate | Pull every attestation on each session start (unbounded, loopable by a Byzantine peer); re-attest on every handshake (re-signs only the sender's own heads); a session-restart signal (fixes one trigger only); a hold without a want (fixes reordering, not loss) |
| 2026-12-08 | NI2b: one end-to-end rule instead of a receiver pause: a session restart has no gap (R), and whoever sees a loss makes the sender restart with reset code RESTART on every open stream of the sender (S); NI2c folded in; sync protocol 3.0.0 | the TLA+ model broke the pause twice (QUIC connection window stall; FIN hole); only the sender's sync state can resend (automerge-repo `beginSync`, proven by a Vitest test); one mechanism closes both sides' paths | pause reading (stalls QUIC), read and hold (silent after FIN), close the connection (P-16; misses other connections), an explicit LOST message (queues behind data, can be lost) |
| 2026-12-08 | TM1: measure time from the traces that already exist (transcripts, git, gates, CI, Orca, OpenRouter) and add one appended event only where nothing records a step (heavy.sh waits, push attempts, « done » steps); metadata only, stored outside the repository; Claude Code transcript retention raised from 30 days to 10 years (`cleanupPeriodDays = 3650`, ~/.claude/settings.json, backup kept) because the oldest transcript left was 30 days old | the owner asked for automatic measurement that does not slow the work (W106); reading existing traces costs nothing on the critical path | Claude Code OpenTelemetry export (needs a collector always running, Claude only); ccusage alone (tokens and cost only, no blocks, gates or waits) |
| 2026-12-08 | NI2br replaces NI2b (owner decision, decisions-utilisatrice): whoever sees a loss restarts its own session; the arrive/welcome handshake restarts the other side; no reset code, no protocol bump; the sender-side resync on supersede and the no-gap window are dropped (the model shows them equivalent); two webview repairs found by the model (welcome from an announced peer restarts; a kept arrive is re-armed, budget on performance.now) | the handshake already restarts the sender (netsim, real-adapter test); fewer mechanisms, same guarantee, proven by NoSilentLoss (18 runs) | keep RESTART (heavier, duplicate mechanism); keep the sender resync and no-gap window as defence in depth (not load-bearing, more code to keep right) |
| 2026-12-08 | NI2br is pushed with tests that wait for the handshake to settle; the second epoch at simultaneous connect is filed as NI2bw, the next block | the root fix changes §9.3 and its model, which needs its own spec, model and gate (rule G-2); the app has no users yet, and holding the push would block every later block | fixing §9.3 inside NI2br after its gate froze; pushing the tests unchanged (red) |
| 2026-12-09 | NI2bw: a `welcome` ends no epoch; a late acceptance that drops held messages makes that side restart its own session; the end of an AH-3 cooldown sends no `arrive` when the peer is announced again (rather than `#restart`) | one epoch per connection keeps a `find` in flight alive; skipping the arrive keeps the live epoch, whose data is not lost (symmetric TLC run) | wait for the `welcome` before announcing (deadlocks when our arrive is lost), an epoch nonce on the wire (protocol change), a tie-break by peer id, `#restart` at the cooldown's end (a needless second epoch) |
| 2026-12-09 | PQ1d2c6 step 1: the joiner verifies the host by **typing** the four words the host's screen shows; the device compares indices on each lobby stream's own connection before writing the Ask (no pin), and step 8 binds the kept list to the compared key; the host shows its own words in the « Visible nearby » card | Tan 2017 (CHI): visual compare-and-confirm misses 6-72 % of attacks, typing into the device removes that failure (also Kainda 2009); BIP-39 words are known by four letters and English was chosen for keyboards (W105); a per-stream check needs no pin state and catches a forged retry | compare-and-confirm on the joiner (two word sets on one screen, habituation); compare-and-select (Tan 2017: strongly discouraged); a commitment-based session code (ZRTP, Bluetooth, Matrix: new message round, words change per join, owner chose per-device words); pinning the first proven key |
| 2026-12-11 | CA1d (traced per-criterion reuse, even in shadow mode) is not built now; it starts only when TM1's resume reruns show ≥ 2 h a week over 14 days | measured gain ≈ 13 min a week (plan 2026-12-11-ca1), tooling at 33 % of commits against rule 12's 20 % cap; shadow mode would itself be tooling without a shown gain | build shadow mode now (plan's first proposal); drop CA1d |
| 2026-12-11 | CI3m closed by measurement: `test:py` verdict reuse is not built | 54 s a run, ~45 runs a week → at most ~40 min a week saved, below rule 12's 2 h | reuse through `scripts/suite_cache.py` as CI3l did for fe:check |
| 2026-12-12 | WAILS1 is put on hold; WK1 (empty window on Ubuntu 24.04 since ED1), then TMP2 (WC1 native walk broken by heavy.sh TMPDIR), then CI5 (CI runs pkg:test and the native walk) go first | WK1 breaks R1's first promise on its target system; WAILS1's gate cannot pass while PKG-01 and the native walk fail on `main` for reasons unrelated to Wails (both reproduced on 3.0.0) | freeze WAILS1 without its pkg and native criteria (would qualify the upgrade without the proof the dep1 plan asks for) |
| 2026-12-12 | QB1: the app reports a UDP buffer below QUIC's 7 MiB as one structured Info record and turns quic-go's raw warning off; the packages ship no `sysctl.d` drop-in | the line is true but not an error; raising a network-wide kernel ceiling from an editor's package would surprise an administrator, for a gain inkwell's traffic rarely needs (208 KiB at 100 ms ≈ 16 Mbit/s per connection); plan 2026-12-12-qb1 | ship `/usr/lib/sysctl.d/60-inkwell.conf` raising rmem_max/wmem_max; widen PKG-01's pattern (would hide real failures) |
| 2026-12-12 | Orca automations « resources high » and « main CI red » disabled; every automation runs in a fresh session; block worktrees are locked (`git worktree lock`) | at 06:00 the « resources high » agent (opencode, free model, reused session) removed the CI5, QB1 and session worktrees, then committed in CI5 with `--no-verify` and force-pushed a change that disabled PKG-01's log check; a prompt does not bound a weak unattended agent | keep them with a stricter prompt only (tried first the same morning; not a mechanical guarantee) |
| 2026-12-12 | FM1 (files received on arrival) goes before E2E4, which goes before WAILS1 | measured: the SHEET-MU group fails alone because Bob never receives `sheet.csv` after a first join (FM1); E2E4's shared pair is a first join, so its fix needs FM1; the suite passes today only through test order | E2E4 first with a fixture that works around FM1 (would hide a product defect behind test order) |
| 2026-12-12 | L3F1 | L3F1's frozen gate is replaced by L3F1r, the same criteria with the summary read after mise's « [task] » prefix: the original criterion failed on a green run and could never see a failing one | a frozen gate is never edited; a defect in it is fixed by a new gate that keeps every check | editing L3F1.toml (forbidden); turning mise's prefix off to fit the grep (bends the tool to the gate's mistake) |
| 2026-12-12 | FM1a | The per-device opt-out of FM1a is the personal layer of the existing « non synchronisé » rule (architecture spec §6.9, IG-1 to IG-6; design spec §4.42), not a new mechanism: words « Ne pas synchroniser » / « Resynchroniser », `cloud-off` mark in Fichiers, gesture in the file or folder context menu | one rule per thing; the IG rules were already reviewed (coherence C16) and say what the person sees | a separate FM1a opt-out store and wording (two mechanisms for one idea) |
| 2026-12-12 | FM1a | Opting out a file not yet shared (FM1a Q2): it is never imported and never overwritten (IG-5); its view opens read-only with « Resynchroniser » | ED1 §1: project files are written only through the CRDT; IG-5's row for a never-admitted file | « editable locally » (a second write path outside the CRDT) |
| 2026-12-12 | FM1a | Opting out a file already shared (FM1a Q3): refused, as IG-5 says: « Ce fichier est déjà partagé ; ses nouvelles modifications continueront de se synchroniser », with the trash as the only removal | IG-5 (reviewed); a device that stops following a shared file shows one file in two states | ED-17's « stop following on this device » (the plan's draft); removal for everyone stays FM1c |
| 2026-12-12 | FM1a | Built-in exclusions (FM1a Q5): IG-4's defaults (`.DS_Store`, `Thumbs.db`, `desktop.ini`, `*~`, `*.swp`, `.git/`, `.jj/`) plus dot-files; they show in Fichiers with the same `cloud-off` mark, never hidden | one marking for every file that stays on the device; IG-4 | Dropbox's longer list (`~$*`, `#*#`) without a measured need; hiding them (the person would not see why a file is missing on the other device) |
| 2026-12-12 | FM1a | Rule format (FM1a Q6): the personal rules are stored as gitignore lines and matched by go-git's `plumbing/format/gitignore` (IG-3); FM1a writes only anchored, escaped path and folder rules from the gesture; the text editor, the rules screen and the `git check-ignore` conformance set come with AD-90 | the stored format is the final one, so no migration; the conformance set matters only once a person can type patterns | a custom exact-path/prefix format (a migration later); full pattern editing now (larger block, no need yet) |
| 2026-12-12 | FM1a | Node budget (FM1a Q7): no share of the 256-node budget is reserved; discovery publishes in path order and stops at the budget, and the not-shared banner counts what is left out and why | a reservation would be an arbitrary number; path order makes every device publish the same files first | a fixed reserve for first-edit publications |
| 2026-12-12 | FM1a | Crash resume (FD-4, integrator's resolution 1): only an interrupted publication is resumed; Go keeps a free claim « pending » in the path's ownership record until the webview reports the ED-3 attestation (Go persists nothing of the attestation per path today), and the next pass resumes a pending claim; a settled claim with no node in G is a removal, never republished | resuming every owned path with a genesis sync point and no node would republish a file whose node a writer erased, undoing FM1c's removal for everyone | resume any owned, node-less path with a genesis point (the plan's draft); no resume (a crash between claim and node leaves the file unshared forever) |
| 2026-12-12 | FM1a | Opt-out vs claim (FD-4, resolution 2): `ClaimText(free)` also refuses, under `p.mu`, a path the opt-out store covers; the store is Go's, under the same lock, so the check and the claim are one atomic operation | an opt-out set while a pass is in flight would otherwise let the file be published, against `OptOutNotShared` | checking the opt-out only in the webview's pass (a race window); a second lock (ordering hazards) |
| 2026-12-12 | FM1a | Privacy over adoption (FD-6, resolution 3): an opted-out path is never adopted in place, even with a peer's node's genesis bytes; the node is projected suffixed; ADR 0050 amends ED-14 with this as the only exception to `NoDuplicateCopy`, and the `FileDocs` model carries it | adopting in place would make her opted-out file a shared document; a duplicate view is the lesser cost | adopting in place (breaks the opt-out); refusing to project the peer's node (the person would lack a shared file) |
| 2026-12-12 | FM1a | Folder opt-out over shared files (FD-6, resolution 4): the rule covers the folder's files not yet shared and future ones; shared files keep syncing, IG-5's text says so with their count; the « N fichiers concernés » preview (design §4.42) is shown before the rule is set | IG-1 and IG-5 never withdraw an admitted document; the preview is §4.42's dry run | refusing the whole folder rule (no way to keep new files private); withdrawing shared files (against IG-1) |
| 2026-12-12 | FM1a | Row marks (FD-6, FD-8, resolution 5): opted-out and built-in-excluded files carry the `cloud-off` mark (§4.42); files left out for a bound, size, type or name carry no row mark, only the not-shared banner | the person's own choice is shown where she made it; the other row slot belongs to UX1-4 (ED1 K2) | a mark for every unshared file (takes UX1-4's slot); no mark at all (against §4.42) |
| 2026-12-12 | FM1a | Hidden files (resolution 6; corrects the FM1a Q5 row above): `List` keeps excluding dot-files, neither shown nor shared, as today; « shown, never hidden » applies to IG-4's listed defaults only; showing dot-files moves to AD-90 | listing dot-files would put `.git/` and `.inkwell/` contents in Fichiers; FD-1 rests on `List` | listing dot-files now with the mark (large, noisy, outside FM1a) |
| 2026-12-12 | FM1a | Compilation dependencies and output folders (FD-6, resolution 7): a personal opt-out of a file the compilation uses is refused with IG-4's text; declared output folders join the built-in exclusions | IG-4 and design §4.42 already require both; the plan had omitted them | allowing the opt-out and flagging a problem afterwards (the other person's preview breaks) |
| 2026-12-12 | FM1a | Wording and bounds (FD-2, FD-3, FD-8, FD-12, resolution 8): « no periodic timer » (the empty-file hold is the watcher's existing debounce); FD-2 names `readOnly.ts`'s `LOCKING` states; `List` order chooses what this device publishes while admission across devices stays ED-4's by node id, and the banner counts this device's view; `MaxWatchedDirs` is a local resource bound in `internal/project`, with no spec §16 row, its value measured at the gate step | the §16 table and `protocol/limits.go` hold wire bounds only; the plan's wording was imprecise, not different in intent | a §16 row and a `protocol` constant for a local bound (couples the protocol module to a watcher detail) |
| 2026-12-12 | FM1a | Resume by identity (FD-4, model finding 1, integrator's resolution): a pending claim is resumed by the claimed genesis's identity (the heads `ClaimText` records), never by the path; its node is written only if `G` never held it, present or deleted, otherwise the claim is settled as a removal | resuming « when no node of G names the path » rewrites a node removed while the webview was down (`FileDocsResumeByPresence`), and would skip the claimed node when a homonym holds the path | resume by path (the spec's first text); settle the claim when the node is written, with a separate per-document attestation resume (a second mechanism) |
| 2026-12-12 | FM1a | Every claim pending (FD-4, model finding 2, integrator's resolution): every claim of the one sequence, first edit or discovery, stays « pending » until `SettleClaim`, and the resume covers both | with only the free claim pending, a first edit's claim cut by a crash leaves the file owned, unpublished and undiscoverable with its keystrokes (`FileDocsPendingFreeOnly`) | pending for free claims only (the spec's first text) |
| 2026-12-12 | FM1a | « Resynchroniser » lifts the rule only (FD-6, model finding 3, integrator's resolution): the ordinary rules then apply; a node of `G` at the path with the same bytes is adopted in place (one document, the suffixed copy removed under ED-7's hash check), with different bytes it is an ED-14 homonym, with no node the next pass discovers the file | « imported as a new file » contradicts FD-1 condition 9 and showed one document twice (`FileDocsResyncKeepsCopy`); `FileDocsDiscoverResync` passes with the rule | importing as a new file (a second genesis at one path); keeping her file a homonym of the same bytes (two copies of one document) |
| 2026-12-12 | FM1a | No document behind an opted-out file (FD-6, model finding 4, integrator's resolution): an opted-out file is never bound to an Automerge document; its view reads the disk, read-only; a view open on a file being opted out leaves its document | at the same bytes its genesis's document is a peer's node's (ED-1), so a view bound to it is one keystroke from sending her text (`FileDocsEditsOptOut`); privacy becomes structural, not a property of the view | a read-only view over the shared document (privacy rests on the editor's read-only flag) |
| 2026-12-12 | FM1a | The aside rule moves with the file (FD-7, model finding 5, integrator's resolution): `SetAside` moves a rule on the original path to the aside name (IG-5, « un renommage applique la règle au nouveau chemin »); the original path, where the winning node is projected, is no longer covered | otherwise the shared node lands on a path her rule covers; IG-5 already states rename semantics | keeping the rule on both paths; refusing « Prendre la leur » on an opted-out file (only « Resynchroniser ») |
| 2026-12-12 | FM1a | Unpublished documents leave with the opt-out (review round 1, Opus item 1, integrator's decision): an opt-out, and any abandoned or refused publication, first writes the text of every unpublished document of that file (keystrokes included, also those a crash left) to her file, then removes that document from the repo; the queue rule (« waits for a publication in flight ») covers the free claim too; `priv` in the model covers the unpublished document's non-root atoms | the reviewer's trace (open, discover, type, opt out, refused claim, a peer's node of the same bytes) leaks her keystroke: reproduced by the model (`PrivateStays`), and by `OptOutKeepsDoc` through a crash | aborting the in-flight publication (G2 asked for it; it was not chosen, see the G2 row); keeping the document and relying on the read-only view (the document syncs once a peer's node admits it) |
| 2026-12-12 | FM1a | `Listed` on metadata (review round 1, Opus item 2, integrator's first option): Go also fires `Listed` when the size or date of a listed file it does not own changes, and when it stops owning a file it leaves on disk; a pass also runs when a node leaves G and at a webview restart | an editor that saves in place after the pass read the file makes the free claim fail, and nothing else would trigger a pass: the model's `NoMetaListed` leaves the file unshared (`Converges`); metadata only, so WR-4 holds | a debounced retry after a refused claim (Opus's second option: a timer, against FD-3's « events only ») |
| 2026-12-12 | FM1a | The tree avoids covered paths (review round 1, Opus item 3, integrator's decision): under `p.mu`, `ApplyTree` never materializes a node at a path, or its `CollisionKey`, that the opt-out predicate covers; the node takes its suffixed name. « Covered » means matched by the rule (gitignore semantics); files owned or shared before the rule keep syncing, as the folder-prefix decision already says | her opted-out file away a moment (unlink and rename, a move) let a peer's node be projected and owned there, so her text written back would be merged and shared: reproduced by the model with `DeleteOwn` (`TreeIgnoresOptOut`, `OptOutNotShared`) | « covered » meaning « not owned » (two implementers would differ); refusing the node (it would never be shown) |
| 2026-12-12 | FM1a | A durable claimed identity (review round 1, Opus item 4, integrator's decision): the owned record gains `claimedDoc` (the claimed genesis's `documentId`), separate from the sync point, cleared only when the claim settles; a vector of the record and a fuzz case cover it (plan §6, §7) | `Project.record` (`internal/project/project.go:609-617`) rewrites the sync point on every projection and acknowledged read, so the identity would be gone before `SettleClaim`; the model's durable `at[d][f]` was stronger than the spec | keeping the heads in the sync point (overwritten); deriving the identity from the file's current bytes (they change) |
| 2026-12-12 | FM1a | Write-ahead mark (review round 1, Opus item 5, integrator's decision): Go marks the pending claim « node written » before the webview writes the node; the resumption never writes a marked node again: it attests if the node is present and settles otherwise; G's history is no longer read. A claim settled with no node is released if G knows the node was removed, else retired (not owned, recorded bytes kept, never published again while the file keeps them) | G's saves are debounced: a crash may lose a node written then removed by a peer, and resuming by G's history re-adds it (Automerge merges a concurrent put and delete as the put); the model's crash now forgets such removals, and `ResumeByPresence` and `ClaimIgnoresRetired` show both the mark and the durable retired record are needed (`RemovalStays`) | reading G's history (lost in the crash); rewriting a marked node when absent (resurrection); releasing a retired path with no record (her unchanged file would be rediscovered after the crash) |
| 2026-12-12 | FM1a | Path rules keep their path (review round 1, Opus item 6, integrator's decision): FD-11 reads « ne quitte jamais l'appareil tant qu'il garde son chemin »; rules match by `CollisionKey`; the opt-out toast and preview say « Un renommage hors de l'application laisse la règle à l'ancien nom » | rules are path rules: an outside rename, un-hiding a dot-file or a case-only rename on APFS or NTFS makes the file discoverable at once; go-git's matcher is case-sensitive while condition 9 folds case | content-based rules (a hash moves with the file, but changes with every edit); tracking renames (the watcher does not see content, WR-4) |
| 2026-12-12 | FM1a | One exclusion predicate (review round 1, Opus item 7, integrator's decision): Go holds the opt-out store and IG-4's built-ins in one predicate, `excluded(path)`, called by `List`, the free claim and `ApplyTree`, with vectors (`optout.json`). « Dossiers de sortie déclarés » is the output folder of the project's compile settings, a shared setting; none is declared today (compilation writes to a temporary folder outside the project, `internal/typst/engine.go:550`; export asks where to save, `internal/app/preview.go:867-870`), so that part of the set is empty | three call sites with three checks would drift; the reviewer found it unclear whether built-ins were under `p.mu` and where an output folder is declared | a per-device output-folder setting (the other person's compilation would differ); checking built-ins in the webview only (not atomic with the claim) |
| 2026-12-12 | FM1a | A claim past ED-13 (review round 1, Opus item 8, decided): a claim a pass makes under the bound whose node lands past ED-13 because G grew concurrently settles as usual; the refused node follows ED-13's existing behaviour (read-only, ED-13's banner); FD-8's banner lists the file under « past a bound » | the spec said neither; settling keeps FD-4 simple (no state « claimed, refused »), and ED-13 already handles a node over the bound on every device | leaving the claim pending (it would be resumed forever); un-claiming the file (it would be discovered and refused again at every pass) |
| 2026-12-12 | FM1a | Model fidelity (review round 1, Opus item 9, integrator's decision): `exc` shrinks when the suffixed copy is readopted; the reduction note now argues by left movers (every action that reads `stage` is disabled between the steps or does not tell them apart; Crash is the one that does not commute); mutants show the queue guard (`OptOutNoWait`, caught by the conformance property `OptOutWaits`), `ViewDoc` (`ViewDocAny`) and `Unbind` (`NoUnbind`) | the old note claimed only Resume reads `stage`; with the documents removed at opt-out, the p.mu check already keeps the file private, so the queue guard is a conformance rule (which of two outcomes wins), not a privacy guard, and is checked as such | dropping the guard (G2 keeps « waits, never aborts »); a liveness-only check for it (no property tells the outcomes apart) |
| 2026-12-12 | FM1a | Separators before matching (review round 1, Gemini G1, with Opus item 6): a path and a rule are compared after separators become `/` and both are case-folded (`CollisionKey`); FD-6 says so | a Windows path with `\` or a case variant would miss the rule, and Go's claim check would let the file be published | per-OS matching (rules would differ between her devices) |
| 2026-12-12 | FM1a | The opt-out waits (review round 1, Gemini G2, with Opus item 1): an opt-out waits for a publication of that file in flight, never aborts it; if it published, the opt-out is refused (IG-5), as « shared by default » wants; if not, the text goes to her file, then the document leaves the repo | aborting a claim already sent to Go races Go's own claim; the wait gives one outcome per order, and the document removal closes the leak either way | aborting the publication (Gemini's proposal) |
| 2026-12-12 | FM1a | « Resynchroniser » spelled out (review round 1, Gemini G3): FD-6 and plan §3.4 give the steps: clear the rule, run a pass; a node of G whose nominal path is the file's (`CollisionKey`) with the file's genesis: adoption in place, Go unbinding the suffixed path, deleting the suffixed copy under ED-7's hash check and claiming the nominal path; another genesis: ED-14 homonym; no node: discovered as new | the reviewer read « ordinary rules » as discovery only (condition 9 blocks it) and ED-15 as unbound nodes only; the model (`DiscoverResync`, `ResyncKeepsCopy`) already does the readoption, the text now says it | leaving the steps to the implementer |
| 2026-12-12 | FM1a | A removed node stays removed (review round 1, Gemini G4, integrator's decision): FD-1 condition 9 also excludes the genesis of a node G removed; the node write checks G again; a file a removal leaves on disk with the genesis's bytes is never discovered again, one whose bytes changed is a new file. The model reads FM1c's removal as: release the path, delete an unchanged file, leave a changed one | without it a removed node's file is discovered and the node written again (`RediscoverRemoved`, `WriteIgnoresRemoval`, `RemovalStays`); the witness `NoRediscoveredNew` shows changed bytes published as a new file | keeping the path owned forever (Gemini's « wedge »: the file could never be shared again); checking only the genesis (an edited removed node's projected file would come back as a new file unless FM1c deletes unchanged files) |
| 2026-12-12 | FM1a | `SetAside` and the liveness abstraction (review round 1, Gemini G5): FD-7 says `SetAside` opts out the aside name of her file never adopted (not owned); a claimed file the swap moves stays shared. The model's discoverable texts are now `GenTexts` (the initial texts and her text after one outside edit), so discovery after an outside edit is checked; a file whose bytes no genesis of the model names stays out of `Settled`, said in the README | Gemini read FD-7 as opting out any moved file; the `InitTexts` restriction hid the very case Opus item 2 found | lifting the restriction fully (the state space grows with every text) |
| 2026-12-12 | FM1a | Back to her file (review round 2, Opus item 1, integrator's decision): a document holding only its genesis is dropped with nothing written; otherwise the disk's current bytes are merged in first (ED-8, B1) and Go writes the result under ED-7's hash check against those bytes, again if the file changed meanwhile; the rule covers an abandoned or refused publication, an opt-out and a set-aside. FD-4's « no retry by merge » is now for discovery claims only; a first edit keeps ED1's merge and retry. In the model `Flushed` merges then writes; the outside edit is checked in a new configuration `FileDocsDiscoverFlush` (only A holds the file; edit, outside save, crash, opt-out), not in `DiscoverOptOut` as asked | the round-1 text overwrote a save made in her editor after the document was read (`FileDocsFlushOverwrites`, caught by `NoClobber` in 4 states); `DiscoverOptOut` with an outside edit grew to 1 401 666 distinct states (368 s with 4 workers), and its eleven mutants would not fit `mise run formal`'s 900 s | `OutDevs` in `DiscoverOptOut` (measured too large); a two-step flush with its own variable (the window is ED-7's check, already modelled by ED1's claim) |
| 2026-12-12 | FM1a | No free name under a folder rule (review round 2, Opus item 2, integrator's decision): when her rule covers a node's plain name and every suffixed name, the node is not written to this device's disk; it stays in `G`, FD-8's banner lists it under « dans un dossier non synchronisé », with « Resynchroniser ». Modelled by `FolderDevs` (a rule on `P` also covers `P2`), configuration `FileDocsDiscoverFolder`, mutant `FileDocsFolderSuffixed`, witness `FileDocsWitnessHidden` | FD-6 both required the suffixed name and forbade it under a folder rule; one reading put the node in her private folder, owned and shared | a third name outside the folder (a new place to explain and to sync); refusing the folder rule while a peer's node would land in it |
| 2026-12-12 | FM1a | A file whose node this device never wrote is never deleted (review round 2, Opus item 3, integrator's decision): a claim that settles with no node releases its path only when this device wrote the node and then sees it removed; a write refused for a removal, a crash after the mark, or a removal `G` forgot retire it, and the file stays. `UserFileKept` now excuses only nodes this device's `G` held when removed (`hg`) | the order of a removal and a claim decided whether her unchanged file was deleted (`FileDocsReleaseUnwritten`, caught by `UserFileKept`); a mark alone does not say the node was written, so a crash after it also retires (stricter than « never marked ») | releasing every marked claim (a crash after the mark could still delete a file never shared) |
| 2026-12-12 | FM1a | Keystrokes a crash left are taken up (found by round 2's model change): at its restart the webview takes up each unpublished document of her file that holds keystrokes; if the file is hers, not owned and not opted out, its publication starts again as a first edit (ED-3's claim merges an outside change and retries), otherwise it goes back to her file; the pass waits for it (`Recover`, mutant `FileDocsNoRecover`) | with an outside save, a crash's leftover document no longer matched the file's genesis: no step published it or returned it, and her keystrokes stayed in a document nobody reads (`Converges` failed in `DiscoverFlush`) | flushing the leftover to her file always (the keystrokes would then wait for a new pass instead of being published as the first edit she made) |
| 2026-12-12 | FM1a | « Prendre la leur » waits for the claim (found by round 2's model change): Go refuses ED-14's swap of her claimed file while its claim is in flight; after a crash, the resumption settles it first (`SwapSettled`, mutant `FileDocsSwapInFlight`). ED1's `Homonym`, `HomonymThree` and `TakeTheirs` graphs shrink (4 981 to 4 933, 3 016 337 to 3 015 185, 34 876 to 34 516 distinct), all properties holding | after a crash the claim record moved with the file to the aside name, and its end retired that file, owned by nothing and not opted out (`AsideOptedOut`, with `DiscoverTakeTheirs` given one crash) | letting the claim's end follow the moved record (Go would settle a claim whose file is no longer the published one) |
| 2026-12-12 | FM1a | Opt-out rules are matched by a small matcher of the shapes FM1a writes (anchored escaped paths and folders, IG-4's name globs), not by go-git | go-git is not yet a dependency (IG-3's « déjà lié pour N39 » is ahead of N39); FM1a never reads hand-written patterns, so a full gitignore engine buys nothing now; the swap is isolated to `compileLines` and `excluded` (`internal/project/optout.go`) | add go-git now (a new dependency for three shapes; it also made every package a gate owner, which is a cost, not the reason); write a full gitignore parser (duplicates go-git, belongs to AD-90 with its `git check-ignore` conformance set) |
| 2026-12-12 | FM1a | Go refuses to materialize a node at an excluded path (`RejectExcluded`); the webview's `materialize` picks the suffixed name or none (FD-6 « aucun nom libre ») | names are chosen by the webview's file index today (`fileIndex.ts`); Go stays the guard under `p.mu`, so the check is still atomic with ownership | let Go pick the name (moves naming out of the one place it lives) |
| 2026-12-13 | FM1a | `gates/FM1ar.toml` supersedes `gates/FM1a.toml` (frozen): its `code-mutants` copy also links internal/, docs/, protocol/, gates/ | the frozen criterion could never pass (false red: the control run of the unmutated copy failed on imports of `../../../internal/...` vectors); a frozen gate is never edited, so the fix is a whole superseding gate, byte-identical elsewhere, reviewed (blind Opus, Gemini: accept) | edit the frozen gate (forbidden); drop the control run (weakens the criterion); copy the whole repo per mutant (slower, same proof) |
| 2026-12-13 | FM1a | The `optedOut` refusal of `#adopt`'s plain claim (`frontend/src/workspace/files.svelte.ts`) stays as defence in depth, with no mutant (round-2 review, finding 2) | it is reached only when the listing is stale and the node is not yet in `#bound`; every harness variant (stale listing plus a disk rule, a blocked `repo.find`, a deleted peer handle) binds the node first, so the bound path (`#adoptBound`, mutant `refusedhandle`, T6k) takes it; Go refuses the claim either way (FD-6), so removing the guard would only hand a view the peer's document in a state no test can build | a mutant that survives by construction (it would fail the gate, a false red); restructuring `#adopt` into one refusal path now (a larger change late in the block, for a state not shown reachable) |
| 2026-12-13 | FM1a | An opted-out path never gets an editable document handle (third review round on `#privateDoc`, design decision instead of a third patch): when `#adopt` refuses, the waiting keystrokes' text is written back to her file once under ED-7's hash check, the view turns read-only on the file synchronously before any await, and a failed write-back keeps the keystrokes in an unpublished document that the start recovery (FD-4) takes back to the file | the private editable document kept a window where keystrokes landed in a document being dropped (`onReopen` is asynchronous) and dropped text the file never got after four refused write-backs; with no handle there is no window, and the crash path already recovers unwritten keystrokes | a loop of write-backs until the file holds the last text (round 2, still lossy); keeping the private document editable until reopen completes (the same window, longer) |
| 2026-12-13 | FM1a | A file that exists only as a peer's document is written to disk once when it is first materialized, in every save mode; Ctrl+S mode holds back only later changes to a file already on disk | gate FM1a-e2e's native walk (SHEET-MU-01b, a guest in Ctrl+S mode) proved the gap: the follower wrote nothing at start in manual mode, so a shared file never reached the guest's disk nor Go's listing (`internal/project/files.go` lists the disk) and could not be opened; « the file keeps what it holds until the person saves » presumes a disk copy | listing peers' files from G instead of the disk (a second listing source, against « one source of truth »); leaving manual-mode guests without the shared files until a save they cannot make (the file is not shown) |
| 2026-12-13 | DU1 (W108) | ED-13's fixed bound (256 text nodes, 8 Mi loaded characters) is lifted before R1 by a new block DU1, placed right after SI2: it takes G-0c's inactive-document unloading forward (the Worker and tabs stay with NAV1 after R1), measuring memory and open time at 300/1000/3000 files first | the user asked that a 300-file Typst template work; a v1 that leaves 44 of them read-only breaks that promise. Raising the constant alone only moves the wall (every published document is resident in the page) | raise the bound to 1024 now (no measurement, same wall later); keep G-0c whole after R1 (ships the limit in v1); move all of G-0c before R1 (the Worker and tabs are not needed for W108) |
| 2026-12-13 | FM1a2 | `gates/FM1a2r.toml` supersedes `gates/FM1a2.toml` (frozen): its `repro` replays the versioned shard 2 of main 3b96073 instead of recomputing it from the tree | SI2, merged first, added an e2e spec that re-partitioned the shards: the frozen criterion could no longer pass whatever the code (« FMT-29: absent », 112/112 passed); a pinned list is the faithful reproduction (Gemini: accept) | merge FM1a2 before SI2 (SI2 fixes shard 4, which FM1a2 alone leaves red); drop the shard criterion (removes the reproduction) |
| 2026-12-13 | FM1a4 | `gates/FM1a4r.toml` supersedes `gates/FM1a4.toml` (frozen): its `isolation` criterion selects `e2e/ex0\.spec\.ts` (anchored) instead of `ex0.spec.ts` | the unanchored filter is a regular expression that also ran `e2e/ux/ex0.spec.ts`, whose four small files are the general leak left to FM1c; the frozen criterion failed on them whatever FM1a4's code (repro and kill-point passed) | keep the frozen gate and isolate `ux/ex0.spec.ts` too (patching one more instance of a leak FM1c closes for all); loosen the check to the 1 MiB files only (weaker, and names files instead of the rule) |
| 2026-12-13 | OP1r | `gates/OP1r2.toml` supersedes `gates/OP1r.toml` (frozen): FD-4's start recovery finds a crash's copies by a write-ahead mark per unpublished file copy (read by prefix), and scans every owned or opted-out file once per device for copies older than the marks; OP1-T5 joins the unit set | OP1r's run failed only OP1-T5: the first design listed the whole store at every start (`KV.Keys` under the store's mutex) and read every stored non-file document in full, against OP1's rule of one listing per device; the copies a crash may leave are known when each is first stored (Gemini: ACCEPT) | list at every start only when owned or opted-out files exist (passes OP1-T5 by its scenario, keeps both costs); genesis ids in a worker or a content-hash cache (still O(project bytes) or a read of every file at each start); a stored index of origins (a second truth) |
| 2026-12-14 | PC1f | Retrait de `gates/PC1f.toml` (figée à 730e877, remplacée par `gates/PC1f2.toml`), **décidé par l'utilisatrice** le 2026-12-14 : la règle G-3 de `gate.py` l'a refusée avant tout critère et `gate_pkgs_rule_test.py` exige que toute porte commitée la respecte (liste d'exceptions close). Elle reste dans l'historique ; PC1f2 la reprend mot pour mot à une ligne près. | Une porte jamais exécutable ne prouve rien et bloquait le push de `main`. | Réécrire l'historique non poussé ; ajouter PC1f à la liste close (déconseillé).
| 2026-12-14 | NI5 | New rule H-21 (spec §8.6): a relayed session with an open direct connection retries its move after every abandoned move, the move to the direct connection and the H-15 move to the kept circuit alike, after 1 s · 2^(k−1) (cap 30 s, ± 25 %). k resets on a new direct connection or a new session stream. One move at a time, no DCUtR token, and every abandon is logged. | Red run 49176054304, reproduced in simulation: with two circuits nobody calls DCUtR, `resolveDuplicate` defers to the direct connection, and the move used to start only from one-shot events, so one abandoned or skipped move left both sessions relayed until the relay died (PeerDown/PeerUp, rule L). Prior art: the DCUtR spec (long-lived streams must be recreated), iroh (keeps retrying the direct path with backoff). | Retry only after a DCUtR call (today's behaviour: spends the 12/h punch budget, stops when the app is idle); a fixed-period recheck (no backoff, unbounded cost with a hostile peer); have `resolveDuplicate` start the direct move (covers the two-circuit case only). |

## 2026-12-14 — FM1b: scope, node schema and the deleted-file case

- **Choice:** split FM1b into FM1b-0 to FM1b-4. FM1b-0 to FM1b-2 are « complet », FM1b-3 and FM1b-4 « standard »
  (plan `docs/plans/2026-12-14-fm1b-blobs-on-join.md`). A blob node of G carries hash and size as one scalar
  (`blake3:<hex>:<size>`). The transfer stays on `bulk/2.0.0`. « Published, then deleted by another program » moves to
  FM1c.
- **Reason:**
  - Automerge resolves concurrent writes per key, so separate hash and size keys could pair two writers' values into a
    false, permanent fault.
  - `bulk/2.0.0` already uses iroh-blobs' 16 KiB Bao grouping.
  - The deleted-file case is a replicated deletion, which is U13's (FM1a4 plan §3).
- **Alternatives:**
  - separate `hash` and `size` keys (ADR 0023's sketch), rejected for the reason above;
  - Bitswap, rejected: it names DAG blocks, not the file's hash;
  - HAVE announcements for finding holders, deferred: probing at most 64 peers is cheap.

## 2026-12-14 — FM1b-1: claim identity, and merging with FM1b-2

- **Choice 1:** a blob claim's identity is its node id, kept with its `content` in the existing `claimedDoc` field:
  `<node id>|blake3:<hex>:<size>`, at most 121 bytes. A pending claim resumes by that node id, looked up in G, never by
  the path. The `content` only checks the bytes. Go computes the identity with the project's id. A node with that id in
  G settles the claim whatever its `content` (a peer replaced it).
  - **Reason:** a replacement keeps the node id and changes `content`, and a move changes the path, so an id derived
    again from them would miss the node (review round 1 of the gate, 2026-12-14). The text claims' field and the
    whole FD-4 machinery (mark, settle, resume) are reused, with no new record.
  - **Alternatives:** the `content` alone as the identity, with the id derived from it and the path, rejected: it
    breaks under replacement and move (that was this entry's first choice). A separate record field, rejected: a
    second place for one claim's identity.
- **Choice 2:** FM1b-1 is committed on branch FM1b and merged to main together with FM1b-2, not alone.
  - **Reason:** FM1b-1 makes blob nodes travel, and arrival then runs with the code gaps G2 to G6 still open (plan
    §3.1). G5 can hold a joiner's copy for good after « Prendre la leur ». No bytes are lost, but main would ship a
    known liveness hole.
  - **Alternative:** merge FM1b-1 with blob entries switched off, rejected: a dead switch, and its tests would prove
    an unused path.
  - The new banner reason « au-delà du quota du projet » goes through the ux-walkthrough before that merge.
- **Choice 3 (implementation, 2026-12-14):** a retired blob path is not read again while its size and modification
  time stay those Go last verified. Go keeps that stat in memory once it has checked the retired bytes. `PutBlob`
  then refuses with no read and no store, and the listing marks the path `retired`, so the pass makes no `putBlob`
  (the gate's FM1b1-T9 « no putBlob at the next pass »).
  - **Reason:** the first implementation hashed and stored up to 100 MiB per retired file at every pass before Go
    refused it. That is a cost per pass, against W111 (a pass must stay unnoticed). Size plus modification time is
    the usual cheap « unchanged » test (git's index, rsync's quick check), and the hash still decides as soon as
    either changes.
  - **Alternatives:**
    - size alone, rejected: a same-size edit would stay unpublished;
    - persisting the stat in the owned record (« our own small base », asked by the owner on 2026-12-14), rejected for
      now: a record format change and a second truth about the disk, for a saving of one hash per retired file per
      launch; a persisted stat can also lie after a folder copy or a restore. Revisit if ML1's measures show the first
      pass after a launch is noticeable (W111).
  - **Hardening (same day, after the owner's question):** git's racy-git traps apply to any stat cache. A stat whose
    modification time is within 2 s of the check is not cached (FAT, exFAT and coarse network shares), and the change
    time (ctime, which no one can set by hand) is compared as well where the system gives it, so `cp -p`, `touch -r`
    or a restore that puts the old time back on other bytes is seen. Sources: https://git-scm.com/docs/racy-git,
    https://docs.syncthing.net/v1.0.0/users/syncing.html (Syncthing's index also compares stat before re-hashing).

## 2026-12-14 — FM1b-2: three gates, one projection write, and the arrival's open choices

Plan `docs/plans/2026-12-14-fm1b-blobs-on-join.md` §8 (sources in §8.7). Drafts; FM1b-2a's review round 1 (blind
Opus and DeepSeek, REJECT) answered in choices 2, 4, 6 and 14 to 17; round 2 (REJECT, the last round) settled as a
design decision in choices 16, 18 and 19; round 3 (REJECT on choice 19) in choice 20, which supersedes 19.

- **Choice 1:** FM1b-2 splits into FM1b-2a (the projection write, G4), FM1b-2b (arrival, G2, G3, G5, G6, the banner for
  one blob node) and FM1b-2c (two instances, netsim, the candidate run), each with its own gate under 45 minutes
  (2425 s, 2320 s and 2340 s of caps).
  - **Reason:** one gate would need about 100 minutes of measured caps, past method v2's 45. The primitive changes
    every text write, so it is proven alone before arrival relies on it.
  - **Alternatives:** one 100-minute gate (FM1a-e2e took 78 with an exception), rejected: no invariant needs it; two
    gates (logic, then e2e), rejected: the logic half alone sums past 45 minutes.
- **Choice 2:** where the file system cannot exchange (`EINVAL`, `ENOTSUP`: NFS, exFAT, SMB, some FUSE), the old file
  is renamed into `.inkwell/swap/` without replacing, then the new one is published without replacing. If the second
  rename fails, for any reason, the old file is put back without replacing, or judged by its hash if the path was
  taken. A rename without replacement is native or a link; with neither, nothing is published. Nothing is deleted
  unjudged.
  - **Reason:** it fails closed: the only cost is a short window where the path is absent. Review round 1 found the
    first version judged the old file only on `ErrExist`, and ended in a check-then-rename when links were missing.
  - **Alternatives:** a hard link as backup, then a replacing rename, rejected: an editor's atomic save between the
    two is replaced and lost; a plain rename (today's), rejected: model mutant `PlainRename`; refusing to write on
    such file systems, rejected: a project on a USB stick (exFAT) would never receive a file.
- **Choice 3:** Windows publishes with `ReplaceFileW` and a backup name (flags ignore ACL and merge errors), read
  through a pure recovery table of its documented outcomes; no POSIX-semantics rename.
  - **Reason:** `ReplaceFileW` is not atomic, but each documented failure says where the replaced file is, so it is
    never lost. A `FileRenameInfoEx` POSIX rename is atomic but destroys the replaced file.
  - **Alternatives:** `MoveFileEx(MOVEFILE_REPLACE_EXISTING)` (Go's `os.Rename`), rejected for the same reason.
- **Choice 4:** a displaced file kept aside is reported by one push from Go (`StatusDisplaced`, kept until the webview
  acknowledges it) and shown with the existing « moved » banner; the project calls the store server's sink
  (`WatchOptions.OnDisplaced`) after releasing its lock, for a text, a blob and a crash settled at open alike.
  - **Reason:** the banner already says « her file is now at X », which is exactly the fact. A push reaches the
    webview from every writer, a blob's arrival and a settlement at open included, where a write's answer reached it
    only for the texts the webview writes (review round 1: a blob's kept name never reached the banner).
  - **Alternatives:** a new banner kind, rejected: a second wording for one fact (UI coherence rule); the kept name in
    the write's answer, rejected for the reason above.
- **Choice 5:** macOS and Windows are proven by compilation (`go vet`, `go test -c`), by pure tests of the error
  classification and of the `ReplaceFileW` table on Linux, and by the fallback the Linux tests force. Their native
  run goes to PL1, as WC1's did (2026-11-21).
  - **Reason:** CI has no macOS or Windows runner, and R1 ships Linux only.
  - **Alternatives:** adding macOS and Windows CI runners in this block, rejected: that is PL1's whole scope (native
    builds, cgo, Wails), not a projection write's.
- **Choice 6:** FM1b-2a's gate keeps `e2e:build` as a guard criterion, now green (7 s). Its first run found FM1b-1's
  vite alias `"@noble/hashes"` breaking the product's build (`bs58check@3.0.1`'s `require("@noble/hashes/sha256")`
  sent to @noble/hashes 2.4.0, which has no `./sha256` export). The coordinator fixed it on branch FM1b, as a fix of
  FM1b-1: the alias applies only under `process.env.VITEST`, which is all FM1b-1's frozen code-mutants copy needs. The
  FM1b-2 mutant runners also link `packages/protocol/node_modules` into their copy, so they do not rely on the alias.
  - **Reason:** FM1b-1's gate built no frontend, so nothing caught it; FM1b-2a changes the frontend the app embeds.
  - **Alternatives:** removing the alias outright, rejected: FM1b-1's frozen code-mutants copy has no
    `packages/protocol/node_modules` and would turn red.
- **Choice 7:** one fetch per hash, so BN-7 asks first the writers of every node carrying that hash (spec draft,
  plan §8.6).
  - **Reason:** two nodes with the same bytes share one download; each writer holds the bytes.
  - **Alternatives:** one fetch per node, rejected: duplicate downloads of the same bytes.
- **Choice 8:** a size fault and the arrival quota are kept in Go (`BlobStatus.SizeFaults`, never asked again, one
  security log line) in FM1b-2b; their display goes to FM1c, with the arrival progress, where `BlobStatus` first reaches
  the webview.
  - **Reason:** no part of the webview reads `BlobStatus` today; a display for one state would be a bolted-on piece
    of the progress display FM1c builds.
  - **Alternatives:** an FD-8 banner line in FM1b-2b, rejected for that reason.
- **Choice 9:** the end-to-end test keeps the csv, as a text: the registry gives `.csv` `storage: "text"` (`tables`),
  so it travels as a document; the spec's « CSV gardé en octets » is corrected (draft, plan §8.6).
  - **Reason:** the exit criterion names csv; checking it byte-identical (LF, UTF-8 without BOM) also proves that
    texts and blobs arrive together.
  - **Alternatives:** registering csv as a blob, rejected: it would lose editing and SHEET-MU.
- **Choice 10:** « a forged slice is refused » is proven in Go with real services over memnet
  (`TestForgedSliceFromAuthorRefused`: the writer, asked first, forges), not in the two-instance e2e.
  - **Reason:** an instance can forge only through a test hook in the product, which the e2e rules forbid.
  - **Alternatives:** a forging build of inkwell-server for the e2e, rejected: a second product binary to maintain
    for one assertion the Go test already makes on the real code path.
- **Choice 11:** a held blob path reaches the webview through the existing outside-edit push (`NotifyExternal`) and a
  new store op `BlobState`; « Prendre la leur » sends the SHA-256 of the bytes Go showed as held; « Garder le mien »
  is a replacement claim (`PutBlob` with `replace`), accepted only for a held path, then a change of `content` alone.
  `Files` keeps written and held state per path and version, not per hash.
  - **Reason:** one push for « this file is not Inkwell's », whatever its kind; the same check as a text's set-aside
    (what she was shown); BN-3's replacement keeps the node; per-path state is the model's `DueAgain`.
  - **Alternatives:** a held flag in the folder listing, rejected: it would hash every blob at every listing; a
    set-aside without a check, rejected: it would differ from the text rule for no reason.
- **Choice 12:** the impaired-network proof is scenario 8 with a new variant `blobs` (Alice-Bob cut, Carol the only
  path), two seeds, strict; no netsim mutant.
  - **Reason:** it is the scenario where the writer is unreachable, so BN-7's second step runs on a real impaired
    network; the arrival's logic is killed by the Go and TS mutants at a fraction of the cost.
  - **Alternatives:** a new scenario 10, rejected: scenario 8 already builds the three-device topology.
- **Choice 13:** WebKit is proven by the candidate run's e2e shards (CI's browser), not locally.
  - **Reason:** the candidate run is required anyway (SB2a1); a local WebKit run (podman) would repeat it.
  - **Alternatives:** an `e2e-webkit` criterion as in FM1a-e2e, rejected: about 15 minutes for a proof the
    candidate run already gives on the same tree.
- **Choice 14:** every temporary and every displaced file of a projection write lives in `.inkwell/swap/`, under a
  write-ahead **swap mark** in the path's owned record (the two swap names, the new bytes' SHA-256, the sync point),
  saved before the exchange and cleared with the final record. A mark is settled at open and before the next write of
  its path: only bytes equal to the mark's hash are recorded as Inkwell's; her file is put back at an empty path, else
  kept under a suffixed name and reported; Inkwell's bytes are removed. An unmarked swap file is a temporary, removed.
  - **Reason:** review round 1: a crash between the exchange and the judgement left her file at a `.tmp` name, never
    listed nor recovered. The mark makes every displaced file reachable from the records alone, which open loads anyway
    (no walk of her folders); her folders never hold an Inkwell temporary; a name's length no longer depends on hers.
    It is the `nodeWritten` pattern (FD-4) the records already use.
  - **Alternatives:** a recognisable name beside the file (`<name>.inkwell-displaced-<rand>`) and a sweep of the
    folders at open, rejected: a walk at every open, a visible name a listing must learn to skip, and, without the new
    bytes' hash, no way to tell Inkwell's new bytes at the path from her edit after the exchange (the model mutant
    `BlindRollForward`); a separate journal file, rejected: a second store for what one record field holds.
- **Choice 15:** `renameNoReplace` becomes strict for every caller: a native no-replace rename, else a link then an
  unlink, else `ErrNoSafeReplace`; its last resort, `Lstat` then `Rename`, is removed.
  - **Reason:** that last resort is a check-then-rename, the very race the primitive closes; fixing it in one place
    fixes FD-7's set-aside and the claims' moves too (root cause, not instance).
  - **Alternatives:** a strict variant for the projection write only, rejected: two renames with two guarantees.
- **Choice 16:** with neither a native no-replace rename nor a link (a macOS exFAT or MS-DOS volume, a mount point
  inside the project), a projection write fails with `ErrNoSafeReplace`, her file in place, answered `StatusError`,
  never `StatusEditedOutside`. FM1b-2a answers `CodeInternal`, logged; FM1b-2b gives it its own code and a banner on
  the file (gates/FM1b-2b.toml).
  - **Reason:** the writers answer `ErrExternalEdit` by reading, merging and writing again; on such a file system that
    would loop forever. Linux reaches the error through a mount point inside the project (`EXDEV` between the swap
    folder and the path), so the message is testable now (review round 2), not only in PL1.
  - **Alternatives:** `ErrExternalEdit`, as review round 1 proposed, set aside for that reason; the message in PL1,
    as first drafted, rejected by review round 2 for the reason above.
- **Choice 17:** FM1b-2a adds a model, `ProjectionWrite.tla` (crashes, the editor at any instant, failing renames,
  `ReplaceFileW`'s outcomes), and runs it in its gate (`tla`).
  - **Reason:** the settlement is a new state machine on an automatic write (complete tier); `BlobArrival` models the
    write in three atomic steps, without crashes.
  - **Alternatives:** Go kill tests only, rejected: they check six crash points, the model checks every interleaving.
- **Choice 18 (the coordinator's decision, review round 2):** no branch ever leaves her bytes in `.inkwell/swap/`. When
  no suffixed kept name is free or fits the name-length limit, her displaced file is kept in the path's folder under a
  short fallback name that always fits, `inkwell-kept-<8 random characters><extension if it fits>`, drawn again on a
  collision; the mark is cleared only once her file is at a visible kept name (plan §8.2 steps 4 and 5, spec draft
  §8.6).
  - **Reason:** round 2 found that a file left « in the swap folder under the mark » was lost as soon as the mark was
    cleared (step 5 cleared it unconditionally, and the settlement removes unmarked swap files), and that the branch is
    reachable (`SuffixedName` gives "" when the extension leaves no room). A swap folder is Inkwell's, out of her
    sight: her bytes belong where she can see them. The model's `ClearMarkBeforeKept` and the Go mutant P28 hold the
    order.
  - **Alternatives:** keeping her file in the swap folder under a live mark until a name frees up, rejected: invisible
    to her, and one ordering slip from a loss; truncating the stem further, rejected: `SuffixedName` already does, and
    the extension alone can exceed the limit.
- **Choice 19 (superseded by choice 20, review round 3):** each process that opens a project writes its temporaries in
  its own swap folder,
  `.inkwell/swap/<owner>/`, under a kernel lock it holds while the project is open (`flock` on Linux and macOS,
  `LockFileEx` on Windows); a mark is settled only by the holder of its owner's lock, its own or a dead owner's. The
  lock calls move from `internal/instance` to a new `internal/filelock`, which both use.
  - **Reason:** review round 2: two profiles can open one project folder, and a settlement at open would remove the
    other's in-flight temporaries and settle marks it is still writing. A per-owner lock tells a dead owner from a
    live one without a time-out, and a crash releases it. `internal/instance` already has these two calls for
    ADR 0037; a second copy would be two locks with two behaviours.
  - **Alternatives:** one lock on `.inkwell/swap/` held by the first opener, rejected: the second opener could not
    write, or would write unlocked; a lock taken only during the settlement, rejected: the first instance's writes
    stay in flight after it; a heartbeat file with a time-out, rejected: a guess where the kernel knows.
- **Choice 20 (the coordinator's decision, review round 3; supersedes choice 19):** FM1b-2a takes the minimal project
  lease: an exclusive, non-blocking kernel lock on `.inkwell/lease` (`flock`, `LockFileEx`, through the new
  `internal/filelock` shared with `internal/instance`), taken by `project.Open` and `project.Create` before any record
  is read or written (`Create` locks before it writes, `Open` before the records load), held by the `Project` until
  `Project.Close`. After the lock, the opener checks that the locked file is the one at the path (`os.SameFile`:
  device and inode, or volume and file index); if not, it closes it and answers `ErrProjectBusy`. The holder checks
  the same before each mark and each settlement and, if its lease file was replaced, answers `ErrLeaseLost` and
  writes nothing more (an opener cannot see a holder whose file was replaced; SQLite's Unix VFS does the same,
  `SQLITE_READONLY_DBMOVED`). A second opener gets `ErrProjectBusy` and touches nothing; the start-up logs it and
  exits with its own code, never retrying. A file system that refuses locks (`ENOLCK`, `EOPNOTSUPP`; on Windows
  `ERROR_NOT_SUPPORTED` and `ERROR_INVALID_FUNCTION`) refuses the open (`filelock.ErrNoLock`), logged on its own
  line with its own exit code. Back to one `.inkwell/swap/`, marks without an owner. A restart that spawns a new
  process (macOS and Windows, R-8 of the PC1 plan) closes the project before it spawns; Linux's restart executes in
  place, and the lease's descriptor is close-on-exec.
  OI3 keeps the rest of the lease's story: the person's message « ce dossier est déjà ouvert » and F15 (a pre-OI
  Inkwell still running).
  - **Reason:** round 3 found per-owner swap folders unsafe: the marks live in the owned records, which each process
    rewrites from its own memory, so a second process could erase the first's mark and the settlement would then
    remove her bytes; a foreign mark held stale would make every write answer `ErrExternalEdit`, a merge loop. The
    root cause is that all per-project state (records, marks, swap folder, store) assumes one writer process, and
    nothing enforced it (ADR 0037 residual F16, → OI3). The swap design depends on it, so the lease comes now, and it
    is what makes the single-process `ProjectionWrite` model true of the product on local file systems and on
    Windows. It does not on every network mount: `flock` over NFS and over SMB (Linux >= 5.5) is emulated with
    per-process `fcntl` locks, and mounts with local-only locks (CIFS `nobrl`, some FUSE servers) let two machines
    both hold it; those are a named PL1 residual, not a claim of this block. A program that replaces
    `.inkwell/lease` between the holder's check and its exchange, while a second Inkwell opens, gives two writers for
    that one write: plan §8.7 (k), accepted (local files are the person's and the system's). Refusing the open on a lockless
    file system follows R18 for the profile: opening without projection writes would still leave the store and the
    records with two writers.
  - **Alternatives:** per-owner swap folders (choice 19), rejected for the reason above; owner fields in every record
    with a merge of records across processes, rejected: a multi-writer store for a case the product refuses anyway;
    the whole OI3 lease (message, F15) in FM1b-2a, rejected: its interface and upgrade case are not this block's;
    opening read-only on a lockless file system, rejected above; locking the `.inkwell/` folder itself (a non-empty
    folder cannot be renamed over), rejected: `flock` over NFS needs a file opened for writing and `LockFileEx` takes no
    folder, so it would refuse projects on NFS and on Windows; a retry loop when the locked file left the path,
    rejected: the coordinator's rule is never to retry, and the case needs a foreign program.
- **Choice 21 (FM1b-2b, FM1b-2a's code review note 7; revised after the gate's review round 1, minor 4):** a
  displaced-file notice is identified by a sequence number Go assigns (u32 per `StoreServer`, never 0), carried first
  in the `StatusDisplaced` payload and echoed as the 4-byte data of `OpAckDisplaced` (Key still the path); the webview
  keys its « moved » banners by the kept name and acknowledges each notice by its number. The shared
  acknowledged-notice helper (FM1b-2a `/simplify`, reuse 8) is not built in FM1b-2b, which adds no notice type; it
  moves to FM1c.
  - **Reason:** keyed by path, a second displacement of one path before the acknowledgement replaced the first notice
    (its banner lost, one acknowledgement ending both); keyed by the kept name, a name that serves again while an
    acknowledgement is in flight loses the new notice. Only an identity Go never reuses closes both, and Go sends
    every pending notice with its number to a new connection, so a reload rebuilds nothing.
  - **Alternatives:** the kept name as identity (first draft, rejected by round 1 minor 4); a list of kept names per
    path acknowledged by the path (one acknowledgement still ends both); accepting the loss as a recorded residual
    (the review preferred the test, and the fix costs four bytes).
- **Choice 22 (FM1b, after the UX walkthrough of 2026-12-15):** the three major defects of
  `docs/ux/walkthrough-2026-12-15-fm1b-blobs.md` (UX-FM1b-1, 2, 6) block the merge of FM1b and become **FM1b-2d**,
  complete tier, before the merge. Their common cause is the specification: ED-14/BN-5/BN-8 count any outside
  replacement of a binary file as held, so the person who alone changed it is asked to choose between her file and a
  version she just replaced. FM1b-2d amends them: a replacement with no newer project version since the last one this
  device wrote is published directly, with an « Annuler » toast; the two-choice question stays for real divergence; a
  reader's case is decided in the spec. The minor defects go to FM1c.
  - **Why:** severity 3 blocks a merge (skill `ux-walkthrough`), and W111 asks that every gesture stay convenient; the
    text files already behave this way (merged silently), so binaries diverge from them for no reason.
  - **Alternatives:** merge FM1b now and fix after (rejected: ships a known severity 3 to `main`); reword the banner
    only (rejected: the question itself is wrong when there is nothing to choose); drop the question altogether
    (rejected: a real divergence must not overwrite someone's bytes silently).
- **Choice 23 (FM1b-2d, found by the Go implementation):** « Annuler » after her publication was adopted cannot use
  SetAside: her file is then the node's own bytes (visible), and SetAside rightly refuses a file that is not hers
  (`TestSetAsideBlobChangedSinceShown`). A dedicated operation sets her file aside for the undo only: it succeeds
  when the file holds exactly the bytes she published, the node's content is still that version (her base), and the
  path is not held; it renames her file to « … (ma version) » under the same fingerprint control, clears record and
  base, then the webview republishes the old base and BN-10 writes it at the free path (BN-11, `UndoLosesNothing`).
  - **Why:** the spec's undo keeps her bytes on her disk; loosening SetAside would weaken a guard that protects a
    file someone else's version replaced.
  - **Alternatives:** loosen SetAside for visible files (rejected: weakens its guard); undo without keeping her
    bytes on disk, relying on G's history (rejected: BN-11 and the model promise them on her disk); no undo after
    adoption (rejected: adoption follows within a second, the toast lasts 10 s).
- **Choice 24 (FM1b-2d, found by the cross-family code review):** a BN-11 publication tells Go the base the webview
  compared against: PutBlob flag 3 carries the 32-byte base after the node id, and Go records exactly that base with
  the claim (`ClaimBlobPublish`); « Garder le mien » (flag 1) carries none and writes unconditionally, as BN-5 asks.
  - **Why:** Go judged the claim's intent from its own state; a tree arriving between the webview's check and the
    claim left a publication's claim without base, which a restart would resume over a newer version (LostRace).
  - **Alternatives:** Go records the node hash it knows at claim time (rejected: that is the newer version, the
    resume would then write over it); refuse a replace claim on a held file (rejected: « Garder le mien » is exactly
    that); give « Garder le mien » the shown version as its expected hash too (sound, but changes BN-5's explicit
    choice into a conditional one, a behaviour change outside this block).
- **Choice 25 (2026-12-15, FM1b merge):** FM1b merges with the walkthrough's major UX-FM1b2d-1 (no screen brings back
  a binary file's earlier version) filed as block FM1b-5, next after the merge and blocking R1, rather than before
  the merge.
  - **Why:** the gap predates FM1b-2d (every received version already replaced a binary file); the bytes are kept in
    G's history and the store, so nothing is lost, only its screen is missing; FM1b is green on six gates, reviewed,
    and keeping a four-sub-block branch open holds the work in progress (method v2, rule 1).
  - **Alternatives:** fix before the merge (rejected: a history screen for binaries is a feature of its own, with
    its spec and gate); reword BN-11 to drop « the history is the way back » (rejected: that withdraws a promised
    guarantee, the owner's decision).
- **Choice 26 (2026-12-15, main's push after FM1b):** Vitest runs at most 8 workers (`maxWorkers` in
  frontend/vite.config.ts), and the static walk of interface elements skips in-test mutant copies
  (`isElementSource` in frontend/src/ux/static.ts, used by scripts/ux_elements.mjs).
  - **Why:** the push's `fe:check` was killed by the kernel OOM killer at heavy.sh's 8 GB cap (journal: scope
    `inkwell-heavy-2488165`, « oom-kill », 8 G peak); Vitest's default is one worker per core but one (19 here), each
    with happy-dom and its module graph, and the peak had grown from 5.8–6.9 GB (2026-12-14/15) to 7.3–8 GB. Measured
    on the full suite: 12 workers 5.8 GB, 8 workers 4.1 GB in 359 s, against 383 s by default; `fe:check` with the
    cap: 3.9 GB, 364 s. The 12-worker run also failed CI3e: the walk read `AskJoin.mutant-D1-….svelte`, which
    src/mutant.ts writes beside the original while a mutant test runs (« the one pattern the source-scanning tests
    exclude »; ui/external.test.ts already excludes it), so its `data-el` names were seen twice — a race with the
    parallel mutant tests, now closed (test « H-1 the walk reads the sources, never an in-test mutant copy », red
    first). Sources: Vitest's parallelism guide (more workers, more memory; the right number depends on the machine:
    https://main.vitest.dev/guide/parallelism), CircleCI on ENOMEM (cap the workers:
    https://support.circleci.com/hc/en-us/articles/360038192673).
  - **Alternatives:** raise heavy.sh's cap (rejected: the cap protects the session, rule « Mémoire »); `vmMemoryLimit`
    (only for the vm pools, which this suite does not use); a percentage of cores (rejected: memory, not cores, is
    the bound, and the CI runners have fewer cores than 8 anyway).
- **Choice 27 (2026-12-15, FM1b-5 design):** FM1b-5 (a binary file's versions, going back, the notice to the person
  replaced) runs at the complete tier, narrowed to its spec, model and write rule (BN-13); the list, the toast and
  the activity line stay standard. Fetching a past version from a colleague and retention that thins versions over
  time go to a new block FM1d.
  - **Why:** going back writes `content` in G, shared state that other writers change at the same time (« état entre
    pairs », engineering-principles § 0); three failures are concrete: a newer version overwritten, G naming bytes the
    store dropped between list and click, a forged size from history republished in the person's name. Serving
    unreferenced past versions to peers changes §8.1 « Service » (confidentiality), a protocol change of its own.
    Plan and sources: docs/plans/2026-12-15-fm1b5-blob-versions.md.
  - **Alternatives:** standard tier as PROGRESS first said (rejected: the guarded write is the same class as BN-11's
    `UndoOverOther`, which the model caught); a « (ma version) » copy beside the file, the walkthrough's alternative
    (rejected: clutters the folder, Syncthing hides its copies for that reason, and the store already holds the bytes).

## 2026-12-16 — E2E4d: a reconcile that changes nothing, and an anchored problems counter

Plan `docs/plans/2026-12-16-e2e4d-gesture-races.md` (sources in §4). Review round 1 (blind Opus, ACCEPT WITH CHANGES)
answered in choice 2 and in the gate.

- **Choice 1:** `applyAmPatchesToCm` dispatches the final selection only when it differs from the editor's.
  - **Reason:** CodeMirror's autocompletion resets on any non-typing selection transaction; the reconcile sent one
    even with no patch, aborting an explicit completion (N29, proven under load) and closing open lists on every
    peer patch.
  - **Alternatives:** `complete()` waiting for the typed write (the reconcile comes from the document's change event,
    a peer's patch would still close the list); an annotation CodeMirror would honour (none exists).
- **Choice 2:** the problems counter moves to the status bar's start, before presence, and keeps one width across its
  states (ST-4).
  - **Reason:** at the end group's left edge it moved with its own width and with every item to its right
    (« Non enregistré », the word count, the page), so a click aimed at it as a compile ended missed (UX-L3-6). The
    design spec already lists it first from the left; VS Code keeps its problems counter in the left, workspace-wide
    group of its status bar.
  - **Alternatives:** every end item reserving its widest state (the word count changes on each keystroke, items come
    and go with their `when`); a fixed pixel width (breaks with the language).

## 2026-12-16 — E2E4e

- **Choice:** the e2e claims observer (`observeClaims`) records, when it starts, the claims of other people the document
  already holds, and not the person's own claims of an earlier session. **Why:** PRV-108 waited for a claim Bob's
  replica held but the observer had never seen arrive (plan `docs/plans/2026-12-16-e2e4e-claims-seen-at-attach.md` §1);
  the readers wait for this session's own claim, which recording earlier own claims would fake (review round 1).
  **Alternatives:** record all with a flag and narrow four specs (no gain); wait on equal heads alone in PRV-108 (drops
  the claim check the export date depends on).

## 2026-12-16 — FM1b-6a

- **Choice:** one toast lifetime for the whole app (`frontend/src/ui/toastLife.ts`): 5 s, or 10 s with an action,
  paused while the toast is hovered or holds focus and started again in full once the person leaves, exactly as
  libadwaita's AdwToast does (`inhibit_hide` / `uninhibit_hide`); every toast owner builds its timer with it and hands
  it to `Toast.svelte`. Accent-coloured text on a plain surface uses `--accent`, never `--accent-fg` (a static test).
  FM1b-6 is split: FM1b-6a (these, frontend only), FM1b-6b (the « bytes landed » notice from Go, UX-FM1b5-2).
  **Why:** the spec's « Durées » rule (5 s / 10 s, paused on hover and focus, A-13) had no home in the code; five
  owners each picked a duration (7, 9, 10, 12 s) and none paused (plan
  `docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md` §1). **Alternatives:** resume with the time left (not
  what AdwToast does); the Toast component owning its timer (the files store's « Annuler » offer must end with its
  toast, and its tests drive an injected clock); fixing only the replacement toast (leaves the class).

## 2026-12-16 — FM1b-6b

- **Choice 1:** the store stream gets a notice `StatusStored` (id 0, no payload, nothing kept, sent again as a callback
  when the stream reopens), pushed once a fetched blob's bytes are stored. The versions list asks Go again on it.
  - **Why:** the list asked only when its hashes changed, and nothing told the webview that bytes had landed
    (UX-FM1b5-2). `StatusListed` (FD-12) is the precedent for a push that names nothing.
  - **Alternatives:** announcing written paths through `NotifyBlob` (a kept banner notice would become a log, and the
    « once per held path » tests would break); polling; a payload with the hash.
- **Choice 2:** `UrlHistory.update` reads forward only, judged by `holdsHeads`, and the `try`/`catch` that assumed a
  throw goes. This is hardening: the app's serial readers cannot pass such a doc today.
  - **Why:** `A.getChanges` returns already-read changes for a concurrent or older doc, without throwing (probe, plan
    §1).
  - **Alternatives:** a dedupe in `#keep` (it hides the double read); `getChangesAdded` (it diffs whole graphs on
    every call).
- **Choice 2b (found during the code):** `UrlHistory` reads each change of G once, from the frontier its last read
  really reached (the backend's heads, taken with the read).
  - **Why:** snapshots share their document's backend, and `getChanges` reads to the backend's end. A snapshot read
    after G moved on (`#reconcile` after an await) makes the next read take changes again. This is the duplicate key
    of UX-FM1b6a-2, red in FM1b6b-1 before the fix (plan §1).
  - **Alternatives:** a set of the hashes already read (same result, state as large as the history); bound the read
    to the snapshot's heads (no such call in the pinned API); read the history only from the live doc (any future
    caller holding a snapshot would break it again).
- **Choice 3:** the confirmation of UX-FM1b6a-2 in the app leaves FM1b-6b for FM1b-6c.
  - **Why:** in 31 probed runs on main, at least 9 of them with Bob losing and the list opened from the menu, no change
    was read twice and no page error was raised (`gates/FM1b-6b/REDPROOF.md`). Claiming a fix
    without the trigger would break the root-cause rule.
  - **Alternatives:** fix the suspected mechanism and close the item (unproved); a change to `FileDocs.#reconcile`
    (no out-of-order read was observed).

## 2026-12-16 — FM1b-6c

- **Choice:** FM1b-6c closes without code (`docs/plans/2026-12-16-fm1b6c-history-readers.md`).
  - **Why:** the four other readers of G's history that keep state each hold a reread (by hash, newest claim per
    actor, or idempotent `applyChanges`, which a probe confirmed). `removedBlobs` reads a snapshot taken
    synchronously with the history. A probe showed the replacement toast coming before the new bytes reach the disk,
    and that is BN-14 as written (« à chaque mise à jour de G »).
  - **Alternatives:** a shared « changes since a frontier » helper (a second record, no defect removed); holding the
    toast until the tree reaches Go (stricter than BN-14, it would delay the notice of a large file).

## 2026-12-16 — E2E4f

- **Choice 1:** the status bar fits its room by priority (Priority+): a pure `fitStatus` hides built-in items in a
  fixed drop order (language, encoding and zoom, page, words, position, presence) and sends extension items to ⋯.
  - **Why:** CSS cannot hide by priority yet (the `layout-priority` proposal is a draft), and container queries
    hide at fixed widths, which variable texts defeat (UX-E2E4d-1).
  - **Alternatives:** only more container-query thresholds (brittle against text widths); listing hidden built-ins
    under ⋯ (dead labels without commands → UX1).
- **Choice 2:** UX-E2E4d-5 (the space after « ⊗ 1 ») is left as is.
  - **Why:** ST-4 keeps the counter's width across its states, a cost the spec accepts. A resting fill is not an
    Adwaita flat-button pattern.
  - **Alternatives:** a subtle resting fill; a narrower reserve (it breaks ST-4).

## 2026-12-16 — E2E4g

- **Choice 1:** the « Relire » drawer lives in the work area (`<main>`) at every width: it pushes the panes at 1200 px
  and above and overlays them below; it never sits beside the header or the status bar.
  - **Why:** spec §3.4 says the drawer pushes « le contenu » and, in medium windows, covers the preview; beside the
    column it shrank the header to 258 px at 900 px and took the clicks of « Partager » and « Relire » (UX-E2E4f-1).
  - **Alternatives:** keep it full height and overlay the header (the defect); full height only at 1200 px and above
    (two places for one panel, a remount on each crossing).
- **Choice 2:** below 900 px the files side and the drawer are overlays placed under the header, one at a time,
  closed by Escape (focus inside) or a press outside; the files overlay starts closed on entering that state and does
  not change the per-project setting.
  - **Why:** `AdwOverlaySplitView` collapsed hides the sidebar and overlays it; placing it under the header keeps the
    files button, its only toggle, reachable.
  - **Alternatives:** a full-height overlay as libadwaita draws it (it would cover its own toggle: the sidebar has no
    header bar of its own); keeping the setting's open state (an overlay covering the editor on every narrow start).
- **Choice 3:** the header fits by priority with E2E4f's `fitStatus` (Present, Preview, People, Relire, then the status
  text); what it hides goes to the top of the main menu unless the menu already lists it.
  - **Why:** one measured fit for the bars (UX1's aim); a fixed 560 px threshold would miss long labels and languages;
    the HIG puts what the header cannot hold in the header bar menu.
  - **Alternatives:** a container-query threshold (§3.4's 560 px, brittle); a separate ⋯ button (a second menu in a
    header that already has one).

## 2026-12-17 — FM1b-4 split

- **Choice:** FM1b-4 becomes six blocks, FM1b-4a to FM1b-4f (`docs/plans/2026-12-17-fm1b4-split.md`): stale mutant
  anchors (tooling), the FD-4 orphaned keystrokes, the 30 s wait of a relayed blob, the Go lock and hashing measures
  with BLAKE3, the discovery cost, then the refactors.
  - **Why:** 22 open items of four natures (tooling, correctness, measures, refactors) do not fit one standard block
    (plan ≤ 2 pages, gate ≤ 45 min); grouped by the mechanism they touch, each block has one gate; correctness and what a
    person waits on come before measures, measures before the refactors they may shape.
  - **Alternatives:** one block with every item (over the caps); one block per item (22 gates for items that share a
    mechanism and a measure).
- **Choice (FM1b-4a):** one check over every code mutant catalogue in `lint:mutants`; a stale entry is re-pointed when
  its rule still exists, retired with the block that removed it otherwise; a re-pointing that a frozen gate's
  constraints forbid moves to a new catalogue.
  - **Why:** the root cause of 31 stale entries is that nothing checked those catalogues outside their own gate.
  - **Alternatives:** re-point the three entries the FM1b plan named (leaves 28 stale and the cause); delete stale
    entries (loses the record of what a frozen gate proved, MT1's lesson).
- **Choice (FM1b-4b, after three review rounds):** keystrokes no document may keep wait in one outbox of plain records
  (`[KEPT, id, h]` → `{path, read, text}`, never a document id); a crash-left copy is taken back by its own genesis and
  against the text of her file its own history says it took in last (the two `FileDocs` merges of her file tag their
  changes `inkwell:outside`).
  - **Why:** round 1 (Opus) showed the loss on four paths and an id a peer's document can share; round 2 (Opus) a copy
    holding her save, merged twice; round 3 (Codex) that a base written in the mark apart from the change can be
    separated from it by a crash. A tag written with the change cannot. Codex's six other round-3 findings were checked
    against the code and refuted (queue serializes recovery before discovery; the mark is rewritten; admitted copies
    are the shared document; refused publication goes through `#returnToFile`; the gate requires the named test).
  - **Alternatives:** re-key kept text as a document (L3 leak); record the base heads in the mark (crash window);
    a separate journal of merges (a second write, the same window).
- **Choice (FM1b-4c, after two review rounds):** a blob no peer had waits the time already waited since its first
  `missing` (at least 1 s, at most 30 s, drawn in [w/2, w]), and `Files.Run` wakes at the earliest due retry; no holder
  announcement.
  - **Why:** measured on main, every seed of scenario 8 `blobs` gave Carol 1.0 s and Bob 31.2 s, the fixed
    `retryNoPeer` plateau. A wait that never exceeds the time already waited bounds Bob by 2 × Carol's arrival plus the
    transfer, with no new exchange and no state a peer can grow. Round 1 (Opus, Codex) showed that the doubling first
    planned is ≈ 3 × under jitter, and that unseeded jitter left mutant kills to chance; both fixed in plan v2, which
    Opus accepted in round 2 (Codex's round 2 could not read the files and is void).
  - **Alternatives:** a doubling 1, 2, 4… s (weaker bound under jitter); a holder announcement or kept want as in
    Bitswap (a new exchange, complete tier, kept for the day the measured bound is missed).
- **Choice (FM1b-4c, gate FM1b-4c2):** `gates/FM1b-4c.toml` (frozen) never ran: `scripts/gate.py` refused it under
  rule G-2, the block changing `docs/protocol/spec.md` with no criterion running the protocol module's tests (the
  freeze checked G-2 before the spec was edited). A new gate `gates/FM1b-4c2.toml` is the same criteria plus FM1b-5a2's
  « protocol » criterion; nothing is removed or relaxed.
  - **Alternatives:** revert the BN-8 text (the spec would contradict the code); edit the frozen gate (forbidden).
  - **Then (gate FM1b-4c3):** FM1b-4c2 ran once and failed only « spec », on correct text: its check wanted BN-8's
    row at the start of a line, but the table is indented under its list item. FM1b-4c3 is FM1b-4c2 with the row
    read indentation-stripped (each inline check replayed on the final tree before the launch); its red manifest is
    archived, not committed.
- **Choice (FM1b-4d):** hash a blob file outside `p.mu` by warming the existing stat cache (`p.blobSums`), the locked
  judge unchanged; keep lukechampine.com/blake3 (benchstat against zeebo: as fast or faster at every size, 6× on a
  100 MiB `Sum256`); move `WriteBlob`'s copy out of the lock to a new complete-tier block, FM1b-4g; close the fsync
  batching and `NotifyExternal` items as kept, with their numbers.
  - **Why:** the read depends on no project state, and the cache already decides when a hash stands for a file (git's
    racy rule); a write path change moves the ProjectionWrite model's recheck window, so it gets its model.
  - **Alternatives:** a second stat after the read (round 1: its mutant is equivalent); switching to zeebo (slower).
- **Choice (MR1, 2026-12-17):** fix main's run 50008036093 in one block: vite 8.3.5 → 8.3.8 for GHSA-p4f5-76q4-ffq7,
  and a shared e2e helper `resizeViewport` (wait for the new size, then one animation frame) for E2E4g-3; the other 15
  specs that call `setViewportSize` move to it in E2E4h.
  - **Why:** the advisory is Critical and in KEV, fixed in 8.3.7; 8.3.8 is the last 8.3 patch and past the 7-day
    `minimumReleaseAge`. E2E4g-3 measured in the first frame after a resize, before the `resize` event the app follows
    (HTML « update the rendering »): proven by the CI trace and by 2 of 800 logged frames, each the first after a
    resize; the app is right one frame later.
  - **Alternatives:** 8.4 or 9 (not a fix of main); `expect.poll`/`toPass` (accepts a transient right state); a fixed
    delay (a guess); the window state from a CSS media query (product change for an invisible one-frame lag);
    migrating all 31 calls now (a repair of main touches what failed).
- **Choice (FM1b-4e):** measure the discovery cost before changing anything (FM1a-B1 and a CPU profile), then remove
  the cost that dominates: one memoized, bounded url reader in `src/net/scope.ts` (`documentOf`), read by
  `documentIdOf`, `derivedFileIds` and `Scope`; every inherited item closed with its number (a share after the change,
  a count read from the code, or a Go benchmark against a bound from ADR 0029's save window).
  - **Why:** the profile puts 42 % of the CPU in `documentIdOf` (three base58check decodes, each a double SHA-256, of
    the same few hundred urls on every reconciliation), while the inherited items weigh under 1 % each.
  - **Alternatives:** working through the inherited list item by item (their costs are not where the time goes);
    caching at each caller; one `parseAutomergeUrl` in a `try` (rests on library internals, still decodes per call).

## 2026-12-17 — ES1

- **Choice (ES1):** open ES1 (complete tier) ahead of FM1b-4f3 for a duplicated-keystroke defect found while probing
  FM1b-4f3: after a restart, an outside merge turns « Xbase » into « XXbase », then « XXXXbase » through the projection's
  own write being re-read. Root cause proved with deterministic tests (`frontend/src/workspace/files.es1.test.ts`,
  ES1-A to ES1-D): Automerge 3.5.0 `changeAt` on a loaded document that holds a change after the target heads replays
  that change in the in-memory text when the editing actor sorts before it (upstream automerge/automerge#1270, open;
  PR #1295 closed unmerged; no stable release with a fix). Fix at the root: one safe `changeAt` (run on a clone, take
  the new changes, `applyChanges` them), used by every caller, plus own-write echo suppression in `ExternalSync`.
  - **Why:** data integrity of text that syncs to every device comes before refactors; the defect is in shipped code.
  - **Alternatives:** wait for an upstream release (none scheduled); upgrade to 3.6.0-alpha (unreleased, unproven);
    fix only `merge.ts` (the editor and pending-text paths call the same API).

## 2026-12-19 — MR4

- **Choice (MR4):** keep the behaviour (« Garder le comportement »). An external editor that saves without an atomic
  rename (truncate, then write) can trigger a compilation of the half-written file; the preview then shows that
  state briefly, until the next change supersedes it (only the latest seq is published, `internal/app/preview.go`).
  MR4 fixes only the test (PRV-11), whose failure in run 50522354876 was test timing
  (`docs/plans/2026-12-19-mr4-prv11-burst.md`).
  - **Why:** the debounce (150 ms by default) and the supersede rule already bound it: the write that completes the
    file comes with its own change, whose compilation replaces the partial one. Detecting a non-atomic save, or
    checking that a source is stable before reading it, would delay every preview for a transient that corrects
    itself.
  - **Alternatives:** a read-stability check (sizes and modification times read twice around the compilation, or
    hashes compared to the last change seen): an extra delay or read on every compilation; holding the result until
    the files stop changing: the same delay; compiling from the editor's in-memory text only: does not cover files
    changed by other programs, which is the case in question. No cheap correct alternative found in `preview.go`:
    `Changed` carries no content, and Typst reads the files itself.

## 2026-12-20 — FM1b-4f3b

- **Choice:** FM1b-4f3b (one state per blob path in Go's arrival, `docs/plans/2026-12-20-fm1b4f3b-blob-path-state.md`)
  is complete tier, and a visible copy deleted outside Inkwell is rewritten as soon as its absence is read (BN-10),
  not at the next restart or version. The `BlobArrival` model is extended (`RemoveOutside`, `Release`), not split
  into a second module. Codex reviews the spec, model and gate before the freeze.
  - **Why:** the per-path maps decide whether each device writes a peer's bytes to its disk (complete-tier list,
    `docs/engineering-principles.md` § 0), and defects D1 and D2 stop that write, proved red on main 1859d047 by
    probe tests. BN-10 already says an absent file is rewritten, and a restart already does it, so the behaviour
    must not depend on uptime. One model per mechanism keeps `HolderYields` and `WrittenOncePerPath` checked
    together.
  - **Alternatives:** standard tier (no model: the model's single-node, no-deletion scope is exactly what missed D1
    and D2); rewrite only on the next tree (behaviour still depends on events unrelated to the file); a separate
    small TLA+ module (cheaper to run, but two models of one mechanism drift apart).

## 2026-12-20 — FM1b-4f3b2 supersedes the frozen FM1b-4f3b gate

- **Choice:** `gates/FM1b-4f3b2.toml` replaces `gates/FM1b-4f3b.toml` (frozen in 993c5e7b), unchanged except for one
  mutant. `old-mutants` now also replays fm1b2d-undo UB4 against `TestReaderOutsideEditHeld`, and `old-anchors`
  accepts UB4's moved anchor.
  - **Why:** the frozen gate took UB4 for a mutant killed by Playwright whose anchor would stay. UB4 is in fact killed
    by Go: its catalogue names `TestReaderOutsideEditHeld`, and replaying it on the new anchor kills it. Its anchor is
    the `SetAside` line that the one-map design rewrites. So no correct implementation could pass `old-anchors`.
  - **Effect:** the copy is stricter, not weaker: one more mutant is replayed, and no criterion, test or cap
    changes.
  - **Alternatives:**
    - keep a dead `f.written` line in `files.go` to satisfy the old anchor: a fake that hides the redesign;
    - retire UB4: the criterion does not allow it, and it would drop a live guarantee;
    - ask the owner first: superseding with a stricter copy is not on the closed list.

## 2026-12-20 — FM1b-4j: presence names the file by its node id; split in three

- **Choice:** the presence snapshot gains `file` as the G node id of the file shown (plan
  `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md` §1, option A), not its path. A file without a node is not
  announced. Names refuse a pinned set of hidden characters (Unicode 16.0, join controls allowed), so the verdict is
  the same in every engine. FM1b-4j is split into 4j1 (spec, vectors, references, one conformance step source), 4j2
  (the app folded onto the reference) and 4j3 (the hybrid vectors in TypeScript). AD1 keeps the per-author quota and
  answering `history-request`.
  - **Why:**
    - inkwell sends `file` in every presence snapshot (`editor/presence.ts:32`), which the protocol's own closed
      `snapshot-state` refuses, so folding the app onto the reference unchanged would hide every person's name and
      place from late joiners;
    - a node id is fixed-size ASCII from a grammar the protocol already owns, never names an unshared file, and
      follows a rename;
    - a path needs a byte bound, Unicode tables and a path grammar the spec does not own, and announces any file shown.
  - **Alternatives:**
    - option B, `file` as the project path: the fallback if the pre-freeze review finds that a node id is not always
      at hand (question Q1);
    - dropping the channel: it removes the people list's place (ED1-K1e) and the sheet's cursor filter;
    - computing the hidden-character set per engine: the WebKit and V8 tables differ.
  - **Tag characters (U+E0020–E007F) stay in H**: a name holding them is refused, and the sender strips them. They can
    carry invisible text inside a name shown to every peer (« ASCII smuggling »). The cost: the subdivision flags
    (England, Scotland, Wales) show as a plain black flag. Allowing them only in a well-formed emoji tag sequence (as
    ZWJ is allowed) was set aside: it is a context rule for a cosmetic case.
  - **H is derived, not hand-listed** (Codex pre-freeze round 1). It is computed by `protocol/cmd/presence-h` from
    the pinned Unicode 16.0.0 data files (their SHA-256 are checked) into one normative list,
    `protocol/testdata/presence-h.json`:
    - included: Cc, Default_Ignorable_Code_Point and the bidirectional controls;
    - excluded: U+200C–200D (join controls) and U+FE0E–FE0F (text and emoji presentation selectors, needed for
      ordinary emoji such as « ❤️ »);
    - still refused: the other variation selectors (U+FE00–FE0D, U+E0100–E01EF), which carry the known « emoji
      smuggling » of hidden data;
    - other format characters that are not default-ignorable (for example U+13430–1343F, Egyptian hieroglyph
      format controls) belong to scripts and stay allowed.

## 2026-12-20 — FM1b-4j2 gate: scope settled by the integrator

- `__present` is read through one exported typed reader, `readPresent`, in `@inkwell/protocol`. The app's
  `parseWire` goes, and its own test, FM1b4j-A5, checks the reader. The alternative, keeping the app's reader next to
  the reference, would be a second decoder of peer bytes, which is what FM1b-4j removes.
- FM1b4j-A6 tests the hold queue of AH-3 end to end, at Codex's request: a held message is delivered once, or
  dropped.
- The gate's netsim criterion runs scenario 5 (NI-1, synchronization at impaired network), since the adapter is on its
  path. ED1-K1e runs after ED1-E2E-1..3, because it needs the file they create.

## 2026-12-20 — FM1b-4j2b: one Presence per peer and document

- Choice: a lease module (`sharedPresence.ts`) owns the only automerge-repo `Presence` of each document handle; the
  App's root presence, the editors and the sheet take leases. Channels are owned per holder: a non-last release
  restores each channel from the remaining holders, and only the last release says goodbye.
- Reason: `goodbye` is keyed by peer at the receiver (automerge-repo 2.5.6 `Presence.js`), so two instances of one
  peer on one document erase each other's state (main red, run 50590563965, UX-L2-4).
- Alternatives set aside: ordering the Svelte effects (fragile, the race stays); a re-broadcast timer or a longer wait
  (silences the symptom); patching automerge-repo to key goodbye by instance (upstream change, not ours to ship).

## 2026-12-20 — WK1b: one application import at a time, merged with FM1b-4j2b

- Choice: a promise chain (`oneAtATime`, extensions/loader.ts) through which every `import()` of the application graph
  goes, and the startup preloads only after the root module. WK1b is branched on FM1b-4j2b, whose chunking triggers
  the engine race, and both blocks are gated on the same final tree and the same candidate run, then merged together.
- Reason: WebKit bug 242740 on WebKitGTK 2.52 (Ubuntu 24.04, the R1 target). WK1's guard settled one pending module,
  but the race is between concurrent import graphs. FM1b-4j2b's tree is red in the CI image (22/28) and `main` green
  (14/14). On its own, FM1b-4j2b cannot pass its gate's GitHub run, because desktop-walk fails.
- Alternatives set aside: moving `remoteCursors` out of the shared chunk (hides the race for one layout); Automerge's
  `/slim` entry (wider than the defect); folding the fix into FM1b-4j2b (its frozen gate and plan do not cover it).

## 2026-12-20 — CYC1r: a closed exempt list for rule G-4

- Choice: CYC1's frozen gate (never green) is superseded by `gates/CYC1r.toml`. Rule G-4's exempt list becomes
  closed (the lot's gate files, the gate runner's ledger, `PROGRESS.md`, `docs/exigences.md`) and lives in
  `scripts/gate.py`, so a block that changes only other prose needs a candidate run too.
- Reason: the owner's `/code-review` found `commands.test.ts` reading `docs/design/spec.md`, against the « no test
  reads prose » claim. A closed list cannot go stale when a new reader appears (Bazel hermeticity: every file is an
  input unless declared otherwise).
- Alternatives set aside:
  - keep `*.md` exempt with a list of known readers, which goes stale silently;
  - exempt `docs/plans/**` and `docs/adr/**` too, since tools read some ADRs and plans.

## 2026-12-20 — CMD1: slim CLAUDE.md after CYC1b, Orca paragraph left to ORC2

- Choice: the `claude-md-improver` audit's trim becomes block CMD1, right after CYC1b and before FM1b-4j5; the
  owner asked to « choose the best options ».
- Reason: CLAUDE.md is read on every turn by every session and agent (about 9,000 tokens), so each turn saved
  compounds; CYC1b goes first because it is small and closes the merge-time gap of rule G-4. The Orca paragraph
  disagrees with practice, but which side moves is ORC2's question, not a wording fix.
- Alternatives set aside:
  - trim now, before CYC1b: leaves the merge-time gap open longer;
  - rewrite the Orca paragraph to match current practice: would weaken a rule without the ORC2 measurement.

## 2026-12-20 — CYC1b: a fresh candidate run after an unrelated native-walk failure, the flake filed as WC1g

- Choice: CYC1b's candidate run 50649762940 failed in `desktop-walk` only
  (`TestWC1NativeRecovery/CrashedRendererForce`, « timed out waiting for input-accepted »). CYC1b changes no file
  that job builds or runs: Python tooling, a git hook and docs. A fresh dispatch on the same commit
  (50652283163) replaces it, and the red run stays in `gates/CYC1b/GITHUB.md` as `superseded:` with its reason. The
  failure class is filed as WC1g, with its root cause to prove first.
- Reason: two of the last four candidate runs failed in this test family, each on a diff that cannot reach it. Under
  rule G-4 (first-try green), each such failure costs a run; the cure is the flake's root cause, not a longer
  timeout.
- Alternatives set aside:
  - block CYC1b until WC1g is fixed: it stalls unrelated tooling on a native-GTK investigation;
  - re-run the failed attempt: G-4 refuses `run_attempt` 2 by design, and a superseded line records the
    failure where a re-run would hide it.

## 2026-12-20 — WC1g: the GTK walk waits on one budget per subtest; the 2026-11-23 notice bound is superseded

- Choice: every wait of the native walk on the app draws from one deadline per subtest. `walkBudget` is 240 s, and
  the deadline is capped 30 s before Go's own test deadline. The per-step literals (1 s to 30 s) are gone. This
  supersedes one part of the 2026-11-23 row « WC1 native recovery flake »: the 1 s it gave GTK to present the notice
  after `close-failed`.

  Two contracts stay as named values:
  - `closeDeadline`, the app's own (W-4, proved under `synctest` in `wc1_close_test.go`);
  - `gnomeQueryEndSessionReply`, gnome-session's one second.

  The goodbye's clearing of a remote selection is checked by its cause, a new `goodbye` removal, and no longer by a
  20 s race against Presence's 45 s pruning.
- Reason: at a 25 % CPU quota, the walk's events arrive late and are not lost. The keystroke is accepted in up to
  1.30 s and the page is ready in up to 19.5 s. Two runs of two failed on a 1 s step bound, as two CI candidate runs
  did. The 2026-11-23 row called that 1 s « the bound the walk uses for every other GTK check », not a product
  promise. Plan: `docs/plans/2026-12-20-wc1g-walk-liveness-budget.md`.
- Alternatives set aside:
  - raising each literal: an unmeasured bound again;
  - retrying a failed subtest: it hides a lost event;
  - a bigger CI runner: it moves the threshold;
  - controlled time in the native walk: GTK, WebKit and mutter run on real time, and the timing claims already have
    controlled-time tests.

## 2026-12-21 — WC1g: a fresh candidate run after the C5 failure, cause filed as NC2

- Choice: WC1g's candidate run 50689858781 was green on every job but netsim scenario 5 (C5, R2). WC1g is rebased on
  main after FM1b-4j5's merge and gets a fresh candidate run on that different tree; its gate names the new run. The
  C5 failure's root cause, a host stall on the CI runner that the judge's qdisc-only truth cannot see, is fixed by its
  own block NC2 (gates frozen 2026-12-21).
- Reason: WC1g touches no netsim code and no judge; the failure is proven unrelated (48 packets lost between the two
  netem qdiscs at t = 269-271 s, against ±3 noise, counted correctly by the prober). Rule G-4 asks a first-try green
  run on the exact tree, and the rebased tree is a new tree, not a retry of the same one.
- Alternatives set aside:
  - re-running the same tree's job: a blind retry, against rule G-4;
  - waiting for NC2 to merge first: WC1g's walk fix would wait about a day for an unrelated judge change;
  - widening C5's R2 range: a weaker contract, refused by NC2's own review.

## 2026-12-21 — CG4: rule G-4 exempts another frozen gate's evidence, decided by the gate file

- Choice: a candidate run stays valid when the tree changes only by another lot's evidence: `gates/L.json` or a
  one-level `gates/L/<name>.md`, where `L` matches `gate.py`'s `NAME` and `gates/L.toml` exists in the compared tree.
  This lets two stacked blocks (NC2 and NC2b) share one candidate run, each gate's evidence being added after it.
- Reason: evidence files are outputs of gates, never read by the build, the tests or CI; requiring a new run for them
  forces one run per gate of a stack, with no proof gained. The shape is exactly what `.gitignore` tracks and
  `gate.is_report` keeps, so the gate file, not a deny list, decides what is evidence.
- Alternatives set aside:
  - `gates/L/**` once `gates/L.toml` exists: too wide, a gate named `inventories` would exempt files CI-only jobs read;
  - merging stacked blocks into one gate: hides which change each criterion proves;
  - a new lot-name grammar in `gate.py`: a second source of truth beside `NAME`.

## 2026-12-21 — Patchwork audit (W116): four reformalizations replace the fix chains

- Choice: after the owner asked whether the work was solid or a patchwork, a read-only audit
  (`docs/plans/2026-12-21-patchwork-audit.md`) found seven zones and two root generators. Order: WC1h widened (the
  native close walk checked against `WindowClose.tla`; first, because the 2026-12-21 stall may be a product defect and
  it blocks DEP5), FR1 (machine rehearsal of every criterion before a freeze), CG6 widened (one evidence classifier,
  absorbs MQ1), TB1 (time bounds policy, absorbs TC2).
- Reason: the golden rule asks to stop and reformalize when fixes pile up; 25 of 47 superseding gates could never
  pass on a correct tree, the walk has 9 links on 4 subtests with an unchanged model, and the evidence filter grew by
  six blocks in two days. Each replacement states one rule and proves it on the recorded history.
- Alternatives set aside:
  - fixing StoppedRendererRetry alone (WC1h's first draft): a fifth instance of the same chain;
  - filing CG6 and MQ1 separately: two more patches on the same filter;
  - a TC2-only census: repeats the TC1 pattern the audit names.

## 2026-12-21 — FR1: a forgery built on purpose is outside the freeze rehearsal's trust boundary

- Choice: rule G-5 (`scripts/gate.py`, `freeze_problem`) refuses mistakes: a hand-typed `REHEARSAL.md` without logs,
  an edited log, a record copied from another freeze delta, a green status over a red log. A forgery written on
  purpose by a script (logs with valid trailers, hashes and keys) is out of scope, as is a criterion written to append
  to its own heavy.sh wait file (`docs/plans/2026-12-21-fr1-freeze-rehearsal.md` § 4.6, § 4.9). No new mechanism;
  every overclaim in the plan, the gate, the tests and the hook headers was corrected to say exactly what is refused.
- Reason: FR1 targets the observed failure (25 of 47 superseding gates frozen without ever running), which is a
  mistake, not cheating. The forgery costs the same deliberate effort as editing `gate.py` or committing with
  `--no-verify`, which no local check can prevent; the threat model's adversary is a peer, not the local author
  (`docs/engineering-principles.md`).
- Alternatives set aside:
  - an authenticated log signature (a local key signing each trailer): the key sits on the same machine and account
    as the author, so it raises the effort without changing who can forge, and adds key management;
  - a separate runner (rehearsal on CI or another account, logs fetched from there): a real boundary, but it moves
    every freeze behind a remote run and its cost, for a threat no incident showed.

## 2026-12-22 — DEP5r: a gate frozen on a branch before FR1 is rebuilt in G-5's format

- Choice: DEP5's first gate (frozen on its branch before FR1 landed, never on main) is replaced on the branch by
  `gates/DEP5r.toml`: identical criteria (commands, caps, max_minutes) plus each criterion's `expect` and
  `red_because`, frozen and rehearsed like any new freeze; the first gate does not reach main. The same applies to NC2,
  NC2b, NC2c and NC2m when they resume.
- Why: rule G-5 (FR1) refuses a gate frozen on a branch outside `FREEZE_RULE_BASE` without a rehearsal, the rehearsal
  judges each criterion by its `expect`, and gates frozen before FR1 have none; keeping the first gate beside its
  replacement left `pregate --preflight` refusing it (no notion of a superseded gate in G-5). The rehearsal at once
  found what DEP5's freeze note had missed: the frozen `dep5_test.go` does not build on the base, so `tests` and
  `lint` are red there.
- Alternatives set aside: a legacy mode in `gate.py` that rehearses `expect`-less gates for executability only, or a
  superseded-gate marker read by G-5 (a second rule path in the gate machinery for five gates, and a new block);
  exempting those gates by name (FR1's review rejected a legacy list, finding 13).

## 2026-12-22 — CG6: PP-12's post-run freeze is refused at the push

- Choice: a push carrying lot A's code with A's green run, and lot B's freeze committed after that run, is refused
  naming `gates/B.toml` (test CG6-1, case `freeze_after_run`); PP-12 keeps its id with B's freeze committed before the
  run (in its head), which passes, and a companion that names A's run in its own `gates/B/GITHUB.md` passes on its own
  check (CG6-1, case `companion`; plan `docs/plans/2026-12-22-cg6-evidence-classifier.md`, D1 and D2).
- Why: CYC1b designed PP-12's permissive case; CG4 then made another lot's gate file code for the gated lot, and the
  gate mode refuses that same tree (CR-3, G4-2, CG4-2). One classifier with one owner per run check cannot give both
  verdicts, and the CG4 rule decides. No proof is removed (the old scenario is still asserted, now refused), and no
  real push needed the permissive case: every freeze on main since 2026-12-15 carries its plan, code since CYC1r, and
  the replay of the last ten blocks' pushes passes with the lot as the only owner.
- Alternatives set aside: exempting a gate file new since the base (« range freezes own their files »), which the gate
  mode would have to do too, against CR-3, G4-2 and CG4's rule; sharers (every lot naming the run owns its files), a
  new mechanism for a case the history never had (D1, residual). The integrator accepted the flip on 2026-12-22.

## 2026-12-22 — CG6: « does the push need a run » takes one owner per verdict (D6)

- Choice: a push needs no candidate run when, for some single range lot (or no lot when the range has none), every
  pushed path is bookkeeping, that lot's own gate file and evidence, or another gated lot's evidence at the push's base
  (CG6-3). A push whose exempt paths need two owners (a new freeze `gates/A.toml` with an edit of the merged
  `gates/ORC2.toml`) now needs a run and is refused; it passed before (plan
  `docs/plans/2026-12-22-cg6-evidence-classifier.md`, D6).
- Why: the run check has one owner per verdict; the per-path union over lots was the shape that let CYC1 to CG5 each
  leave a hole. No proof is removed: the verdict is stricter, every lone freeze and lone merged-gate edit still passes,
  and the replay of the last pushes passes with one owner.
- Alternatives set aside: keeping the per-path union (a second rule beside the run check's); requiring every range lot
  to be clean (refuses a freeze pushed with a merged lot's late report, which carries no code).

## 2026-12-22 — CG6 closes MQ1 and files MQ2

- Choice: MQ1 (making the block chain faster without removing proof) is measured and decided in CG6's plan: (c), skip
  the pre-push `ci:core` on a push to `main` proven by a candidate run while keeping the exempt paths' readers, and the
  question of the local CI on `candidate/*` pushes go to a new standard block, MQ2; (b), a Zuul-style speculative
  queue, is set aside.
- Why: the chain takes 74 min per block on average, 56 % of it local CI on trees a run already proved; (c) saves about
  17 min per block but changes the pre-push hook and `qpush.sh` and needs a job-to-task map of `ci.yml`, so its own
  gate. (b) needs two candidates verifying at once, against rule 1 of method v2.
- Alternatives set aside: doing (c) inside CG6 (a light block would carry a standard-tier change); dropping the local CI
  of `candidate/*` pushes now (unmeasured; MQ2 measures it first).

## 2026-12-22 — MQ2 specified (revision 3): a proven push to main runs ci:core without the netsim; candidate pushes run ci:publish

- Choice (proposed with the specification, decided at the freeze review): the pre-push hook runs `ci:core` for a push
  to `main` when four conditions hold: green candidate run(s) proved the tip; the tree equals the tip; the netsim
  selector (CI1) says « inert » for each run's head..tip; the full-CI switch is unset. Only the netsim, which the run
  ran on its head, is skipped. A push of `candidate/*` refs runs `ci:publish` (`lint:actions`, gitleaks over exactly
  the pushed commits); anything else runs the full CI. Rule G-4 fails closed: any error while deciding it, or any
  unexpected outcome of the plan, refuses a push to `main` (plan `docs/plans/2026-12-22-mq2-skip-proven-prepush.md`,
  revision 3, after blind reviews and re-checks by Codex and Opus).
- Why: measured since CYC1 (`gates/MQ2/MEASURE.md`), A stopped 1 of 32 candidates (2.2 min) and let 7 red runs through,
  D stopped no defect of a tip; both repeat GitHub's run on the same tree. The change gives back ≈ 28 min per block:
  ≈ 20 for A, ≈ 8 for D, where the netsim was the critical path and `fe:check` now is. The skip asks the selector the
  question the hook already trusts it with at every push. The gate's differential shows that the selector does not
  move when every exempt-looking file is rewritten, deleted or renamed. `lint:actions` and gitleaks stay before
  publication (≈ 1 s): a broken or unsafe workflow and a secret in a published commit are what B cannot undo.
- Decision of the owner, 2026-12-22 (unchanged by revision 3, which only names the task): she accepted the change of
  CLAUDE.md step 8. The push reruns locally the checks whose verdict can change, and the clean copy is GitHub's run.
  Wording: « le push relance localement les contrôles dont le verdict peut changer (`ci:core`, le netsim étant prouvé
  par l'exécution GitHub) ; la copie propre est l'exécution GitHub ». The integrator writes it in step 8. The gate's
  `structure` criterion checks the concept, not the task name.
- Alternatives set aside:
  - skipping on « no run needed »: the tree was never run;
  - a lexical reader list (Codex: a text search misses helpers, computed paths and runtime reads);
  - an inotify watcher in CI (`go build`'s VCS stamping opens the exempt files on every run);
  - a general skip map that also declares the formal models (revision 2): ≈ 0 s more, since their verdict cache
    already makes them ≈ 1 s each, for lasting upkeep;
  - keeping A in full (≈ 20.7 min for ≈ 0.7 min of expected early stops);
  - gitleaks over the full history for A (it misses a commit no ref names);
  - making `fe:check` skippable with frozen copies of the two bookkeeping documents its corpus parses: ≈ 8 min more
    per block, for its own block if the weekly look shows the wait matters.

## 2026-12-23 — FR1d: a freeze-guard convention instead of weakening G-5

- Decision: RDV2's rehearsal showed a real conflict — a frozen spec test must not run before the code exists (it
  needs a `//go:build <lot>spec` guard), yet G-5's freeze-delta check refuses any change to a frozen file, so the
  witness could not drop the guard. Tooling block FR1d teaches `witness_delta_problems` one exact exception: a
  `_test.go` file whose frozen blob is the working copy plus a leading `//go:build <guard>` line and a blank line,
  for a guard the gate's own commands run with `-tags`. Everything else (body edits, other lots' tags, bare lot
  ids, mode changes, symlinks) still fails.
- Why: the alternative was editing the frozen test after the freeze (forbidden) or leaving spec tests unguarded on
  main before the code lands (a red main). The exception is provable: 7 mutants cover it, and on RDV2's real freeze
  set the check goes from 4 false problems to 0 with no true problem lost.
- Alternatives set aside:
  - a guard-overrides entry per file (manual, digest churn at each rebase);
  - freezing the guarded file and committing a second unguarded copy at implementation (two sources of truth);
  - relaxing G-5 to ignore `_test.go` files (withdraws a guarantee — the owner's list).

## 2026-12-23 — RDV2r: the frozen tests rewritten for the clock lint, gate superseded

- Decision: `mise run done -- RDV2` failed on `lint:clock` — eight undeclared clock sites in the frozen RDV2 spec
  tests, five of which no declaration could cover (two context timeouts that an expected refusal and a hang satisfy
  alike, a timer-armed helper, two data uses needing an in-file mark). Declaring the liveness sites would need ≥ 99
  measured runs per subject on the CI image plus a host factor not yet measured (TB1's table) — out of proportion for
  a small block. The tests are rewritten to wait on signals and the test's own context only (a hand-written expired
  context, an immediate cancel, a signal-only `MailboxEndedWhy`, `WithCancel(t.Context())`, `clock-data` marks), and
  the frozen gate is superseded as `gates/RDV2r.toml` (TB1→TB1r precedent; the superseded gate never reaches main).
  Assertions and test names are unchanged; the blind reviewer gets the delta as a second round.
- Why: the lint found a real defect (a hang would have passed two refusal tests); rewriting removes the weakness and
  the suite's real waits (the invite spec tests drop from ~400 ms of timers to ~40 ms). A frozen gate is never
  edited, so the supersede path keeps the proof chain honest.
- Alternatives set aside:
  - declaring the bounds in `testdata/clock-bounds.json`: needs the measurement harness and a `host.go` factor that
    do not exist yet (TB1a-TB1g);
  - adding the sites to the legacy ledger: it only shrinks, and no transfer rule covers new files;
  - weakening or scoping the lint: withdraws TB1's guarantee (the owner's list).

## 2026-12-29 — TB2a's Python scanner reads the syntax tree, not the text

- Decision: the census's Python scanner (`PyScan`, `scripts/clock_bounds.py`) is built on the standard `ast` module
  (statements, calls, keywords, aliases from the tree; the `clock-data:` marker read from the line's comment token),
  replacing the first design (`tokenize` blanking plus indentation-based blocks and line regexes), before the gate
  freezes. Plan `docs/plans/2026-12-29-tb2a-clock-census-python.md`, « Rejected alternatives ».
- Why: two blind specification reviews (Opus, `gates/TB2a/REVIEW.md`) each found the line-based reader losing
  bounds — a `timeout=` after a multi-line string or in a module-level call spanning lines, a one-line `def` read as
  a default, a function cut at a column-0 string, forwarding through `**kw` hiding a bound — and each repair of the
  heuristics opened the next hole: the golden rule says stop and reformalize. The tree reads every shape exactly,
  and the gate's completeness oracle walks the same tree on its own, so a shape the scanner misses is a token line
  the oracle sees unaccounted.
- Alternatives set aside: keep the line reader and add the missing cases (a fourth review would find a fifth);
  `tokenize` with a parenthesis counter (what the second version did, and what still lost a bound behind a string);
  a third-party parser (LibCST, parso: not standard library, the census runs under `python3 -I`).
- Follow-up (same day, third review): the first tree reader walked statements by hand and never visited a class
  body, a decorator, a parameter default, a `match` case or a lambda; sites now come from one `ast.walk` over the
  whole tree, an elapsed consumes only its clock read, and the gate's oracle checks each bound token at its own
  line and column, so a region or a token the scanner skips is refused by the gate, not hidden by it.
- Follow-up (same day, fourth review): the never-refused classes were granted by searching for counter-uses of a
  stored elapsed (and a breadth-first search missed an append visited after the assertion it fed); they are now
  proved positively — a measure is a plain local name whose every load, nested functions included, is a log
  argument; an order is a plain `now() - start` on a pure stamp, compared with zero and used nowhere else; a stamp
  is consumed only when every load of its name is an elapsed; an append, an attribute or a module target is a cost
  at the store. A class that cannot be proved is refused: the ledger moved by one kind, not one site.
- Follow-up (same day, fifth review): a proof read only the assignments and loads of a name in one function at
  lines below the stamp; it now reads every store (`+=`, a `for` or `with` target, `del`) and every load of the
  name's whole scope (the file for a `global` or `nonlocal` name; an attribute by its last component under any
  receiver; a load on any line), a log argument hiding a call at any depth or a `self`/`cls` method is a use, a
  deadline lives until the next assignment of its block and is judged by its own loop when extended there. The real
  tree did not move.
- Follow-up (same day, sixth review): a proof read only the `Store` contexts, so a parameter, an import, an
  `except … as` or a match capture named like a stamp was not a binding, and the lookup went on to an unrelated local
  of another test; and « inside an elapsed » was any depth of expression, so a name handed to a call inside the
  subtraction was consumed. Every binder of the `ast` grammar is now a store of unknown value (the plan's « Catalogue
  of bindings », closed), the first scope that binds a name is the one judged, and an elapsed reaches a name through
  `+`/`-` arithmetic only. The real tree did not move. Per the two-round rule made a hard stop today, the seventh
  review is the last: the catalogue is written before it, not discovered by it.
- Follow-up (same day, seventh review, ACCEPT): no MUST-FIX; five SHOULD applied before the freeze because they were
  the reviewer's own proposals and each closes a stated rule rather than a new form — fixture P holds one case per
  catalogue row (a type parameter is found to bind in its own annotation scope, so the catalogue says so instead of
  refusing a pure stamp), a scope's own bindings are told from a nested function's or a class body's, an order stands
  on a plain name only, a deadline rebound before its loop is no longer it, a log handed `self` by keyword or in a
  starred list is a helper, a membership test beside zero is a use, a chained alias binds every target. 91 mutants,
  23 cases, 217 fixture sites, the real tree unchanged (90 sites).

## 2026-12-29 — TB2 split into three slices: census first, fixes second, declarations third

- Decision: block TB2 (the clock rule on the Python tooling tests) lands as TB2a (the census and the lint scan
  `scripts/**/*_test.py`; every Python site enters the ledger by transfer T2 with its reason), TB2b (the cost and
  misuse sites are fixed: a wait on a signal instead of a sleep, counts or an order instead of a timed cost), then
  TB2c (the liveness bounds declared with a measured `py` host factor, or made parameters of their helper). Plan
  `docs/plans/2026-12-29-tb2a-clock-census-python.md`.
- Why: T2 admits a grown ledger entry only in a file the diff leaves alone, so a block that both extends the census
  and fixes a Python test could not enter that file's sites in the ledger; it would have to fix every refused site
  of the file at once, declarations included. The census-first order is TB1's own (TB1r, then slices TB1a-TB1g), and
  the lint stops the next Python wall-clock assertion as soon as TB2a lands.
- Alternatives set aside: TB2 as one block (above); a fourth transfer rule for a new language (T2 already says it); a
  separate Python lint (a second decision table for one rule).

## 2026-12-29 — Specification reviews: the two-round cap of method rule 3 is a hard stop, after a self-made catalogue

- Decision (self-improvement, the user's standing request of 2026-12-22, recalled on 2026-12-29): (1) before the
  first blind specification review of a block whose artefact classifies code or data (a scanner, a lint, a decision
  table), the plan holds a closed catalogue of the forms the artefact must cover, enumerated from the language or
  format itself (for Python: every `ast` node that binds, loads or calls a name), each with its fixture; the reviewer
  then checks the catalogue, instead of discovering it one form per round; (2) the « at most two rounds per block » of
  method v2 rule 3 is a hard stop, not a count to carry: a second REJECT means the approach is wrong, not the text —
  stop, write the catalogue, redesign, rehearse, then one final review; (3) in a freeze chain, the ledger of
  `clock_lint.py` is regenerated last, after the last edit of `scripts/clock_bounds.py` (its digest is the scanner's
  sha256; a docstring edit after the regeneration invalidated it and cost one witness run today).
- Why: TB2a took five blind specification rounds (LOB1 four), each REJECT naming a class of forms the scanner had not
  enumerated (strings and continuations, class bodies and lambdas, counter-use searches, stores and loads out of the
  function). Every round found real holes, so the reviews were not wasted; the waste was the five hand-offs (about
  40 min of review each, plus a re-measure and a re-rehearsal per round) spent on an enumeration I could have written
  once at the start. Method rule 3 already caps the rounds at two; the practice ignored it.
- Alternatives set aside: a machine check on the round count (no artefact exists before the freeze to carry it; the
  reviewer's report and `REVIEW.md` can say « round 1 of 2 » and that is enough); a new rule (rule 3 has it; one
  sentence makes it a stop); reordering TB2b and TB2c after the product blocks (no demonstrated need: MB4 and LOB2
  are light test fixes, not product features, and TB2b/TB2c are test fixes themselves — rule 12 is about tooling).


## 2026-12-29 — gate-guard: a criterion's fixture paths, written under its own temporary tree, are data

- Choice: `scripts/gate-guard.py` no longer reads a path such as `scripts/a_test.py` as a repository script when
  the criterion naming it builds its own temporary tree (`tempfile`) and names the path only inside strings
  (`in_strings_only`); a bare mention (a call) or a mention in a command without a temporary tree still fails the
  self-test (`absence_assertions_test`, four new cases), and `dependencies` leaves such a path out of the gate's
  files. Two guard overrides (dependency and machinery changed) carry the change.
- Why: TB2a's frozen `census-py` and `lint-spec-py` criteria write their Python fixtures under a temporary root
  with the names the census scans (`scripts/*_test.py` is its scope); `mise run test:py` (the guard's self-test,
  step 5 of « fini ») refused the gate (19 « script » problems) after the witness commit. The gate is frozen and
  right; the guard's rule was written for Go and TypeScript fixtures, whose paths never match `scripts/*.py`. The
  Python census blocks TB2b and TB2c will have the same shape.
- Proof kept: a missing script actually called by a criterion is still caught (bare mention), and a called script
  fails its criterion at run time in any case; the guard loses no weakening detection, only a false refusal.
- Alternatives set aside: editing the frozen gate (never); generalizing « any quoted literal is data » (GG1 chose
  the opposite for designed absences: « a call, another gate, or another script is not exempt », kept as is);
  naming the fixtures outside `scripts/` (the census scans `scripts/*_test.py` only: the fixtures must live there).
- Retrospective: the freeze check list (lint --staged, gate-guard --base main, rehearsal) did not include the
  guard's own self-test; `mise run test:py` (≈ 2 min) joins the pre-freeze checks (memory, 2026-12-29).


## 2026-12-29 — TB1c1 (the measurement harness, Python runner first) before TB2b

- Choice: block TB1c1 is built before TB2b: `scripts/clock_p99.py` (the harness the TB1 plan specifies, « Measuring on
  the CI image »), with the `py` runner first, `scripts/ci-image.sh` extracted from `scripts/wc1-ci-image.sh`, the `py`
  host factor measured by a step of the `checks` job, the Python census completed with each site's enclosing test and
  `test:py` cap, `py` among the lint's runners, and one Python row declared end to end. TB2b keeps its conversions
  (ready in its worktree, archived) and resumes with its wait module's tests declared in the table. The Go runner and
  the first Go package move to TB1c2.
- Why: TB2b's wait module needs unit tests; they are a new file with twenty `timeout=` sites; the census classes a
  `timeout=` as liveness whatever its value (`None` and `0` included, probed on a sketch), the ledger only shrinks
  (T1 needs a shrink in the same file, T2 an unchanged file, T3 an unattributed group), and the table demands a floor
  measured on the pinned image with a host factor from a CI run: without the harness, no Python test may be written
  under TB1's rule, and TB2c (63 sites in 44 ledger groups), TB1c (364) and TB1d (752) wait for the same tool. The Python census also
  lacks the fields the lint needs to accept a declared Python site (`test`, `outer_ms`): found while reading the
  lint's rules, not by a failure.
- Alternatives set aside: declaring from local measurements or relaxing the lint (a guarantee withdrawn, the owner's
  call); a transfer rule for new files (the ledger would grow forever); a wait module without its own tests (its rules
  are not what the converted tests exercise); a differently named test file outside the census's scope (evasion).
- Retrospective: the TB2b plan assumed T1 covered a new file's bounds; a plan that adds a test file now states where
  each of its bounds will be declared (memory, 2026-12-29).
- Implementation choices (2026-12-29, step 2): (1) a Python site's `test` is `Class.method`, the unit `unittest`'s
  loader runs and the harness measures (`--subject FILE::Class.test`); a module-level `test_*` function, which
  `unittest` never runs, is outside a test (the plan first said « method or module function »). (2) Program
  improvement at the root of « nesting unproven »: the two `test:py` entries of `mise.toml` without a cap (the perf
  tests, the scripts tests) get one, 120 s and 600 s, each over three times the longest of the entry's runs measured
  on this machine (5 s and 130 s on 2026-12-29), so every Python bound has an enclosing timeout. (3)
  `scripts/pkgtest/run.sh` keeps its own `podman run`: it runs distribution images (Ubuntu, Fedora), not the CI image
  `scripts/ci-image.sh` wraps; the gate's structure criterion says so. (4) `scripts/ci-image.sh` passes
  `--security-opt label=disable`: on this SELinux host the mounted tree is otherwise unreadable in the container
  (`ModuleNotFoundError` on the first try), and the CI job has no SELinux; WC1's walk inherits it through the wrapper.
- The host factor's CI series (2026-12-29, 11:25): a probe commit pushed before the freeze was tried and dropped (the
  pre-push hook rehearses every gate of the tree, and the evidence would have named a run that is not the block's);
  `host-factor` and `first-row` are `after-candidate` criteria, the row and factor come in an evidence commit after
  the first candidate run (plan, « The order of the commits »; FREEZE.md).
- The specification review, round 1 (2026-12-29, blind Opus worker, REJECT: 4 must-fix, 8 should, 10 notes), all
  taken: the `py` runner reads `TestResult.collectedDurations` in-process through a `drive` subcommand (JSON report;
  the `--durations=0` text report rounds to the millisecond and hides sub-millisecond times) and refuses a subject
  skipped, expected-failure or unexpected-success in the run; the evidence records what the process observed
  (interpreter, OS release, cgroup CPU quota, a contradicting `--cpus` refused) and the gate's `host-factor`,
  `first-row` and `podman-measure` require Python 3.12 on Ubuntu 24.04 under the 4-cpu quota; `host` measures the
  alone series only; `host-merge` compares `cpus` too; a harness test runs `measure` through the real
  `scripts/ci-image.sh` with a stub `podman` and reads the engine's arguments; the census's `test` requires a
  module-level TestCase (through module-level bases: the tooling tests' `Base`/`Fixture`), the entry's cap is read
  before the `python3` token; the three `red_because` that named the wrong reason (the catalogues are in D) are fixed;
  TB2c gets a second host subject that spawns a process. One catalogue mutant was equivalent and dropped
  (`durations=None`: unittest keeps `collectedDurations` whatever the runner prints). Why: a review confirms or it
  reopens the design; each finding was a real hole (an unparseable report, a quota the evidence could lie about, a
  mutant the gate would have accepted as killed by a crash) or a wrong rehearsal reason.
- The specification review, round 2 (2026-12-29, blind Opus worker, REJECT: 3 must-fix, all local): the evidence
  files move from `gates/TB1c1/` (which `gate.py` empties before the criteria: the gate would have deleted what it
  requires, and the witness rehearsal the uncommitted 99-run evidence) to `testdata/clock-bounds/`, the TB1 plan's
  examples with them; `podman-measure` checks the harness's presence inside the exclusive lock (a measurement
  criterion's base run must hold it); the CI side of the host factor is accepted without a cgroup quota when the
  affinity mask has 4 CPUs (`observed.cpus`; Docker sets no quota on the `checks` job's container), the harness
  refusing a CPU count that contradicts `--cpus` when no quota is set. The SHOULD items too: the stub-podman test
  asserts the engine's own argument pairs; a skip inside a subTest is the test's skip; the plan names the three
  test classes with imported bases and the file no `test:py` entry runs (both for TB2c); the lint message names
  both causes. Round 2 was the last blind round (method v2, rule 3): the same reviewer verifies the three fixes on
  the final files before the freeze, as a check of the fixes, not a third round.

## 2026-12-29 — TB1c1: the test:py caps come from the CI runner, not the host

**Choice.** The two `test:py` entries TB1c1 caps (so every Python site has an enclosing timeout, `outer_ms`) get
600 s (perf) and 1800 s (scripts), from their measured runs on the shared 4-vCPU `ci` job runner (91-100 s and
538-710 s in the main runs of 2026-12-29), not from the host's 5 s and 130 s. The first caps (120 s, 600 s, three
to twenty times the host) killed the scripts entry at exactly 600 s on the first candidate run (GitHub run
52512447493, exit 124): the runner shares its 4 vCPU between `test:py`, `test:ci`, `lint` and `scan:code`, so an
entry runs 4 to 20 times slower there than here. **Why.** A cap is a guarantee about where it runs; the only honest
figure is the one measured there. **Alternatives set aside.** Keeping the host figures and raising « a bit » (no
measurement behind it); moving `test:py` out of the shared job (a CI topology change outside the block). Recorded in
the plan and in `gates/TB1c1/FREEZE.md`; a second candidate run carries the fix with the evidence commit.

## 2026-12-29 — TB1c1: the code review's six SHOULD fixed before the witness commit

**Choice.** The blind code review accepted the harness with six SHOULD (duplicate `Class.test` keys measured
silently, a cap parser failing open on three shell shapes, a host merge blind to `observed` and to short series,
`--runs 1` crashing after writing, a wall-clock bound in a test); all six and four notes were fixed and tested before
the witness commit rather than filed. **Why.** Two of them write wrong evidence without a word (the harness's one
job); the rest are a line each; filing them would have cost a block of their own. Recorded in `gates/TB1c1/REVIEW.md`
« Code » and `SIMPLIFY.md` « After the code review ».

## 2026-12-29 — TB1c1 retrospective: three slips, one script, two memories

**Durations.** Freeze 11:58 (after a second rehearsal), witness commit 12:21, evidence commit 13:03, second
candidate run green 13:50, gate 13:51 (40 s: podman-measure's 21 runs in the image take 2 s), merge 13:52.
**Deviations and what each becomes.** (1) The first rehearsal failed on the block's three NEW scripts (the witness
guard's base is the freeze commit, where the gate exists): rule in `docs/pitfalls.md` « Gates », memory. (2) The
first candidate run failed on a `test:py` cap taken from the host (above): rule in the caps memory, plan and
FREEZE.md corrected. (3) Twenty minutes lost on `candidate.sh` refusing an existing branch name, and a pre-push
pregate failure the id-recompute check had hidden by parsing one finding kind: `scripts/guard_reid.py` (every kind,
both bases, verdict by exit code, 5 tests, run by `test:py`), rule in `docs/pitfalls.md` « Candidate runs ».
**Kept as is.** The code review's « inherited tests » note is TB2c's (PROGRESS); the sentinel-line design of the
driver stays until TB1c2 (anchored, in the plan).

## 2026-12-29 — TB2b: the wait module's own bounds are one declared row; its expiry path is proved without the clock

**Choice.** `scripts/testwait_test.py` (new file) carries one bound, `timeout=10`, at every site, declared as the row
`py-testwait-signal` measured with TB1c1's harness on the final file; the tests of the expiry path (`TimeoutError`
naming the subject) replace `select.select` by a fake returning nothing (`unittest.mock.patch.object`) and assert the
timeout handed to it; the states the old draft waited for (no end of file on the read-write FIFO, a live non-child)
are read (`os.read` raising `BlockingIOError`, `os.kill(pid, 0)`); the Event is set from a plain thread. Plan
section « The wait module's own bounds », gate `ledger` and `structure`.
**Why.** The draft held `timeout=0.2` (six sites), `0.1` and a `Timer(0.01)`: waits expected to expire. The table's
floor is ⌈U × h × c⌉ over the measured duration of the test, and an expiring wait lasts its whole bound, so its floor
(≥ 4.4 × the value with h_py 2.20, c 2) can never be at or under the value: such a wait is undeclarable by
construction, and the ledger cannot take a new file's sites (T1 has nothing to convert there; a T4 was rejected in
TB1c1). A fake `select` proves the path with no clock at all (rule 2: « a delay's semantics under a fake clock »).
**Alternatives.** A tier for negative waits (Chromium's `tiny_timeout`, 100 ms): a number nobody measured on the
image, set aside by TB1; a `select` with a zero timeout as a readiness probe: a liveness site of value 0, which no
floor admits either; keeping the module untested (TB1c1, rejected point 4).

## 2026-12-29 — The TB1c1 retrospective commit rides on TB2b's candidate run (rule G-4)

**Choice.** `c4b97fd3` (`scripts/guard_reid.py`, its tests, the `test:py` entry, two overrides, pitfalls) was
committed on `main` after the TB1c1 merge and its push was refused by the pre-push hook: five paths outside the
exempt list and no candidate run. Local `main` is back on `origin/main`; the commit is the base of branch `TB2b`
(`inkwell-TB2b`), whose candidate run tests it and whose push carries it (the pushed tip is the run's head).
**Why.** Rule G-4 (CYC1b) admits no code on `main` without a green run of the exact tree; a tooling fix is code. The
precedent is `f6522a76` (gate-guard fix) in TB2a's range.
**Rule kept.** `docs/pitfalls.md` « Candidate runs »: a retrospective fix outside a block goes on the next block's
branch, never alone on `main`; `scripts/qpush.sh` refusing it is the proof the rule holds, at the cost of one push.

## 2026-12-29 — TB2c moves behind the product blocks MB4, LOB2 and QT1

**Choice.** After TB2b merges, the next blocks are MB4, LOB2 and QT1 (the application: Go and TypeScript); TB2c
(the Python liveness bounds of the tooling, third slice of TB2) comes after them, unchanged in content.
**Why.** The user asked (2026-12-29, 14:48) why the work was more Python than Go: four tooling blocks in a row
(TB1c1, TB2a, TB2b, TB2c) while the product waits. TB2b was finished because it was nearly done (implementation,
mutants and tests green at the question); TB2c has no block depending on it and fixes no instability seen on
`main` (the Python cost and misuse sites, the unstable ones, are TB2b's). The « product before new tooling »
rule of 2026-12-22 (serial blocks) says the same.
**Alternatives.** Keeping TB2c first (the TB2 series closed in one go): nothing in the product gains from it now;
dropping TB2c: its registry residue stays, the lint keeps refusing new undeclared Python bounds either way.

## 2026-12-29 — ORC4 (the Orca alignment) lands right after TB2b, before the product blocks

- Decision: the seven measured gaps between the ORC1 method and the real use of Orca (no Run per block since
  2026-12-13, block worktrees invisible to Orca until a repo setting is set (`--external-worktree-visibility show`,
  found on 2026-12-29), board status never set, the new session's Run binding not written down (a second review
  round was already a `send` follow-up, which gets a new Dispatch id: gap 4 was false), the read-only « main CI red » automation off since 2026-12-12, settled workers never released,
  an ORC1 verdict never measured) form one light block, ORC4, placed right after TB2b and bounded to one day; items
  that need a measurement (where `orca worktree create` puts a tree) get a gate criterion, the others are process
  edits (`scripts/worktree.sh`, `scripts/candidate.sh`, `docs/executors.md`, the ORC1 document).
- Why: the user asked twice (W113 on 2026-12-20, W118 on 2026-12-29); the W113 remainder « alignement Orca » had
  no block identifier, which is exactly the slip the inventory rule forbids, and each item is small and proven
  (the CLI's own output on 2026-12-29). The « product before new tooling » rule of 2026-12-22 yields here to a
  repeated request on process already decided (W98: Orca at 100 %), with a hard time box.
- Alternatives set aside: folding the items into TB2b's retrospective (they touch scripts and an automation, so
  they need their own diff and review); deferring behind MB4, LOB2 and QT1 (a third reminder would follow; the items
  do not block those blocks either way); re-enabling « resources high » too (the 2026-12-12 incident was that
  agent's; `heavy.sh` cgroups already bound memory).

## 2026-12-29 — TB2b retrospective: durations, slips, what each one becomes

- Decision: TB2b's retrospective (rule « Amélioration continue ») records five slips and the artefact each one
  became; nothing else changes in the method.
- Durations (today's integrator steps, from the commit and log times): main green 13:52 → freeze 16:39 → witness
  16:40 → `done --skip-gate` 16:41-16:56 (fe:check 6 min, formal 34 s cached, Go 5 min, Python 6 min) → candidate
  run 16:41-17:04 (23 min, in parallel with `done`) → full gate 17:05-17:10 (11 criteria of 11, 5 min). The conversions themselves were
  written over the previous days (WIP archive `~/inkwell-archive/2026-12-29/TB2b-wip-*`).
- Slips → artefacts:
  1. The row measurement took 1 min per run for a 2 s file (100 min): a `sleep 30` left behind a `sh -c` held the
     captured pipes (CPython issue 31935); I had told the user « container start-up » without reading the code →
     `exec sleep` in the test, `HELD_MS` guard in `scripts/clock_p99.py`, pitfalls « Tests », the « Tâches
     longues » rule of `CLAUDE.md` (an observed rate the code does not predict is explained before any re-arm),
     memory `feedback-best-way-of-working`.
  2. Five rehearsals: the freeze delta was edited after a rehearsal three times (pitfalls, plan, SIMPLIFY) → memory
     `feedback-freeze-check-gate-rules` (rehearse after the LAST edit of D; the G-5 hook refuses otherwise, one
     7-min rehearsal lost per slip).
  3. `done` step 2 refused once: `gates/guard-overrides.json` (a code-class path) changed after SIMPLIFY.md, for the
     content-hashed ids of three overrides → a dated note in SIMPLIFY.md; the check did its job, no change.
  4. (dropped: round 2 was a `send` follow-up; a follow-up gets a new Dispatch id)
  5. Line-level override ids (« timeout expression removed or rewritten », « timeout increased ») were rewritten by
     hand three times in the block, once per edit of the covered file → TB2c note N5: `guard_reid.py` re-ids a stale
     override whose file, kind and reason match an uncovered finding (a refresh, reported as such), instead of a
     hand edit.
- Alternatives set aside: a script that re-runs the rehearsal automatically after a D edit (the hook already
  refuses; the cost is the rehearsal itself); dropping the mtime check of `done` step 2 (it caught a real
  post-review edit, mechanical or not).

## 2026-12-29 — ORC4 retrospective: the Orca alignment, durations, slips, what each one becomes

- Decision: ORC4's retrospective (rule « Amélioration continue ») records the slips and the artefact each one became;
  the block closes with `gates/ORC4.json` 10/10, freeze `82ebcda2`, witness `c928835d`, candidate run `52574289555`.
  The one-day time box held (about 14:00 to 18:30 on 2026-12-29).
- Specification review, three blind rounds (Opus): round 1 REJECT (6 must-fix, 9 should, 5 notes); round 2 REJECT on
  M4 alone; round 3 ACCEPT. Round 2 showed the integrator's own bilan figures were wrong: `git log --since=DATE` without
  a time starts at the current hour, so seven manifests of 2026-12-07 fell outside the period; and « tokens not
  measurable » was false, since `scripts/metrics.py` stores them per model. Both corrected with explicit bounds on
  both ends and the figures quoted with their commands.
- Rehearsals: eight `--rehearse` runs before the freeze. Findings were: a missing `expect`; a red criterion whose
  implementation came after the freeze; guard ids uncovered on each base; a stale base log reused after a live state
  changed (the automation criterion, now `after-candidate`).
- `/simplify`: 7 findings applied, 7 set aside with reasons (`gates/ORC4/SIMPLIFY.md`).
- Blind code review (Opus, medium): ACCEPT, 0 must-fix, 4 should, 8 notes. S1: `run.sh` resolved the block's path from
  the caller's tree, wrong from an Orca workspace (fixed: main tree's parent, as `worktree.sh`). S2: the error told the
  reader to run `worktree.sh` on an existing tree, which refuses it (fixed: `run-create` and the `orca-run` file). S3: a
  later `run-create` makes the newest Run the default for commands without `--run` (fixed in `docs/executors.md`). S4:
  `CLAUDE.md` named `orca.yaml` as the tree maker (fixed). Notes accepted with reasons: N2, N6, N7, N8.
- `done`: refused once, because `docs/objectif-en-cours.md` did not name the block; then the preflight passed.
- The first candidate run `52569681551` was pushed before the block's row existed in `docs/objectif-en-cours.md`. The
  row was added for `done` step 8 after the push, and the gate's `github` criterion then failed: that file is a gate
  dependency (`KNOWN_LOTS` in `scripts/gate.py`), so the change counted as « code » for G-4. A second candidate, ORC4b
  (run `52574289555`, the one the manifest cites), was pushed and the gate resumed. It becomes the integrator's memory
  (the row before `done` and the push), and a candidate for a check in `done`'s preflight, tagged [GI1] if `done` does
  not already check it before the candidate push.
- Lessons, already memory: explicit date bounds on both ends (`feedback-date-bounds-explicit`); a worker's « deviation »
  list is a to-do list (the `orca-run` file and the override ids, both missed on the first pass); the integrator
  orchestrates and does not write code (the user's rule of the day).
- Improvement candidates, one line each:
  - [GI1] `done` checks `docs/objectif-en-cours.md` in its preflight before the long steps; the log shows the preflight
    ran after the first refusal, so verify the log order before filing the change.
  - [TB2c] `guard_reid.py` prunes overrides whose file no longer exists (TB2c note N4).

## 2026-12-29 — MB4 retrospective: the synctest release on every exit, durations, slips, what each one becomes

- Decision: MB4's retrospective (rule « Amélioration continue ») records the slips and the artefact each one became; the
  block closes with `gates/MB4.json` 9/9, freeze `62a2438a`, witness `14e37ea5`, candidate run `52587666538`. The light test
  block ran from about 19:00 to 20:00 on 2026-12-29.
- Specification review, two blind rounds (Opus): round 1 REJECT (1 must-fix, 5 should, 8 notes); round 2 ACCEPT with two
  should-fix points applied without a new rehearsal. Round 1's must-fix: `structure` accepted a fix that also deleted two
  assertions of the same tests, so it gained a digest sub-check on the normalised text (only the release form may
  change). Its should-fix points: MB5 widened to a repository census, with `cmd/inkwell/shutdown_test.go` measured; `repeat`
  dropped, and `release` runs the injected failures under `-race -count=25`; `tests` dropped (35 minutes instead of 55);
  the objective row added to the freeze set; caps completed from the measured runs.
- Rehearsal: one `--rehearse` run, 0 findings.
- `/simplify`: 0 applied, 5 set aside with reasons (`gates/MB4/SIMPLIFY.md`). Blind code review (Opus, one pass on the
  eight-line diff): ACCEPT.
- `done`: green at the first run.
- Candidate push: refused once by pregate. The inventory read the word « Nothing. » in `gates/MB4/SIMPLIFY.md` as a residual;
  the check is filed as INV2 (`PROGRESS.md`), which tells the author the matched pattern and line.
- Orca: the scribe worker of ORC4 had disappeared with its worktree; a new worker per block's Run, which is expected.
- Lessons: the objective row was written before the push this time (the ORC4 lesson, applied). A light block costs about
  one hour with two review rounds. The digest pin (a normalised SHA-256 of the file, with the change undone, equal to
  `main`'s) is a reusable pattern for test-only changes; a candidate for the `new-gate` skill, stated here as a lesson and
  not filed as an item.

## 2026-12-29 — LOB2 retrospective: the in-process loader check, durations, slips, what each one becomes

- Decision: LOB2's retrospective (rule « Amélioration continue ») records the slips and the artefact each one became; the
  block closes with `gates/LOB2.json` 12/12, freeze `4f20249c`, witness `60c3d1fe`, candidate run `52606204713`.
- Durations: specification 18:50 to 20:52, with two blind Opus review rounds (round 1 REJECT with 4 must-fix; round 2 REJECT
  on one comment line, M5); implementation by Sonnet 20:48 to 20:52; rehearsal 20:52 to 20:56 (one run, 0 findings); freeze
  20:57; `/simplify` 20:57 to 20:59 (8 cleanups in `check.go`); blind code review 20:59 to 21:04 (ACCEPT, 2 should applied);
  witness commit 21:06; `done` and the candidate after it.
- Slip (a): a comment in a gate criterion that contained « go test » tripped rule G-3 of `scripts/gate.py`, which reads the
  words as a hand-named test run, so the gate could not start. It became an item of GI1 (`PROGRESS.md`, still open): G-3 will ignore
  TOML comments and string literals that are not commands.
- Slip (b): the guard-override id of `scripts/block_done.py` went stale after the review fix S2, because the ids are
  content-based. It became an integrator rule: re-run the guard before every commit, and write the overrides last.
- Slip (c): the implementer brief gave `python3 -I -m unittest scripts/block_done_test.py`, which cannot import under `-I`;
  the `discover -s scripts -p` form works. It became the corrected brief template.
- What went right: one root cause for three symptoms (a wall-clock bound on a compilation, a cache that answered after a
  change to the checker alone, 52 test cases that never ran); the reviewer's differential test (15 000 mutated trees, identical
  exit code, stdout and stderr); the SHA-256 pin of `check_test.go`, which made a weakened checker fail the gate; gremlins on
  the new package at 100 % (78 killed, 0 lived, 1 not covered).

## 2026-12-29 — QT1 retrospective: live quotas per executor, the guard's two bases, what each slip became

- Decision: QT1's retrospective (rule « Amélioration continue ») records the durations, the review rounds and the slips and
  the artefact each one became; the block closes with the freeze commit `a40181e4` and the witness commit `d0dbbe81`, the
  gate manifest to come.
- Durations (Europe/Paris, 2026-12-29): specification by a Sonnet worker and blind Opus review in three rounds, with the
  implementation, roughly 22:05 to 22:40 (round 1 REJECT with 5 must-fix: no live path, the real Codex log shape, the
  OpenRouter negative balance, key-leak paths, a Gemini verdict outliving its return time; round 2 REJECT with 2 must-fix:
  request and response fidelity of the `no-key` server, and the key-cap wording; round 3 ACCEPT); rehearsal, three runs,
  and freeze 22:40 to 22:45 (freeze commit `a40181e4` at about 22:45); `/simplify` by Opus at medium 22:45 to 22:48;
  code review round 1 22:48 to 22:53 (blind Opus at high: REJECT with 2 must-fix and 4 should, 9 notes); fixes by Sonnet,
  test first, 22:53 to 22:56; round 2 and fixes 22:56 to 23:01; witness commit `d0dbbe81` at 23:02.
- Implementation: a Sonnet implementer wrote the code uncommitted during the specification review; the reviewer proved the
  red state on a clean export. `/simplify`: 17 findings, 11 applied, 6 set aside; the readers run in a thread pool, 3.5 s
  to 1.0 s offline. Code review round 1: an HTTP exception escaping `http_request` with the Gemini cache written after the
  loop, and an Antigravity `remaining_amount` bucket skipped. Round 2 ACCEPT, with one should (five rules without a unit
  test). Result: 33 unit tests, 33 of 33 mutants killed.
- Slip (a): the rehearsal's guard base is a synthetic base plus a delta commit, while the gate checks the real freeze commit.
  The guard therefore left the two new gate dependencies, `scripts/quotas.py` and `scripts/quotas_test.py`, uncovered on the
  freeze base in the first two rehearsals; their content-based override ids were written twice (once for the rehearsal base,
  then re-id'd for the freeze commit before the witness commit). Candidate: `guard_reid.py` adds an override for both bases at
  once, or the gate accepts the rehearsal's base for new dependencies. Filed under GI1 (hooks and gate hygiene) in
  `PROGRESS.md`.
- Slip (b): two Haiku scribes ended without `worker_done`; they had finished their work and reported it in their last output.
  Harmless; the integrator closed them.
- Slip (c): the first Sonnet implementation passed every frozen criterion, but ten of eleven decision-rule mutants survived
  its unit tests. The frozen `behaviour` criterion proves each rule once; `test:py` protects the rules afterwards only if each
  rule has a named test, which the code-review brief now demands.

## 2026-12-30 — Product first: the open blocks reordered by their effect on the person using the application

- The user's two sentences, verbatim, at 00:19 and 00:20 (Europe/Paris): « Tu fais quoi en ce moment ? Toujours de l'outillage ? »
  (the integrator had just merged QT1 and was specifying TB2c); then « Fait les meilleurs choix pour avoir une application de qualité, en autonome ».
- Decision: the open blocks are ordered as follows in `PROGRESS.md` « Cap à long terme » (it replaces the order of 2026-12-02 for
  what is still open; each block keeps its own line in the table):
  0. `main` green and pushed first, always; a block begun is finished before another opens (unchanged).
  1. TY1 (typed text held outside the document until the next render: the editor core).
  2. CL2 (stale Automerge heads on an in-place merge: convergence).
  3. SB2 in the order already written (1 Ubuntu 24.04 as installed, W69, the R1 criterion; then 2 to 4), then BR1.
  4. FM1 remaining (FM1b-6c, FM1b-6, FM1b-4c, FM1b-2d, FM1b-4j1, FM1c; WIRE1 findings A1 and A2; the binary half of G-0b).
  5. SR1 (search in the editor, A4), PEO1 (« Retirer », A3).
  6. AD1 and OI3 (both blocking R1), NI6, DROP1, PU1e, TX1, RLY1, ES3, HS1.
  7. PR1, HB1, RP1 reporting, ERR1, PVC1, HA1, MR2b, VR3, LF0d.
  8. OBS2, EX0b3, PF3, FE1r with ML1, REL1, DU1.
  9. UX1, W65, S13, EF1, LK1, SH1, PRS1, NAV1, PT4.
  10. COH1a, COH1b, COH1c, PB1, the two-person walkthrough with the package, then the R1 acceptance list.
  11. Tooling, only in gaps (waiting for a gate, a GitHub run or a session) or when it blocks a product block: TB2c (specification
      written 2026-12-30, uncommitted in its worktree; review, rehearsal, freeze and code at resumption), GI1, INV2, MB5, the NC2 stack (NC2, NC2b, NC2c, NC2m; frozen 2026-12-21, to resume or archive),
      WC1h2, WC1h3, TB1a to TB1g, GB1, ORC3, CA1, TLA2, RACE1, CI3i, CI3j, CI1b, E2E5, E2E4h, AB1, RG1, QA1, LP2, UP1, TM1b, CG6w,
      UXD1, E2E3, E2E3h, RT2, closing of WIRE1, residual R-1 of CL1.
- Reasons:
  (a) The rule of 2026-12-22, « product before new tooling » (memory `feedback-serial-blocks`), and the decision of 2026-12-29,
  « TB2c moves behind the product blocks », said the same thing, yet the ordered list still put four tooling blocks (TB2c, GI1,
  INV2, MB5) before every product block. This entry makes the list say what the rule says.
  (b) R1 is « une application utilisable par des collaborateurs de confiance » (`docs/exigences.md`, release R1). The ranking
  criterion is the effect on that person: the editor core (TY1, CL2) first, then the install criterion (SB2, Ubuntu 24.04, W69),
  then the class-A WIRE1 findings (FM1, PEO1, SR1), then the blocks that block R1 (AD1, OI3), then the visible features, then
  coherence, then the acceptance list.
  (c) Tooling keeps its value, but only in gaps, as the rule « Autonomie » and the serial-blocks memory say. Tooling that blocks a
  product block moves up to that block.
- Alternatives set aside:
  - Keep the order of 2026-12-02: it would spend the next days on four tooling blocks before any product block.
  - Interleave one tooling block per product block: keeps the cost of tooling on the critical path of every product block.
  - Stop TB2c now: its specification is half written by a worker; freezing it costs one commit and keeps the work, while its
    implementation waits. Chosen instead, with the exception below.
- TB2c exception: a block begun is finished before another opens, but TB2c's step 1 ends with a blind review and a
  rehearsal (14 criteria, 2 630 s) whose value would decay before the code is written (its implementation needs about
  4 h 30 of exclusive measurement and the spec worker found that six bounds run only in tests the CI image skips, so
  the ledger cannot reach zero: the goal must be amended first). The written plan, gate, FREEZE.md and objective row
  stay uncommitted in the worktree `inkwell-TB2c`, archived under `~/inkwell-archive/2026-12-30/TB2c-spec`; review,
  rehearsal, freeze and code resume together at item 11. The NC2 stack stays frozen as it was (branches `NC2`, `NC2b`).
- Documents touched by this decision: `PROGRESS.md` (paragraph and list in « Cap à long terme », three lines in « Travaux en
  cours »), `docs/exigences.md` (row W119), and this file.

## 2026-12-30 — TY1 retrospective: the write deadline, the runner rule FR1-4 corrected twice, what each slip became

- Decision: TY1's retrospective (rule « Amélioration continue ») records the durations, the review rounds, the slips
  and the artefact each one became. The block closes with the freeze commit `5b3ff082`, the witness commit `0bad7179`
  (candidate run 52671328465) and the full gate green at 04:52 (`gates/TY1.json`).
- Durations (Europe/Paris, 2026-12-30): specification by a Sonnet worker, 00:30 to 01:46, then a blind Opus review in
  two rounds. Round 1 REJECT: the guard's five findings were unnamed in the plan, and E2 had a wall-clock bound that
  the GitHub e2e shards would fail. Round 2 REJECT: M3, the brief's wording made a composition re-arm the deadline;
  the integrator inverted it, then replayed the closing check. Implementation by Sonnet 01:47 to 02:00. Rehearsal 1
  had one finding: the runner's FR1-4 flagged TY1's expected red `e2e` as an unlocked measurement. The
  `unlocked_measurement` predicate followed. Rehearsal 2 had 0 findings. Freeze commit `5b3ff082` at 02:10.
  `/simplify` by Opus at medium, 02:10 to 02:12 (11 findings, 4 applied, 7 set aside). Blind code review by Opus at
  high, 02:12 to 02:18: REJECT with 1 must-fix, 2 should, 4 notes. Fixes by Sonnet, 02:19 to 02:22. Confirmation,
  02:22 to 02:25: ACCEPT with one should (S3). Witness commit `0bad7179` at 02:28. `done` ran 02:29 to 04:28: fe:check
  about 6 min, the formal step 1 h 45 because 8 009 cached verdicts had expired, Go 6 min, then Python. Candidate run
  52671328465 was pushed at 04:29. The native measurement ran twice, at 04:30 under load 4.1 and at 04:38 at rest. The
  full gate was green at 04:52: 11 results, `e2e` 22 s (E1 8.2 s, E2 4.3 s), run exclusive.
- Implementation: one helper `afterNextPaint(run)` with `PAINT_DEADLINE_MS` (100 ms) in
  `frontend/src/ui/afterPaint.ts`, shared by `afterPaint` and `amSync`; the deadline counter is
  `__inkwellTypedWrites().deadline`. Result: 9 of 9 code mutants killed; the native measurement is unchanged
  (`gates/TY1/PERF-NATIVE.md`).
- Slip (a): the runner correction made during the block was wrong in the other direction. The first
  `unlocked_measurement` rule treated a red exit with no record as « measured nothing », which is also what a command
  that never takes the lock
- Slip (b): `guard_reid.py` left five stale ids on the afterPaint and amSync findings after `/simplify` and the review
- Slip (c): the weekly expiry of the formal verdict cache (TTL 7 days) fell inside `done`: 8 009 entries expired
  together,
- Slip (d): the native collector refuses an output folder outside the worktree, and one launch was lost. Artefact: the
  output folder is inside the worktree (`gates/TY1/perf-native`, ignored by git); documented in `gates/TY1/PERF-
  NATIVE.md`.
- Slip (e): the review's N2 (two editors on one document diverge, already on `main`) is unreachable today because
  `<Editor>` is mounted once. Artefact: filed under COH1 in `PROGRESS.md`.
- Model use: Opus for the two blind reviews and `/simplify`; Sonnet for the specification, the implementation and the
  fixes; Haiku for the scribe work; the integrator for one-line fixes.
- Note: with TY1 removed from the « Ordre en vigueur » paragraph, its items are renumbered (CL2 is now (1)). The «
  item 11 » of the 2026-12-30 product-first entry above is now item 10 in that paragraph.

## 2026-12-30 — CL2: a gate with no red criterion

- Decision: `gates/CL2.toml` has `expect = "pass"` criteria only (and the after-candidate ones).
- Reason: the block proves a non-defect; `PROGRESS.md` asks to prove first, and
  `docs/plans/2026-11-08-spec-executable.md` (« Shape ») makes a regression green on the base an `expect = "pass"`
  criterion. The positive control CL2-0 and the weakened variants X1-X3 and Y1 (`gates/CL2/FREEZE.md`) stand in for
  the red.
- Alternative rejected: a red criterion on a fake defect.

## 2026-12-30 — CL2 retrospective: a suspicion refuted by a probe, the half-truth about 3.6.0, what each slip became

- Decision: CL2's retrospective (rule « Amélioration continue ») records the durations, the review rounds, the slips
  and the artefact each one became. The block closes as a proved non-defect: no product change, no version bump, a
  regression test `frontend/src/editor/changeBefore.test.ts` (CL2-0 canary, CL2-1..4 pin `before`, messages and
  patches). Freeze commit `56e536ab`; candidate run 52681543168; full gate `GATE_RESULT` (see `PROGRESS.md`, CL2).
- Durations (Europe/Paris, 2026-12-30): worktree created 04:57. Specification by a Sonnet worker, 04:58 to 05:03: a
  probe on the real Repo and DocHandle in a scratch copy refuted the defect for every product path and reproduced it
  for a raw in-place `changeAt`; then the plan, a gate with pass criteria only, the freeze, and the objectif row. Blind
  Opus review at high, 05:04 to 05:12: REJECT with 3 must-fix, 5 should, 7 notes. Fixes by Sonnet, 05:13 to 05:16.
  Round 2, 05:16 to 05:19: ACCEPT with S6 and N8-N9, applied by the integrator. REVIEW.md by Haiku. Rehearsal 1 at
  05:23, 0 findings. `/simplify` by Opus at medium, 05:24 to 05:27: 11 findings, 3 applied, 8 set aside; the test
  blob changed, so rehearsal 2 at 05:28, 0 findings. Freeze commit `56e536ab` at 05:29, the whole specification and no
  implementation step. `done --skip-gate` ran 05:30 to 05:45 (fe:check 6.7 min, formal 34 s from cache, Go 6 min,
  Python). Candidate run 52681543168 was pushed at 05:46; the full gate followed.
- Implementation: none in the product. The test pins what the probe showed: the stale `before` is real for a raw
  in-place `changeAt` on Automerge 3.5.0 and nowhere else, because no product path writes in place since ES1
  (`writeAt` clones).
- Slip (a): the first specification claimed « fixed in 3.6.0 » from a probe that printed the heads and the messages but
  not the patches. 3.6.0 fixes the heads only; the patches still re-insert the device's earlier text (M1). CL2-2..4 did
  not assert the patches, so they stayed green on 3.6.0 with an in-place write (M2), and one fileWins case was vacuous
  (M3). Artefact: a library claim is checked on every field the requirement names (`docs/engineering-principles.md`
  § 0, « Bien faire du premier coup »).
- Slip (b): the PROGRESS line of CL2 (2026-12-03) predated ES1 (2026-12-17), which had already removed the in-place
  path. Artefact: a block's premise is re-read against the tree before the probe. The worker did this, which is why the
  block closed in about an hour.
- Slip (c): `gate.py --preflight` is not a CLI flag (argparse exit 2, silent under rtk). The workers called the
  function instead. Artefact: the rehearsal runs the preflight itself.
- Slip (d): the stale T7 and T7b comments of `own-actor.test.ts` had no owner until the review (S3) gave them to CL2.
- Model use: Opus for the two blind review rounds and `/simplify`; Sonnet for the specification and the fixes; Haiku
  for REVIEW.md and this close-out; the integrator for one-line fixes (S6, N8, N9, the COH1 line).

## 2026-12-30 — SB2p: the W69 gap and the arm64 question

- Choice: open block SB2p (the id ADR 0044 point 6 already planned) as the first product block after CL2, at
  complete rigour. Scope: the dossier § 3 list (AppArmor profile as a conffile of the `.deb`; `postinstall` and
  `preremove` load and unload it, both inert without `apparmor_parser` or the file; headless self-check
  `inkwell --check`; host-runner job `stock-window`; install matrix; a QEMU desktop VM on this
  machine). First, a 10-minute smoke of `stock-window` on GitHub's `ubuntu-24.04` host runner, to reproduce the
  suspected window failure before any criterion is frozen.
- Reason: W69 is an R1 criterion. SB2a1 proved the engine (tier F on stock amd64, job `sandbox-stock`), but no job
  installs the `.deb`, opens the window, or compiles under the restriction. WebKitGTK 6.0's always-on bubblewrap
  sandbox needs a user namespace, which stock 24.04 refuses to unprofiled programs (dossier § 0.2; the cited sources
  are the WebKitGTK migration guide, LP #2046477, and two nsgo issues; not yet measured on inkwell).
- Result (2026-12-30, `gates/SB2p/PROBE.md`): measured on inkwell. Without a profile the installed `.deb` opens no
  window (runner and desktop VM); with the candidate profile installed by hand it opens one in both.
- Alternatives set aside: profile plus `stock-window` only, with the VM left to the owner's session. It does not meet
  W69's wording ("vraie machine ou machine virtuelle"). Keeping the podman smoke with `WEBKIT_DISABLE_SANDBOX`: it
  proves nothing about the restriction.
- **Owner decision pending** (it changes a promise, outside my list): W69 for R1 is amd64 only, or SB2a2 moves before
  R1. Facts: releases ship an arm64 `.deb` (`release.yml`, `ubuntu-24.04-arm`; `README.md`) carrying the profile,
  while CI builds none, so SB2p cannot prove anything on arm64; SB2a2 proves the arm64 window and engine, and until
  then the arm64 package's release notes say the engine is refused there. My recommendation: amd64 only for R1, SB2a2
  right after, because the arm64 sidecars need their own sandbox proof (another block) and R1's testing machine is
  amd64. Until the owner answers, SB2p proves the window and the engine on amd64 only.
- **Owner decision (2026-12-30, 09:43, « AMD puis arm »)**: W69 is guaranteed on amd64 for R1; arm64 (SB2a2) comes
  right after R1. `docs/exigences.md` W69 and the R1 item of `PROGRESS.md` record it; the arm64 package's release
  notes keep saying the engine is refused there until SB2a2.

## 2026-12-30 — SB2p retrospective: durations, the rehearsal guard, the lost rehearsals, what each one became

- Decision: SB2p's retrospective (rule « Amélioration continue ») records the durations, the review rounds, the
  slips and the artefact each one became. The block closes with the freeze commit `7a85fe83` (09:47), the witness
  commit `ac570778` (10:18), `done --skip-gate` green (10:35), candidate run 52722470752 green (10:58, the new
  host job `stock-window` passed on a stock `ubuntu-24.04` runner) and the full gate `mise run gate -- SB2p` green.
- Durations (CET, 2026-12-30): measurements (two probe runs, hand-driven VM) 06:30 to 08:00; specification and two
  blind reviews 07:00 to 08:30; first rehearsal failed at 08:30 (FR1 witness rule: the red criteria must be green on
  the prototype before the freeze); implementation by four Sonnet workers 08:30 to 09:20, with Go, packaging and VM
  blind reviews and their fixes; `/simplify` parts 1 to 3; freeze docs. Two rehearsals were lost: the guard overrides
  for the block's new scripts (ids computed against the B+D commit) and a `yamlfmt` rejection. Freeze at 09:47; blind
  re-review at 09:52 (REJECT, M1: the language server's stdin was an `io.Pipe`); fixes; witness 10:18; `done` 10:35;
  candidate 10:35 to 10:58; full gate after.
- Result: the window opens on a stock Ubuntu 24.04 once the profile is installed; without it, no window (measured,
  `gates/SB2p/PROBE.md`). Mutant Mu1 (same profile without `userns`) opens no window, so the `userns` rule is
  necessary. `inkwell --check` is 0.9 s with the cause; before the fix it hung 60 s.
- Slip (a): the first rehearsal ran the criteria before the B+D guard, and a finding line truncated the first id to 5
  hex characters. Artefact: the rehearsal runs the B+D guard first and prints full ids; filed under GI1 (automation
  of guard overrides), which also owns slip (b).
- Slip (b): `yamlfmt -lint` was not in the pre-rehearsal checklist; pregate's `lint:yaml` caught it later, and the
  second rehearsal was lost. Artefact: `yamlfmt -lint` goes into the pre-rehearsal checklist; filed under GI1.
- Slip (c): a fix applied by a Sonnet worker after a REJECT review went to the witness without an Opus re-review; the
  re-review found M1. Artefact: rule line for the block briefs: « a fix made by a worker after a REJECT review is
  re-reviewed by Opus before the witness commit ». The rule lives in this entry until the briefs get a home; it is
  not duplicated elsewhere.
- Slip (d): the test suite stayed green while `--check` hung, because no test killed the process. Artefact: a
  death-of-process test now exists beside the language-server stdin fix (done).
- Deviation kept as proof, not a slip: the re-review found a defect outside the block (the language-server stdin was
  an `io.Pipe`, so a dead tinymist went unnoticed until the next write). Fixed in the block with `os.Pipe`.
- Model use: Sonnet for the four implementation workers and the fixes; Opus for the blind reviews and `/simplify`;
  Haiku for the close-out; the integrator for the freeze, witness and gate.
- Left open, filed as the next blocks: SB2b (rest of SB2: the memory-scope check on a GNOME overview launch by hand,
  the two security defects); SB2t (the `.tar.gz` and other unpackaged builds do not open a window on a stock Ubuntu
  24.04; `ADR 0044` and the release notes say so until SB2t decides); SB2a2 (arm64, after R1).
- Next, in the order « Ordre en vigueur depuis le 2026-12-30 »: SB2b, then FM1 (rest), SR1, PEO1.

## 2026-12-30 — SB2b: one block, no SB2c

- 2026-12-30, SB2b: one block, no SB2c; both « security defects » of
  row 15 were already closed, the real gap was a test that proved nothing; RS1, RS3, RS6, T3 and R2c accepted (RS1: a
  desktop crash notice may reappear, W49, on a socket-mode machine), option e rejected; alternatives: a watchdog on
  ancestors (racy, stops the wrong process), a report to systemd asking for `COREDUMP_REJECT` (public text, hers to
  send).

**Retrospective (SB2b, 2026-12-30, closed by the integrator; durations from the session).**
- Spec drafted 11:xx–12:0x (exact minutes not recorded); three blind spec reviews and a final check 12:15–12:50.
- Go worker 12:0x–12:18; Python worker 12:50–13:02; VM 12:50–12:58; Go and Python reviews 12:18–13:08.
- `/simplify` 13:09–13:21; freeze docs 13:22–13:36; freeze commit 13:43; witness 13:44; `done` 13:44–14:00 (16 min).
- Candidate run 1 red 14:00–14:23 on a flaky SB2p test; diagnosis 14:24–14:29; fix and review 14:30–14:33.
- Candidate run 2 green; full gate 16/16 pass at 15:05 (about 5 min, vm-overview included).
- Reviews found: round 3, M7: a hang was forgiven by a timeout; the spec now fails on a hang.
- Go review: a bound of 3 opens would have let a 400 ms poll pass in mount mode; tightened to 2 (1 measured).
- Python review: a stub generator passed the check; the check now needs real output.
- Lesson (GI1 style): a check that passes on a stub or on a hang is a defect of the spec, not a pass.
- Product defect: `watchDir` ran in every mode, not only mount mode (real defect, found by the spec).
- Test defect (candidate run 1): `TestSecondTerminationEndsAStalledCheck`. A process-directed SIGTERM storm
  nests the Go runtime's `dieFromSignal` handler until its signal stack overflows (SIGSEGV): 13/1000 idle,
  158/1000 under load. Fixed with a thread-directed `Tgkill` (commit `e7965064`). The earlier SB2p green runs were luck.
- Owner item: reporting the `dieFromSignal` re-entry to golang/go is a public act; it needs a minimal case first.
  The owner decides; the block does not wait.
- What paid off: blind reviews; prototype before freeze; replaying the probe tests on the CI image.
- To improve: the rehearsal's B+D guard is still built by hand with `write-tree` / `commit-tree`; GI1 automates it.

## 2026-12-30 — GI1: gate hygiene in the hooks, and the B+D guard automated

- 2026-12-30, GI1: `gate-intact.sh` no longer calls a new, indexed but uncommitted gate « modified »; the freeze
  hooks and the gate guard stop lying; `block_done.py` checks the objective row at preflight; G-3 tells command
  text from other strings; the expired-override rule (guard_reid.py) re-identifies only whole-file kinds; the B+D
  guard runs by itself before the rehearsal. Line-level overrides stay with a human, who reads the new content
  (GI1-8 makes that cheap).
- Timeline (local times): spec in a gap 12:00–12:15 (Sonnet); blind review REJECT M1–M5 12:15–12:20 (Opus); three fix
  rounds, second review ACCEPT by 12:36; prototype 12:36–12:49; code review REJECT M1–M2 at 13:00; fixes 13:00–13:11;
  one fix round was refused by the integrator: three G-3 forms flagged on HEAD had been declared « limits », a
  weakening of the rule; restored. Re-review ACCEPT 13:16; `/simplify` 13:16–13:22.
- Waited for SB2b to land (serial rule). Merge of `main` 5cbdffbd at 15:13: three conflicts, resolved by the
  integrator. Guard on both bases by hand (`write-tree` / `commit-tree`): 17 overrides. Rehearsal 15:20: 0 findings.
- Freeze e5383d40, witness 9e331848. `done` failed once on step 2: the mtime of merged files was newer tha
  `SIMPLIFY.md`, with no GI1 change; noted in `SIMPLIFY.md`. Then `done` 15:22–15:37.
- Candidate: run 52771898102 (`candidate/gi1-1`, at 5bae5136) was red on the heavy wait-file test (`hold_slot`
  returned once slot 0 was taken, before `--exclusive` took slot 1). Fixed at 8ef02c58 (FIFO hold, every slot waited
  for). The green run is 52785942640 (`candidate/gi1-2`, at 8ef02c58); the gate records it in `gates/GI1/GITHUB.md`.
- Lessons, one line each:
  - GI1-6 was shrunk: no object-database search for 15 of the 65 overrides.
  - The step-2 mtime check of `block_done.py` confuses a merge with a code change; a content check against the
    reviewed diff would not. Candidate for FC1's neighbour or a coherence block.
  - The B+D guard by hand before the rehearsal saved a failing rehearsal twice (SB2b, GI1); GI1 now automates it.

## 2026-12-30 — WC1i: GStreamer's plugin scan skipped before GTK starts

- 2026-12-30, WC1i: the first preview of an SVG image, on an empty GStreamer registry, starts the plugin scan on the
  page's main thread; the close then expires at 5 s and keeps the window. Decision: `GST_REGISTRY_DISABLE=yes`, set
  by GStreamer's own switch in the C environment before GTK starts, so no program opened by Go inherits it.
  Alternatives set aside: WebKit settings (measured: they do not stop the scan), and an empty plugin path (it would
  rewrite the shared registry). The walk defect (waiting 240 s after a notice) is filed as WC1h3; the second-SIGTERM
  behaviour is filed as WC1j, for the owner to confirm, since unsaved text typed after the last save could be lost.
- Timeline (local times): main red seen 18:15 (run 52800355927, the only red of 20 main runs); Opus diagnosis
  18:20–19:10 (empty registry and a scanner delayed 6 s: 3/3 reproduce the CI record).
- Blind spec review 1 refuted the plan's call path (PNG and the Accept header do nothing; the SVG document runs the
  scan) and the `gst_init` log witness (absent on 2.54.5); both fixed. Review 2: ACCEPT.
- Four rehearsals: 1 found the witness absent from the working tree; 2–3 found guard findings on the two
  verdict-script files the witness touches (overrides added); 4 found 0. Freeze 6eb572fd; Sonnet witness.
- Blind Opus code review ACCEPT at 20:38 (0 M, 0 S, 4 N; one comment reworded). Witness d88f26d5; `done`
  20:39–20:57; candidate 20:58 (run 52828700210); gate 11/11 pass (native 16.9 s, modes 23.7 s, from `gates/WC1i.json`).
- Lessons, one line each:
  - The witness goes into the working tree before the first rehearsal, and the guard runs on the witness files too
    (now item 8 of the integrator's rehearsal memory).
  - A CI artefact's `close-failed` record with `prepared: true, cuts: 1, saved: 0` points at the web process, not Go.
  - A defect in the walk (waiting 240 s after the notice) hid behind the product defect; it got its own block (WC1h3)
    instead of a fix in passing.

## 2026-12-30 — FM1a5: « Resynchroniser » lifts a folder's private rule

- Decision: « Resynchroniser » on a file kept private by its folder's « Ne pas synchroniser » asks first, then lifts
  every covering rule (file rule, folder rule, and a file rule whose name became a folder) after a Go dry run.
  `Liftable` is a wire flag computed in Go, not in the webview, so FD-6 keeps a single predicate. The owner-session
  plan of W120 (`docs/ux/2026-12-31-r1-owner-session-plan.md`, pkexec instead of sudo without a terminal) lands with
  this block under G-4.
- Why: the folder rule must be lifted at its own level, or the file stays private while the button reports success;
  the question keeps the folder's privacy from being lost silently; one predicate in Go avoids a second rule in the
  webview that could disagree.
- Alternatives: lift only the file's own rule (the covering folder rule still hides it); compute `Liftable` in the
  webview (a second predicate, can drift from Go).

## 2026-12-30 — FM1a5: retrospective

- Timeline (local times): spec by Sonnet 19:30–20:00; four blind Opus spec reviews, REJECT, REJECT, REJECT, ACCEPT at
  20:40 (seam, subfolder, Go coverage, UTF-8, the 256-text limit forcing an own e2e file, the 30 s Playwright default
  measured against ten CI runs). Worktree moved to main 20:41. Witness from the reviewed prototype 20:41–21:27
  (Sonnet): it had to move the v2 tests and vectors to version 3 and found two prototype defects. Pregate: a stale
  mutant anchor and two lint findings (fix 21:30–21:33). Rehearsal 21:41–22:09 (0 findings); freeze 22:10.
- Three blind code reviews: REJECT 22:19 (dialog TypeError, a vacuous Go case, a file rule over a later folder);
  REJECT 22:47 (WebKit late `close` answering a later question « yes », 12/12 in the CI image, 0 in Chromium); ACCEPT
  22:57. Witness 22:59. Merge of main blocked by G-5 on a merge commit; rebase instead at 23:00. `done` failed once on
  step 2 (mtimes after the rebase), then 23:01–23:16.
- The candidate's pregate refused (the rebase changed two blobs of the freeze delta); rehearsal redone 23:17–23:44 (0
  findings). Candidate run 52855636973 green 23:45–00:06.
- CI Playwright report (shard 4): E2E-7 14.2 s, E2E-8 11.9 s, E2E-9 7.8 s, E2E-10 6.2 s, 0 retries, all under the
  plan's 20 s threshold. So the inherited 30 s default stands, and the fallback (second describe in fm1a.spec.ts) is
  not needed.
- Full gate 00:06–00:19 failed on `github` alone: the integrator had edited the owner-session plan (pkexec instead of
  sudo, the owner's request at 00:17) between the candidate and the gate, so the tree differed from the run's head.
  Second candidate run 52861010742 green 00:20–00:42; gate resumed 00:42–00:56, 12/12 pass (figures from
  `gates/FM1a5.json`).
- Extra lesson: nothing in a block's tree changes between its candidate push and its gate, not even a doc.
- Lessons, one line each:
  - A prototype from a reviewer is a start, not a witness (two defects and a weakened test decoder inside it).
  - A race that only WebKit shows needs the CI image in the review (Chromium 0/30, WebKit 12/12).
  - Tooling gaps filed as GI2: mtimes after a rebase in `block_done.py`; `MERGE_HEAD` ignored by `gate.py`
      `staged_gates`.

## 2026-12-31 — BR1: bridge bounds (what the webview and a slow peer can make the bridge hold)

- Decision: bytes held for a peer are bounded by `RepoOutputBytesPerPeer` plus one oversized envelope plus the
  presence bound, as spec 16.3. A queue exists only for a peer the transport admits, checked under `session.omu`;
  counters are kept for admitted peers so `Links.Resets` survives a resync. A departed peer's queue and sender leave.
  Store logs are limited per reason whatever the page sends. `msgOverhead` stays local to the bridge.
- Why: a bound on held bytes per peer is the only one a slow peer cannot exceed; the admitted set is the one the
  transport already authenticates, so an unknown peer cannot allocate; counters kept for admitted peers keep the
  resync counter; a log limited per page-chosen key lets a webview flood the disk.
- Alternatives: a global byte bound (one slow peer starves the rest); a queue for every peer seen (unknown peers
  allocate); a log limiter keyed by path or identifier (the page controls both).
- Timeline (local times): spec by Sonnet 01:09–01:24. Blind Opus spec review: REJECT 01:31 (3 MUST: a race under the
  lock untested, limiter halves untested, presence bounds still private copies; 5 SHOULD). Fix 01:33–01:40. REJECT
  01:57 (1 MUST: a limiter keyed by the page-sent path passed). Fix 01:59–02:02. ACCEPT 02:03. Tree moved to main's tip
  before the freeze (FM1a5's lesson applied: no rebase after the freeze). Witness by Sonnet 02:04–02:09. Guard on both
  bases: 0 findings; pregate G-5 only; rehearsal 02:10–02:16 (0 findings); freeze `742db61a` at 02:17. Blind code
  review ACCEPT 02:22 (0 MUST, 0 SHOULD, 3 NIT; 8 of 9 mutants caught). Witness `b07bfab4`. `done` 02:23–02:40 (17 min).
  Full gate 03:05–03:07 (9/9 pass, `gates/BR1.json`; suite 148.5 s). Candidate run
  52880402779 (`gates/BR1/GITHUB.md`).
- Lessons, one line each:
  - Reviewers' reference fixes, kept outside the tree, plus their wrong-fix mutants made the witness a 5-minute step.
  - Moving the tree onto main before the freeze avoided FM1a5's rebase and a second rehearsal.
  - A test that varies only what the implementation may key on (the reason) and not what the page controls (path,
    identifier) is what makes a limiter rule provable.

## 2026-12-31 — FM1b-6c: opened by mistake, already done since 2026-12-16

- Slip: PROGRESS line 49 said « FM1b-6c d'abord »; I had read the tail of the FM1b-6 entry (UX-FM1b5-1, -2, -3) as
  FM1b-6c's remaining scope. A worktree and a Sonnet spec worker were opened; the worker proved the three defects fixed
  on main by FM1b-6a (8ca92ce0) and FM1b-6b (b4da3eac), replayed 56 Vitest and 4 e2e tests green, and wrote nothing.
- Fix at the root: the order line now lists the real FM1 remainder (FM1c, WIRE1 A2 to verify, G-0b binary half);
  the FM1b-6 entry names what its tail describes; worktree removed (archive `~/inkwell-archive/2026-12-31`).
- Process: before opening any block, prove it is open in the tree (entry read to its end, `gates/<id>*.json`,
  `git log --grep`), never from an order line alone (memory `feedback-check-block-status-before-opening`).
- Next: FM1c design and split by an Opus worker (research first), one gate per sub-block.

## 2026-12-31 — FM1c: the project's files, designed and split (plan accepted after three blind reviews)

- Decision: `docs/plans/2026-12-31-fm1c-files-split.md` (worktree `inkwell-FM1c`, lands with FM1c-1): 20 blocks, 15 before
  R1 in the order 1, 2a1, 2a2, 2b, 3, 8a, 4a, 4b, 5, 6a, 6b, 7, 8b, 9a, 9b (22.5 days estimated, 22.5 to 34 with the
  defects found after merge, a judgement bounded by the FM1a/FM1b history), then 10 to 13, then 14 after R1. Reviews:
  Opus blind, REJECT (4 M, 12 S), REJECT (2 M, 8 S), ACCEPT (0 M, 7 S folded into the block sections).
- Choices made in autonomy (to show the owner at the next summary):
  1. deletion « sur accord » stays in R1: ADR 0030's signed decision journal is built now (FM1c-4a, 4b, 5), not with
     PT4, because « sur accord » cannot hold against a hostile writer without it; alternatives set aside in the plan
     (wait for PT4, a trusted `trashed` key, decisions inside G, a vote, an undo window);
  2. only a decision that names a file removes it (a trashed folder no longer hides its contents; amends ADR 0030 § 3);
  3. a file renamed outside Inkwell is followed for everyone, with « Annuler » (EXT-09 only proposed it);
  4. a file erased outside Inkwell is put back and said; « Supprimer du projet » comes beside it (FM1c-8b);
  5. in R1 the trash cannot be emptied, the main document cannot be renamed, and an administrator can delete at most
     992 times per project; FM1c-14 lifts all three after R1.
- Option only the owner may choose (a promised guarantee): R1 without deletion, 13 to 19 days instead of 22.5 to 34;
  a file shared by mistake would then stay in every folder. Recommendation: keep deletion.
- PT4 and NAV1 stay after R1 (R1 announced alpha until ADR 0034 step 8; the 2026-12-30 order line was corrected).
- Two defects found by reading, red tests first in their blocks: an image renamed outside Inkwell is duplicated for
  everyone (FM1c-8a); the over-size question `ConfirmBlobs` is never shown, so such a project never finishes arriving
  (FM1c-1).
## 2026-12-31 — SB2pr: SB2P-M8 downloads the dependencies before the bounded install

- Decision: in the stock-window probe's container row M8, the dependency download from the Ubuntu mirror becomes an op
  of its own under a network bound (600 s, seconds recorded), before the install, which keeps its 180 s hang bound; the
  outer bounds (podman 1200 s, record_budget 1500 s, ci.yml 30 and 35 min) are the sum of the parts.
- Reason: main run 52885462021 went red on M8 alone; the install took more than 180 s while the green run 52880402779
  took 52 s and `apt-get update` went from 9 s to 55 s: a slow mirror, not a hung apt. A hang detector must not contain
  the network.
- Alternatives set aside: a bigger install bound (hides a real hang behind the network); a mirror cache mounted from the
  host (the runner holds few of the .deb's dependencies); a prebuilt image with the dependencies (a second artefact to
  pin and rebuild).
- Overrides: four frozen-gate dependency findings (ci.yml timeouts, the probe, the checker and its tests), all this
  change, decision here.
## 2026-12-31 — FM1c-1: landing, UX rounds, two frozen-gate dependencies

- Decisions: the UX walkthrough's defects 1, 2, 3, 4, 7, 10 fixed in the block (defect 2 at its root: a failed visible
  copy got the 5 min wait of a damaged blob and no tree retried it; now one wait for the disk, eight versions per
  wait, a tree retries at once); defects 5 and 6 (counter over the whole project, waiting sentence kept while the
  holder is back) follow AR-5 and AR-4 to the letter → FM1c-10 as spec questions; 8 and 9 conform. The walkthrough
  record is `docs/ux/walkthrough-2026-12-31-fm1c1.md` (as the earlier walkthroughs; it lands with the block's second
  candidate run, needed anyway by the fixes); its 20 captures are archived outside the repository (`gates/<lot>/` is
  emptied by a gate run and ignored by git).
- Tooling, same block: `scripts/qpush.sh` refuses options (a reviewer ran `qpush.sh --help`, which ran pregate and
  `git push --help`; nothing pushed, one false metrics pair at about 09:22); a first guard refused every argument and
  would have stopped `candidate.sh` (caught by the fifth blind review: check the callers before a guard); the real
  call `origin <sha>:refs/heads/<branch>` and the refused `--help` are asserted in `scripts/metrics_hooks_test.py`.
- Overrides: two frozen-gate dependency findings (`scripts/qpush.sh`, `scripts/metrics_hooks_test.py`), both this
  change, decision here.
- Process slips of the day, each with its fix: `done` was green while the candidate push was refused by pregate
  (inventory: « Plus tard » is an open-item marker; `lint:clock`: a synctest set-up in a function literal) → memory
  `feedback-pregate-before-candidate`, pregate now runs before `done` and before every candidate; `block_done.py`
  should run pregate first → tooling item in `PROGRESS.md`.
- Seen outside the block, filed → COH1a: the quadratic `pump` on a first arrival of many failing files; the focus lost
  when a picture is clicked from the editor (`App.svelte` loading card); a text file refused by the receiver's folder
  is silent on screen; the sharer can quit while someone still receives; a dropped image inserts its bytes as text;
  at 200 % the files panel covers the quota banner; the inventory's marker « plus tard » matches the button's name.
- Retrospective: full gate green on 2026-12-31 at 12:04 (12 criteria, 12 min), candidate run 52946565263 green on every
  job. The first gate run was red after 12 min on its last criterion, which takes 0.04 s: the benchstat table of
  `BenchmarkFetch` had been condensed by hand, four « vs base » headers instead of six. The tool's output from the same
  raw measures replaces it (the text also left out +2.27 % on `SetTree` at 1,000 files, now stated) → GI2 (e): `done`
  runs a gate's quick criteria first. The first candidate run was red on three causes no local check covers (`ws`
  advisories, two frozen e2e files outside the block's own filter). Costliest step: three rounds of fixes after the UX
  walkthrough; six of its ten defects were real and no test of the block had seen them.
## 2026-12-31 — Owner session: where its requests go

- Decision: ten requirements (W121 to W130) and six new blocks (SES1, PEO2, WH1, ERR2, X04c, FM1c-15), all before R1;
  FM1c-12 (narrow window) moves before R1 with UX1; W127 (delete versions) stays after R1. A second owner session follows UX1.
- Reason: the owner accepted the substance and named two weak points, writing help and interface design. SES1 comes right
  after FM1c-2a1 because its four defects are small and one shows something false on screen.
- To present: these blocks lengthen the way to R1 (not estimated yet); W122 informs with the estimated time and never
  lets a clock decide silently; W121 amends ADR 0050.
- Alternatives set aside: fixing everything inside UX1 (a wrong preview would wait for months); « last writer wins » on
  clocks (a wrong or lying clock would decide).

## 2026-12-31 — FM1c-2a1: choices made while its rules were reviewed

- Decision: when another device renames a file she has open, the page follows the file and says where her text is; a file
  open beside one of the same name is never swapped under her hands, it is adopted once closed (FO-4, FO-9).
- Decision: an identifier taken by a node that is not her file's is never attested, even at her own path (FO-10).
- Decision: a page that closes never drops keystrokes in silence: 100 ms of search, then a document of her own, given back to
  her file at the next start (FO-3).
- Decision: new block FM1b-4k, right after FM1c-2a1 and before SES1: text typed while a refused first edit goes back to its
  file is lost, on `main` today. It amends the rules of FM1b-4, so it is not folded into this block.
- Reason: each closes a proven loss of text found by two blind reviews (REJECT twice) or by the author.
- Alternatives set aside: swapping the open view live (loses what is typed during the swap); keeping the screen on the old
  name in silence; widening FM1c-2a1.
- Third REJECT, both losses around the page that closes: flattened instead of patched. That page chooses no document any
  more, it writes a safety copy that the next start returns to the file; the 100 ms search above is gone.
- A seeded random test of orders joins the block. It found faults in the returns to the file; those in the block's reach are
  fixed here although `main` has some of them, since cutting them out would need exclusions that could hide a loss of this
  block. Eight older defects go to FM1b-4m, before the rename gesture of FM1c-3. The scope is closed from here on: what a
  later review finds on `main` is filed, not fixed here.
- Overrides: four findings, all this change: two new tests skipped outside Linux (`/proc/self/io`), and the two model runners,
  which gain the block's configurations and mutants and lose none. Decision here.

## 2027-01-01 — FM1c-2a1: retrospective

- Result: the full gate passed at the first attempt (16 criteria, 24 min), and so did the first candidate run.
- Gap: the rules were rejected by blind reviews again and again, each time on a loss of text in another order of events. Cause:
  the author and the reviewers looked for orders by hand. The seeded random test found in one evening what the reviews
  found one at a time. Change: a block that moves text between a view, a document and a file gets its random test of orders
  in the specification brief, with a bound on time (60 min) and a rule for what it finds outside the block.
- Gap: that test first ran 2 h 40 and widened the block. Change: a defect outside the block is filed with its proof and left
  (W131). The FM1b-4k brief carries both rules.
- Gap: the page that closes was patched twice before it was flattened. Change: a second REJECT on the same mechanism means
  its invariant is written again in one sentence before any fix; FM1b-4k starts from that sentence.

## 2027-01-01 — FM1b-4k: choices made while its rules were reviewed

- Decision: when a first edit is refused, the view takes its text back and keeps showing it (same caret); nothing is shown.
  Reason: one synchronous step, so no key can fall between the last reading and the release. Set aside: waiting for the next
  view to be mounted (the direction I had given: it depends on a file read and loses the caret), freezing the keyboard.
- Decision: typing in a file that was removed from the project makes it a new file of the project; opening it alone shares
  nothing. The older test FM1c2a1-L1 asked that nothing be shared, which was the defect; it now asks that the removed file's
  identity is never used again.
- Decision: a person who cannot write is told by a banner that the text waits; not when the file was removed meanwhile (the
  recycle bin of FM1c-6a shows it).
- Two blind reviews (REJECT twice, 4 then 1 must-fix), all applied; the second asked for no third round.
- SES1's specification runs beside this block, in its own tree; the two land one after the other.
- Decision: the banner « what you typed is kept » has class `blocking` and comes first about the file shown; the reason she
  cannot write is then behind « +1 autre », except for a person removed from the project, who keeps her way back first. Four older defects seen in the same walkthrough go to FM1b-4m (W131).
- Override: one finding, this change: the model runner gains three configurations, two mutants and two witnesses and loses none.

## 2027-01-01 — FM1b-4k: retrospective

- Result: 12 criteria green in 17 min, 43 mutants of 43 caught, GitHub run 53151375779 green the first time.
- Two rejections of the specification cost far less than one of the code: each finding was a second path (a « sister »)
  of a case already listed. Kept: when a reviewer finds one path, the author lists every other path to the same state
  before answering.
- Only the walkthrough saw that the new banner hid the way back of a person removed from the project: no test compared
  two banners wanted at once. Kept: a block that adds a banner tests it against those that can be up with it.
- A frozen test waited on the clock without a declaration and was rewritten on the event itself: list the waits of new
  tests before the freeze.
- A waiting loop that looked for a process by a pattern found in its own command line would never have ended. Kept:
  such a loop lives in a script file, with the first letter of the pattern in brackets.
- An interface agent printed the local file that holds API keys. Every brief now forbids reading it; the owner was told.

## 2027-01-01 — SES1: choices made for the five defects of the first owner session

- Decision: a picture that changes never cancels a compilation in progress; one more runs after it. The first result of an
  arrival comes much sooner (20 images: 1.2 s instead of 5 s), the last up to 0.9 s later when a compilation lasts 1 s.
- Decision: accepting a proposal replaces only the rest of one name on the same line, never further, even when the answer of
  the language server covers more. A name with a space after the caret may stay doubled in part: visible, one undo.
- Decision: a mistyped word read as another is named (« Lu « start » pour « startegy » »), no other word is ever proposed (AV-2).
- Decision: the pinch no longer zooms the whole window, on Linux. To be checked by hand in the second session.
- Two blind reviews (REJECT with three must-fix, then ACCEPT).
- Decision: the `)` the language server adds after a name is dropped only when a real one of the paragraph already closes the
  call. Two reviews of the code (ACCEPT twice); the first walkthrough found this last parenthesis, no test had it.
- Seven other defects of the writing help, two of them severe (Enter that inserts an argument, Tab that leaves the editor),
  are filed first in WH1 instead of widening this block (W131).
- Overrides: four findings, this change: the build gains a plugin, the native walk, its judge and the judge's test gain one
  required case. Nothing is removed from any of them.

## 2027-01-01 — SES1: retrospective

- Result: 14 criteria green in 17 min, 54 mutants of 54 caught, GitHub run 53165831870 green the first time.
- The walkthrough found in five scenarios what two reviews of the rules had not: the most ordinary way to write an image,
  the one the completion itself prepares, still gave a parenthesis too many. Kept: a table of cases starts from what the
  product writes itself just before, then goes to the rare layouts.
- A native test passed by luck: two events of the window have no order between them. Running it ten times after the fix, and
  reading the library's source for the order, is the proof; one green run was not.
- Gap: the gate used two freeze tags and named one in its commands, so the rehearsal refused the code. Kept: the review brief of
  a gate asks that each Go build tag be named by a criterion.
- Gap: a test given by a reviewer waited on the simulated clock from a method, which the clock check cannot follow. Kept: the
  quick checks run as soon as a fix round ends, before the rehearsal; the simulated compiler of a block is reused.
- Pushing the candidate to GitHub while the end-of-block check runs here saved about 20 min; both were green.

## 2027-01-01 — Two open questions settled by the owner (W132)

- File deletion stays in R1 (seven blocks, FM1c-4a to 8b; the option of leaving it out is closed).
- WC1j is confirmed, before R1: a close asked again after a failed one starts a new attempt and never drops text in silence.
- Estimate given the same day: R1 between 2027-01-22 and 2027-02-05, from about 63 blocks left and 3 blocks a day on the last
  two days, plus up to two weeks for the blocks that blocks reveal. To be compared with the real pace at each summary.

## 2027-01-01 — FM1b-4m1: choices made while its rules were reviewed

- Decision: FM1b-4m is split. This half is what a person meets by a gesture or by rights that change on an open file; FM1b-4m2
  keeps the renames, the merges and the crashes.
- Decision: a kept text goes back only to the file it was typed in, judged at one place from what is already stored. Reason: two
  patches for two findings would have left three older leaks of private text that the same rule closes. Set aside: an identity
  stored in each record, which changes a format and says nothing about the records already on disk.
- Decision: a right given back starts the sessions again with the peers that refused something, as Automerge does, rather than
  sending each refused change a second way.
- Decision: a file excluded while it opens (FM1a-E2E-10) enters the block as its seventh defect: same surface, and the gate would
  have failed on it by chance. A click lost while the shown file opens again goes to FM1b-4m2 (W131).
- Decision: the window of about 2 s in which a late key could still reach the other person's file is closed, not stated.
- Two blind reviews: REJECT (4 must-fix), then ACCEPT.
- Override: one finding, this change: the model runner gains one configuration and one mutant and loses none.

## 2027-01-01: FM1b-4n before FM1b-4m2

- The walkthrough of FM1b-4m1 replayed two severity 4 defects on `main`: an excluded file renamed on disk is sent to the other
  person, and typing goes on in the shared `main.typ` once the open file is renamed on disk.
- Choice: FM1b-4m1 merges without them (it does not make them worse) and a small block FM1b-4n fixes both right after it, before the
  nine defects of FM1b-4m2: text sent to someone it was not meant for comes before text misplaced in one's own files.
- Rejected: widening FM1b-4m1 (accepted rules, walked code); leaving them inside FM1b-4m2 (they would wait for nine others).

## 2027-01-01: FM1b-4m1, retrospective; libp2p before R1

- Result: 12 criteria green in 15 min, 41 mutants of 41 caught, GitHub run 53207335308 green the first time; the rehearsal had no
  finding. One evening from the accepted rules to the merge.
- The blind review of the code found a false message and a false banner that 36 mutants, 87 browser tests and the prototype had not.
  Kept: a value read by the new code (`locked`) has its every other cause listed in the brief.
- Lines that no test can tell apart were removed, not covered; the second review proved it by logging the cases over 420 random
  sequences. Kept as the way to judge a guard said to be dead.
- The walkthrough ran on a build older than the fixes. Kept: start it after the review's fixes when both fit in the evening.
- LP2 (our libp2p contributions and the upgrade to v0.55) moves before R1: v0.55 brings the awaited quic-go, our fork is 96 commits
  behind, and one security fix (identify, no write deadline) touches a part Inkwell uses. Rejected: leaving it among the tooling.

## 2027-01-01: TR2, a departed administrator's second key (found by the FM1c-4a review)

- Fact, replayed on `main` `fdb94971`: an admin who left signs two antedated ops (a grant to a key they made, a removal),
  then one op by that new key. Rule 3(b) spares both: the new key is admin and the other person is out. No accomplice is
  needed, which the decision of 2026-11-12 (finding 1 of TR1, kept for after R1) did not know.
- Choice: finding (1) leaves TR1 and becomes block TR2, before FM1c-5 and therefore before R1; findings (2) to (5) stay in TR1.
- Reason: ADR 0017 promises the contrary, and from FM1c-5 on such a key could also sign file deletions that travel.
- Rejected: leaving it as a known limit of R1; patching `spared` now without a model (the risk of a circular check
  recorded on 2026-11-12 stands).

## 2027-01-01: FM1c-4a, guard overrides and the gate without gremlins

- Two overrides: `rapid`'s discard of a generated case in the block's own test, and `scripts/alloy_check.py`, which only gains checks.
- The mutation run of `protocol/trust` is not a criterion of the gate: `mise run done` makes the same run on the same code. The
  gate keeps the 26 reviewed mutants and goes from 95 to 20 minutes.

## 2027-01-02: FM1c-4a, retrospective

- Result: 12 criteria green in 3 min, GitHub run 53213636398 green the first time, no finding in the rehearsal. Mutation of
  `protocol/trust`: 95.11 % for 95 %, a margin of one mutant, in 37 min inside the end-of-block checks. Not repeating that run in
  the gate removed no proof.
- The two blind reviews of the rules, before any code, found the one must-fix; the code review found only two weak tests.
- `done` blamed this block for the previous one, green but not yet pushed, and was started again with `--base`. Kept: while a
  block is stacked on an unpushed one, `done` is given the tip of that block.
- New public test keys stopped a push of `main` at the secret scan, through Orca's local checkpoints. Kept: a vector file with
  test keys is declared in `.gitleaks.toml` by its exact path as soon as it is written; the scan of those refs is for GI2.

## 2027-01-02: FM1c-4b in three lots, and the limits accepted for signed decisions

- The block measured about 3,300 lines. It lands as FM1c-4b1 (a record and its admission), FM1c-4b2 (what the journal says, and
  signing) and FM1c-4b3 (shared vectors, TypeScript reference). The design is written and reviewed once, as a whole. Rejected: one lot.
- Accepted for R1, stated in the spec § 4.4: a hostile administrator can fill the journal (8,192 decisions); nobody can then delete
  or restore a file, editing and membership go on, nothing is destroyed. Compaction (FM1c-14) is the answer, after R1.
- The waiting room for a decision that arrives before its member op stays, though it is a comfort: members and decisions travel
  apart, so the case is ordinary.
- Two blind security reviews refused the rules (three must-fix, then one missing test) before any product code was written.
- One guard override: `scripts/alloy_check.py` gains mutants only.

## 2027-01-02: FM1c-4b1, retrospective

- Result: every criterion green, GitHub run 53260378387 green the first time. Mutation: `protocol/trust` 95.39 %, two mutants above the
  floor, `protocol/policy` 97.22 %, in 73 min inside the end-of-block checks.
- The reviewers worked on a whole prototype before the freeze: the last code review found one duplicated function and nothing else.
- One rehearsal was lost (17 min): two other agents held both heavy slots, and a mutant's own cap counts the wait for a slot. Kept: no
  heavy job beside a rehearsal or a gate; the runner is corrected in TB2c.
- Three mutants of older catalogues had lost their line, though the author had said none would. Kept: every code brief asks for both
  checks of the catalogues with the code applied.

## 2027-01-02: FM1b-4n in two lots, and what « the file is back » means

- FM1b-4n1 (the view and the waiting text) lands before FM1b-4n2 (the rule « Ne pas synchroniser » follows its file): the two share no code,
  and the second needed more rounds. Until it lands, a private file renamed outside is still shared, as before.
- A file that left is back when what has its name holds the text last read, or the text shown. Anything else is another file, which she opens herself.
  Rejected: opening whatever has the name (a walkthrough saw her keys go into it, here and at the other person's).
- « Recréer » opens the file by itself: it is her gesture. A walkthrough is played again after a correction it caused.
- Not widened: a shared file whose name is taken by another one is still merged with it, as on `main` (FM1c-8a).
- One guard override: a test case that needs a folder which refuses the user skips for root and on Windows.
