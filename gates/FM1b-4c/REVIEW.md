# FM1b-4c — reviews before the freeze

## Round 1 (2026-12-17): blind Opus (REJECT) and Codex gpt-6-luna (REJECT)

Each finding was checked against the code before it was taken.

| Finding | Source | Taken | Where in plan v2 |
|---|---|---|---|
| `Run` waking at the least `until` of all failures spins on a written blob's old failure, while paused, or on a held path; `now.After(until)` never starts a blob at exactly `until` under synctest | Opus 1 | yes | §3: `pump` returns the earliest `until` of the blobs it would start but for it, `!now.Before(until)`; FM1b4c-4, mutant `stale` |
| The doubling with jitter [w/2, w] bounds Bob by ≈ 3 × Carol's arrival, not 2 ×; B4 at 2 × + 4 s would be red on correct code (≈ 3.5 % per file, Monte-Carlo) | Opus 2, Codex 1-3 | yes | §2: option A, w = the time already waited (≤ Carol's arrival), so Bob ≤ 2 × Carol + transfer; A' (doubling) kept as the rejected alternative |
| Unseeded jitter: the `uncapped` mutant survives ≈ 3.9 % of runs; netsim `--resume` is no replay | Opus 3, Codex 5-6 | yes | §3: `jitter` a field of Files, fixed to w in the tests; FM1b4c-3 restated as a count (≥ 15 asks in 10 min: capped 20, uncapped ≤ 1) |
| A silent author « up » in the service waits `Timeout` per attempt | Opus 4 | residual | §1 → FM1c |
| BN-8 resets on a peer that connects or leaves | Opus 5 | yes | §3, criterion `spec` checks « se connecte ou part » |
| Amplification: N blobs × 64 peers × the extra rounds | Opus 6 | bound stated | §2 « Cost bound » (≤ 12 rounds per blob in 30 s, `maxFetching` 8 in flight) |
| No hook counts Carol's asks | Opus 7 | yes | §4: a counting Transport around her bulk node |
| B4 mixes the transfer time into one total | Opus 8, Codex 2 | partly | §4: the 5 s allowance written down from its parts; Bob's ask times are not in the app's logs (a new log line for a measure only is not added) |
| B4 has no red run behind it | Opus 9 | yes | FREEZE.md: main's Go code with the new pass, seeds 20771-20774 |
| Mutant kills must be the named test failing | Codex 4 | already | `go_mutants.run` requires the named test's own failure event |

## Round 2 (2026-12-17)

- Codex gpt-6-luna: REJECT without a finding on the content: its three items say the plan, the gate and the
  netsim diff were « not visible » or « not readable » in its sandbox output; it names no line, no scenario. Void as a
  review; not counted as a round.
- Blind Opus, round 2: ACCEPT. The three round-1 majors re-checked as resolved (the bound: next ask by
  max(C + 1 s, 2C), the jitter only shortens it; the counts with the jitter fixed to w: 6 asks in [0, 30 s], `flat` 31;
  capped 20 asks in [10, 20 min], `uncapped` 1; test 1 by ≈ 4 s). Minors, all taken: FM1b4c-4 fails fast through a pump
  hook and its arrival comes with no peer change (a spin under synctest would otherwise hang until the wall timeout,
  read as « survived »); the wake-up strictly after now (a blob held back by `maxFetching` alone); after the cap, up to 2
  rounds per 30 s; a `jitter` mutant killed by FM1b4c-5; FREEZE.md before the freeze, seeds swapped if none is red.

## Code review after the smoke (2026-12-17, Codex gpt-6-luna on 16911c0b): REJECT, refuted

- Majors 1-2 (« fetch still sets now + retryNoPeer », « Run discards pump's result »): false; `git show
  16911c0b:internal/app/files.go` holds `holderWait(now.Sub(since))` (line 789) and `wait := f.pump(…)`,
  `timer.Reset(wait)` (lines 687-689). Codex read another tree.
- Major 3 (« synctest.Wait right after SetTree may leave the first fetch in flight »): `synctest.Wait` returns once
  every goroutine of the bubble is durably blocked, so the memnet exchange and the fetch have ended; the six mutants
  each killed by their test show the counts discriminate.
- Minor 4 (the spin guard blocks on ctx.Done): `startFilesPeer`'s cleanup cancels Run's context; no hang.
- Minor 5 (legitimate wake-ups in one instant): Run pumps at most three times in one instant on correct code (a wake,
  a peer change, a fetch's end); the guard trips at six. Kept.
