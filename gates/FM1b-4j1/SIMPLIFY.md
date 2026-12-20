# FM1b-4j1 — /simplify

Reviewer: Claude Opus 5.5 (integrator). The block's code diff (about 3 000 diff lines without `repo.json` and the
generated `presence_h.go`) was read under four angles: reuse, simplification, efficiency and altitude. Before that,
Opus read the Sonnet-written code itself (protocol/repo, frontend/packages/protocol).

## Applied

- [done] **Altitude, one stable refusal for invalid UTF-8.** The Go decoder said « invalid UTF-8 ». The TS decoder
  used the text the frozen `bad-utf8` vector pins. Two translations bridged them: a `startsWith` in
  `parseRepoMessage` and a `stableReason` in the test reference. Now both decoders emit the vector's text, from one
  named value each: Go `errInvalidUTF8` (protocol/repo/cbor.go) and TS `INVALID_UTF8` (src/cbor.ts). Both
  translations are gone. Go tests that tolerated either text now compare with `errors.Is(err, errInvalidUTF8)`:
  `TestDecoderUTF8AtDepth`, `TestProfileRefusalBadUTF8`, `TestProfileRefusalTag`, and the reason check of the corpus
  test, which also drops its « invalid UTF-8 » escape. The differential keeps them equal.
- [done] **Altitude, `Context` has no JSON default.** `Context.UnmarshalJSON` read an absent `known` as true, so the
  production type had two defaults: the zero value, which holds, and the JSON one, which is known. The vector loaders
  now preset `Context{Known: true}` before decoding, for vectors only:
  - `conformance/reference.go`;
  - the fuzz seed loader in `repo_test.go`;
  - `cmd/repo-verdict`.

  The method and its test are removed.
- [done] **Simplification, the TS parser no longer masks faults.** `parseRepoMessage` turned any `Error`, a
  `TypeError` included, into a peer refusal. It now maps only `InvalidRepoMessage` and `InvalidCBOR` and rethrows the
  rest. A decoder fault is not a peer's verdict, and P1 (never throws on any input) still holds.
- [done] **Simplification, `RepoDecode` is derived.** It is `Exclude<RepoParse, { kind: "invalid" }>` instead of a
  parallel union.
- [done] **Reuse, one node-id test.** `repo.ts` re-declared `/^[0-9a-f]{32}$/`. `blobnode.ts` now exports `isNodeId`
  over its existing `NODE_ID`, and the presence check calls it.
- [done] **Efficiency and consistency, TS `inPresenceH`.** It stops at the first range above the code point, as Go's
  `inH` does; the ranges are sorted and disjoint. The `tedge` anchor line is kept.
- [done] **Efficiency, `presenceName`.** The byte count of a code point is computed from its value; there is no longer
  one `TextEncoder.encode` per character.

## Set aside

- [obsolete: the frozen mutant anchors `treason` and `greason` pin these lines, and the spelled-out reason per channel
  is what the PF-5 table reads] Merging the `anchor` and `head` branches into `"presence." + key`.
- [obsolete: the frozen anchors `tfive`, `tfilter` and `tclosed` pin the TS form] One `hasUnknownKey` helper in TS,
  mirroring Go.
- [obsolete: false positive. A missing `__presence` and a non-map `__presence` are two rows of the spec (« __presence »
  versus `presence.type`), and the vectors pin both] Folding the two into `presenceReason`.
- [obsolete: AH-1 vectors and the spec name the field `undecided`. A held message is a valid message the receiver
  keeps; the consumer that acts on it is FM1b-4j2's] A distinct `kind: "held"` result.
- [obsolete: required by the frozen gate (`structure`), until FM1b-4j3] Deriving `PENDING_TS` from the vectors'
  `enforce` field instead of a ledger.
- [obsolete: three decoders, three languages. The Go generator and the JS vector oracle are independent on purpose,
  and the every-code-point tests N2 and `TestPresenceNameSetAll` prove that they agree] Three loaders of
  `presence-h.json`.
- [obsolete: a second guard, at generation time only, that costs nothing at run time] `genpresence.go` re-checking
  range order.
- [obsolete: kept explicit. `msgTable` names the three AH-1 types next to their decoders, and the `ghpage`, `geph` and
  `gknown` anchors pin it] `holdable` derived from the table.
- [obsolete: a value inside `data` is bounded by the 1 024-byte `data` limit before this check, so the copy is bounded
  too] An early-reject length check before `utf8Length`.
- [obsolete: false positive. S1 checks that the module reads `step.json`, which is what the `tstep` mutant breaks]
  The S1 test compares `CURRENT_STEP` with `step.json`.
- [obsolete: the frozen vector `bad-utf8` pins the text, and the differential compares Go with TS on every line]
  `errInvalidUTF8` and `INVALID_UTF8` as two copies of one literal.
- [obsolete: two named values, already compared by the differential] One table of reason texts shared by both
  languages.
- [obsolete: kept. `decodeRepoMessage` is the throwing form that P1 compares with, and that
  `admission.fm1b4f4.test.ts` and FM1b-4j2's callers use] Removing `decodeRepoMessage`.
- [obsolete: kept. Moving every test file off a literal step is a repo-wide change beyond this block's diff, and C1
  plus `TestCurrentStepIsStepFile` tie both languages to `step.json`] Sharing the parser of `INKWELL_PROTOCOL_STEP`
  between Go and TS.

## Verified

- [done] `parseRepoMessage` is the one non-throwing core in TS. Go keeps `repo.Decode`, which the gate names, with the
  PF-5 reason as the error text.
- [done] `step.json` (protocol/vectors) is the single source of the conformance step in both languages: C1,
  `TestCurrentStepIsStepFile` and the `gstep` and `tstep` mutants.
- [done] H comes only from `protocol/testdata/presence-h.json`. Go's `presence_h.go` is generated from it by
  `go generate`, and TS imports it. No range is hand-listed.
- [done] Base vectors are unchanged (`vectors-match-draft`), with `bad-utf8` included.
- [done] The gate criteria were rerun on the final tree after these changes: `gates/FM1b-4j1.json` once the gate runs.
- [done] **Mutation (« fini », step 5)**, gremlins v0.6.0, 4 workers, timeout coefficient 10, `-count=1`, on the
  merged tree 8f751c76 plus the coverage test below. These are the protocol packages the block touched; the run was
  late, after the merge, and is recorded here:
  - `protocol/repo`: 98.36 % (120 killed, 2 lived);
  - `protocol/conformance`: 96.08 % (417 killed, 17 lived, the same as FM1b-4f4's measure);
  - `protocol/cmd/repo-verdict`: 100 % (4 killed).
- [done] **Coverage.** The push CI found `protocol/cmd/repo-verdict` at 82.6 %, below the 85 % floor. The new
  `TestRunReportsAWriteFailure` covers the write-failure path, which stops the program so the differential never
  reads a short output as complete. It is now at 87.0 %.
