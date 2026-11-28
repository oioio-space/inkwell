# IV1 - red witnesses (draft gate, before the cross-family review)

Recorded on 2026-11-28, at step 1, before any IV1 code.

- **Tree.** Worktree `inkwell-iv1` at `main` `018ecbc`, plus step 1's files:
  - the spec, ADR 0046 and the plan;
  - the model `Invitation.tla`, its mutants and its configurations;
  - the vector generator `protocol/cmd/vectors/invite.go` and `protocol/vectors/invite.json`;
  - the IV1 runs in `scripts/tla-check.sh`;
  - this gate.
- **Runner.** A small runner reads `gates/IV1.toml` and runs each criterion's `command` once, with bash, from the
  worktree (`MISE_TRUSTED_CONFIG_PATHS` set to it, `INKWELL_FORMAL_NO_CACHE=1`).
- **Machine.** At rest. netsim ran alone, under `heavy.sh --exclusive`.
- **Logs.** Raw logs are in the session scratchpad (`crit/*.log`); TLC logs in `~/.cache/inkwell/tla/logs/IV1*.log`.

| Criterion | Cap | Exit | Duration | Reason read in the output | Right reason? |
|---|---|---|---|---|---|
| `docs` | 30 s | 1 | 0 s | « spec §16 lacks the IV1 « salon » row of plan §5 », the same for `protocol/testdata/limits.json`, « ADR 0046 is not accepted ». Every §8.2, README and CHANGES anchor is present | **yes**: the §16 row is pinned to `protocol/limits.go` constants by `TestLimitsMatchSpecification`, so it enters with them at step 2. The ADR is accepted after the review |
| `tla` | 390 s | 0 | 128 s | 32 ✓, no ✗, with no cached verdict. Redeem: 66,450 states, 23,802 distinct, depth 21. Ask: 40,394, 11,096, depth 22. RedeemWide: 1,333,139, 359,533, depth 28, 66 s. AskWide: 418,186, 91,745, depth 28, 23 s. MI1-MI18 each caught by its named property, and the nine witnesses reached. The structure check holds | green as expected: the model is step 1's |
| `vectors` | 180 s | 1 | 0.5 s | « 41 cases not enforced at step-3 ». The digest matches, `lobby.json` is unchanged, `TestCorpus` and `TestGenerateMatchesCommittedCorpus` pass, because the proposed cases are informational until enforced | **yes**: step 2 writes the reference and the decoders `lobby_decide` and `lobby_retry`, and sets `enforce` |
| `decide` | 330 s | 1 | 33 s | « FuzzDecide did not run », and `TestDecideVectors`, `TestRetryVectors`, `TestDecideInvariants` missing. `FuzzLobbyDecode` ran 30 s clean (1.7 M executions). The purity check passes on today's package | **yes**: step 2 |
| `invite` | 240 s | 1 | 2 s | the 11 named tests are missing | **yes**: step 2. The defect itself is reproduced below |
| `stack` | 420 s | 1 | 9 s | the 4 named tests are missing | **yes**: step 2 |
| `mutants` | 660 s | 1 | 0 s | « IV1 mutant entries differ from the frozen table: MG1-MG6 » | **yes**: their anchors are step 2's code |
| `mutation` | 300 s | 1 | 0 s | « protocol/invite/decide.go is missing ». Today's package measured on its own (same gremlins call): efficacy **72.97 %** (54 killed, 20 lived, 11 not covered, no time-out, 4 s) | **yes**. Step 2 must also kill or justify the 20 survivors of today's `lobby.go` and `ticket.go`, since the criterion measures the whole package |
| `regression` | 600 s | 0 | 91 s | `internal/invite` 0.6 s, `internal/app` 33.8 s, `internal/transport` 3.0 s, `internal/transport/p2p` 76.2 s; every package of the protocol module passes (`TestLimitsMatchSpecification` included) | green as expected: the guard. The step 1 files break nothing |
| `lint` | 420 s | 0 | 12 s | `mise run lint` (golangci-lint, cache warm) and `mise run lint:sh` (`scripts/tla-check.sh` included) clean | green as expected |
| `test-py` | 180 s | 0 | 2 s | 17 tests. `tla_shards_test` assigns each run, the 32 IV1 ones included (shard 2/3), exactly once; `formal_cache_test` passes | green as expected |
| `netsim` | 2640 s | 0 | 1702 s | `e2e:build` 5 s (warm), then 12 runs strict, every one PASS with C1-C5 and CJ: editor 126-128 s, reader 143-144 s, seeds 20772 20773 20774, r1 and r2 each; seed 20774 r1 is NS8's seed itself | green as expected: regression evidence only (NS8 never reproduced locally: 51 earlier replays, 12 here). The proof of the fix is `invite` and `stack` |
| `simplify-report` | — | 2 | 0 s | `gates/IV1/SIMPLIFY.md` absent | **yes**: step 3 |

Caps (G-1): 6,390 s ≤ `max_minutes` 107 (6,420 s), checked with `gate.deadline_problem` (None). Rule G-2 holds:
`regression` runs the protocol module's `./...`.

## The whole formal suite (`timeout 900 mise run formal`)

- **Verdict.** 340 TLA+ runs (the 32 IV1 ones included), all ✓, no ✗. The Alloy leg is all `ok`.
- **It took three runs.** This worktree started with no stored TLA verdicts, and the cold sequential suite takes about
  35 min.
  - Runs 1 and 2 reached their 900 s cap, with 138 and then 244 ✓. Their only ✗ was the run in flight at the cut, exit
    143 (SIGTERM), not a verdict.
  - Run 3, reusing the stored verdicts, passed with exit 0 in 699 s.
- **CI.** It shards the suite in three. The IV1 runs join shard 2/3, which grows from 86 to 118 runs (about 2 min
  more).

## Three checks were wrong or too weak, then corrected

- **`decide`, the purity check.** It used `go list -deps` for every forbidden package. `fmt` reaches `os`,
  `syscall` and `io/fs`, so today's package already failed (« protocol/invite imports ['syscall', 'io/fs', 'os'] »),
  and so would a correct implementation. The fix checks I/O packages among the direct imports only, libp2p and
  inkwell among all dependencies, and that no file reads the clock (`time.Now(`, `time.Since(`, `time.After(`,
  `time.Sleep(`): time is injected. Re-measured: red only for the missing tests.
- **`decide`, the fuzzers.** `go test -fuzz '^FuzzDecide$'` printed `PASS` in 0.003 s with no such fuzzer, so a
  missing fuzzer passed. The fix requires `fuzz: elapsed:` in each fuzzer's log. Re-measured: « FuzzDecide did not
  run ».

- **`netsim`, the join clause.** The criterion first checked C1-C5 only, though its comment promised that each
  run's invitations complete. The result files carry CJ: each joiner logs its join restart exactly once (rule J-7),
  and NS8's failure is a join that never happens. CJ is now required. The check was re-evaluated on the same 12 result
  files: exit 0.

## Rule changes found while measuring (spec, before the freeze)

- **Per-attempt deadline (IV-5, IV-7).** One deadline counted from the first send could end a retried Ask that the
  host had just accepted and was still signing: a ghost member. That breaks the model's assumption that the
  deadline never cuts a request the host holds. Now each attempt waits for its own deadline (30 s or 150 s from its
  send). That covers the host's read (10 s), `T_ask` and `D_dec`: 140 s < 150 s and 20 s < 30 s. A retry starts only
  within the start budget, counted from the first send. The `lobby_retry` cases are unchanged; only their wording
  says « budget de départ ». The digest the gate pins is the same.
- **Supersede is for Redeem.** A second Ask from a peer whose Ask waits still gets Busy, as the model has it.

## The defects, reproduced on today's code

- **D1, the lost Welcome (NS8).** The out-of-tree witness (`~/.cache/inkwell/ns8-evidence/lost-welcome-test.txt`,
  `TestDiagnosticRetrySameDeviceAfterLostWelcome`) was added through `go test -overlay` as a new file of
  `internal/invite`; no file of the tree was edited. Run with `-race -count=10`, it is **FAIL 10/10**: « same
  authenticated guest cannot recover its Welcome after the host committed: invite: the invitation is not valid »
  (`lostwelcome_witness_test.go:48`). Step 2's `TestRedeemAfterLostWelcome` is this witness, and must pass.
- **D2, the join window.** It is deterministic from the code (plan §3). `openForJoin` sets a fixed 2 min before
  `Connect` (`internal/app/invites.go:202-206`, `:383-384`). The host's `AskTimeout` starts at its read
  (`internal/invite/flow.go:388`). The window's timer sweeps the host, still a stranger, at t0 + 120 s
  (`internal/transport/p2p/node.go:799-800`, `:818-821`), before the host's Declined at t0 + connect + 120 s. The
  model reproduces it as mutant MI9 (`HeardNotClosed`, 6 steps). Step 2's `TestJoinWindowLastsTheRequest` and Go
  mutant MG6 pin it in code.
- **D3, D4 (review findings 1, 2).** Model mutants MI5 and MI6 (`RefusalChangesNothing`), and MI7 and MI8
  (`NoLateAccept`), are today's code's orderings.

## After the cross-family review (round 1, `gates/IV1/REVIEW.md`), the changed criteria rerun once

Same tree, same runner, `INKWELL_FORMAL_NO_CACHE=1`. The review changed: the model (review C1: the list's size,
`WelcomeFits`, MI19, a witness; the room 0 to 2), the 45 vectors, and the gate (`docs`, `tla`, `vectors`, `invite`,
`mutants`). The two Wide configurations were dropped (README « Invitation »: 7.7 min for no rule).

| Criterion | Exit | Duration | Reason read in the output | Right reason? |
|---|---|---|---|---|
| `docs` | 1 | 0 s | §16 row and `limits.json` row missing, ADR 0046 not accepted. The first rerun also reported the new README anchor, whose gate text lacked « ; review C1 ». The anchor was fixed and `docs` rerun | **yes** (after the anchor fix) |
| `tla` | 0 | 79 s | 32 ✓, no ✗: 2 sound runs (Redeem 281,330 states, 86,848 distinct, depth 22, 19 s; Ask 151,531, 37,134, depth 23, 10 s), MI1-MI19 each by its named property, 10 witnesses | green as expected |
| `vectors` | 1 | 1 s | « 45 cases not enforced at step-3 » | **yes**: step 2 |
| `invite` | 1 | 1 s | the 12 named tests missing, `TestMemberWelcomeTooLarge` among them | **yes**: step 2 |
| `mutants` | 1 | 0 s | entries MG1-MG7 missing | **yes**: step 2 |
| `regression` | 0 | 86 s | every package passes, `protocol/cmd/vectors` (the regenerated corpus) and `TestLimitsMatchSpecification` included | green as expected |
| `lint` | 0 | 7 s | clean | green |
| `test-py` | 0 | 2 s | `tla_shards_test` assigns every run exactly once (shard 2/3: 118) | green |

`netsim`, `decide`, `stack` and `mutation` are unchanged and not rerun. Caps: 6,420 s ≤ 6,420 s (G-1). The whole
`timeout 900 mise run formal` passed: exit 0 in 98 s, 340 ✓, no ✗. The other models' verdicts were reused, and the 32
IV1 runs were recomputed.
