# FM1b-4f1 — review of plan and gate before the freeze

Reviewer: Claude Opus (blind, standard tier), two rounds.

## Round 1 — REJECT (2 major, 8 minor), all taken

| # | Finding | Taken as |
|---|---------|----------|
| 1 | Item B (bytes to a node id) had no mutant | `nohash` added, killed by FM1b4f1-6 |
| 2 | Caps unmeasured, FREEZE.md absent | measured on the base, `FREEZE.md` |
| 3 | A forget no longer trims an over-bound loaded map | stated in plan §1 M |
| 4 | BLAKE3 cost moved into `decode` unstated | stated in plan §1 B |
| 5 | FM1b4e-2's reference must not fall to `id` alone | plan §2: compares `id` and `nodeId` |
| 6 | « module » too weak a check for N | `module-wide` with `MAX_ID_URLS` required |
| 7 | `at` copies found only by exact body | stated in plan §2 (three unrelated `at` helpers) |
| 8 | `store/journal.ts` reads its record the same way | added to J (plan, structure, vitest) |
| 9 | PROGRESS still said « read-only bytes type » | updated |
| 10 | FM1b4f1-4 without a mutant | `empty` added |

## Round 2 — ACCEPT (2 minor)

- The N regex broke on a `/` between the two words: now `[\s\S]{0,300}?`.
- Plan line width: cosmetic, left.
