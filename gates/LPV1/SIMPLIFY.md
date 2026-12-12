# LPV1 — /simplify and checks

Diff: `internal/transport/p2p/linkproof.go` (`endProof` classifies by cause; `isVerdict`; `refuseLink`, the one place
a violation closes and is reported, once per connection, not once the node stops; `handleLinkProof` goes through it;
`linkState.reported`), `linkproof_test.go` (`TestEndProofReportsVerdict`).

- **Reuse:** the test reuses `modelWire` (scope_model_test.go), the fake connection the scope model already uses;
  `errors.Is` on the existing sentinels, no new error type.
- **Simplification:** the two report sites (`endProof`, `handleLinkProof`) share `refuseLink`, so the « stopping » and
  « once » rules live in one place. `errServerOpened` is not in `isVerdict`: only `handleLinkProof` raises it, and it
  calls `refuseLink` directly.
- **Efficiency:** one atomic compare-and-swap per refused connection; nothing on the success path.
- **Altitude:** the fix is where the decision is made (the classification), not in the test's wait (`closeWait` is
  unchanged).
- **Mutants (by hand, each run against the named test):** the old `IsClosed` rule fails the three verdict cases and
  `reported-once`; dropping the stopping check fails `io-error-node-stopped` and `verdict-node-stopped`; dropping the
  once flag fails `reported-once`; reporting every error fails `io-error-closed`.
- **Red run:** with the test and the old rule (the first mutant), `named` fails on the verdict-on-closed cases.
