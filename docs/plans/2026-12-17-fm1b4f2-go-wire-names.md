# FM1b-4f2 — Go and the wire's names: one sentinel, one reading of `excluded`, claim-order vectors

Tier: standard. Split from FM1b-4f (`docs/plans/2026-12-17-fm1b4-split.md`, triage). Behaviour unchanged; no byte on
the wire or the bridge changes. One text changes: the reason `internal/app` logs for a tree entry Go did not write
under her rule now carries `ErrOptedOut`'s message. Gate: `gates/FM1b-4f2.toml`.

## 1. Items

**E. One sentinel for « opted out here »** (`gates/FM1a/SIMPLIFY.md`, altitude 4). `ErrExcluded` (a tree entry Go
will not write: her rule covers the path) and `ErrOptedOut` (a claim Go refuses: her rule covers the path) state one
fact, the person's opt-out rule. `ErrExcluded` goes; `Project.apply` wraps `ErrOptedOut`, and `ApplyTree`'s
classification maps it to `RejectExcluded` as before. The wire's reason codes (`RejectExcluded`, `RefusedOptedOut`)
are unchanged. The other half of the finding, one `p.optedOut(rel)` predicate « including the ownership rule », is
closed: a claim refuses an owned path under a rule (FD-6: a new publication is refused) while a projection writes an
owned file under a rule (IG-5: an owned file keeps syncing), so the two call sites differ on purpose; both already call
the one predicate `p.excluded`.

**D. One reading of the reason `excluded`** (`gates/FM1a/SIMPLIFY.md`, altitude 2). The webview reads the reason two
ways at three sites of `workspace/files.svelte.ts` (`#refusedByName`, `#place`, `resync`): at the node's plain path it
means « her own file keeps this path here » (FD-6), elsewhere « the node has no name here ». The split moves to where
the fact is recorded, `#treeFacts`: an `excluded` refusal at the node's plain path is recorded as `ruledPlain`, a
webview-only reason. The comparison uses the plain path stored in the fact (`fact.plain`), the value today's
readers compare with, not a freshly computed one: a fact keeps its plain path until the next reconciliation drops
it. `#refusedByName` and `#place` then test one name each; `resync`, which lifts the rule, clears both `excluded` and
`ruledPlain`. Go's wire reason stays one code: what « plain » is belongs to the
webview's materialization, not to Go (ADR 0011).

**B. Claim-order vectors** (`gates/FM1b-1/SIMPLIFY.md`, altitude). The fake disk (`workspace/fakeDisk.ts`
`claimText`) mirrors by hand the order of Go's refusals in `claimLocked` (`internal/project/tree.go`): opted out, owned
(a free claim), another document's claim in flight, absent, changed since read, retired with the same bytes. One
vector file, `internal/project/testdata/claimorder.json`, lists setups and the refusal expected. A setup is seven
inputs, each side building it its own way: `rule` (a folder rule covers the path: an opt-out of an owned file is
refused, `ErrShared`), `record` (Go owns the path), `free` (a discovery's claim), `claimOther` (another document's
claim is pending), `file`, `sumMatches` (the file's text is the one read), `retiredSame` (Go retired the path, same
bytes). Paths are `.md` (a listed type: `listedValid` answers first otherwise, and the fake has no such check).
Impossible setups are refused by the gate: settling a claim deletes its record and pending claim, so a retired path
has neither; a pending claim has its record; an absent file has no text. The gate derives the expected refusal from
Go's order, so the file cannot contradict it; `TestClaimOrderVectors` (Go) and FM1b4f2-V1 (Vitest, beside FM1a-V1 for `optout.json`) both read it. The
precedent is `testdata/optout.json`, already read by Go and the fake (FM1a-V1).

**K. FM1b-4c's test reshapes** (`gates/FM1b-4c/SIMPLIFY.md`, simplification 4, reuse 3): closed, none done.
Merging `TestHolderWaitBounded` and `TestHolderWaitCapped` would remove names the frozen gate `gates/FM1b-4c3.toml`
counts; a `spinGuard` type would have one user; each of `relayed`'s five results has callers; `tapNode`
(`internal/app/ni2a_test.go`) counts frames sent and discards incoming ones, `countingBulk` counts frames received:
different jobs.

## 2. Proof (rule 16: cheapest layer)

- Go: the owners of the changed packages (`scripts/gate_pkgs.py --owners`) and the readers of the sentinel and of
  `RejectExcluded` outside them (`internal/bridge`, `internal/app`) pass, `TestClaimOrderVectors` among them; the
  vector file holds a case per refusal, an accepted claim, and a case per pair of adjacent refusals that can hold
  together.
- Vitest: FM1b4f2-V1 (one test per vector case) and every suite that imports `files.svelte.ts` or `fakeDisk.ts`.
- Go mutants `internal/project/fm1b4f2.mutants.toml`: `sentinel` (the classification tests another sentinel: killed by
  `TestApplyTreeAvoidsOptOut`), `order` (owned checked before opted out in `claimLocked`: killed by
  `TestClaimOrderVectors`). FM1a's eleven Go mutants (`internal/project/fm1a.mutants.toml`, killers named by
  `gates/FM1ar2.toml`) replayed: T1 and N1 sit on the changed branch of `apply`. TS mutants
  `frontend/src/workspace/fm1b4f2.mutants.toml`: `ruled` (`#refusedByName` no longer spares `ruledPlain`: killed by
  FM1a-T6; the same change replayed on the base, 23 s), `resynckeep` (`resync` keeps `ruledPlain`: killed by
  FM1a-T6i, replayed on the base, 18 s), `fakeorder` (the fake checks owned before opted out: killed by
  FM1b4f2-V1). No mutant guards `#place`'s half: the same change on the base hangs the FD-6 tests (150 s and 300 s,
  twice) instead of failing them, which no gate can count; a test that hangs rather than fails is a defect of the
  recovery suite, → FM1b-4f3.
- Not replayed, with the reason: `fm1b2a.mutants.toml` (no anchor on a changed line; `scripts/code_mutants.py
  --check` keeps every anchor found) and the fuzz targets (no decoder changes).
- The wire unchanged: `go test ./protocol/...` from `protocol/` is not needed (no protocol file changes); the bridge's
  reason tests (`internal/bridge`, `fm1a_wire_test.go`) are among the owners.
- Structure: no `ErrExcluded` left in Go; no `reason === "excluded" && path === r.plain` left in the webview; the
  vector file read by both tests.

## 3. Out of scope

`files.svelte.ts` recovery (FM1b-4f3); admission's url rule and `setRoot` (FM1b-4f4).

## 4. Sources

- One sentinel per fact, matched with `errors.Is` through wrapping: « Working with Errors in Go 1.13 »
  (go.dev/blog/go1.13-errors) and the Google Go style guide's best practices, « Error structure »
  (google.github.io/styleguide/go/best-practices#error-structure): callers branch on a sentinel, so two sentinels
  for one fact make each caller choose, as `ApplyTree`'s classification did.
- Shared vector files driving two implementations, the pattern of Project Wycheproof (github.com/C2SP/wycheproof) and
  of this repository's `protocol/vectors` and `testdata/optout.json`: a JSON case list each side replays, so a
  mirror cannot drift silently. Considered instead: generating the fake from Go (no shared runtime; the fake is
  TypeScript by design, ADR 0011) and dropping the fake's check order (the suites rely on it to stand for Go).
