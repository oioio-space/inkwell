# CI3n — TLC shards balanced by measured cost, verdict key free of the shard rule

Light, tooling. Found 2026-12-10: run 48261745570 (`main`, `0186fd1`), job `formal (tla 1/3)` cancelled by its
`timeout-minutes: 45` while uncached.

## Root causes

1. **Cache key.** `scripts/tla-check.sh` hashes every function it defines (`runner_sha`, `declare -f`), `run()` among
   them. The shard-assignment `case` lived inside `run()`, so commit `9de2d0d` (it added `AskMutual*` to that `case`)
   changed the key of all 589 verdicts. Everything else in the key is already per run, so no re-keying is needed
   (`scripts/formal_cache.py`): the model and every module it reaches, its `.cfg`, the jar SHA-256, the Java version,
   the run's own name, kind, property and `workers` (and the seed, depth and traces of a simulation), and the code of
   `run()` and `die()`. `xmx` stays out of the key on purpose: a heap too small makes a run fail, which is never
   stored, and does not turn a failure into a pass. Fix: the rule moves to `shard_of()`, which `runner_sha` leaves out
   (where a run executes changes no verdict). Adding or moving a run no longer invalidates any other.
2. **Balance.** Shards were assigned by name, not by cost; shard 1 (the `NoSilentLoss*` family, 37 min alone) could not
   finish uncached, so its verdicts were never saved and every push reran it.

## Measured durations (uncached, GitHub runner)

Gap between consecutive ✓ lines of one shard. Sources: run 48261745570 (shards 2/3 and 3/3 whole, 1/3 up to its
cancellation), run 48211435246 (shard 1/3, whole, 26 runs uncached: `NoSilentLoss*`, 37.7 min). The 96 runs reached by
neither (families `RF*`, `NI2a*`, `BridgeOutbox*`, `OISingleInstance*`, `SP1*`/`SendPath*` first runs, `SyncIndicator*`,
`AdmissionHold*` first runs, all cached in both) were timed locally with the cache off and scaled by 1.69, the
local-to-runner ratio of seven runs measured on both (`OISingleInstanceHang` 154 s on the runner, 70 s here; the other
six agree within 15 %). Total: 589 runs, **137.5 min**. Runs of 30 s or more (53, 114.6 min):

| run | s | run | s | run | s |
|---|---|---|---|---|---|
| NoSilentLossSym | 1533 | HP1cSupersedeLive | 167 | AdmissionHoldEpochNoRestart | 69 |
| NoSilentLoss | 347 | OISingleInstanceHang | 154 | HP1cSupersedeBackwardAck | 68 |
| NoSilentLossRearm | 327 | HP1rLinkLost | 151 | InboundLifecycleByzantine | 66 |
| InboundLifecycleHonest | 305 | SandboxScopeFaults | 125 | ProjectChangeSpawnFaults | 66 |
| FileDocsHomonymThree | 295 | SP1GrownKeepalive | 121 | InboundLifecycleSmallWindow | 65 |
| InboundLifecycleByzantineSafety | 270 | BridgeOutboxRouterTimerLive | 113 | NI2aAll | 62 |
| AdmissionHoldWide | 226 | AdmissionHoldByz | 105 | SP1RelayKeepalive, DirectUpgradeStaleAppliedLive | 61 |
| LinkProbeHonest | 198 | PeerUpAckLate | 103 | DirectUpgradeH15Off | 58 |
| PU1dCloseScopeNegotiated | 173 | HP1cSupersedeThree | 102 | AdmissionHoldResidualTight, HP1cSupersedeAnyTiming, ProjectChangeFaults | 57 [CI3n] |
| PU1dCloseScopeAny | 101 | DirectUpgradeTwoCircuits | 100 | InboundLifecycleCredit, AdmissionHoldEpoch | 55, 54 |
| BridgeOutboxEmptyOnOverflow | 93 | DirectUpgradeHonest | 89 | 20 more between 30 and 52 | 22 min |
| OISingleInstance | 86 | RF1Flood | 76 | SyncIndicatorMesh | 74 |

The other 536 runs total 22.9 min. Before: 1/3 about 58 min (25.6 done at the cancellation, plus `NoSilentLossSym`,
`NoSilentLossRearm` and the rest), 2/3 21 min, 3/3 43 min.

## Decision

Six shards, assigned by family prefix in `shard_of()` (first match wins), cost taken from the table:

| shard | families | est. (min) | margin under 45 |
|---|---|---|---|
| 1/6 | `NoSilentLossSym`, `RepoGen`, `ConnCredit`, `WriteBudget`, `RFR` | 26.0 | 42 % |
| 2/6 | `NoSilentLoss*` (rest), `FileDocs`, `IV1` | 23.8 | 47 % |
| 3/6 | `InboundLifecycle`, `SP1`, `BridgeOutbox` | 23.1 | 49 % |
| 4/6 | `AdmissionHold`, `DirectUpgrade`, `HP1c[!S]*` | 21.5 | 52 % |
| 5/6 | `HP1cSupersede`, `PU1d`, `LinkProbe`, `PeerUpAck`, `HP1r` | 23.0 | 49 % |
| 6/6 | `OISingleInstance`, `NI2a`, `NI2b`, `RF1`, `ProjectChange`, `SandboxScope`, `SyncIndicator`, `SendPath`, `SyncOrder`, `AskReason`, `AskMutual` | 20.1 | 55 % |

Five shards do not keep 30 %: 137.5 / 5 = 27.5 min on average with `NoSilentLossSym` (25.5) indivisible. The floor of
the largest shard is `NoSilentLossSym` alone, so shard 1 is the bound; a new family goes to the cheapest shard.
`scripts/tla_shards_test.py` (every run in exactly one matrix shard, none empty) follows the matrix, so it covers the
six. The `formal` aggregate lists the six outputs. Left alone [CI3n]: splitting `NoSilentLossSym` (one model run), changing
`xmx` or `workers`, or any bound of a model.
