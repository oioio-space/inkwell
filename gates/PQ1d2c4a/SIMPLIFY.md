# Diff: main..PQ1d2c4a (worktree inkwell-PQ1d2c4)

Reviewer: Opus 5.5 (independent blind review, then integrator replay), 2026-12-07.

The block adds the pure `protocol/fingerprint` package: four English BIP-39 words from SHA-256, then Argon2id, then
44 bits (spec §8.9.6). It removes the per-host language setting. `Host.Answer` now takes the words that were shown,
so an answer applies only to the request whose words the person compared (spec §8.9.8). The implementation is by
Sonnet (`go-dev`); the review that counts is Opus. Codex worked on the draft and the gate before the freeze.

## Applied

- **Request IDs are process-unique.** IDs restarted at 1 for each `Host`, so after the runtime restarted, an answer
  to an earlier request could target the same device's new request. It was not exploitable, because the words were
  the same, but the `Answer` contract claimed otherwise. Root fix: one package-level `atomic.Int64` (`requestIDs`).
  The answer model now requires the answer to target the same pending request, and a new test proves it:
  `TestAnswerOfAnEarlierHostNeverReachesANewOne`. Replayed by the integrator: with `ID: 1` forced, that test fails
  at the ID check.
- **An unreachable host is coded.** A failed `node.Connect` in `enter`, and the "not nearby" path, both wrap
  `invite.ErrNoAnswer`, which `askCoded` maps to `CodeAskUnreachable` (rule L-9). `TestAskOutcomeCodes` covers both,
  including a real `Session.Ask`. The redeem path's error chain also gains `ErrNoAnswer`, which is accurate, and
  nothing maps it differently.
- **`askCoded` is a switch, not a map.** `request.fp` is renamed `words`, and the M9 anchor follows the rename.
- **The PQ1d2b2b A1 mutant anchor** was broken by this block. It is now `identity.FingerprintV2(key, bound)` →
  `(key, nil)`. Replayed: `TestAskFingerprintV2` kills it.
- **Comments and tests claim only what they prove.** The `Joiner.Words` comment is fixed. The French-interface claim
  is removed, because nothing at runtime takes a language. The duplicate golden test and the "cold" claim are gone
  from `identity`. The conformance word `count` is now the number of distinct words read through `Words`, so the
  check can fail. The M8 description matches its mutation.
- **M10 mutates EndStream → EndDecline.** The drafted mutant was equivalent: it compiled and changed nothing
  observable.

- **The conformance checker is proven to reject wrong fingerprint expectations.** Gremlins left three mutants alive
  in `conformance/fingerprint.go` (29:42, 29:57, 51:9). Each one let the checker return before it compared anything.
  `TestReferenceFingerprintRejectsWrongExpectations` tampers each expected field of every fingerprint vector and
  requires an error. The implementer applied all three by hand and the test failed on each. The integrator replayed
  51:9, and the test failed.

## Set aside

- **The frozen gate header still says "DRAFT".** A frozen gate changes only on the owner's word, and the header
  changes no verdict.
- **`internal/identity/wordlist/en.txt` is kept as a symlink** to `protocol/fingerprint/wordlist/en.txt`. No Go code
  reads it any more. The frozen gate's `vectors-ts` criterion and the generator's usage line still name that path,
  and the link keeps a single copy of the list.

## Verified

- All ten gate criteria exit 0 on the final tree (implementer report). Its two load-bearing claims were replayed by
  the integrator: the ID test kills an ID mutant, and the A1 test kills A1.
- `gates/` and `docs/protocol/spec.md` were left untouched by the implementer.
- Mutation protocol/conformance: 98.8 % (318 killed, 4 lived, 13 not covered), measured before the test above. That
  test kills three of the four. The fourth is `reference.go:574:11`, a file this block does not change → MUT2.
- Mutation protocol/fingerprint: 100 % (13 killed, 1 not covered).
- `mise run done -- PQ1d2c4a --skip-gate --base main`: exit 0.

## Residuals

- `TestAskAnswerModel` covers neither the two-minute timeout nor the Busy path → PQ1d2c5.
- The `OnPending` callback and the `invite:requests` event to the webview → PQ1d2c4b.
- Stale mutant anchors in earlier blocks are older than this block: PQ1d2b2b V1 and L1, and others listed by the
  review in `protocol/invite/pq1d2b1.mutants.toml` among the rest → MUT2.
