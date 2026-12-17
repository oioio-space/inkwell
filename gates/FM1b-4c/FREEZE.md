# FM1b-4c — measure before the freeze

Main's Go code (832afb2f) with the new scenario-8 `blobs` pass (Carol polled in Bob's loop, clause B4; the pass is
committed with the code), seeds 20771 to 20774, strict, Chromium, the machine to itself (2026-12-17, 07:10-07:16).

| Seed | Carol holds both (ms from the publication) | Bob holds both | B1 | B2 | B3 | B4 (Bob <= 2 x Carol + 5 s) |
|---|---|---|---|---|---|---|
| 20771 | 1011 | 31180 | pass | pass | pass | **fail** |
| 20772 | 1010 | 31205 | pass | pass | pass | **fail** |
| 20773 | 1009 | 31176 | pass | pass | pass | **fail** |
| 20774 | 1011 | 31171 | pass | pass | pass | **fail** |

Red for the right reason on every seed: Carol holds the files 1.0 s after the publication, Bob 30.2 s after her, the
fixed `retryNoPeer` plateau (plan §1); B4's bound would be 7.0 s. FM1b-2c's runs also showed a 1.0 s mode; none of
these four seeds hit it.
