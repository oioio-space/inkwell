# /simplify, PQ1d2c4c

Diff reviewed: the uncommitted worktree `inkwell-PQ1d2c4c` against `HEAD` (Hello `name`, reason 6 NoAnswer, decline
memory, nearby rows, vectors). Frozen: `gates/PQ1d2c4c.toml`, the test names and pinned assertions, the mutant anchors of
`internal/invite/pq1d2c4c.mutants.toml` (G1-G18), the `withMutant` anchors U1-U3, the vector bytes.

## Applied [done]

1. **One window test in the host.** `Host.hello` and `Host.Visible` each read `cfg.Now().Before(h.visible)` under the
   lock; both now call `Host.visibleName() (bool, string)`, the only place that tests the window and reads the name
   taken at its opening. The `p.Situation{Stage: p.StageHello, Visible: visible}` line (anchor G18) is unchanged.
2. **`judged` kept, with its reason** (comment on the field): `judgement.at` cannot order two judgements made at the same
   instant under a controlled clock (the fake clock of the tests, `synctest`), so the oldest-first eviction needs the
   counter.
5. **Comment at `SetVisible`:** the host cleans so the wire never carries an uncleaned name; the joiner cleans again
   because the wire is untrusted (§8.9.1).
6. **`internal/app/invites.go` `ask`:** one-line comment pointing at `invite.Hello.Shown` as the canonical « name, else
   machine » rule (the joiner's own name falls back to the machine the same way). Not a shared helper: the two sides take
   different types.
7. **`AskJoin.svelte`:** the asked person is a `$derived` (`askedName`) read where the function was called; one
   `nearby.find`.
10. **`protocol/cmd/vectors/lobby2.go`:** the eleven `rp-refused-*` cases are one table (`id`, text, wire, reason or -1)
    in the same order; the generated `lobby2.json` is byte for byte the same (`TestGenerateMatchesCommittedCorpus`, the
    24 cases of `vectors-match-draft`).
12. **`protocol/invite/lobby.go`:** the reasons are one `const` block; `reasonReserved` (5) and `ReasonNoAnswer` (6)
    follow `iota`. Values unchanged (G9, G10 anchors unchanged).

## Set aside

- **3 (`maxDeclined` scan is O(64))**: negligible at 64 and only on a full memory, off the hot path; a heap or list
  would add code for no measured gain (HOT_PATHS does not include it).
- **4 (`p.CleanName` directly inside `internal/invite`)**: `identity.CleanName` stays, since `internal/app` calls it (and
  `identity` for the machine name). Inside `invite` the call is `identity.CleanName` at five sites, and the mutant G13
  anchors on `h.name = identity.CleanName(name)`: changing that line breaks a frozen anchor, and changing the four others
  only would leave two spellings of one call. Revisit with the next change of the mutant catalogue.
- **8 (`Hello.Shown` has one consumer)**: it is the single, documented place of the rule and the one that G14 mutates.
- **9 (the vector generator re-states the cleaning rule)**: independence of the generator from the reference codec is the
  point of `vectors-go`; the vector bytes are pinned.
- **11 (the independent runner duplicates the cleaning rule)**: same reason; the runner is mutation-tested.

## Verified

`vectors-match-draft`, `vectors-go`, `go-named` (race, count 2), `go-mutants` (G1-G18), `ts-named`, `ts-mutants`,
`i18n-strings`, `e2e` (ASK-2, ASK-4, ASK-5): see the closing report of the block for the numbers.
