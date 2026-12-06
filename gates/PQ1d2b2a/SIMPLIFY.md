# PQ1d2b2a — /simplify notes

Scope: the diff of the block against `a9ad069` (gate freeze): `protocol/trust` (`issuev3.go`, `list.go` `build` and the
`IssueWith` doc, `opv3.go` validation split), `internal/identity` (`MLDSAPublicKey`, `FingerprintV2`), `protocol/invite`
(`OpenSealed`, `SealedTicket`), their tests and `protocol/trust/pq1d2b2a.mutants.toml`.

## Findings, applied

- **Reuse.** Issuance goes through the existing `List.build`: one new step to shape the op for the list's kind
  (`shape`, before the validation that already stood there) and one to sign it (`signFor`); every refusal of
  `IssueWith` (`ErrNotAdmin`, `ErrOutranked`, `ErrLastAdmin`, `ErrTooManyOps`, `wouldStand`) and the final `apply`
  (K-1, K-2, R-0) stay the single place of each rule. No second issuer, no private copy of §4.11.3.
- **Validation split.** `validateV3Keys` became `validateV3Body` (everything but the signature length) plus the length:
  an issuer checks the unsigned op with the same code the reader uses, so a bad template (no key, wrong size, invalid
  subject) is refused before a 3373-byte ML-DSA signature is spent (the test counts signatures).
- **No key in `protocol/trust`.** The composite signer is an interface (`CompositeSigner`); `identity.Device` already had
  `Public`, `Sign` and `SignComposite` with the right signatures and only gained `MLDSAPublicKey`.
- **Fingerprint v2.** The v1 cache (LRU with per-key single flight) is reused as a second instance keyed by the 32-byte
  digest; `computeIndices` and its v2 twin share one `indices(in, salt)`. The domain constant appears once (the doc
  comment names the spec section instead of repeating the string; the boundary criterion counts it).
- **Sealed ticket.** The opening and padding check moved to `openSealedText`; `OpenSealed` parses by prefix (v2 →
  `ParseTextV2`, otherwise `ParseText`) and `OpenSealedTicket` keeps its v1-only contract for its current caller
  (`internal/invite`, unchanged in this slice; PQ1d2b2b switches it to `OpenSealed`).

## Considered, not applied

- Returning `TicketV2` with a zero pin for a v1 text: a zero pin is refused by §8.3, so it would overload a forbidden
  value; `SealedTicket.Pin` is nil for v1 instead.
- A pre-check of the issuer's composite key against its bound key before signing: `apply` already refuses it (K-1),
  and a second check would be a second place for the rule (mutant T6 proves the single one is load-bearing).
- `Seen`/`SeenListing` filled by the issuer for cuts, suspensions and exits (§4.11.1 « DOIT »): the classical issuer
  does not fill them either (no decision journal frontier exists in the app yet); a v3 op carries the template's, as a
  v1 op carries none. The rule belongs with the decision journal, not with this slice (→ PQ1d2c).

## mutation protocol/invite

Survivors of gremlins on `wormhole.go` (95.9 % efficacy, above the 95 % bar), both equivalent:

- `wormhole.go:546:7` CONDITIONALS_BOUNDARY (`n < 0` → `n <= 0`): `n == 0` means an empty text; the mutant takes the
  1024 zero bytes as the text, which `ParseText`/`ParseTextV2` refuse as malformed — the same verdict
  (`ErrMalformed`) as the padding check of the original.
- `wormhole.go:549:7` CONDITIONALS_BOUNDARY (`n < minTicketText` → `<=`): a text of exactly 10 bytes is refused by the
  mutant at the padding check and by the original at the ticket's decoding (no ticket encodes in 10 bytes) — the same
  `ErrMalformed`.

## mutation protocol/trust

gremlins on the files of the block (`issuev3.go`, `list.go`, `opv3.go`; the others unchanged since the freeze,
excluded): 96.8 % efficacy, above the 95 % bar; `issuev3.go` has no survivor. The four survivors are the ones
`gates/PQ1d2a/SIMPLIFY.md` (« mutation protocol/trust ») already justified as equivalent, lines shifted by this diff:

- `list.go:181:5` INCREMENT — PQ1d2a's `list.go:181:5` (`i--` after removing a pending op);
- `list.go:438:58` BOUNDARY — PQ1d2a's `list.go:436:58` (`r < v.rank[me]`, ranks are distinct);
- `list.go:507:16` BOUNDARY — PQ1d2a's `list.go:503:16` (`len(heads) <= MaxPrev`);
- `opv3.go:123:49` BOUNDARY — PQ1d2a's `opv3.go:115:49` (`n*32 > len(r.b)`, the read fails on the same input).

The two other survivors of `protocol/invite` are in code this block does not change, mutated because `wormhole.go` is
mutated whole (PQ1e's code, no note of them in `gates/PQ1e/`), both equivalent:

- `wormhole.go:139:59` ARITHMETIC_BASE (`i+1` → `i-1` in « word %d » of an error): only the error's text changes, never
  its verdict (`ErrMalformed`) nor what is accepted;
- `wormhole.go:378:43` BOUNDARY (`Cmp(fieldP) >= 0` → `> 0`): the one input that changes, a key whose X25519 half is p
  itself, is ≡ 0 mod p, so its exchange gives an all-zero secret, which the same function refuses next (§8.4.2, « un
  secret nul ») with the same `ErrMalformed`.

## Code review (DeepSeek, ACCEPT WITH CHANGES), verdicts

1. « The hybrid shape leaves `Seen`/`SeenListing` uncleared, so a signed op could be refused by the same list » —
   **not real.** A version 3 op carries both lists (§4.11.1: a cut, a suspension or an exit MUST fill them); only the
   classical branch clears them, because a version 1 op has none. `validateV3Body` checks them (bounds, strict order)
   before signing, and nothing in `apply` refuses a valid one. Proven by `TestIssueV3WithSeenListsApplies` (green
   before any change): suspensions, resumes, a SetRole and a Remove, with no list, one or both, all applied by the
   list and by a replica, the template's lists kept.
2. « Hybrid `shape` validates only version, sigalg and key; `GenesisV3` validates nothing before signing » — **half
   real.** `validateV3Body` begins with `Op.validate` (name and root bounds, UTF-8, kind, the fields of each kind): an
   Add with a 129-byte name or a kind 9 is refused before signing (`TestIssueV3ValidatesBeforeSigning`, green before).
   `GenesisV3` did sign a genesis with an over-long name or root, refused only at `Apply` (the same test, red before):
   it now runs the same `validateV3Body` before signing — one validation, reused.
3. « The error message of `shape` states the opposite of its condition » — **real, reworded** (« a hybrid list needs a
   composite signer, and this one signs Ed25519 only »), in `shape` and `signFor`; mutant T3's anchor follows it.
