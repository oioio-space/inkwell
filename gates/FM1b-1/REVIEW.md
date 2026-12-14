# FM1b-1 — cross-family review of the gate before the freeze

Complete tier. Codex is out of quota until 2027-01-06 and Antigravity until about 2026-12-20; OpenRouter is not
recharged (owner's choice); Gemini 3.6 Flash returned HTTP 503 all day on 2026-12-14. The cross-family reviewer is
DeepSeek v4.1 Flash (free, opencode, agentic in the worktree, read-only), alongside a blind Opus review. The gate
author (architect, Opus) checked each finding against the code and fixed what was real.

## Round 1

**DeepSeek, REJECT** (raw output archived with the block's logs).

| # | Finding | Triage |
|---|---|---|
| 1 | Major: `go-suite` red on main for the wrong reason (empty owner selection) | Real. The selection is now changed packages + reverse importers + source-loading tests, with the five expected packages required; the header says it is red on main by design (no Go diff yet). |
| 2 | Major: the frozen `spec` sentence derives the claim identity from `content`, false after a replacement or a move (BN-2 keeps the node id) | Real, a design fix: the claim stores `<node id>\|<content>` (≤ 121 bytes) in `claimedDoc`; resume looks the node id up in G and settles whatever its current `content`. BN-3 and the decision entry corrected. |
| 3 | Minor: bare-substring check on `main_test.go` | Fixed: brittle checks replaced. |
| 4 | Minor: `vectors` cannot prove the generator derives independently | Fixed in round 1 by a sandbox; the sandbox itself was void (round 2, A). |
| 5 | Minor: no mutant for the changed-file and « another identity pending » refusals | Fixed: Go mutants C6–C9, A5. |
| 6 | Minor: `--owners` omits the reverse closure | Fixed with 1. |
| 7 | Minor: comment and command list different test counts | Fixed. |
| 8 | Minor: `blob:` URL key skip, ED-13 text-only count, `Referenced` re-derived after restart untested | Fixed: mutants `urlkey`, `ed13`, `refload`. |
| 9 | Minor: concurrent discovery and FD-1 condition 9 for blobs | Fixed: FM1b1-T9, mutants `history`, `gone`; the moved-then-removed leftover is filed under FM1c (plan risk g). |
| 10 | Minor: 40 s cap margin | Caps re-measured: 2480 s of 2700 s. |

**Opus, blind:** ten findings, overlapping the above (identity under replacement, claim ordering, wire
vectors in `storestream_fm1a.json`, FD-3 amendment, stale mutant anchors, `INKWELL_PROTOCOL_STEP` pin, caps).
Stale anchors found on main (ed1 M4, G1, G4) are filed under FM1b-4; the new `old-anchors` criterion covers only
anchors found exactly once at 8ec23e0.

## Round 2

**Opus, ACCEPT.** All ten findings confirmed fixed with evidence. Minors to watch at implementation: the
code-mutants estimate sits at half its cap; `FilesOptions.Project` wiring is proven only by
`TestPutBlobIdentity` and Go mutant A5.

**DeepSeek, REJECT.** Round-1 majors 1–4 confirmed fixed. Two new findings:

| # | Finding | Triage |
|---|---|---|
| A | Major: the `vectors` sandbox is void — `.task/fm1b1/gen/frontend` was a symlink to the real `frontend`, so the physical cwd was the repo and the real generator ran next to the committed `blobnode.json` | Real (DeepSeek reproduced `getcwd` resolving the link). The copy now has real directories, only the two `node_modules` are linked; the copied generator runs by absolute path; a self-check refuses any sandbox folder resolving into the repo's `protocol/` or `frontend/`; a canary that tries to read `blobnode.json` from its folder, `frontend/` and the cwd must fail. Proved on `filegenesis.mjs` (reproduced byte for byte), the round-1 layout is caught by the self-check, a linked vectors folder by the canary. Residual: a generator climbing out through a `node_modules` link is stopped only by the source scan. |
| B | Major: resuming an unmarked pending claim whose file is gone is unproven on the real path (PutBlob → absent file → settle retired) | Real. FM1b1-T4 gains a ninth case (pending, node absent from G, file gone → retired, nothing deleted, no node written); TS mutant `absentfile` killed by it (22 TS mutants); plan §7 names the path. |

Both are local fixes to the gate, with no design change, so they are applied without a third round (method v2,
rule 3: a third round is only for a major that calls for a design decision). Rerun on main after the fixes:
`vectors` red (« blobnode.mjs absent », replayed by the integrator), `vitest` red (19 faults, T4 0 of 9),
`code-mutants` red (catalogue and test files absent).

# FM1b-1 — cross-family review of the code, after the smoke

Same reviewers: DeepSeek v4.1 Flash (free, opencode, read-only in the worktree) and a blind Opus review, both given
the non-test diffs and asked for correctness and security bugs with a concrete failure scenario each. Raw outputs in
`~/inkwell-archive/2026-12-14/FM1b-1/`.

## Round 1 — Opus REJECT, DeepSeek REJECT

| # | Finding | Fix (each with a test seen failing without it) |
|---|---|---|
| O1 | Major: G with no blob node never tells Go « nothing referenced », so the GC never runs and refused bytes fill the quota | `#referenced` starts undefined: the first reconciliation of a start always sends (FM1b1-T12b). |
| O2 | Major: a quota refusal on resume retires a never-published file for good | Go accepts a file whose hash is already stored (`TestPutBlobResumeNotChargedAgain`); the webview leaves the claim pending on `quota` (FM1b1-T4j). |
| O3, D2 | Minor: `ClaimBlob` trusts `PutBlob`'s read on a racy stat, or where ctime is unknown (Windows) | Shortcut only with a known ctime and a modification time older than the racy margin, else hash under the lock (`TestReadStatTrusted*`, `TestClaimBlobHashesARacyRead`). |
| O4 | Minor: the per-change bound counts nodes, not operations; deep paths can pass the G1 guard (65 536) and peers refuse G | `writeNodes` plans by counted operations, folders included, under 16 384, still ≤ 1024 blob nodes (FM1b1-T6b); BN-6 amended. |
| D1 | Major: a tree over `MaxNodes` (10 000) is refused whole, so a peer or a big project stops every projection | The tree sends texts first, then blobs in path order up to the bound, the rest reported « nodes » as ED-13 does; discovery stops at the bound (FM1b1-T13a, T13b). |
| D3 | Minor: the TS claim-identity grammar was laxer than BN-4 | `splitBlobClaimIdentity` parses the content with BN-4's grammar (FM1b1-V1b). |
| D4 | Minor: are packages or trashed blobs under-reported to the GC? | Checked, no: only `PutBlob` and the fetch of tree entries write the blob store. |

## Round 2 — DeepSeek ACCEPT, Opus REJECT

DeepSeek confirmed every round-1 fix. Opus confirmed O1, O2, O4, D1 and D3, and found three defects the fixes
introduced, all local (no design change), so they are fixed without a third round (method v2, rule 3):

| # | Finding | Fix |
|---|---|---|
| N1 | Major: the racy margin was measured from the claim, not from the stat (git's racy rule), so on FAT a file rewritten during a slow read could be published torn | Each trusted stat carries the time taken just before it (`project.StatAt`); trusted only if its modification time is older than that time minus the margin, else hashed under the lock (`TestClaimBlobMarginIsFromTheStatNotTheClaim`, `TestRetiredStatMarginIsFromTheStat`). |
| N2 | Major: every pass re-hashed each over-quota file to check « already stored » | Only a resume reads again: a pending claim of the path whose identity has this size (`Files.resumes`); otherwise the quota refuses with no read (`TestPutBlobOverQuotaWithoutPendingClaimIsNotRead`). |
| N3 | Minor: a `tooBig` answer on resume left the claim pending for ever, though it proves the bytes changed | Only `quota` keeps the claim pending; `tooBig` settles it retired and the next pass reports « tooBig » (FM1b1-T4k). |

Each fix was seen failing by a manual mutation; the gate's go-named, go-mutants, vitest, code-mutants and old-anchors
commands, `mise run lint` and `GOOS=windows go vet ./internal/...` pass after them. The full gate is the final proof.
