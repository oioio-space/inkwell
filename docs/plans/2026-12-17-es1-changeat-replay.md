# ES1 — one safe `changeAt`, and Inkwell's own write never merged back

Tier: **complete** (an automatic write of the application that reaches every device: the merge of an outside edit,
the editor's rebase, the landing of keys typed before the document existed; `docs/engineering-principles.md` § 0,
method v2 rule 4). Gate: `gates/ES1.toml`. Decision: `docs/autonomous-decisions.md` « 2026-12-17 — ES1 ». Born
during FM1b-4f3 (PROGRESS, ES1 row), which resumes after it. Opens **ES2** (§ 2.5).

## 1. Defect and root cause (proved on main e3979afb)

What the person sees: after a restart, an outside edit of their file turns « Xbase » into « XXXXbase », and every device
receives it. Two links, each replayed with fixed actor ids (LOW = `11…`, HIGH = `ee…`):

1. **Library.** `A.changeAt` (Automerge 3.5.0, `frontend/package.json`) on a document that holds a change after the
   target heads replays that change in the materialized JS document when the writing actor sorts before that change's
   actor; the OpSet, hence the saved bytes, is right (`frontend/src/workspace/files.es1.test.ts`, ES1-A/B).
   Upstream: automerge/automerge#1270 (open); the cause is the PatchLog's stale actor indices after fork/isolate (PR
   #1295, closed unmerged on 2026-12-11, superseded by #1510 « PatchLog Improvements » on `main`). No stable release
   carries the fix: 3.5.0 (2026-09-16) is `latest`, 3.6.0-alpha.1 (2026-12-16) is `next`. `DocHandle.changeAt`
   (automerge-repo 2.5.6, `dist/DocHandle.js:511`) only wraps `A.changeAt`: same defect, and its `change` event carries
   the wrong patches (measured: a spurious `splice "X"` beside the right `del`).
   Frequency, random histories (3 actors, 1–4 later changes, 600–1 200 per seed, seeds 1, 2, 3, 9): document from
   `A.load` 45–87 % of runs wrong; `A.clone` 2–9 %; `A.loadIncremental(A.init())` 1/298; built in session, or loaded
   then sent the later changes, 0. Automerge 3.6.0-alpha.1, same seeds: **0/600**.
2. **Application.** Three callers: `integrate` (`store/merge.ts:372`, growth pieces and the `fileWins` rewrite on top),
   the editor's rebase (`editor/amSync.ts:264`), `PendingText.#land` (`store/pendingText.ts:301`, `handle.changeAt`).
   The projection writes the in-memory text; `ExternalSync.#read` re-reads it, finds it differs from the file it
   merged, and merges it as an outside edit. Replayed through the real `ExternalSync`, projection and a Repo handle:
   the disk receives « XXbase », « XXXbase », « XXXXbase » with 3 acknowledgements, and the *bytes* end « XXXbase »:
   the re-merge makes the memory error durable. The same probe on the two other callers: memory « XXbase\nmore!\n »
   (amSync) and « XXbase\n » (PendingText) where the bytes say « Xbase… ».
   Found on the way: amSync's recovery after a throwing rebase, `A.clone(next)` (`amSync.ts:274`), takes a **new
   random actor** (measured: `A.clone` without an actor never keeps it), so this device's later keys are authored by
   an actor `authorActor` (OA-1) does not know.

## 2. Design

### 2.1 `writeAt`, the one way to write as of past heads (`frontend/src/store/writeAt.ts`)

`writeAt<T>(doc, heads, pieces: readonly A.ChangeFn<T>[], options: { message?: string; time?: number } = {})
→ { doc: A.Doc<T>; heads: A.Heads | undefined }`. Each piece is written on the previous one's change (as the three
callers chain today); `heads` is the last change written, `undefined` when no piece changed anything.

1. `scratch = A.clone(doc, { actor: A.getActorId(doc) })`;
2. for each piece: `r = A.changeAt(scratch, at, { ...options }, piece)`, `scratch = r.newDoc`, `at = r.newHeads ?? at`;
3. nothing written: `{ doc, heads: undefined }` (the same object: the handle sees no change);
4. `[next] = A.applyChanges(doc, A.getChanges(doc, scratch))`, returned with `at`; `finally A.free(scratch)`.

Why it is sound, read on the pinned code (`@automerge/automerge/dist/mjs/implementation.js`: `clone`, `_change`,
`getChanges`, `applyChanges`, `progressDocument`, `diff`) and measured:
- **Same bytes (W2).** The copy has the same OpSet and actor, so Automerge picks the same actor (its derived
  `13b22309…` actor when the device's latest change is not under `heads`, `history/log.ts` OA-1) and seq: the change
  is byte-identical to what `A.changeAt` writes on `doc` (same hash in 6/6 fixed cases, 0 differences in 1 200 random
  histories). Authorship, `mine`, claims and the history view are unchanged.
- **Right memory (W1).** `applyChanges` takes the ordinary path (`applyAndReturnPatches` from the doc's heads), never
  `isolate`: 0 wrong in 3 × 600 + 1 200 random histories, every origin above.
- `getChanges(doc, scratch)` is heads-based (`handle.getChanges(getHeads(doc))`): only the new changes, 0.1 ms. No
  `A.view` (ES1-D's view materializes the whole text: 162 ms at 2 Mi).
- **Listeners (W4).** `DocHandle#checkForChanges` emits `A.diff(after, before, afterHeads)`, served from the
  `mostRecentPatch` that `applyChanges` records with `before` = the doc's heads: right patches (one `del`, measured).
- **Saves.** `saveSince` (the repo, `store/journal.ts`) and `saveIncremental` include applied changes as local ones
  (measured: four paths give identical bytes). `message` and `time` are kept (decoded); `patchCallback` is not
  offered (no caller passes one; it would belong to `applyChanges`).
- **All or nothing (W3).** A throwing piece isolates and fails only the copy, then freed: the live document is
  untouched and writable (measured). amSync's clone recovery and its comment go; `recover(doc, …)` keeps the actor.
- **Cost (W5).** Medians of 5, random letters, node 24, this machine:

| Text | `A.changeAt` | clone | getChanges | added `applyChanges` | per incoming peer change today |
|------|-------------:|------:|-----------:|---------------------:|-------------------------------:|
| 64 Ki | 18.4 ms | 0.1 ms | 0.1 ms | 11.7 ms | 11.6 ms |
| 512 Ki | 145 ms | 0.1 ms | 0.1 ms | 92 ms | 92 ms |
| 2 Mi | 581 ms | 0.3 ms | 0.1 ms | 374 ms | 378 ms |

  The extra cost is one `applyChanges`, what any single peer change already costs on that document in 3.5.0; resident
  memory of the copy is negligible (+1 MB at 2 Mi: 3.x keeps ops compressed). Pieces are batched into **one** apply:
  a 2 Mi file in 32 growth pieces costs +0.37 s, not +12 s with an apply per piece.

Rejected: Automerge 3.6.0-alpha.1 (fixes it, 0/600, but an alpha of the CRDT core: ES2 takes the stable release);
backporting #1510 into a self-built wasm (a Rust toolchain in the build, a fork to keep); forking at the target heads
then a plain `A.change` (no isolate, but the device's seq collides with its own later change, which is why 3.5
derives `13b22309…` actors: authorship would change); detect-then-repair (compare with `A.view`, reload on mismatch:
two paths, 162 ms per check at 2 Mi, a save and load to repair — a patch, not a fix); fixing `merge.ts` alone (the two
other callers are red, § 1).

### 2.2 One way in, enforced (C1)

A Biome GritQL plugin, `frontend/biome-plugins/no-direct-change-at.grit`, declared in `frontend/biome.json`
(`plugins`, includes `src/**`, `!src/store/writeAt.ts`, `!**/*.test.ts`), flags `$obj.changeAt`, `$obj["changeAt"]`
and `{ changeAt }` (destructuring, import) with a message naming #1270, `writeAt` and ES1. Verified on Biome 2.6.3:
the four forms flagged in `.ts` and in a `.svelte` script, nothing in the excluded files. It runs wherever Biome runs
(post-edit hook, `fe:check:staged` in pre-commit, CI); tests may still build histories with `A.changeAt`.

### 2.3 The callers (C2)

`integrate`: `writeAt(current, base, pieces ?? [apply], { message })` inside `handle.update`; `branch` = its heads; the
`fileWins` rewrite reads its (now right) text. amSync `rebaseWaiting`: pieces from `chunkEdits(edits)`; `rebase.local`
= heads `?? base`; on a throw, `recover(doc, …)` with the untouched document. `PendingText.#land`: `handle.update(doc
=> writeAt(doc, base, pieces).doc)`, its heads recorded as `#written`, behind the readiness check `DocHandle.changeAt`
did (`update` has none).

### 2.4 Own echo ends the read (E1), defence in depth

`Projection.holds()`: what the file holds as far as the projection knows (`last`: its last write, or the text adopted
after a merge). In `ExternalSync.#read`, the re-read after `#merge` ends the read when it equals `text` (today) or
`projection()?.holds()`. It replaces a round that, with a right document, does nothing: the projection wrote with its
own sync point (`encodeSyncPoint(heads, text)`), so `integrate` returns `undefined` (`merge.ts:343`); only a second
acknowledgement goes (measured 2 → 1 in the EXT-02 scenario). It bounds any future memory error to one wrong write
instead of one per round. A file another program writes between the merge and the re-read differs from both and is
still read (three rounds at most, as today).

### 2.5 Canary → ES2

ES1-A becomes `ES1-canary … (→ ES2)` in `store/writeAt.test.ts`: the pinned library still gives « XXbase\n » in
memory and « Xbase\n » in bytes. An Automerge upgrade that fixes #1270 turns it red in that upgrade's own run. **ES2**
(standard, a new row of PROGRESS « Cap à long terme », added at the freeze): on a stable Automerge ≥ 3.6.0, `writeAt`'s
body becomes one `A.changeAt` on the document (the seam, plugin and properties stay), the canary goes, the cost of
§ 2.1 disappears. Strict expected-failure markers (Vitest `test.fails`, pytest strict xfail) are rejected: they pass
on any failure, an API rename included, and lose the diagnosis.

## 3. Proof (rule 16: the cheapest layer that holds the class)

**Executable model** (`docs/plans/2026-11-08-spec-executable.md`: « propriétés (fast-check) sur notre usage
d'Automerge », « test à modèle fast-check contre une référence Automerge directe »). Six fixed seeds (1–6), one `it`
per property and seed (`… seed N`), shrinking on.

| Test | Rule | What |
|------|------|------|
| ES1-P1 | W1 | random histories (2–3 peer actors, a third of them repeated bytes so `00…`/`ff…` extremes occur, 1–4 later changes; device from `A.load`, `A.loadIncremental(A.init())`, `A.clone` with and without actor, `A.merge`, in session; optional own later typing; target heads anywhere; 1–4 pieces, splice or `updateText`): text in memory = `A.view` at the heads = `A.load(A.save())`; 200 runs/seed |
| ES1-P2 | W2 | same histories on two identical copies: `writeAt` and the library's own chain with the same options give the same heads and decoded changes (hash, actor, seq, deps, message, time) |
| ES1-P4 | W3 | a piece throws at a random point: the error propagates; heads, text, actor unchanged; a later `A.change` works |
| ES1-P5 | W4 | through a Repo `DocHandle`: the `change` event's patches applied to the previous text give the new text |
| ES1-B | W5 | indicative benchmark `writeAt.bench.ts` (rule 8; not a gate criterion: a real-time ratio fails under load, rule 16): 512 Ki, 8 pieces, `writeAt` against the library's chain, expected ≈ 1.08, ≈ 1.6 with an apply per piece; result recorded in `gates/ES1/SIMPLIFY.md` |
| ES1-M | W1, C2 | `fc.commands` over `mergeOutside` (the production merge): PeerEdit, Deliver, Restart (`A.load`, `loadIncremental`, clone; a new random actor, as a new session), DeviceType, Outside(line, text, fileWins) from a recorded sync point. Reference: a line array (a command replaces one line's content; a line with an undelivered peer edit is edited nowhere else; without `fileWins`, a line changed since the point is not edited from the file). After each command, text = reference = view; at the end = `load(save)`. 60 sequences of ≤ 16 commands per seed |

**Named, deterministic** (fixed actors; each red on main except X2, a regression guard): ES1-C `mergeOutside` gives
« Xbase\n » in memory and bytes (main: « XXbase\n »); ES1-H growth pieces (a file adding 130 Ki, ≥ 2 pieces) and ES1-I
`fileWins` on the ES1 history: memory = bytes = expected; ES1-E amSync: a key waits, the handle's document is replaced
by a loaded copy holding HIGH's « X »: document = bytes = editor « Xbase\nmore\n! »; ES1-R amSync's recovery keeps the
device's actor (main: a random one); ES1-F `PendingText` landing on a loaded document (main: « XXbase\n »); ES1-G the
D2 symptom through `ExternalSync`, projection and a Repo handle: file edited while closed, one merge: writes
`["Xbase\n"]`, one acknowledgement, memory = bytes = disk (main: XX, XXX, XXXX; 3); ES1-X1 an outside change while
typing elsewhere: one acknowledgement (main: 2); ES1-X2 a program writing between the merge and the re-read is merged
in the same read. The canary (§ 2.5) passes on 3.5.0.

**Mutants** (`frontend/src/store/es1.mutants.toml`, each killed by its test in a copy of the tree): `noclone`
(changeAt on the document itself) and `scratch` (the copy returned) by ES1-P1 (prototype: 114 and 732 of 1 200
histories); `actor` (copy without the actor), `noapply` and `chain` (every piece at `heads`) by ES1-P2 (1 200, 1 200,
788 of 1 200); `swallow` (a throw returns the document) by ES1-P4; `integrate` (merge.ts back to
`A.changeAt`) by ES1-M; `amsync` by ES1-E; `pending` (back to `handle.changeAt`) by ES1-F — these three also by the
Biome plugin on the mutated file; `noecho` by ES1-X1; `alwaysstop` (the read ends after one merge) by ES1-X2.

**No TLA+ or Alloy** (an exception reviewed before the freeze): the defect lives in the library's materialization of
one document, which a model over text atoms abstracts away (a model mutant would have to encode Automerge's PatchLog);
the one new transition, E1's early end, replaces a round proved to do nothing, and `FileDocs.tla` (ED-8) models the
merge at the point as one step, without the re-read loop, so its invariants are untouched. **No e2e**: the store rig
(real `ExternalSync`, projection, Repo handle; Go's store stream as the `Disk` fake, whose text passes through
unchanged) replays D2's exact symptom in under a second; FM1b-4f3's D2 probe stays the application-level witness.

## 4. Order, scope, coherence

Freeze (this plan and gate reviewed by another family first, ES2 row added), then TDD: ES1-P1…P5, canary red,
`writeAt`, the plugin, each caller with its named test, E1; `/simplify`, mutants, the gate. Unchanged: OA-1
`authorActor` (W2), ADR 0011 (the CRDT stays in the webview), `FileDocs.tla`. Tests that emulate the editor with
`update` around `A.changeAt` (`ui/history/claim.test.ts`, `own-actor.test.ts`) keep their meaning: same bytes by W2.
`files.es1.test.ts` folds into the new tests (ES1-A canary, ES1-C kept, ES1-B and ES1-D subsumed by P1 and P2).

## Sources

- automerge/automerge#1270 https://github.com/automerge/automerge/issues/1270 ; PR #1295
  https://github.com/automerge/automerge/pull/1295 (closed 2026-12-11; root cause, supersession by #1510).
- Versions and dates: https://www.npmjs.com/package/@automerge/automerge (`npm view … time`, 2026-12-17).
- Pinned code read: `@automerge/automerge` 3.5.0 `dist/mjs/implementation.js`; `@automerge/automerge-repo` 2.5.6
  `dist/DocHandle.js` (`changeAt`, `#sendUpdate`, `#checkForChanges`), `dist/storage/StorageSubsystem.js:135`.
- Biome linter plugins (GritQL, `includes`, `register_diagnostic`): https://biomejs.dev/linter/plugins/
- fast-check model-based testing: https://fast-check.dev/docs/advanced/model-based-testing/
- Vitest `test.fails`: https://vitest.dev/api/test#test-fails
- Measurements: scripts run with node 24.22 under `scripts/heavy.sh` (prototype oracles and mutants of § 3, cost
  table of § 2.1), not kept in the tree; the implementation re-measures W5 with the indicative benchmark ES1-B.
