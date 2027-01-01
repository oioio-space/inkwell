# FM1c-4a: what was measured before the freeze

On 2027-01-01, i7-1370P, another block working beside. « Green » is the throwaway prototype applied to a copy of this
tree with the freeze tag removed and the drafts copied; « base » is this tree. Every command was run exactly as written
in `gates/FM1c-4a.toml`, but the last three.

| Criterion | Base | Green | Cap |
|---|---|---|---|
| plan, spec | pass, < 1 s | pass | 20 s each |
| formal | pass, 14 to 20 s | pass, 12 to 17 s | 60 s |
| structure | red: « still has the freeze tag fm1c4aspec » | pass | 20 s |
| trust-queries | red: « undefined: Cut » | pass, 34 to 41 s, then 2 to 3 s | 100 + 60 s |
| cost | red: « undefined: Cut » | pass, 7 to 9 s | 40 s |
| go-mutants | red: « fm1c4a.mutants.toml is absent » | pass, 23 to 60 s, 26 of 26 (23 of 23 before the code review) | 150 s |
| regression | pass, 83 s | pass, 82 to 96 s | 250 s |
| protocol | pass, 39 and 48 s | pass, 57 to 80 s | 200 s |
| inventory, github, simplify-report | not run: after the candidate | | 60, 180, 20 s |

Random tests at 2,000 draws each (100 in the gate): `QueriesMatchReference` 106 s, `PastNeverChanges` 38 s,
`HeldDecisionsOutliveTheOp` 64 s, all pass.

`BenchmarkFoldAtCap`, base against prototype, alternated, benchstat on 10 runs each: chain 295 and 298 µs, cascade 650
and 643 µs, wideFan 837 and 836 µs, no significant difference (p = 0.74, 0.35, 0.91). Memory: −1.5 %, **+8.9 %** (1.04
to 1.14 MiB, cascade), +0.6 %; allocations: +0.1 %, −4.9 %, −1.0 %.

`BenchmarkFM1c4aPerDecision`, best of three in the gate, with its bound: `InPast` 1.1 µs (10), `EverAdmin` 3.8 µs (15),
`AdminAt` 12.1 µs (45), `CutsOn` 28.4 µs (100).

## Gremlins on protocol/trust, for « done »

The criterion `mutation` is gone: step 5 of « fini » makes the same run (2,237 and 2,555 s). On the prototype it gave
349 killed, 19 lived, 24 not covered, 2 timed out: 94.84 %. None of the 19 is in `authority.go`; each is on a line that
exists today, unchanged (line of today given).

One of them is killed since: `list.go:481`, the order « standing heads first » of `capPrev`, which
`TestCappedPrevPrefersStandingThenNewest` already aimed at, but the hashes are random and a wrong order passed by chance
(3 runs of 20 for one mutant). The test now plays six lists: both mutants of that line fail 30 runs of 30, and the
unchanged code passes 30 of 30. So the count becomes 350 of 368, 95.1 %: computed from that run, not measured again.

That leaves no margin: one unstable mutant more gives 349, 94.84 %, and « done » stops after 40 minutes. So the code
step writes the section « mutation protocol/trust » of `SIMPLIFY.md` all the same, with the reasons below:
`scripts/block_done.py` accepts a justified score.

The reasons of the 18 others were read in the code, not proved by a test:

- **No input tells them apart.** `fold.go:90` (ranks can be equal, since the heap may hold the same entry twice; equal
  ranks mean the same key, so nothing changes), `fold.go:398` and `:496` (position 0 is the genesis,
  never a suspension), `list.go:405` (ranks differ), `listv3.go:146`, its comparison of two ops (an op is never equal to
  another) and its `len(v.nodes) > 0` (a skeleton is never empty: `BoundKey` returns before, and a waiting op needs a
  standing admin), `op.go:335` (the current version was accepted before), `attestv2.go:67` and `opv3.go:121` at the
  limit of the bytes left (the read that follows refuses the same input).
- **Same verdict.** `op.go:294`: an over-long field is refused later, by the checks of the op.
- **Same result, more or less work.** `fold.go:513`, `list.go:474` (64 heads exactly: sorted, then all kept),
  `list.go:712` and `:722` twice each (an index read only once an error set it).
- **Observable only in a corner, not tested.** `list.go:172`: the order in which waiting ops enter does change, and near
  the 1,024 bound so can the ops that enter. `list.go:724`: two checks can have the same index; if the context ends
  between them, `LoadError.Err` differs, `Index` does not.
