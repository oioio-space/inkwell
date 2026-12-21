# NC2 — /simplify

Reviewer: the Orca Opus /simplify worker (claude-opus-5-5, read-only, on `git diff HEAD` of the implementation; findings
in `nc-scratch/nc2-simplify-findings.md`), findings applied by the Orca Opus implementation worker; then the integrator
(Claude), who judges and attests.

Scope: `scripts/netsim/c5model.py`, `scripts/netsim/c5model_test.py`, `scripts/netsim/run.sh`,
`scripts/netsim/topology.sh`, `frontend/e2e/netsim.spec.ts`, `.github/workflows/ci.yml`, `.env.reference`,
`gates/guard-overrides.json` and the two plans.

## Applied

- **E1 (efficiency).** The C5 clause asks `c5model.py e2e` only once the receiver can have logged `HORIZON_S` past the
  last step: it sleeps until `tZero + (seconds + HORIZON_S) s + 250 ms` first, inside the same 15 s bound as before
  (the plan's « at most 15 s »). Before, the first calls almost surely came back « incomplete », and each one parsed
  every trace of both sides.
- **A1 (altitude).** `topology.sh` keeps the topology's naming in one place. It gains:
  - `wan-ip NAT`, which prints a NAT's wan address;
  - `inject-drop FROM_NAT TO_NAT`, the nft netdev ingress rule on `w-FROM_NAT`, its counter named `dropped`;
  - `inject-clear`, which flushes the rule first (the end of the loss), prints the counter and deletes the table.

  The spec calls `topo(...)` and keeps only the timing and a person → NAT map, as its other scenarios do. Its
  `NAT_WAN` address table, inline ruleset and `ip netns exec wan nft` calls are gone. `off_ms` is now taken once
  `inject-clear` returns, a few milliseconds after the flush. The counter stays exact for the interval.
- **A2 (derivable state).** `e2e_truth` returns `horizon_s`, the horizon it ran with, and the spec copies the
  reducer's record. The verdict's horizon check now reads the horizon the reduction used, not a TypeScript copy of
  `HORIZON_S`. The spec still passes `--horizon`, which `structure` pins. `test_e2e_from_qlog` asserts the new key.
- **S1.** `Row(NamedTuple)` names the judged row's 11 fields, with defaults for `conn`, `figures` and `qdisc`.
  - `qdisc_range` replaces `_qdisc`'s length test.
  - `as_row` reads a `Row` or a plain tuple of 8 to 11 elements, so tests that build tuples are unchanged.
  - `margin_used`, `margin_used_r2q`, `judge_run`, `_replayed_level` and `host_share` read fields, not `row[6]` or
    `row[10]`.
  - `_rows` and `cmd_verdict` build `Row`s.
  - HostStall's « judge of main » is `r._replace(lo_t=…, hi_t=…, qdisc=None)`, not `r[:6] + r[10] + r[8:10]`.
- **S2.** In `e2e_truth`, `edges = series(s.sent)`; the copy of `series` is gone. `read_qlog` sorts `sent` once, by
  time only (a linear pass on a trace written in event order, which cannot compare a missing `packet_type` with a
  string). `qualifies` and the pairing no longer sort it again.
- **S3.** `_excesses(xs, top)` is the one place of the (1 − top) quantile and its excesses, used by `tail_quantile` and
  by `derive_scale`'s degenerate-tail guard. `0.9` is no longer written twice. `1 - 0.1 == 0.9` in binary floating
  point, so the derived scales are unchanged; NC2m `scale` recomputes them with main's module.
- **S4.** `cmd_scale` builds `r2q_runs` once and passes it to `derive_scales` and to `rejected(r, "honest", ks)`.
  Output keys and values are unchanged.
- **S6.** One style for « no stall »: the module function `_unheld` is the default `release` of `_ack_samples` and
  `ProbePath`, and `trace` passes `stall.release if stall else _unheld`. The `None` branch is gone.
- **S7.** `e2e_conn` is typed `Record<string, Omit<E2E, "sent" | "lost">>`. The measured text's e2e summary is built
  in a named `e2eText` before the template, without the three `as E2E` casts.
- **S8.** The test helper `read_qlog(name)` is now `load_fixture(name)`, so it no longer shadows `m.read_qlog(path)`,
  whose contract differs.
- **While there.** `Statistics.test_r2q_false_failure_rate`'s docstring said « the host stalls of the model ». Under
  revision 6 the design runs draw none, so it now says so. This test is outside the AST pin, which covers
  `setUpClass` and the two pinned tests.

## Set aside

- **E1, reducer half** (settledness checked from the tail of the receiver's trace before parsing). It cannot stay this
  simple and exact. A receiver whose connection is closed never stops settling, and `connection_closed` may sit
  anywhere before the last record. A tail-only check would therefore call a closed connection « incomplete » until
  the deadline, a false refusal. Finding the probed connection also needs the sender's traces parsed. The spec-side
  sleep removes the retries this half was for.
- **E2** → NC2 (stream `read_qlog` in blocks, plus a header-only pass that skips non-peer traces). Deferred to the
  measured `qlog_bytes` of the first netsim run (`netsim` criterion, printed in C5's measured text): apply if a side
  exceeds 100 MB. The header-only skip would also change one behaviour: a corrupt relay trace would no longer refuse
  the run. Today an unreadable inner record of any trace in the sender's directory refuses the observation by name.
- **S5** (`_assess_chunk` counts R2q refusals by « R2q » in the reasons). Having `judge_run` return the clauses it
  refused is an API change for one counter. « R2q » is pinned in every R2q reason by the `replay` criterion, so the
  count cannot silently drift.
- **The guard-override entry for `topology.sh`.** `scripts/gate-guard.py --base main` does not report
  `topology.sh`: no frozen criterion's command names it (earlier gates mention it in comments only), so there is no
  finding to override. An entry would be an id no finding matches. Its change is proven only by NC2's live `netsim`
  criterion, which runs `inject-drop` and `inject-clear` (`NETSIM_C5_INJECT`).

## Code review

Round 1: Opus REVISE (`nc-scratch/nc2-code-review-opus.md`) and Codex (`nc-scratch/nc2-code-review-codex-out.md`; the
integrator checked its five findings and rebutted all but the minor one below). Applied by the Orca Opus worker, each
with its root cause.

- **A young trace read as corruption (Opus 1, required).**
  - Root cause: quic-go v0.64.1 creates each trace with `os.Create` and writes through `bufio.NewWriter`, a 4 KB
    buffer (`qlog/qlog_dir.go:47-56`). The header and the first events reach the file only at the first flush.
  - So a connection younger than its first 4 KB leaves an empty file, or a header cut short. `read_qlog` raised
    « corrupt » on it (« no header », or « record 0 unreadable »). The reducer reads every trace of the sender's
    directory, so the refusal was final and C5 failed an honest run.
  - Fix: a trace without a whole record is not written yet (`QlogTrace.written` False, never started). In the
    sender's directory it is no candidate. As the probed connection's receiver trace the result is « incomplete »
    (retried), never « corrupt ».
  - Red before the fix, replayed on this tree with `nc-scratch/cr1/red.py` (output in `red-before.txt` and
    `red-after.txt`): a young sender trace, 0 bytes or a cut header, gave « corrupt trace …: no header » or « record 0
    unreadable »; the probed receiver's young trace gave the same. After: the sender's young trace is skipped
    (sent [0, 53], lost [0, 0]), and the receiver's gives « incomplete: … not written yet ».
  - Test: `Rule.test_e2e_from_qlog`, both young forms on each side.
- **A whole last record that does not read (Codex, minor).**
  - Root cause: `read_qlog` treated any unreadable last record as a write in progress. quic-go's `jsontext` encoder
    ends every record with a newline (`qlogwriter/writer.go`; every record of the fixture ends with one).
  - So a last record that has its newline is whole: unreadable, it is corruption. Only a last record without its
    newline is in progress.
  - Fix: the framing decides (RFC 7464). A record without its newline is in progress if it is last, corrupt if
    another follows.
  - The pinned `reducer` cases keep their outcome: the cut tail has no newline (ignored), and the inner record cut to
    20 bytes is followed by others (« corrupt »).
  - Red before: `b"\x1e{}\n"` appended to the receiver trace was accepted (lost [0, 0]). After: « corrupt … record 150
    unreadable ». Test: `Rule.test_e2e_from_qlog`.
- **The qlog archive replaced C5's measured text (Opus 2, required).**
  - Root cause: the C5 clause ran `tar` on the live traces. `a.stop()` and `b.stop()` stop only the typists, so the
    apps keep writing. GNU tar exits 1 on a file that grows while it reads it (« file changed as we read it »), and
    `execFileSync` threw. `clause()` then replaced `measured` (the verdict's reasons, `host_share`, the refusals, the
    injection) with the tar error, on exactly the runs whose diagnosis matters.
  - Fix: `archiveQlog` copies the traces first and archives the copy. Each copied file is a prefix of its trace, which
    the reducer reads.
  - A real archive error is returned and appended to `measured`, beside the verdict, never swallowed and never in
    its place. C5 has already failed whenever it archives.
  - Proven by the live `netsim` criterion only (the spec has no unit harness).
- **The reducer wait was not bounded, and one direction could spend the other's (Opus 4).**
  - Root cause: `spawnSync` had no `timeout`, and the deadline was checked only between attempts. The two directions
    ran one after the other against a single deadline.
  - Fix: `e2eSeries` calls the reducer with `execFile` (asynchronous) and `timeout` set to what is left of the
    deadline, so a call is killed at the deadline. AB and BA run concurrently, each with its own retries, so neither
    spends the other's wait. The clause still waits at most 15 s after it starts, as the plan says.
- **`netsim-c5` upload re-run (Opus 3).** `overwrite: true`: a re-run of the netsim job replaces the attempt's
  artefact. The name stays the frozen `netsim-c5`, which the `artefact` criterion downloads by name.
- **Transition spike test (Opus 7).** `test_single_step_spike_at_the_p2_p3_drop` passes `noise_t = q_hi` (the qdisc
  truth), so it checks the tolerance the judge uses.
- **Minors.**
  - `stop_stack` unmounts the qlog tmpfs (Opus 5): its pages stayed charged to the run's cap through scenarios 6-8. A
    failed unmount is reported on stderr, not fatal.
  - A failed injection fails C5 by name (Opus 6), « the injection failed: … ». It is kept out of the verdict input, so
    the gate's `netsim` script reads `injected` as absent, never as a string.
  - `cmd_profiles` (Opus 8): `truth_*` mean the qdisc truth again, main's meaning beside `nominal_path_loss`, and
    `e2e_*` give the end-to-end quantiles.
- **Plan.** The « Trace tails » section of `docs/plans/2026-12-21-nc2-c5-host-drops.md` states both framing rules.
- **Overrides.** The three ids (`c5model.py`, `c5model_test.py`, `run.sh`) are rekeyed against the merge base
  cf8d5f90.
  - `main` has since moved (WC1g): `gate-guard --base main` reports WC1g's changes as reversals until the branch is
    rebased.
  - `main` changed `gates/guard-overrides.json` (WC1g's entries), so the rebase merges that file.
  - `main` did not touch the three netsim files, so their ids stay valid after the rebase.

## Verified

To run once the machine is free (the /simplify and code-review edits were made while another job had it; only light
checks ran):

- Already passed after the edits (light):
  - `python3 scripts/gate-guard.py --base cf8d5f90` (the merge base): pass, with the three rekeyed ids;
  - `--self-test`: pass;
  - `mise run inventory`: 0 unfiled;
  - the NC2m `model` loader pre-check: frozen constants equal main's, `RUNS` and the Statistics AST unchanged, named
    tests present;
  - `bash -n` and `shellcheck` on `topology.sh` and `run.sh`;
  - `biome check` on the spec: clean;
  - `tsc --strict` on the spec: no error in the edited region (e2e specs are not in the tsconfig, so `fe:check` does
    not type-check them);
  - `nc-scratch/cr1/red.py`: the young-trace and whole-last-record cases, red before and green after.
- Still to rerun:
  - NC2 `structure`, `reducer`, `replay` and `py`, the last including the extended `test_e2e_from_qlog` and the
    Transition spike test;
  - NC2m `model`, the full `c5model_test.py` suite;
  - `mise run fe:check` and `mise run lint:env`;
  - `python3 scripts/gate-guard.py --self-test`.
- Proven only live (NC2 `netsim`, the integrator's exclusive-machine run):
  - `topology.sh inject-drop` and `inject-clear`;
  - the spec's sleep, its concurrent reductions with their timeout, and the qlog snapshot archive;
  - the tmpfs unmount.

## Rebase on main (2026-12-21, after WC1g's merge)

The rebase touched only bookkeeping and override lists (conflicts in PROGRESS.md, docs/objectif-en-cours.md and
gates/guard-overrides.json, both sides kept); no code line changed, so the reviewed diff stands. The light criteria
(structure, reducer, replay, py) pass again on the rebased tree.

## Rebase on main d4dd9b44 (GG1b, CG4)

Rebased on main after GG1b and CG4 merged. Conflicts only in PROGRESS.md, docs/objectif-en-cours.md,
docs/autonomous-decisions.md and gates/guard-overrides.json, resolved by keeping both sides; the duplicate CG4 entry
(CG4 is done on main) removed. No code file changed in the rebase.
