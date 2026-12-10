# PQ1d2c6: reviews before the freeze

## Cross-family review, round 1 (2026-12-09)

Reviewer: NVIDIA Nemotron 3 Ultra (free model, OpenRouter through opencode, read-only on the step-1 worktree). Scope:
the spec and CHANGES diff (§8.2.3, §8.9.3 to §8.9.9), the plan, `AskMutual.tla`, its configurations and mutants, the
README section, the drafts (`vectors.md`, `tests-and-mutants.md`, `gate-timings.md`) and `gates/PQ1d2c6.toml`. Verdict:
« fix first », 11 findings (4 major, 7 minor). Full text: `review-nemotron-round1.md`. Triage by the integrator
(Opus). Each finding was then checked against the files and the code by the architect (Opus): every claim about the
model with TLC (pinned jar, `scripts/heavy.sh`), and every claim about the code by reading `internal/transport/p2p`.

| # | Finding | Verdict | Evidence and action |
|---|---|---|---|
| 1 | AV-1 requires « compare before writing » but not atomicity: a gap between `AskCheck` and the write, where the TLS connection could renegotiate or migrate | accepted (the spec now says why there is no gap) | Checked in the code. `CallLobby` (`internal/transport/p2p/lobby2.go`) takes one connection (`bestConn`), waits for its link proof (`awaitScoped`), and opens the stream on that connection. The proven key is a field of the connection's `linkState`, set once by `settle` (`close(done)` would panic on a second call). The identity is the libp2p TLS 1.3 certificate's key, fixed at the handshake. TLS 1.3 has no renegotiation ([RFC 8446 §4.1.2](https://www.rfc-editor.org/rfc/rfc8446#section-4.1.2)), and the libp2p handshake binds the peer id to the certificate ([libp2p TLS](https://github.com/libp2p/specs/blob/master/tls/tls.md)). QUIC migration changes the path, not the handshake. Neither part changes while the connection lives. Spec AV-1 now says so, and fixes the one thing the code must do: read the compared key once, on the stream's own connection, when the stream opens, and never look it up again by peer. `tests-and-mutants.md` pins `ProvenKey` that way (read in `CallLobby` right after `awaitScoped`), and T20 checks it is still that key after the connection closes. A connection closed between the comparison and the write makes the write fail (IV-5), which is fail-closed. Not major: the code it reads is the pre-change code |
| 2 | « an illegible entry connects nothing », but `Joiner.call` opens the stream and writes before any parsing, and `AskJoin.svelte` has no `verify` phase | rejected | The reviewer read the code as it is before this block. The ordering is exactly what the gate makes red: `go-named` T13 `TestAskIllegibleConnectsNothing` and T6 `TestAskComparesBeforeWrite`, `ts-named` J6v, `go-mutants` G1/G2 (red run: all absent) |
| 3 | `act` matches only `act`, not `action`: a person who types `act` meaning `action` gets a silent mismatch | rejected | BIP-39's English list is unique by its first four letters (checked on `internal/identity/wordlist/en.txt`: 2048 words, no four-letter prefix shared), and a token shorter than four letters can only be a whole word (103 three-letter words; 110 (short word, longer word) pairs where one is the other's prefix). A short token naming another word gives other indices, so AV-1 stops the request with nothing written: fail-closed, not silent. The person sees it twice: the verify step shows the entry's reading under the field before « Send » (« read as: act », T14 J6v, mutant U1), and a stop says the words are not those of the device reached (J7v). The vector `en-short-not-prefix` pins the rule |
| 4 | the model's `Check` compares and writes in one step: no TOCTOU state | accepted (model restated, mutant added) | A connection is a constant record in the model, which matches the code (finding 1). The model's header now says why. A new rule operator, `WriteConn(c) == {c}`, writes the Ask on the connection compared. Mutant **MA10** `AskMutualWriteOther` (`WriteConn <- WriteOther`) writes it on any live connection under the same identity, which is the only way the key written to can differ from the key compared. Caught by `KeptBindsCompared` (5 states: compared on `H`'s connection, written on `Q`'s, `Q`'s list kept under `KQ`) and by `AskOnlyToHost`. Go mutant G3 maps to it |
| 5 | `KeptBindsCompared` says « bound = the current connection's key », not the spec's « the key whose words were compared » | accepted (property restated) | New ghost `ckey`: the key compared on the current attempt (`"none"` when no comparison). `KeptBindsCompared == kept # NoKept => kept.bound = ckey`. The old form missed MA10: a scratch run with the old invariant under MA10 found no error (1,140 distinct states). The new form catches it. All earlier mutants are still caught by their properties (16 verdicts below) |
| 6 | `MaxTries` 3, `MaxLoss` 2 below the spec's `RetryAttempts` 4 | accepted | Every `AskMutual*` configuration now has `MaxTries = 4` (`protocol/limits.go` `LobbyRetryAttempts = 4`) and `MaxLoss = 3`. `AskMutual`: 1,021 states, 420 distinct, depth 17, liveness included, < 1 s. `AskMutualHonest`: 36 states, 27 distinct, depth 15. The `tla` criterion now pins `MaxTries = 4` and `MaxLoss = 3` in `AskMutual.cfg` |
| 7 | the `go-mutants` cap (480 s) was not rehearsed | accepted | Rehearsed on today's code with the criterion's own Python: the same packages, 20 `go test -json` runs, 12 comment-only mutants in the files the real ones will touch. 12.4 s wall (`gate-timings.md`). Cap lowered to 300 s; the sum is now 2140 s = 35.7 min ≤ 45 (9.3 min margin) |
| 8 | `regression` leaves out the full `internal/transport/p2p` suite under `-race` | rejected | Already filed as **RACE1** in `PROGRESS.md`: the suite did not finish in 9 min 50 s under `-race`, which no cap of this gate can hold, and it runs nowhere today. The gate runs the p2p tests that touch the change (`Lobby\|LinkProof\|Proven` under `-race`, plus T20 and `TestLobbyV2ProvenKeyToHandler` twice) |
| 9 | `vectors-go` checks that the independent runner does not import the reference, not that it derives the words itself | partly accepted | The criterion follows the earlier gates' convention. A cheap, stronger check was added: `lobby2_test.go` must call `argon2.IDKey(` and contain the spec's domain string `"inkwell/fingerprint/v2"`, so a runner that does no derivation of its own fails. The words of `fingerprint.json` are already produced by an independent generator (Node and OpenSSL, compared with `cmp`) |
| 10 | the « 30 GPU-years » is 5-10 times too high: an H100 reaches 1-2 × 10^5 Argon2id/s, so 3-6 GPU-years | rejected (the reviewer's figure); our own bound corrected | 1-2 × 10^5 evaluations/s would need 13-27 TB/s of DRAM traffic at the minimum 128 MiB per evaluation, 4-8 times the H100's 3.35 TB/s, and 64 MiB does not fit in its 50 MB L2. No measured hashcat figure exists for these parameters (the only « benchmark » found is a ChatGPT estimate its author retracted). Re-deriving our figure showed the first draft counted 3 × 64 MiB per evaluation, while the minimum is 2 × 64 MiB: each 1-KiB block is computed from the previous block (which can stay on chip) and one reference block ([RFC 9106 §3.2](https://www.rfc-editor.org/rfc/rfc9106.html)). That gives at most 2.5 × 10^4 evaluations/s, so at least 22 H100-years. With the best known trade-off on one-pass Argon2id (a factor of 2.1 on the time-area product, RFC 9106 §7.2) counted in full, the floor is about 10. The plan now gives the parameters and the arithmetic, and calls the figure an upper bound on the rate, set by memory bandwidth. The spec (§8.9.6, residual 3) and CHANGES now say « au moins une dizaine d'années-GPU H100 (borne du débit mémoire) », and the `spec` criterion pins the new sentence |
| 11 | residual (4), the path of the words, is acknowledged but not mitigated | no action | The reviewer's own conclusion: inherent to a code without a commitment round (set aside by the owner's W104), and documented correctly |

After the fixes:
- **Model.** All 16 `AskMutual*` runs pass under `scripts/heavy.sh`: 2 sound, 10 mutants, 4 witnesses, 10 s. The gate's
  `tla` criterion, run as written (18 verdicts, structure checks), exits 0 in 38 s.
- **Gate.** `spec` is green with the new pins. `vectors-go` and `fuzz-entry` are red for the right reasons. `gate.py`
  `deadline_problem` and `spec_tests_problem` both return `None`. The caps sum to 2140 s.
- **Override.** The `scripts/tla-check.sh` entry in `gates/guard-overrides.json` was renewed (id `9abc3e8e…`, 16 runs).
- **Pregate.** `mise run pregate` passes.

A second round goes to the same family on the new diff, because MA10 and the restated property change the model.

## Cross-family review, round 2 (2026-12-09): verdict « freeze »

Reviewer: the same model, on the diff after the round-1 fixes. It confirms every round-1 fix and every round-1
rejection. Three findings: two minor, one very minor. Full text: `review-nemotron-round2.md`. Triage by the integrator
(Opus); checks and fixes by the architect (Opus).

| # | Finding | Verdict | Evidence and action |
|---|---|---|---|
| R2-1 | `Receive` checks step 8 against `jc.key`, not the key the spec names (`ckey`) | accepted | `Receive` now checks `b # ckey`, the spec's wording. MA10's catching property changes: with step 8 on `ckey`, the forger's list is kept only if it binds `KH`. So `KeptBindsCompared` no longer sees MA10; `AskOnlyToHost` catches it (4 states: compared on `H`'s connection, Ask written on `Q`'s), and `KeptFromHost` would too. `KeptBindsCompared` still catches MA6 (`NoStep8`, 6 states). All 16 runs pass, and the state counts are unchanged (420 and 27 distinct). The README, spec §8.9.9, the plan and the `tla` criterion's pinned verdict now say `AskOnlyToHost` |
| R2-2 | Go mutant G3 is mapped to MA10, but T9 may only exercise « Hello on link A, Ask on link B » | accepted | MA10 can happen in Go at two layers. At the invite layer, the joiner compares `s.ProvenKey()` and writes on `s`, the same object; another key can only come from another link to the peer. T9 now states that A and B are two links to **one PeerID**, A being both the Hello's link and the peer's first live link, and that B gets zero request bytes. So G3 is MA3 plus MA10 at that layer. At the transport layer, `CallLobby` picks one connection and opens the stream on it, but `ProvenKey` could still be read from another connection to the same peer. That is a real, expressible bug, not excluded by construction. New mutant **G13**: `ProvenKey` reads the key of `ConnsToPeer(id)[0]`. T20 `TestLobbyCallProvenKey` is extended to kill it, using the `newRawPeer` fixture of `linkproof_test.go` (two raw hosts with one Ed25519 key, the second proving another ML-DSA key, the model's `Q`). The stream is steered to each connection in turn (an idle stream wins `bestConn`'s « more streams » rule), and `ProvenKey` must be that connection's key both times, so the mutant is killed whatever the swarm's order. The draft and the gate's want-map now have G1-G13. Rehearsed with a 13th comment-only mutant in `internal/transport/p2p/lobby2.go`: 37 s for 21 runs, cap unchanged at 300 s |
| R2-3 | the `rj-digit` vector expects `why` `not-ascii` for a digit, which is ASCII | accepted (rename, no rule change) | The spec text and the code did disagree on one point. « Saisie des mots » makes a word with a digit or a letter outside `a`–`z` illegible, but the code called both cases `not-ascii`, which is wrong for an ASCII digit. Renamed to `not-a-z`, and §8.9.8 now defines each `why` (`not-a-z`, `not-a-word`, `count`). The cases (`rj-accent`, `rj-digit`, `rj-fullwidth`, `rj-turkish-i`) and their order are unchanged. Updated `vectors.md`, the gate's `vectors-match-draft` expectations and the `spec` pins. No user-visible text uses it (the UI codes stay `ask-words-illegible`, `ask-words-differ`) |

After the round-2 fixes:
- **Model.** All 16 `AskMutual*` runs pass (10 s). The `tla` criterion, run as written, gives 18 verdicts and exits 0
  in 38 s.
- **Gate.** `spec` is green. `vectors-match-draft`, `vectors-go` and `fuzz-entry` are red for the right reasons. The
  caps sum to 2140 s = 35.7 min ≤ 45 (9.3 min margin). `deadline_problem` and `spec_tests_problem` both return `None`.
- **Override.** The `scripts/tla-check.sh` entry was renewed (id `2a31a282…`).
- **Pregate.** `mise run pregate` passes.

None of the three fixes is a design change. Each one aligns the model's wording with the spec, names a check more
precisely, or adds a mutant and its test. The verdict stands: ready to freeze.

## Errata to the frozen gate (owner's approval, 2026-12-10)

Found at step 2 (implementation), each replayed by the integrator before the change. The owner approved
the three corrections; no criterion, threshold or proof is weakened.

1. `vectors-match-draft`, case `ac-one-word`: the entry `expect maid patient cut` used `cut`, which is not
   a word of the list (`internal/identity/wordlist/en.txt` has `cute`, not `cut`), so a conforming
   `AskCheck` answers `entry-illegible` (§8.9.8), not the expected `words-differ`. Corrected to `cute`, in
   the gate and in `docs/plans/drafts/pq1d2c6/vectors.md`; the case still differs in its last word only.
2. `i18n-strings`: the pinned type line listed `{ word; name }`, but the generator
   (`frontend/src/build/mf2Types.ts`) sorts variables and `i18n1a.test.ts` requires its exact output, so
   both criteria could not pass together. Corrected to `{ name; word }`.
3. `e2e`: `--grep 'ASK-[124567] '` also matched `UX-ASK-6` (`frontend/e2e/ux/UX-ASK-6.spec.ts`), giving
   7 passes against the required exactly 6. Added `--grep-invert 'UX-ASK-'`; the six named tests and the
   « exactly 6 passed » check are unchanged.
