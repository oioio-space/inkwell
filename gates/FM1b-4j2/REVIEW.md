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

(after the implementation)
