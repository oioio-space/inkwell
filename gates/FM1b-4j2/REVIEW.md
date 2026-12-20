# FM1b-4j2 — cross-family reviews

## Specification

Family: OpenAI Codex (read-only), two rounds on the plan (§2, §4, §6 Q1), spec §9.4 AH-1/AH-3 and §9.5 PF-1..PF-5,
the current app decoding and this gate, before the freeze
Verdict: ACCEPT (round 2)

### Round 1 — REJECT (1 major, 2 minor)

| # | Finding | Taken as |
|---|---------|----------|
| 1 | Nothing showed an undecided message going through the real AH-3 hold queue | FM1b4j-A6 drives the app's hold queue (`WailsNetworkAdapter` over `AdmittedSet`): held while the set is unknown, delivered exactly once once it is known and admits the document, dropped when it is known without it; mutants `hnow`, `hnever`, `hrefused`, killed by A6 |
| 2 | `structure` did not prove `readPresent` is exported by the package | `structure` requires its re-export by `frontend/packages/protocol/src/index.ts` |
| 3 | The code-mutants cap rested on estimates | measured on a 15-mutant stand-in with tree copies (23 s); cap 180 s |

### Round 2 — ACCEPT

Codex re-read the gate and FREEZE.md and accepted the three fixes.

## Code

Family: OpenAI Codex (read-only), on the block's code after /simplify, with every gate criterion green
Verdict: ACCEPT (final round, on a bundle of exact excerpts)

The first two passes read the diff and the files through a truncating shell. They established no defect, but they
left four points unverified:
- the delivered bytes;
- the hold lifecycle;
- peer strings reaching the UI;
- the stop/start withdrawal next to closePublisher.

The integrator then built one bundle (`.task/fm1b4j2/review-bundle.md`, not committed). It holds the exact code of
these points with file:line: the reference decode and the CBOR subarray, the adapter, tests A2 and A6, the
`peerFiles` derivation, PeopleDialog's use, `announcePlace` and `closePublisher`. Codex judged the four points on it
and found no defect:
- the delivered bytes are `m.data`, a subarray of the input, never re-encoded (A2);
- A6 holds while unknown, delivers once when admitted, and drops and counts when not;
- only paths resolved through this device's G feed `peerFiles` and the UI;
- the stop/start withdrawal uses the same Presence object that closePublisher pauses and resumes.
