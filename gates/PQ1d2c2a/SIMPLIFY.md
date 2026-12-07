# PQ1d2c2a — /simplify notes

Diff reviewed by the implementing worker (Claude Sonnet), then re-read by Opus on 2026-12-07 (rule « Sonnet ne fait
pas foi »): `protocol/trust/attestv2.go` (`NewAttestationV2`), `internal/trust/protocol.go` (three forwards),
`internal/app/persist.go`, `takeover.go`, `attest.go` (the three writers) and the fixtures of `internal/app/*_test.go`.

## Checked

- **One writer per thing.** Creation and take-over share the same two steps (assert `CompositeSigner`, `GenesisV3`);
  attestation chooses by `trust.Hybrid(w.list())` in one place (`Wiring.newAttestation`). `IssueWith`/`IssueBatch` are
  untouched: the list kind already shapes them (PQ1d2a). No second writer remained: `grep trust.Genesis\(` and
  `trust.NewAttestation\(` in non-test code find only the classical branch of `newAttestation` and the protocol itself.
- **Refusal writes nothing.** A signer that is not composite is refused with `ErrClassical` before `GenesisV3`, so the
  trust directory stays empty (`TestCreateRefusesClassicalSigner`); a take-over never re-applies history.
- **`NewAttestationV2` mirrors `NewAttestation`** (sort and dedup heads, validate, then sign), so the two stay one
  reading; the signer's sigalg is checked as `signV3` does.
- **Protocol module** imports nothing of inkwell; `internal/trust` only forwards.

## Applied

- Test fixtures that created a classical project through `startRuntime` or issued an Add without a key now use the
  hybrid creation and an `addOp` helper (the device's own ML-DSA key); the classical-path tests (inkwell1 text, relay
  join, lost Welcome, `TestClassicalProjectUnchanged`, the classical half of `TestExpectKeyFollowsOpenList`) start from
  an explicit classical store (`startClassicalRuntime`). `countingSigner` now counts composite signatures too, so the
  test still counts every signature the wiring makes.

- After the gate's first run (Opus, 2026-12-07): netsim failed at `freshInvitation` because three end-to-end
  assertions still expected a ticket v1 (`/^inkwell1:/` in `frontend/e2e/helpers.ts`, `collab.spec.ts`,
  `project-change.spec.ts`); a project the app creates is hybrid now and a hybrid host gives a ticket v2 (spec §8.3).
  Only the expected prefix changed (`/^inkwell2:/`), each with its reason; the poll and retry delays are unchanged, and
  the base guard's finding on that line is recorded in `gates/guard-overrides.json`. The app itself depends on no
  ticket prefix.

## Considered, not applied

- A `trust.Genesis`-for-device helper shared by creation and take-over (three lines each): not worth a new function
  while PQ1d2c3 deletes the classical path and keeps one call site each.
- Folding `newAttestation`'s classical branch away: it stays until PQ1d2c2b refuses classical lists (the table and
  `TestClassicalWiringStillAttestsV1` pin it, mutant W10).

## mutation

No `protocol/*` package is below the bar by this block's own code: `NewAttestationV2` is killed by its two tests; the
gate's `go-mutants` criterion holds W1–W10.
