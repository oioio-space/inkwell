# FM1c-4b1: what was measured before the freeze

On 2027-01-02, i7-1370P, another block working beside. « Green » is the throwaway prototype of this lot alone applied to
a copy of this tree, with the freeze tag removed and the catalogue copied; « base » is this tree. Every command was run
exactly as written in `gates/FM1c-4b1.toml`, but the last three.

`spec` was corrected at the end: it ignored line breaks, and had passed on a § 4.4 that a script of mine had melted into
one paragraph. Each rule must now open its own line. Red on that text, green on the restored one (same words).

| Criterion | Base | Green | Cap |
|---|---|---|---|
| plan, spec | pass, < 1 s | pass | 20 s each |
| formal | pass, 91 s, two other heavy jobs beside | pass, 88 s | 145 s |
| structure | red: « still has the freeze tag fm1c4b1spec » | pass | 20 s |
| policy | red: « no non-test Go files » | pass, 29 s in all: 15 s are the fuzzing (1.6 M inputs) | 45 + 30 + 45 s |
| bound-key | red: « BoundKeyAt undefined » | pass, 3 s | 40 s |
| cost | red: « BoundKeyAt undefined » | pass, 12 s once the machine is free | 60 s |
| go-mutants | red: « fm1c4b1.mutants.toml is absent » | pass, 72 s with another job beside, 51 of 51 | 150 s |
| regression | pass, 88 s | pass, 85 s | 185 s |
| protocol | pass, 57 s | pass, 54 s | 180 s |
| inventory, github, simplify-report | not run: after the candidate | | 60, 180, 20 s |

`go-mutants` took 47 s for 47 mutants with the machine free. Each mutant takes its own slot of `heavy.sh`: while two
other jobs held both slots, one mutant waited its 60 s and was said not to have run, and the criterion ended at its cap.
A gate has the machine to itself, so neither cap moves for that.

## The worst costs of one decision

Best of three, each on the dearest list found for it; the bounds are about four times the measure.

| Benchmark | Measured | Bound |
|---|---|---|
| `Apply`, the whole admission after 1,023 others | 0.22 ms | 1 ms |
| `BoundKeyAt`, after 1,000 changes of role of one member | 1.37 ms; 2.3 ms in the reviewer's run | 6 ms |
| `BoundKeyAtOutOfOrder`, the first question after a member op out of order, an administrator gone and back 500 times | 0.98 ms | 5 ms |

The last one was 320 ms. Cause: an op that comes out of order drops the order of the list kept for these questions, and
with it the verdict of each departure, which costs a sweep of its ancestors. That verdict depends on those ancestors
alone, so the list keeps it by op (`List.cuts`), and the rebuilt order finds it. Without that memo the benchmark gives
187 ms, over its bound. One sweep per departure remains the first time, as when the list is loaded.

Not cured: the walk itself. A hostile full journal costs 8,192 times 2.3 ms, plus the signatures, about 22 s; the note
gives the need to FM1c-5. The whole fold of a list of 500 departures has the same cause and the same cure: sharing that
memo with `current()` too, tried in a throwaway copy, takes it from 194 ms to 1.2 ms with every test of `protocol/trust`
green. It is block TC1's, so it is not applied here.

Lot 4b2's, on the full prototype (`BenchmarkFold`, `ManyFiles`, `DeadRestored`, draft `4b2-caps_test.go.txt`): a worn
journal 45 ms; 1,146,880 files and 4,096 concurrent restorations 0.36 s, where it was 2.7 s, and 0.59 s when each file
is named twice; 4,096 dead decisions and 4,096 restorations that saw them, over 800 suspensions and resumptions, 0.36 s.

## Random tests

Beyond the gate's 100 draws: `AdmissionMatchesReference` 4 × 2,000 draws, 68 to 71 s, pass; `BoundKeyAtMatchesReference`
2,000 draws, 15 s, pass. Alone, and within 1,500 draws, the random test of the admission catches D7, J1 to J5, J19, J20,
J23, J24 and J27, and the one of the fold catches F1 to F15 (F4, F9, F10 and F15 need more than the gate's 100 draws).
The others have their own test: what the draws cannot promise is a case.

**A defect the frozen tests caught in the prototype.** A decision waits for a member op; the op arrives; the decision
comes again before `Retry`: it was stored, then its waiting copy was stored a second time. `TestFM1c4b1Concurrent` saw
it once, under gremlins' coverage run. `TestFM1c4b1Waiting` now plays it step by step, the random test draws whether
`Retry` is called, and mutant J19 keeps it. The code step must write that line (`settle`).

## Gremlins, for « done »

- **`protocol/trust`**: 352 killed, 17 lived, 24 not covered, 2 timed out: **95.39 %**, in 40 minutes, with
  `BoundKeyAt`, `binder.past` and the memory of departures (`List.cuts`) added. The 17 are FM1c-4a's, a few lines down
  in `list.go` and `listv3.go`; `gates/FM1c-4a/MEASURED.md` gives their reasons, and none is in what this lot adds. The
  eighteenth, the order in which waiting ops take the last places, is killed by `TestFM1c4b1LastPlacesInOrder`. Two
  mutants above the floor: the code step writes « mutation protocol/trust » in `SIMPLIFY.md` all the same.
- **`protocol/policy`**: 70 killed, 2 lived, 43 not covered: **97.22 %**, in 3 minutes. The two change no answer:
  `record.go`, `signed < headLen` (a record of exactly that size has no member op, so it is malformed two lines later)
  and `cmpID(…) >= 0` in `items` (the same node twice in one list: `valid` refuses it as well).
- **What gremlins does not see.** It never mutates the condition of a `switch case` and says « not covered », though
  the statements are covered at 100 %. All of `valid`, the form of a record, is written so. Its 37 comparisons were
  mutated by hand, negation and boundary: 36 killed; the last, a restoration with opaque bytes, has its case since, and
  is killed. That was the first round; `record.go` has not changed since.
