# FM1b-4f4 — /simplify

Reviewer: Claude Opus 5.5 (integrator), four angles (reuse, simplification, efficiency, altitude) on the block's whole
diff (54 files changed plus 11 new, about 3 650 diff lines).

## Applied

- [done] Altitude, checked: one owner per language, `protocol.ParseDocumentURL` / `ParseNodeURL` (Go, `protocol/url.go`)
  and `parseDocumentUrl` / `parseNodeUrl` (TS, `frontend/packages/protocol/src/url.ts`). Both handshake decoders,
  admission, `documentOf`, the history, `observe.ts` and Go's `validRootURL` call them; `isValidAutomergeUrl` and
  `parseAutomergeUrl` are gone from `frontend/src` and `frontend/packages`.
- [done] Reuse: `ed1kit.ts` builds its root with `testkit.rootRef` instead of a third copy of « `rootOf`, else throw ».
- [done] Simplification: the conformance `documentURL` check dispatches its two modes with a `switch` instead of a map
  literal built on every call.
- [done] Simplification: `checked` (url.ts) says why it tests the Base58 alphabet itself before `bs58check.decodeUnsafe`:
  base-x's leniency (for example leading whitespace) has varied across versions, and DU-1 must not depend on it.

## Set aside

- [obsolete: refusals are memoized by rule FM1b4e-1] Efficiency: `documentOf` keeps a refused url's `undefined` answer,
  so a peer could fill the 16 384-entry map with refused strings of at most 160 characters. Keeping only accepted
  answers was tried: FM1b4e-1 (« an invalid one (its undefined answer kept) ») and FM1b4e-3 fail, by design of the
  earlier block. The eviction costs at most one re-decode of a bounded url (≤ 160 characters, linear), never a wrong
  answer; the edit was reverted.
- [obsolete: frozen anchors] Simplification: `projectUrlOf` (admission.ts) and `listable` (history.svelte.ts) are
  one-line helpers used once. They host the gate's code-mutant anchors and leave no second check path.
- [obsolete: frozen name and a test import] Simplification: `MAX_ID_URL_LENGTH` aliases `MAX_NODE_URL_LENGTH`;
  `scope.fm1b4e.test.ts` and the retired-mutant text of `fm1b4e.mutants.toml` name it. The early length test in
  `documentOf` stays, so a long url is never stored as a key.
- [obsolete: distinct invariants] Simplification: the two production « `rootOf`, else throw » sites
  (`workspace.svelte.ts`, a root automerge-repo just created; `#announcedRoot`, a projectUrl admission already
  parsed) keep their own messages, each naming the invariant that broke; one shared helper would save a line and lose
  that.
- [obsolete: changing `#announced` trips gate-guard] Simplification: `#announced` could return a `RootRef` itself;
  rewriting its line makes `gate-guard` read a rewritten timeout expression. `#announcedRoot` stays a thin wrapper.
- [obsolete: public protocol API] Simplification: the url.ts constants (`DOCUMENT_URL_PREFIX`,
  `DOCUMENT_ID_PAYLOAD_BYTES`, `MIN_/MAX_DOCUMENT_URL_LENGTH`) are exported without an app consumer. They mirror the Go
  module's exported constants (ADR 0034: the protocol package is reusable as is).
- [obsolete: the shape the plan specifies] Simplification: `DocumentUrl.url` and `RootRef.url` repeat the input string.
  The plan (§3.3) fixes `RootRef = { url, id, brand }`: `open` and `setRoot` need both without reparsing.
- [obsolete: bounded, measured below the noise] Efficiency: the head split in `parseNodeUrl` allocates (at most four
  heads within 160 characters); `joinRecord` re-validates a recorded root per call (one bs58check of 38 characters,
  microseconds; `PendingJoin` is not polled in a loop); the handshake url is parsed twice per handshake, not per
  message.
- [obsolete: deliberate oracle] Reuse: `url_test.go` keeps its own math/big base58 encoder, independent of
  `decodeBase58`, as the test oracle; the vector generator and the conformance helper live in other packages.
- [obsolete: cosmetic] `repo/message.go` parses `projectUrl` before testing it is a string; a non-string parses as
  `""` and is refused by the same condition.
- → COH1a Altitude, out of this block (plan §3.2 puts the check at `internal/app`'s entry points): `project.RootState`
  still reads a root with `CutPrefix("automerge:")` and `store.ValidPrefix`; `SetRootURL` / `ReplaceMissingRoot`
  accept any string, so each new writer must remember `validRootURL`; recorded roots are cleaned at four sites
  instead of once at load; the signed genesis `root_url` (`protocol/trust/op.go`) is bounded but not checked against
  DU-1 at decode (a protocol validity change, needs a spec decision). Filed on the COH1a row of PROGRESS.md.
- → COH1a Reuse: valid-URL test fixtures repeat literals (`automerge:2GhQLH2FZjA34fYBByxLAhnyw4s4` in three UI tests,
  `automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ` in four places) and `fileIndex.ts` rebuilds `automerge:${id}` by hand;
  one exported fixture and the owner's prefix, with the COH1a reader sweep.

## Verified

- Go: `go build ./...` and `go vet` (protocol), `go test ./protocol ./protocol/conformance` after the edits: green.
- Vitest `src/net`, `src/workspace`, `packages/protocol` after the edits: 895 passed, 2 skipped.
- Implementation run, criterion by criterion with the gate's commands: structure, vectors-regen (byte-identical),
  go-protocol, go-fuzz (FuzzDocumentURL 60 s), go-app, vitest, code-mutants (9 of 9 killed), go-mutants (7 killed),
  types, inventory: green; `mise run pregate` and `mise run fe:check` green.
- The FM1b4e-4 change follows DU-2 (plan §2: a node url over 160 characters is refused before any decoding), not a
  weakened test.
- Mutation (step 5, gremlins v0.6.0, `--workers 4 --timeout-coefficient 10`, `-count=1`, memcap): mutation protocol
  96.95 % (2127 killed, 67 lived, 6 timed out; the run covers the whole module), protocol/repo 99.03 %,
  protocol/conformance 96.08 %. No survivor in `url.go`, `limits.go` or `repo/message.go`. The one survivor in the
  block's code, `conformance/reference.go` `documentURL` (`matchExpect` error negated: a vector expecting another
  document_id passed), is killed by the new `TestReferenceDocumentURLChecksTheExpectedID` (checked by hand: the
  mutated line fails the test, the original passes); the conformance figure is the rerun with that test. Every
  other survivor (admit/ledger.go, blob/wire.go, bridge/*, conformance/attestwant.go, blobnode.go, fingerprint.go,
  lobby2.go, reference.go:607) is in code this block does not change.
