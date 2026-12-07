# PQ1d2c2b — /simplify notes

Block « classical removed »: the protocol has one format of member op (3), attestation (2), lobby (`2.0.0`) and ticket
(`inkwell2:`). Written by the implementing worker; **to be re-read by Opus** (rule « Sonnet ne fait pas foi ») before the
`/simplify` marker is armed. This file records what was removed and why nothing it proved is lost; it does not arm the
marker.

## Checked

- **One decoder, one gate.** `trust.Decode`, `DecodeAttestation` and `ParseTextV2` each read the version byte first and
  refuse anything but 3, 2 and 2 as `ErrMalformed` (nothing read after it); there is no second constructor and no
  fallback. `grep` of non-test code for `Genesis(`, `trust.New(`, `NewAttestation(`, `inkwell1:` finds nothing
  (`scripts/classical_gone.py` rules T/I/P/A/C/V/M/S all clean).
- **Joiner and host.** `Joiner.call` offers `[]transport.LobbyVersion{transport.LobbyV2}`; a host that answers `na`
  ends the attempt (`ErrHostNeedsUpdate`, `ActionStop`). `Host.Invite` returns a `TicketV2` pinned to the host's ML-DSA
  key. The application's `newAttestation` is `trust.NewAttestationV2(w.signer, …)` only; `startClassicalRuntime`,
  `startWithGenesis` and the classical store builders are gone from the tests.
- **Wire.** The 262 144-byte lobby reply, the IV-8 one-Welcome-per-2-s rate (host side) and `p2p.HandleLobby`,
  `AskLobby`, `ProtocolLobby`, `MaxLobbyResponse`, `LobbyV1` no longer exist; the node serves `ProtocolLobbyV2` only.
- **Corpus.** `protocol/vectors/lobby.json` and `attest.json` are deleted; their refusal cases live in
  `hybrid.json#op-v1-refused`, `attest_v2.json` and `protocol/testdata/legacy/`; the generator
  (`protocol/cmd/vectors/legacy.go`) builds each refused classical byte string with encoders written from the old spec,
  not from the codecs, so the refusal is checked against independent bytes. `TestGenerateMatchesCommittedCorpus`
  keeps the committed files byte-equal to the generator.
- **Frontend.** `@inkwell/protocol/reference.ts` decodes the op v3 (bound key, composite signature, key length by kind)
  and folds with rule 4 (a lower level beats a concurrent grant). The old fold applied « last wins » and passed on the
  hash order of the old ops; it now implements the rule the Go fold implements (`fold.go: survivors`). Vectors read
  their project from `context.project_hex`, the `op-genesis` fixture is gone.

## Applied

- Dead after the removal (`mise run deadcode` reported them): `identity.Fingerprint` (the classical four words of an
  Ed25519 key; the Ask of the joiner uses `FingerprintV2`) with its salt and cache, and `invite.SizeMatters` (a hint
  for the classical reply size; the 2.0.0 Welcome is bounded by its stream budget). Both deleted.
- `identity.FingerprintV2` takes the documentation of `Fingerprint` (same words, cache, Argon2id cost).
- `startHybridRuntime` is the only runtime constructor that writes a genesis (`startWithGenesis`'s genesis callback had
  one caller left); tests that started a « classical » runtime to exercise join, retry or relay now start a hybrid one.
- `lossyLobby` (join retry after a lost Welcome) wraps `lobbyNode.CallLobby` and hangs up after the first successful
  exchange, as the old wrapper did for `AskLobby`; `windowNode` lost its `HandleLobby` and `AskLobby`.
- Review round 1 (Opus), all applied:
  - spec §4.11.1 states the per-kind op rules itself (role 1-3 for Add and SetRole, `person` zero except on an Add,
    Remove/Suspend/Resume with role 0, person 0 and an empty name, `author != subject` for Suspend/Resume, the meaning of
    `role`, `person`, `prev`) and the attestation fields `seq` and `doc`; §4.1 no longer points back to §4.11 for them
    (they matched `protocol/trust/op.go validate` and `reference.ts`).
  - one rule for a classical object (op v1/v2, attestation v1, `inkwell1:`, lobby 1.0.0): malformed, treated as any
    malformed bytes (§1.4.2, new row); §4.1, §4.3, §4.11.5, §4.12, §8.3 and §16 point to it. The code already dropped the
    peer on a v1 attestation (K10, `TestLegacyInjectionChangesNothingEndToEnd`); the spec now says so, and no message
    beyond the generic error is promised (`ErrOldTicket` is gone).
  - the 1.0.0 remnants of the lobby decision are deleted in this block [done] (root cause: they belong to the removed format):
    `Situation.SinceWelcome`, `Fits`, `FitsNow`, `WelcomeInterval`, `LobbyWelcomeInterval`, `MaxLobbyReply`,
    `ReasonTooLarge` (no producer left: the host sets nothing but the byte budget of IV-8; wire value 5 is reserved and
    refused at decoding, `TestReplyBounds`), `MaxReply` re-derived as a Hello/Refused bound (513 bytes), the dead
    `reader.u32`, the `lobby_decide` cases that drove them (9 of 33 removed, vectors regenerated), `limits.json` and §16,
    §8.2.1 IV-2/IV-3 (the size step is gone, steps renumbered), §20.7, and `Invitation.tla` (`room`, `grown`, `oversize`,
    `Grow`, `TooLarge`, S8; mutants MI5, MI19, MI21 and their three witnesses retired; `mise run tla` over `^IV1` green).
  - `reference.ts`: rule 4 now counts only an op that stood in the previous pass and is not a rule-2 exception cut, as
    in `fold.go`; ops are verified under the key bound in their own past (K-1) instead of the last key seen. Vectors
    generated by Go first, the TS runner failing on both, then fixed: `fold-dead-cut-does-not-compete`,
    `fold-readmitted-key-binds-by-past`; each fails again if its fix is reverted by hand.
  - `ParseTextV2` uses `cutPrefixFold` once, and K5's anchor follows it (K5 killed).
  - `TestNewerRequestSupersedes` reads the newer reply as a Welcome (`ReadWelcomeV2`) instead of its first byte; stale
    comments fixed (`expect.go`, `flow.go`, `protocol/invite/lobby.go`, `DecodeReply`, `listv3.go` §4.11.3).
- `p2p` lobby tests moved to the 2.0.0 stream through two helpers (`lobbyAnswer`, `askLobby`); the rule tests IV-4,
  IV-6, IV-7 and the open-window test keep their assertions.
- Review round 2 (Opus):
  - Unknown object version stated once, in §1.4.2: former versions (op 1 and 2, attestation 1) are malformed and the
    peer is dropped; a higher version is ignored without sanction. §4.1 and §4.3 now only name the former versions and
    point to §1.4.2. Root cause: the decoder gave `ErrMalformed` for both, so the link layer dropped a peer for a
    forward-compatible v4 object. `trust.ErrUnknownVersion` is joined to `ErrMalformed` for a higher version (the
    decoder assertion of `legacy_refusal_test.go` stays) and `trust.Sanctioned` tells the link layer (`wiring.go`,
    `attest.go`, which also stops dropping on an unassigned sigalg). Tests: `TestUnknownHigherVersionIsToldFromFormerOnes`,
    `TestPeerHigherVersionIsIgnoredWithoutSanction` (red with `Sanctioned` ignoring `ErrUnknownVersion`, green with it).
  - `TestHostV2MemberRedeemRefusedByBudgetKeepsTicket`: a member's Redeem refused by the byte budget leaves
    `Outstanding(tk)` true, then serves and spends the ticket after a refill. Manual mutation (frozen gate, so not in
    `pq1d2c2b.mutants.toml`): `h.consume(t.Secret)` moved above `Reserve` in `internal/invite/flow.go` decide() makes
    it fail (« a Redeem refused by the byte budget spent the ticket (MI21) »); restored, green.

## Tests removed, and why nothing they proved is lost

| Test | Proved | Why it is gone / where it lives now |
|---|---|---|
| `internal/trust.TestHybridFollowsTheGenesis` | a list is hybrid iff its genesis is | there is no non-hybrid list; a classical genesis is refused by `Decode` (`protocol/trust/legacy_refusal_test.go`, `internal/app TestOpenRefusesClassicalListOnDisk`) |
| `internal/app.TestCreateRefusesClassicalSigner`, `TestHybridWiringRefusesAClassicalSigner` | a signer that cannot sign composite creates and issues nothing (`ErrClassical`) | `trust.CompositeSigner` is the only signer type of `GenesisV3`, `IssueWith` and `NewAttestationV2`: the case does not compile, `ErrClassical` is deleted |
| `internal/app.TestClassicalWiringStillAttestsV1`, `TestClassicalProjectUnchanged` | interim PQ1d2c2a branches (v1 attestations, `1.0.0` served, `inkwell1:` texts) | the branches are the code removed; the kept side is `TestHybridWiringAttestsV2`, `TestAppServesLobbyV2Only`, `TestJoinByTicketText` |
| `internal/app.TestTakeOverOfAClassicalHistoryStartsAHybridProject` | a take-over archives the old ops and starts a one-op list | converted, not removed: `TestTakeOverOfAHistoryStartsANewProject` runs it on a hybrid history; the classical history is refused at open (`TestOpenRefusesClassicalListOnDisk`) |
| `internal/invite.TestWelcomeRate`, `TestMemberWelcomeBuilds`, `TestMemberWelcomeTooLarge` (and the `TooLarge` cases of `TestRefusalChangesNothing`) | 1.0.0: one Welcome per 2 s per peer; the reply fits 262 144 bytes | the 1.0.0 reply is gone; the 2.0.0 bounds are `TestHostV2MemberBudget` (IV-8 byte budget) and `TestWelcomeV2BoundsBeforeRead` (16 Mio, 1024 objects); `ReasonTooLarge` stays for a list past the 2.0.0 bound |
| `internal/invite.TestHostVersionFollowsList` | a node serves the version of its list (1.0.0 or 2.0.0) | one version: `TestAppServesLobbyV2Only` |
| `internal/transport/p2p.TestLobbyReadsReplyAfterHostStopsReceiving` | the 1.0.0 caller half-closes its write side after the request and still reads the reply when QUIC cancelled it | the 2.0.0 caller never half-closes; it writes one frame and reads until the host's EOF (`askLobby`, `TestLobbyV2StreamedResponse`) |
| `internal/transport/p2p` 1.0.0 negotiation cases of `TestLobbyVersionNegotiation`; the oversized-answer case of `TestLobbyGivesNoAnswer` | fallback to 1.0.0, `MaxLobbyResponse` | the 2.0.0 half of the test stays (unknown version refused before any stream, no handler → `ErrLobbyVersion` at once, served answers); the answer size is bounded by the Welcome budget, not by the lobby |
| `protocol/invite.TestLobbyRoundTrip`, `TestLobbyDecodeRejects`, `FuzzLobbyDecode` (request half), `TestReplyBounds` Welcome part | the 1.0.0 request/reply codecs | `RequestV2`, `WelcomeV2` and the Reply of Refused/Hello have their round trips, rejects and fuzz targets (`FuzzDecodeRequestV2`, `FuzzReadWelcomeV2`); the Ticket v1 tests were converted to `TicketV2` |
| `protocol/invite.TestSizeMatters` | the hint above | function deleted (dead) |
| `protocol/trust.TestIssueV3NeverMixes`, `TestListV3RefusesClassicalOps`, `TestAttestationV2RefusesV1`, `TestListV3FoldMatchesV1` | no mixing of v1 ops in a v3 list; fold equal to the v1 fold | `TestDecodeRefusesClassicalOps`, `TestDecodeRefusesClassicalAttestation`, `TestSyncMessageWithClassicalOpChangesNothing` (gate criteria, mutants K1, K2, K6); the fold has its reference model (`TestFoldMatchesReference`) and the fold vectors, now v3 |
| `identity.TestFingerprintGolden`, `SameIndicesAcrossLanguages`, `DiffersPerKey` | the classical words | converted to `TestFingerprintV2Golden` (pins the words of a fixed device), `TestFingerprintV2` (same indices in fr/en, one bit changes them, wrong sizes) |
| vectors `op-genesis`, `op-add-writer`, `op-trailing-byte`, `op-version-2-not-negotiated`, `op-bad-signature`, `attest-valid`, `attest-wrong-project`, `attest-heads-unsorted`, `ticket-text`, `lobby-request-*`, `lobby-reply-*` | classical codecs | hybrid counterparts in `hybrid.json` and `attest_v2.json`; refusals in `op-v1-refused`, `sync-ops-classical`, `list-classical-refused`, `attv2-v1-refused` |

## Equivalent survivors

- `protocol/trust/opv3.go:60`, `o.Version != opV3Version`, and the matching check in `validateV2`
  (`attestv2.go`): the decoders (`Decode`, `DecodeAttestation`) and the issuers always set the version, so no input
  reaches a value other than 3 (2) there; the check is a guard on a struct built by hand. Mutating it changes nothing
  observable.

## Considered, not applied

- Dropping the `versions` parameter of `CallLobby` and the `LobbyVersion` type (one version left): the transport
  interface (`transport.LobbyCaller`) is the seam tests fake; the type also carries `ErrLobbyVersion` for a refused
  offer. Not worth an interface change in a block that removes formats.
- Historic gates `IV1`, `IV1r` still name `vectors/lobby.json`; they are committed and frozen and run with the tree of
  their time.

## Mutation

`protocol/trust` and `protocol/invite` are touched. The gate's `go-mutants` criterion (K1–K11 of
`internal/app/pq1d2c2b.mutants.toml`, each killed by its named test) is the proof for the refusal paths; the survivors of
a gremlins run over the touched packages are to be listed here by the integrating session (`mutation protocol/trust`,
`mutation protocol/invite`) before the marker is armed.

## Guard overrides, mutants and leftovers

- `gates/guard-overrides.json`: three entries for code deleted with the 1.0.0 lobby path (the write-deadline line of
  `handleLobby`, `lobby_exchange_test.go`, `internal/trust/hybrid_test.go`); each says why nothing is lost.
- `TestCappedIssueKeepsSubjectOpsStanding` no longer relies on a flooder that K-1 refuses: it floods with the first
  flooder whose key is bound in the past of its grant (a case without one returns, nothing to measure).
- Removed as dead after the switch: `List.everAdmin` (`protocol/trust/list.go`).
- Netsim mutants MG3 and MG7 of block IV1 are `retired` in `scripts/netsim/mutants.toml` (their code is gone).
- Mutants K1 and K5 needed a stronger test and a multi-line anchor; K3's anchor follows the `both` rename.
- Left to the integrating session: gremlins mutation score of `protocol/*` (step 5), netsim and the full gate (step 6).

## Integrator review (Opus, 2026-12-07)

- Two rounds of Opus review of the whole diff (security of every decoder and of the downgrade path, lost proofs, spec
  against code, the TS reference fold); round 2 accepted, its two should-fix points applied (higher versions ignored
  without sanction through `trust.Sanctioned`, which keeps the HEAD rule of dropping on `ErrMalformed`; the member
  Redeem refused by the byte budget keeps its ticket).
- Replayed by the integrator: weakening the TS rule-4 competitor set back to liveness (`reference.ts`,
  `nextCompeting = new Set(next)`) fails `fold-dead-cut-does-not-compete`; file restored byte for byte.
- `internal/app/attest.go` now drops a peer only for a sanctioned error; an unassigned `sigalg` is ignored as spec
  §1.4.2 and §4.12 say (it was dropped at HEAD, against the spec).
- `reference.ts` reformatted by Biome (two long lines wrapped; `fe:check` refused them), no logic change.
- `scripts/scratch_guard_test.py`: `tracked()` skips index entries deleted in the working tree (root cause of a `test:py` error in `done`: `git ls-files` listed `lobby_exchange_test.go`, deleted but not staged, and the test read it). Any block that deletes a Go test hit it before its commit.

## mutation protocol/conformance

`done` step 5 measured 88.1 % (41 survivors, most of them a negated `if err != nil` or verdict check in a runner).
Now 99.68 % (312 killed, 1 lived, 3 timed out, 12 not covered; `gremlins unleash --workers 4 --timeout-coefficient 10
./conformance` under `GOFLAGS=-count=1`, as `done` runs it).

Root cause: a conformance runner that returns nil early, or never compares a field, lets every wrong implementation
pass; no test fed a runner a vector that is wrong in one place (block P3's method, `gates/P3/SIMPLIFY.md`). Four of the
holes were real, not equivalent, and are fixed in the runners:
- `directup.go` `matchJSON` marked the verdict as checked without comparing it: a directup vector with verdict
  `reject` passed. It now requires `accept`, like the other decision runners.
- `trust_op_v3+verify` never compared `lamport` or `size`; it now matches them (and `hash_hex`, `project_id_hex`)
  through `matchExpect`.
- `trust_list` never compared each op's `hash_hex`; it does for every op the decoder reads.
- `trust_fold` ignored `order_independent`; a value other than `true` is now refused (both orders are always run).
- `syncack.go` `syncOrder`: `&& (len(woken) > 0 || len(e.Wake) > 0)` was implied by `!slices.Equal`, so two of its
  mutants were unkillable; the dead term is removed. `reference.go` `run`: the `public_key` branch before
  `spec.hasInput && c.input == nil` was dead (`public_key` has no `hasInput`); removed with its mutant.

Tests (`protocol/conformance/runner_mutation_test.go`, table-driven per property over every enforced vector of the 33
runner decoders): `TestRunnersRefuseTheOppositeVerdict`, `TestRunnersRefuseWrongExpectations` (each expectation and
each event's `expect`, `leave`, `prefix`, `wake`, changed in one place), `TestRunnersRefuseUnknownNames` (kind, ticket,
waiting, end, request, result, role, lane, outcome, class, bucket, op, dir, class, origin, conn, err, address),
`TestRunnersRefuseMissingParts`, `TestInboundLifecycleDecodeEventBounds` (a decode event delivering no whole frame is
valid, a negative count or no truncated tail is not: `inbound.go:90`). Only vectors enforced at `CurrentStep` are
used (the step-6 bridge vectors do not pass yet); `note` members and fewer `keys` are no mistake and are not made;
`list-classical-refused`'s undecodable v1 op has no hash to compare, so its `hash_hex` is exempt. Each property
fails on the runner with its early return restored (the first runs of the tests listed the holes above before the
fixes).

Not killed, justified:
- `reference.go:574` `pass == 1` (`trust_fold`): equivalent. Both passes run and are held to the same members; the
  mutant only swaps which of the two orders runs first.
- Timed out, not counted (non-terminating by construction): `directup.go:144` boundary and negation (`in.PeriodMs <= 0`
  with a period of 0 makes the `for t` loop add 0 forever) and `directup.go:151` (`*` → `/` makes the period 0).
- Not covered (12): lines the corpus never reaches in other runners (`linkprobe.go`, `lobby2.go`, `syncack.go:40-42`,
  `admit.go:190`, `directup.go:99`), listed by gremlins, outside the 33 decoders of this step.
