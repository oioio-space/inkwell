# NI2a — /simplify review

Diff reviewed: the whole uncommitted block (webview hold and want, Go want channel, bridge envelope 18, vectors, mutants).
Behaviour unchanged, no test weakened; the mutant anchors that moved were updated and re-proved killed (see the end).

## Reuse

Applied:
- `#sendHistoryRequest` decodes the heads with the existing `hexToBytes` of `frontend/packages/protocol/src/envelope.ts`
  (now exported) instead of a second regex decoder.
- `protocol/bridge` `EncodeWant` / `DecodeWant` use the package's `reader` (`u16`, `take`, `done`) and the `appendStr16`
  that `EncodeHeads` uses too; TypeScript `encodeWant` / `decodeWant` share `putStr16` / `readStr16` with
  `encodeHeads` / `decodeHeads`.
- One document bound: `bridge.MaxWantDoc` and `attestwant.MaxDoc` are both `protocol.MaxDocumentIDBytes` (no import
  between the two packages, no way to drift).
- One shared key helper: `pairKey` is the only place that builds `peer\0doc`; `Admission.waiting()` is gone (see
  Efficiency), so it does not rebuild the key inline.

Dismissed:
- Replacing `attestwant.Meter` by `directup.Bucket`: the Meter needs a continuous refill, pinned by conformance;
  `directup.Bucket` refills whole tokens.
- Extracting a history component: the history pages are §9.6's block, not this one.
- Removing the `Period` alias: out of the block's scope.

## Simplification

Applied:
- `Refusal.last` removed: never read.
- `#wants` stores `{peer, doc, due}` (keyed by `pairKey`): `#settle` and `#pump` no longer split strings.
- `coverage.filter` computes the changes and the not-accepted ones once (`changes`, `missing`): the "uncovered" test
  is `missing.some(not refused)` and `reject(missing)` takes the same list, instead of nested `some` calls that
  re-derived `accepted` / `covered`.
- `internal/app`: one `map[PeerID]*wantMeters{sent, served}` replaces two parallel maps and the `wantMeter` helper that
  took a constructor argument.

Dismissed:
- Letting the drain judge return the enforced message (to drop the `checked` map): a non-coverable message is enforced
  in `#deliver`, after the drain, so the judge cannot return it without moving the enforcement (and its drop count)
  into the drain; the change would grow the code.
- Removing the "revoked" force: it must refuse at once (review point 1); `Coverage.filter` alone would only make the
  change wait.
- Moving the `oldPeer` seam: it is an unexported test seam like `onEmit`, and mutant G6 anchors on it.
- Merging `#strays` into `#docs`: the `#strays` bound is per stranger document on purpose.
- Clock injection instead of `coverageWaitMs`: wider than the block.

## Efficiency

Applied:
- `Admission.waits(id, doc)` is O(1): a per-peer `Map<doc, count>` of waiting messages, kept in step by `#startWait`
  (hold, wait) and `#endWait` (drain), and cleared by `#empty`. `waiting()` (which built a deduplicated list through
  string keys) is replaced by `waitingFor(doc)`, so an attestation re-judges only the peers that wait for that
  document; `hasWaits(peer)` (O(1)) replaces the `waiting().some(...)` scan at a revocation. A revocation could not
  use "`#judge` is a no-op without waits": the judge also delivers held messages of an unknown scope, so the guard
  stays, now O(1).
- `Admission.expired()` iterates the deadlines without spreading them into an array.
- `#pump` re-arms its timer only when the next due time changed (`#timerAt`), and stops calling `takeWant` for a peer
  once it failed in that pump (the bucket cannot refill within one pump).

Dismissed:
- Re-filter cost: bounded by 30 s x the attestations received.
- Per-document coverage version cache: not worth its state for that bound.
- `forDoc` index in `attestStore`: the scan is bounded by 257 documents x members at 128 wants per 15 s.
- `wantSent` / `wantServed` growth: the single map is bounded by the member list and cleared at the project switch.

## Altitude

Applied: none needed; the want cadence stays in the webview (which owns the coverage) and Go only caps and carries it
(ADR 0011 and the bridge invariants hold).

Dismissed: none beyond the entries above.

## Checks after the changes

- Mutants moved with the code: Go G1-G3 (now anchored on `served: attestwant.NewServedMeter()`, the served-cap block,
  and `w.wantMeters(p).sent.Allow`), TypeScript NA1 (`return "uncovered";`), NA2 (`waitingFor` loop), NA3 (the
  `{ peer, doc, due }` literal), NA8 (`!docs.refused(x.hash)` replaced by `true`), NA11 (`next: Math.max(...) }`). Each
  still applies the same fault; all 8 Go and all 11 TypeScript mutants are killed by their named test.
- Not caused by this block: the vitest `TimeoutNegativeWarning` comes from automerge-repo's throttle
  (`helpers/throttle.js:101`, `lastCall + delay - Date.now()`), triggered by `DocHandle` change events, in
  `WailsNetworkAdapter.test.ts` "3 peers converge — seed 6" (about -19.9 s: a 20 s gap since the last throttled call);
  the small ones (-1 to -55) come from the seeds 14 and 15 of the same suite and from `enforcement`, `fileAdmission` and
  `syncIndicator` tests. None passes through the new code.

## Test timing (seed 6)

- Cause: in "un lecteur forge une modification … seed 6" the forger sent more than HOLD_PER_DOC (4) uncovered sync frames for one document within the coverage wait. Admission.hold overflowed (the designed bound), the peer was reset and cooled down, the forged changes were discarded whole, so `coverageStats.removed` stayed 0 while `admissionDrops` showed `{"hold queue overflow": 1}` on a and b. The code was right; `removed > 0` relied on timing.
- Evidence: 2 failures in 15 loaded runs, seed 6 only, with the overflow drop on both honest nodes.
- Change: the three seeded tests that wait for a refusal (forger, offline demoted writer, sealed member list) assert it through `refusedUncovered` (removed > 0 OR a "hold queue overflow" drop on a node that heard the forger); no wait lengthened, nothing weakened. Two deterministic fake-timer tests added in the adapter suite (one held forged frame cut at 30 s with the honest changes delivered; five uncovered frames overflow and nothing forged is delivered). `afterEach` now restores real timers so a failed fake-timer test cannot hang the next one. Result: 15/15 loaded runs of enforcement + coverage + coverage-bounds.

## After the review (type check)

- `frontend/src/net/attest-hold.test.ts`: the `deliver` helper's `payload` is typed `Uint8Array` (it was inferred as
  `Uint8Array<ArrayBuffer>` from its default, which svelte-check refused for encoder output). Reviewed: one annotation,
  no behaviour change, nothing else to simplify.
