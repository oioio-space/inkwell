# FM1b-4j2b — reviews

## Specification

Reviewer: Claude Opus, blind, with the standard-tier checklist (method v2 rule 3), on the plan
`docs/plans/2026-12-20-fm1b4j2b-one-root-presence.md`, this gate, FREEZE.md, the red-on-main probe, the current
presence code and automerge-repo's `Presence.js`, before the freeze
Verdict: ACCEPT (round 2 finding resolved by a design rule, see below)

### Round 1 — REJECT (3 major, 4 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | The tests built an App-like lease; the App's own code was untested | `rootPresence()` in the lease module, driven by P1/P2/P6; App.svelte may not import, stop or start a Presence; mutant `mapp` |
| 2 | The github criterion accepted a retried or re-run pass | `run_attempt == 1`, `/attempts/1/jobs`, the `e2e-report-*-1` JSON artifacts: one WebKit result per test, passed on retry 0 |
| 3 | The same race on non-root handles (csv grid ↔ text) | one Presence per (peer, handle) everywhere; `new Presence` only in `sharedPresence.ts`; P7, mutant `msheet` |
| 4 | Mutants written with the code | the 12 descriptions frozen; the code review confirms each (`<id>: confirmed`) |
| 5 | `mreuse` tied to one design | a lease never restarts an instance paused by closePublisher; P4, `mpaused` |
| 6 | Only the place reconciled on join | name and file; P1, `mname`, `mplace` |
| 7 | No-node case (PF-2) | P6, `mnofile` |

### Round 2 — REJECT (1 major)

All seven resolved. Major: a non-last release on a shared csv handle would withdraw the live cursor of the remaining
holder. Method v2 rule 3 allows two rounds; the finding is resolved by a design decision, not a patch: channels are
owned per holder, and a non-last release restores each channel from the remaining holders (plan § « Channels per
holder »), with P7 extended and mutant `mchannel`. Checked by the integrating session (Opus) against the plan, P7 and
the catalogue list.

## Code

Reviewer: Claude Opus, blind, on the diff, the plan, the gate and automerge-repo's `Presence.js`; it ran the block's
tests and the FM1b-4j admission tests (24/24) and `code_mutants.py --check`
Verdict: ACCEPT (round 1; 3 minor findings, all applied: see SIMPLIFY.md)

Findings: the `stateOf` comment (fixed); `pagehide` paused for good after a back/forward-cache restore (fixed in
`closePage.ts`, named test); `lease.file()` returned the shared node during a hand-over (now the holder's own).
The lease logic holds in every acquire/release order checked; each caller holds one lease and releases it; P1–P7 run
two real Repos over SimNet on fake timers; the re-pointed FM1b-4j2 mutants `asend`, `aname`, `aoptout` still test
what their descriptions say.

Each mutant's anchor and replacement does what its frozen description says (`mdouble` and `mapp`, re-anchored after
the review, re-checked by the integrating session):

- mrelease: confirmed
- mdouble: confirmed
- mlast: confirmed
- mreuse: confirmed
- mpaused: confirmed
- mtwice: confirmed
- mplace: confirmed
- mname: confirmed
- mcursor: confirmed
- mchannel: confirmed
- mnofile: confirmed
- mapp: confirmed
- msheet: confirmed
