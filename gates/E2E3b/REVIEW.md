# E2E3b — cross-family review before the freeze (Gemini via agy, round 1, 2026-12-01)

Prompt: the session scratch `e2e3b/review-prompt.md`; files reviewed: the plan, the gate, AdmissionHold.tla and its README section, the targeted code.

1. **blocker** — [admission.ts:295-300](frontend/src/net/admission.ts#L295-L300) (and [2026-12-01-e2e3b-admission-hold.md:31-32](docs/plans/2026-12-01-e2e3b-admission-hold.md#L31-L32)):
   **Problem:** Unbounded hold-queue DoS by a Byzantine member while `known === false`. Previously only the ≤257 documents in `AdmittedSet` could enter `Admission.hold`. Under AH-1, every valid `documentId` (up to 64 chars) is `undecided` while loading. Because `bytes = msg.data?.byteLength ?? 0` is `0` for `doc-unavailable` and empty-`Uint8Array` `sync`/`request` messages, a Byzantine peer can send 4 zero-byte messages for arbitrarily many distinct fabricated `documentId`s: `p.bytes` stays `0`, `p.queue.filter(...) < 4` passes, and `p.queue` grows without bound (OOM plus $O(N^2)$ `filter` scan per message). Even 1-byte payloads allow ~8.4M queued entries.
   **Fix:** Enforce a total per-peer queued message limit in `Admission.hold` (e.g. `p.queue.length >= 1028`, covering 4 × 257 admitted docs) and charge a per-message floor (e.g. `Math.max(bytes, 1024)`) toward `p.bytes`; replace the $O(N)$ `p.queue.filter` scan with a per-document counter or bounded map.

2. **blocker** — [WailsNetworkAdapter.ts:489-502](frontend/src/net/WailsNetworkAdapter.ts#L489-L502) and [workspace.svelte.ts:611-620](frontend/src/workspace/workspace.svelte.ts#L611-L620) ([loader.ts:36-40](frontend/src/workspace/loader.ts#L36-L40)):
   **Problem:** Held messages for an admitted variant `V` can still be overtaken after `known` turns `true` (AH-4 broken across the `!ready` transition). When `refresh()` adds `V` and sets `known = true`, `workspace.svelte.ts:619` calls `BootstrapLoader.ensure(V)` which starts `repo.find(V)` asynchronously, so `ready(V)` ([workspace.svelte.ts:564-566](frontend/src/workspace/workspace.svelte.ts#L564-L566)) is still `false` when `adapter.drain()` runs inside `onChange`: `V`'s held message remains in `p.queue`. Once `repo.handles[V]` enters `"requesting"`/`"ready"`—before `BootstrapLoader`'s `.then(() => adapter.drain())` microtask runs, or if another caller opened `V`, or during synchronous `SimNet` delivery inside `shareConfigChanged()` at line 618—`#receiveMessage` checks only `!ready(docId)`, not whether `p.queue` still holds an earlier message for `(from, docId)`, and immediately calls `this.#deliver(m2)` ahead of `m1`.
   **Fix:** In `#receiveMessage`, never deliver directly for `(from, docId)` while `this.#admission` holds any message for `(from, docId)`: drain ready held messages for `(from, docId)` before delivering `m2` (or queue `m2` behind `m1` if any held message precedes it).

3. **blocker** — [E2E3b.toml:139-172](gates/E2E3b.toml#L139-L172) and [ci.yml:145-154](.github/workflows/ci.yml#L145-L154):
   **Problem:** The `github` criterion can pass when download fails or when a class-A spec fails its first attempt. First, `subprocess.run(["gh", "run", "download", ...], capture_output=True)` (line 165) ignores the exit code; a failed download leaves `d` empty and `classA = []`, passing the criterion. Second, `ci.yml:149-153` uploads `frontend/test-results/**/trace.zip` and `error-context.md`; when only *one* test in a shard fails its first attempt, `actions/upload-artifact` strips the common ancestor (`frontend/test-results/<test-dir>/`), leaving `trace.zip` directly at `d/{n}/trace.zip` with no subdirectory, so `glob("*/*")` with `is_dir()` returns `[]` and silently skips the trace. It also does not verify that the `e2e` jobs ran in the workflow.
   **Fix:** Require `gh run download` to exit `0`, verify the `e2e` shard jobs ran and succeeded via the jobs API, and match `rglob("trace.zip")` / `rglob("error-context.md")` (inspecting `error-context.md` / Playwright job logs for `ZZ-1|PRV-108|PRS-37|SHEET-MU-01`, or uploading from `path: frontend/test-results` in `ci.yml` so the test directory name is preserved).

4. **blocker** — [E2E3b.toml](gates/E2E3b.toml) vs [gate.py:351-390](scripts/gate.py#L351-L390):
   **Problem:** Rule G-2 refusal: `spec` requires modifying `docs/protocol/spec.md`, but `gates/E2E3b.toml` has no criterion matching `PROTOCOL_TESTS` (`cd protocol && ... go test ./...` or `TestLimitsMatchSpecification`). Once `spec.md` is edited relative to `main`, `gate.py:380-390` (`spec_tests_problem`) will abort `mise run gate -- E2E3b` with `ValueError`.
   **Fix:** Add a criterion running `cd protocol && timeout -k 10 120 ../scripts/heavy.sh go test ./...` and keep the cap sum within `max_minutes` (bump `max_minutes` from `55` to `57`, or trim 120 s from other caps).

5. **major** — [workspace.svelte.ts:649-665, 727-743](frontend/src/workspace/workspace.svelte.ts#L649-L665) and [scope.ts:28-53](frontend/src/net/scope.ts#L28-L53):
   **Problem:** `AdmittedSet.known` can get stuck `false` forever when `refresh()` never runs. In `openStart()` (`workspace.svelte.ts:651-664`), `this.open(saved)` calls `this.#admitted.setRoot(saved)` (`known = false`), then `await this.#repo.find(saved)` rejects if the root is unreadable; `openStart()` catches the error, checks `Projects.RootState()`, displays `start.rootUnreadable`, and returns at line 664 without calling `refresh()`. Every message for any other document is then held forever instead of refused (`#not-admitted`). Similarly, before the first `setRoot()` (while `openStart()` awaits `Session.PendingJoin()` and `Projects.Current()`), starting with `known = false` strands `known = false` on early exit at line 664, while starting with `known = true` drops early peer frames. Also `refresh(doc)` (`scope.ts:38`) reads `doc.meta?.variants` without guarding `doc === undefined`.
   **Fix:** Mark `known = true` (e.g. `settleEmpty()` / `refresh(undefined)`) on any `openStart` abort path where no root will be loaded, guard `doc?.meta?.variants` in `AdmittedSet.refresh`, and decide explicitly whether pre-`setRoot` holds (with `openStart` settling `known = true` on abort) or refuses.

6. **major** — [WailsNetworkAdapter.ts:88-93](frontend/src/net/WailsNetworkAdapter.ts#L88-L93) and [workspace.svelte.ts:614-617](frontend/src/workspace/workspace.svelte.ts#L614-L617) ([README.md:170](docs/protocol/tla/README.md#L170)):
   **Problem:** An epoch change (`setRoot` to a new root) while messages are held reproduces the class-A hang. `scopeChanged()` calls `this.#admission.clearQueues()` and `this.#heard.clear()`, dropping any held message from a peer that already switched to the new root `R2` (e.g. a sync for `V2` of `R2` arriving before `G`'s `setRoot(R2)` ran). Because `scopeChanged()` does not reset the peers' Automerge sync state, a peer already holding `V2` with equal heads (`last_sent_heads == my_heads`, `have_responded == true`) will never resend `V2`, leaving `G` stuck on « Vérification… ».
   **Fix:** When `scopeChanged()` discards queued messages (or on any live epoch change with announced peers), reset the sync session with announced peers (`#gone` + `#sendHandshake(peer, "arrive")` / cooldown-free re-announce) so both Automerge `Repo`s restart their sync state for the new epoch.

7. **major** — [AdmissionHold.tla:35-36, 161, 186, 195-200, 212](docs/protocol/tla/AdmissionHold.tla#L186-L214) and [README.md:169-172](docs/protocol/tla/README.md#L169-L172):
   **Problem:** Three simplifications in `AdmissionHold.tla` hide real implementation bugs: (a) `ReceiveG` and `Judge` deliver `Scope(G)` documents immediately upon `Refresh`, omitting `ready` / `BootstrapLoader` and thereby hiding Finding 2's post-`known` overtaking window; (b) `Reset` on overflow (`lines 197-198`) is modeled as an instantaneous two-sided reset with empty channels, whereas `WailsNetworkAdapter.ts:491-498` drops only `G`'s peer state and enters a 30 s–600 s cooldown during which `G` discards all incoming frames (including `R`) while `H` keeps sending; (c) `HoldMax` is a message count (`Len(held) < HoldMax`), hiding the 0-byte `doc-unavailable` / empty-`data` flaw in Finding 1.
   **Fix:** Add a `ready[Docs]` state set asynchronously after `Refresh` to `AdmissionHold.tla` (so `Judge` and `ReceiveG` exercise the `known && ~ready` transition and enforce `AH-4` across it), and model asymmetric peer reset/cooldown on overflow.

8. **major** — [E2E3b.toml:68-107](gates/E2E3b.toml#L68-L107):
   **Problem:** The `code-mutants` marker scheme can pass while the rule is broken, is brittle to Biome formatting, and omits `scripts/heavy.sh`. Any non-`*test*` `.ts` file under `frontend/src` (including `simnet.ts`, `testkit.ts`, `fakeStore.ts`, or dead code) satisfies `len(sites) == 1`, and any arbitrary `<replacement>` (e.g., `throw`, or breaking `T1` for all three markers) passes as long as at least one `E2E3b-*` assertion fails—without pinning M1/M2/M3 to their target files or requiring their specific tests (`T3`, `T2`/`T4`, `T6`/`R1`) to fail. Replacing `lines[i + 1]` also breaks if Biome wraps a line across multiple lines. Finally, line 96 runs `pnpm ... exec vitest` without `../scripts/heavy.sh`, bypassing the memory cap.
   **Fix:** Run `vitest` inside `code-mutants` through `scripts/heavy.sh`, pin each marker (`M1`, `M2`, `M3`) to its target file (`admission.ts` / `WailsNetworkAdapter.ts`, `scope.ts`, `workspace.svelte.ts`) and required killing test title(s), and match an exact multi-line/token anchor (or use a catalogue like `scripts/netsim/mutants.toml`) rather than `lines[i + 1]`.

9. **major** — [E2E3b.toml:121-136, 174-176](gates/E2E3b.toml#L121-L136):
   **Problem:** `e2e` and `e2e-webkit` are already green on `main` (per [PROGRESS.md:52](PROGRESS.md#L52), local WebKit passed 54/54 without retries), so a single `--retries=0` run is neither red on `main` for the defect nor statistically able to catch a ~10% race if the rule breaks. In addition, `fe-check` (line 176) runs only `biome check src/net src/workspace`, skipping `svelte-check --tsconfig ./tsconfig.json` and all existing Vitest files (`admission.test.ts`, `WailsNetworkAdapter.test.ts`, `admission-sharing.test.ts`, `loader.test.ts`, `workspace.test.ts`, `syncIndicator.test.ts`), so type errors or regressions from changing `parsePeerMessage` or `AdmittedSet` would go undetected by the gate.
   **Fix:** Include `svelte-check --tsconfig ./tsconfig.json` and the existing `src/net` + `src/workspace` Vitest tests in `fe-check` (or `vitest`), and rely on the deterministic fake-timer defect test `E2E3b-R1` (plus `--repeat-each` if local e2e stress is desired) rather than a single `--retries=0` pass as proof of non-regression.

10. **major** — [admission.ts:152-178](frontend/src/net/admission.ts#L152-L178), [WailsNetworkAdapter.ts:469, 480-490](frontend/src/net/WailsNetworkAdapter.ts#L469-L490), and [2026-12-01-e2e3b-admission-hold.md:43-44](docs/plans/2026-12-01-e2e3b-admission-hold.md#L43-L44):
    **Problem:** Unspecified/misordered handling of `ephemeral`, `#syncRecv`, `doc-unavailable`, and `p.bytes` on drop:
    (a) In `WailsNetworkAdapter.ts:481-490`, `#admission.ephemeral(from, message)` consumes a rate-limit token and advances `p.session`/`p.count` before checking readiness at line 490; if `parsePeerMessage` returns an undecided `ephemeral` message (or reaches line 482), a peer can burn its ephemeral budget on undecided docs.
    (b) `WailsNetworkAdapter.ts:469` bumps `this.#syncRecv` before admission/hold, so undecided `sync`/`request` messages later dropped as `#not-admitted` or overflowed are counted as accepted.
    (c) Neither the plan nor `AdmissionHold.tla` states whether `doc-unavailable` is held when undecided (if held, `#hear` at line 553-556 deletes the doc from `#heard` and forwards to `Repo` on `drain`), and `Admission.drain` (`admission.ts:315-328`) must subtract `m.data?.byteLength ?? 0` from `p.bytes` when dropping refused messages as well as when delivering, or `p.bytes` leaks.
    **Fix:** Pass `known: boolean` in `Context` (instead of `undecided(id)`), return `{ kind: "undecided", message }` only for `sync`/`request`/`doc-unavailable` after `c.announced`, `id(documentId)`, and `data instanceof Uint8Array` checks, drop `ephemeral` immediately when `!admitted`, bump `#syncRecv` only after admission is decided positively, and decrement `p.bytes` on refused drops in `drain`.

11. **minor** — [spec.md:2235-2256](docs/protocol/spec.md#L2235-L2256) and [2026-12-01-e2e3b-admission-hold.md:25-35](docs/plans/2026-12-01-e2e3b-admission-hold.md#L25-L35):
    **Problem:** Spec §9.4 amendment gaps: `spec.md:2242-2244` currently drops any non-admitted `documentId` as `#not-admitted`, and `spec.md:2255-2256` states overflow on an admitted-not-loaded doc causes « refus et règle H », whereas `admission.ts:300-306` (and AH-3) resets the peer with a doubling cooldown (15 s–600 s). The plan also does not explicitly state in AH-1 that `ephemeral` is excluded from holding and how `doc-unavailable` is treated.
    **Fix:** Amend §9.4 step 2 and lines 2255-2256 together to name the held message types (`sync`, `request`, `doc-unavailable`; never `ephemeral`), the three hold bounds (4/doc, 8 MiB/peer, total count/peer), epoch-change clearing, and the peer-reset cooldown on overflow.

12. **minor** — [E2E3b.toml:110-119](gates/E2E3b.toml#L110-L119):
    **Problem:** The `spec` criterion checks `"AH-1".."AH-4"` and `"AdmissionHold"` anywhere in `docs/protocol/spec.md`, so it would pass even if those strings appeared only in a changelog or another section rather than §9.4.
    **Fix:** Slice `spec.md` between `### 9.4 ` and `### 9.5 ` (and `tla/README.md` between `## AdmissionHold` and the next `## `) before checking for `AH-1`..`AH-4` and `AdmissionHold`.

## Round 2 (Gemini via agy, 2026-12-01)

### Round 1 findings status ([REVIEW.md](gates/E2E3b/REVIEW.md))

1. **R1-1** — **Resolved**: [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L35-L38) (AH-3), [E2E3b.toml](gates/E2E3b.toml#L59), and [AdmissionHold.tla](docs/protocol/tla/AdmissionHold.tla#L219-L231) enforce the 1028-message per-peer bound, 1 KiB floor, and O(1) per-`(peer, doc)` counter (`M4`/`M5`, `NoCountBound`/`NoByteFloor`).
2. **R1-2** — **Partly**: [AdmissionHold.tla](docs/protocol/tla/AdmissionHold.tla#L234-L237) and [README.md](docs/protocol/tla/README.md#L161-L163) drain due messages on receive (`~(Behind(m) /\ DueFor(m.d))`), but [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L39-L41) omits receive-path draining (see Finding 2).
3. **R1-3** — **Resolved**: [E2E3b.toml](gates/E2E3b.toml#L189-L203) checks `ci-e2e-1`/`ci-e2e-2` status, `gh run download` exit code, and `rglob("*")` + `error-context.md` (with a residual gap when `error-context.md` is absent; see Finding 5).
4. **R1-4** — **Resolved**: [E2E3b.toml](gates/E2E3b.toml#L125-L128) adds the `protocol` criterion (`cd protocol && ... go test ./...`) within `max_minutes = 95` (5650 s ≤ 5700 s).
5. **R1-5** — **Partly**: [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L42-L43) adds `settle()` on failed `open()` and allows missing docs in `refresh()`, but leaves pre-`setRoot` `known`, `openStart()` exits without `open()`, and superseded `open()` races unhandled (see Finding 1).
6. **R1-6** — **Resolved**: [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L44-L45) (AH-6), [AdmissionHold.tla](docs/protocol/tla/AdmissionHold.tla#L366-L374) (`EpochNoRestart`), and [E2E3b.toml](gates/E2E3b.toml#L62) (`E2E3b-T6`, `M7`) restart announced peers' sessions on epoch change.
7. **R1-7** — **Resolved**: [AdmissionHold.tla](docs/protocol/tla/AdmissionHold.tla#L136) models `rdy`/`LoadVariant`, asymmetric `Overflow` + `cool` + `CooldownEnd`, and `Cost`/`Charge` bounds with 6 anti-vacuity witnesses.
8. **R1-8** — **Partly**: [E2E3b.toml](gates/E2E3b.toml#L78-L123) pins target files, exact anchors, and `scripts/heavy.sh`, but does not pin each mutant ID to its rule's test(s) (see Finding 4).
9. **R1-9** — **Resolved**: [E2E3b.toml](gates/E2E3b.toml#L49-L72) runs `svelte-check` and all `src/net` + `src/workspace` Vitest suites in `vitest`, and documents `e2e`/`e2e-webkit` as non-regression.
10. **R1-10** — **Resolved**: [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L29-L34) excludes `ephemeral` before rate budgeting, bumps `syncRecv` only on delivery, specifies `doc-unavailable` holding, and releases refused bytes in `drain()`.
11. **R1-11** — **Resolved**: [2026-12-01-e2e3b-admission-hold.md](docs/plans/2026-12-01-e2e3b-admission-hold.md#L25-L38) states the §9.4 step 2 + overflow amendment, held types, bounds, epoch clearing, and reset cooldown.
12. **R1-12** — **Resolved**: [E2E3b.toml](gates/E2E3b.toml#L136-L143) slices `docs/protocol/spec.md` (`9.4`..`9.5`) and `docs/protocol/tla/README.md` (`## AdmissionHold`..next `## `).

### Adversarial checks (non-finding checks)

- **AH-6 restart loop / host storm:** `setRoot()` is called only from `openStart()`, `#resumeJoin()` (once per fixed `root`), and `join()` ([workspace.svelte.ts](frontend/src/workspace/workspace.svelte.ts#L705-L730)), never from incoming peer messages, and `scopeChanged()` iterates only `this.#announced` (removing peers before sending `arrive`, which `H` rate-limits at 3 burst + 1/20 s in [admission.ts](frontend/src/net/admission.ts#L269)). No attacker-driven epoch loop exists (see Finding 7 for the 20 s stall edge case).
- **Red on `main`:** `vitest`, `code-mutants`, `spec`, `github`, and `simplify-report` are red for the right reason (implementation, mutant catalogue, §9.4 amendment, candidate run, and `/simplify` report are absent); `formal` and `test-py` (`tla_shards_test.py`) cover the added model and shard mapping.

### New findings

1. **blocker** — [workspace.svelte.ts:639-678, 727-734](frontend/src/workspace/workspace.svelte.ts#L639-L678) and [scope.ts:10-53](frontend/src/net/scope.ts#L10-L53) ([2026-12-01-e2e3b-admission-hold.md:49-50, 58-59](docs/plans/2026-12-01-e2e3b-admission-hold.md#L49-L50), [README.md:190-191](docs/protocol/tla/README.md#L190-L191)):
   **Problem:** `AdmittedSet.known` before the first `setRoot()`, early `openStart()` exits, and superseded `open()` calls can either strand `known === false` forever or drop early/variant messages:
   (a) `start()` ([workspace.svelte.ts:590-631](frontend/src/workspace/workspace.svelte.ts#L590-L631)) connects `Repo` and `WailsNetworkAdapter` before `openStart()` awaits `Session.PendingJoin()` and `Projects.Current()`. If `known` starts `true`, peer frames arriving in that window are dropped as `#not-admitted` (reproducing the Class-A hang). If `known` starts `false`, `openStart()` exits without calling `this.open()` when `state !== "absent"` (`lines 662-664`), `ReplaceMissingRoot` throws (`lines 670-674`), or `generation !== this.#generation` (`lines 643, 648, 659`), leaving `known === false` forever and never judging held messages (violating AH-2/AH-5); [AdmissionHold.tla](docs/protocol/tla/AdmissionHold.tla#L123) hides this by starting at `setRoot`.
   (b) In `open(url)` (`lines 730-734`), if `repo.find(url)` rejects after a newer `open(url2)` advanced `this.#admitted.epoch`, an unguarded `settle()` in `catch` flips `url2`'s `known` to `true` before `url2`'s variants load, dropping `url2`'s held variant syncs as `#not-admitted`.
   **Fix:** Initialize `AdmittedSet.known` to `false`; call `this.#admitted.settle()` on every `openStart()` exit that will not open a root (`lines 662-664, 670-674`) and in `stop()`; guard `settle()` in `open()`'s `catch` with `if (generation === this.#generation && epoch === this.#admitted.epoch)` (or pass `settle(epoch)`).

2. **major** — [2026-12-01-e2e3b-admission-hold.md:39-41, 55-57](docs/plans/2026-12-01-e2e3b-admission-hold.md#L39-L41) vs [AdmissionHold.tla:234-237, 257](docs/protocol/tla/AdmissionHold.tla#L234-L237) and [README.md:161-163](docs/protocol/tla/README.md#L161-L163) ([WailsNetworkAdapter.ts:489-502](frontend/src/net/WailsNetworkAdapter.ts#L489-L502)):
   **Problem:** Plan/model contradiction on AH-4 receive-path draining. `AdmissionHold.tla:257` (`~(Behind(m) /\ DueFor(m.d))`) and `README.md:162` require `#receiveMessage` to drain due messages for `(peer, doc)` before handling a new frame for `(peer, doc)`, whereas the plan states `#receiveMessage` holds behind any existing held message and drains only in `AdmittedSet.onChange` and `BootstrapLoader` completion. When `V` becomes `ready(V) === true` before `BootstrapLoader`'s `.then(() => drain())` runs (e.g., `BootstrapLoader` has 4 other variants active in [loader.ts:27](frontend/src/workspace/loader.ts#L27) while the user opens `V` in the UI, or `handles[V]` turns `"requesting"`/`"ready"` before the microtask), 4 incoming frames for `V` queue behind `m1` instead of draining it, overflowing the 4-message per-doc limit ([admission.ts:297](frontend/src/net/admission.ts#L297)) and putting an honest peer into a 30s–600s cooldown. `AdmissionHold.tla` hides this bug because line 257 blocks `ReceiveG` whenever `DueFor` is true.
   **Fix:** Align AH-4 and Design in the plan with `AdmissionHold.tla`/`README.md`: in `#receiveMessage`, when `this.#admission.holds(from, docId)` is true and `(from, docId)` is decidable (`known && (!admitted || ready)`), drain `(from, docId)`'s held messages first before deciding whether to hold or deliver the incoming frame.

3. **major** — [workspace.svelte.ts:730-751](frontend/src/workspace/workspace.svelte.ts#L730-L751) and [WailsNetworkAdapter.ts:88-93, 582-602](frontend/src/net/WailsNetworkAdapter.ts#L88-L93):
   **Problem:** `scopeChanged()` sends `arrive` carrying the stale previous `projectUrl`. `open(url)` calls `this.#admitted.setRoot(url)` at line 730—synchronously triggering `bindScope` → `adapter.scopeChanged()` → `#sendHandshake(peer, "arrive")`—before `this.#adapter?.setProject(url)` runs at line 751 (after `await this.#repo.find(url)`). Peers receiving that `arrive` store the old epoch's `projectUrl` in `#projects` and receive it via `onProject`.
   **Fix:** Call `this.#adapter?.setProject(url)` before `this.#admitted.setRoot(url)` in `workspace.open(url)` (and set `setProject(root)` before `setRoot(root)` in `#resumeJoin` at line 705).

4. **major** — [E2E3b.toml:78-123](gates/E2E3b.toml#L78-L123) (`code-mutants`):
   **Problem:** `E2E3b.toml:100-101, 117-118` accepts any mutant `M1..M7` if *any* test listed in `killed_by` fails, without pinning each `M_i` to its corresponding rule test (`T1`/`R1`..`T6`) or checking `replacement != anchor`. For example, `M4` (no count bound) or `M5` (no 1 KiB floor) could pass via `E2E3b-T1` even if `E2E3b-T3` fails to catch a missing floor/count bound, and `M2` ("judged before known") could pass via a mutant that breaks `E2E3b-T1` instead of `E2E3b-T2`. Also `M6` targets `workspace.svelte.ts` while `code-mutants` runs only `src/net/admission-hold.test.ts` and `src/net/scope.test.ts`, which requires `E2E3b-T5` in `net/` to drive `workspace.open()`.
   **Fix:** Map each mutant ID in `E2E3b.toml` to its required killing test(s) (`M1` → `E2E3b-T1`/`E2E3b-R1`, `M2` → `E2E3b-T2`, `M3` → `E2E3b-T4`, `M4`/`M5` → `E2E3b-T3`, `M6` → `E2E3b-T5`, `M7` → `E2E3b-T6`), assert `all(status.get(k) == "failed" for k in required[id])` and `m["replacement"] != m["anchor"]`, and ensure `E2E3b-T5` exercises `workspace.open()`.

5. **major** — [E2E3b.toml:193-205](gates/E2E3b.toml#L193-L205) and [ci.yml:149-154](.github/workflows/ci.yml#L149-L154):
   **Problem:** When only one test in a CI shard fails its first attempt, `actions/upload-artifact` strips `frontend/test-results/<test-dir>/`, leaving `trace.zip` and `error-context.md` at the artifact root with no test name in `f.relative_to(d)`. `E2E3b.toml:200-202` reads only `error-context.md` (`text[:4000]`) and skips `trace.zip`, so a single class-A failure that omits `error-context.md` (or puts the test name past 4000 chars) passes `github` silently.
   **Fix:** Also inspect `trace.zip` entries (`test.trace`) via Python's `zipfile.ZipFile` for `ZZ-1|PRV-108|PRS-37|SHEET-MU-01` (or scan the CI job logs).

6. **minor** — [AdmissionHold.tla:366-374](docs/protocol/tla/AdmissionHold.tla#L366-L374) and [README.md:188-190](docs/protocol/tla/README.md#L188-L190):
   **Problem:** `EpochChange` keeps `rdy` unchanged (`TRUE` once loaded), so `AdmissionHoldEpoch.cfg` never exercises `!rdy` + `LoadVariant` after an epoch change (the case where a new root introduces an unloaded variant whose sync arrives before `refresh`).
   **Fix:** Allow `rdy' \in {FALSE, rdy}` (or `rdy' = FALSE`) in `EpochChange` so post-epoch `LoadVariant` and `ReadyWait` are explored under `Epoch`/`Wide`.

7. **minor** — [WailsNetworkAdapter.ts:472-476, 516-526](frontend/src/net/WailsNetworkAdapter.ts#L472-L476) and [README.md:192](docs/protocol/tla/README.md#L192):
   **Problem:** `README.md:192` abstracts away `arrive` rate-limiting as delayed acceptance, yet `PeerUp` + `openStart` (`setRoot`) + two project changes or reconnects within 20 s consumes the 3-token `arrive` bucket on `H` ([admission.ts:269](frontend/src/net/admission.ts#L269)); `G` has already called `#gone(H)` in `scopeChanged()`, leaving `G` `offline`/`alone` for 20 s until `H`'s `#schedulePending` fires.
   **Fix:** Document this bounded 20 s stall in the plan/README residuals (and verify `openStart` triggers `setRoot` at most once on normal startup).

8. **minor** — [admission-adapter.test.ts:70](frontend/src/net/admission-adapter.test.ts#L70) vs [2026-12-01-e2e3b-admission-hold.md:33, 78-79](docs/plans/2026-12-01-e2e3b-admission-hold.md#L33):
   **Problem:** The plan specifies counting refused messages as `"not admitted"` while keeping existing `src/net` tests unchanged, yet `admission-adapter.test.ts:70` asserts `admissionDrops.get("invalid peer message") === 50000` when `known === true` (default).
   **Fix:** State explicitly in the plan that direct drops when `known === true` keep `"invalid peer message"`, and only held messages refused during `drain()` count as `"not admitted"`.

9. **minor** — [2026-12-01-e2e3b-admission-hold.md:37-38](docs/plans/2026-12-01-e2e3b-admission-hold.md#L37-L38) vs [admission.ts:303](frontend/src/net/admission.ts#L303):
   **Problem:** The plan states the overflow cooldown is "15 s to 600 s", whereas `admission.ts:303` computes `(delay ?? 15000) * 2`, starting the first cooldown at 30 s (`admission.test.ts:322`).
   **Fix:** Update the plan and §9.4 amendment text to "30 s to 600 s".

10. **minor** — [workspace.svelte.ts:523, 612-620](frontend/src/workspace/workspace.svelte.ts#L612-L620) and [2026-12-01-e2e3b-admission-hold.md:58-59](docs/plans/2026-12-01-e2e3b-admission-hold.md#L58-L59):
    **Problem:** If `bindScope(admitted, adapter)` is registered after `workspace.svelte.ts:613-620`, `repo.shareConfigChanged()` runs before `adapter.scopeChanged()` disconnects peers on an epoch change, and `stop()` (`line 523`) currently tracks only one `#offScope` callback.
    **Fix:** Specify installing `bindScope` before `shareConfigChanged`/`loader.ensure` and unsubscribing both in `#offScope`.

## Code review after the smoke (OpenRouter, deepseek/deepseek-v4-pro, scripts/review-or.py, 2026-12-01)

Gemini's quota was spent (resets in 7 days); the fallback of method v2. Cost: 0.058 + about 0.09 USD (a first call cut by its reasoning budget).

# Code Review Findings for E2E3b

## Finding 1 (Major) – `frontend/src/net/WailsNetworkAdapter.ts` (≈ line 505–510)
**Problem:** In `#receiveMessage`, the early ephemeral delivery path
```ts
if (!message.documentId || this.#isReady(message.documentId)) this.#deliver(rewritten);
return;
```
delivers an ephemeral message only if the document is ready, otherwise the message is silently dropped.
The plan declares (AH‑1) that an ephemeral for a *not admitted* document is dropped before any rate budget is spent, but it does **not** explicitly drop an ephemeral for an *admitted‑but‑not‑ready* document. The old code behaved identically (direct return), so this is not a regression. However, the comment `// Never held: …` is ambiguous about the budget consumption: the budget **has already been spent** inside `this.#admission.ephemeral(from, message)`, so a peer’s ephemeral budget is consumed even though the message is discarded. This is the existing behaviour, but it should be clearly documented that ephemeral for a not‑ready document consumes budget and is dropped.

**Fix:** Add a short comment explaining that the budget is spent before the readiness check, e.g. `// Budget consumed; drop if not ready (never held).`

---

## Finding 2 (Major) – `frontend/src/net/WailsNetworkAdapter.ts` (≈ line 490–500)
**Problem:** The `#judge(peer, doc?)` path uses
```ts
const { deliver, refused } = this.#admission.drain(peer, (d) =>
  doc === undefined || d === doc ? this.#verdict(d) : "keep",
);
```
When `doc` is specified (the receive‑path judge), messages for **other** documents are kept (`"keep"`), even if they are already decidable (admitted and ready). This means that a held message for a ready document may be left in the queue until the next full `drain()` (triggered by a scope change or loader completion). The plan’s AH‑4 only mandates judging the pair’s messages on frame arrival, so this is **correct**, but it introduces a non‑obvious latency: a ready message for a different document will not be delivered until the next epoch change or loader callback, possibly delaying the sync indicator.

**Fix:** No change required, but consider augmenting `drain` to also flush other ready documents when a frame for a specific pair is received, to reduce unnecessary delays. Alternatively, document this behaviour explicitly.

---

## Finding 3 (Minor) – `frontend/src/net/admission.ts` (line `HOLD_FLOOR` usage)
**Problem:** The `holdCost` function charges `HOLD_FLOOR` (1024) for every message, including those with a very small payload. This matches the spec’s floor, but when a message is later delivered or refused, the same `holdCost` is used to release bytes. The byte accounting is consistent.
However, the overflow condition `(msg.data?.byteLength ?? 0) > MAX_FRAME` still uses the raw byte length without the floor, so a single message just above `MAX_FRAME` triggers an immediate reset, while a series of small messages that cumulatively exceed the byte bound may be held until the bound is hit. This asymmetry is by design (a lone message may exceed the byte bound), but it is easy to miss.

**Fix:** Add a short comment next to the `MAX_FRAME` check explaining the lone‑message exception.

---

## Finding 4 (Minor) – `frontend/src/net/scope.ts` (`bindScope` ordering)
**Problem:** The `bindScope` listener fires **before** the workspace’s share/loader listener on the same `onChange`. This guarantees that the adapter drains held messages before the loader starts ensuring new documents. Consequently, a held undecided message for a newly‑admitted document will remain “kept” after `drain` because ready returns false, and it will be delivered only later when the loader finishes and triggers `drain()` again. The design is correct but adds a full drain‑keep‑redrain cycle for every such message.

**Fix:** Consider calling `loader.ensure(id)` synchronously before draining, or within the `drain` callback for still‑held messages. Not required for correctness.

---

## Finding 5 (Minor) – `frontend/src/net/WailsNetworkAdapter.ts` (≈ line 530–535)
**Problem:** The `scopeChanged()` method clears `#heard` but does **not** reset the `syncRecv` counters. The plan states “what was heard concerned the old one”; clearing `#heard` is sufficient for the protocol, but the accumulated receive counters now span epochs and may confuse diagnostics.

**Fix:** Reset `syncRecv` inside `scopeChanged()` to keep per‑epoch statistics clean.

```ts
this.#syncRecv = new Map();
```

---

## Finding 6 (Minor) – `frontend/src/net/admission.ts` (`drain` verdict cache)
**Problem:** The `drain` method caches the `Verdict` for each document in a local `verdicts` map to avoid calling the `judge` function repeatedly. While the adapter’s `judge` is pure, a caller that passes a stateful function could receive stale verdicts for the same document within one drain. The implementation is safe as used, but the documentation of `drain` does not warn that the judge function may be called at most once per document.

**Fix:** Add a JSDoc note that `judge` is called at most once per document and the result is reused.

---

## Finding 7 (Minor) – `frontend/src/net/admission.ts` (`holdCost` with undefined data)
**Problem:** For `doc-unavailable` messages (which lack a `data` field), `holdCost` evaluates `m.data?.byteLength ?? 0` → 0, then `Math.max(0, HOLD_FLOOR)` → `HOLD_FLOOR`. This correctly applies the floor. However, TypeScript may infer `m.data` as `Uint8Array | undefined`, making the `??` work. No runtime issue.

**Fix:** None.

---

## Finding 8 (Minor) – `frontend/src/net/admission-hold.test.ts` test `E2E3b-T3`
**Problem:** The test for AH‑3 creates an `Admission` with `now = 0` and never advances `now` between operations. The overflow cooldown’s `until` is set to `0 + delay`, so `retryAfter` (likely `until - now`) returns the full delay. This works, but if the `Admission` implementation later changes to use `Date.now()` internally, the test will become time‑sensitive.

**Fix:** Advance `now` to a realistic value (e.g., `1_000_000`) to make the test robust against future changes.

---

## Finding 9 (Minor) – `frontend/src/net/WailsNetworkAdapter.ts` (≈ line 460–470)
**Problem:** When `scopeChanged()` restarts sessions, it iterates over `[...this.#announced]`, deleting each peer and sending an `arrive` handshake. If a peer’s old `welcome` (from the previous session) arrives after the deletion, `#acceptHandshake` will treat it as a new peer and add it back, potentially causing the repo to have two overlapping sync states for the same peer. The existing handshake logic likely guards against this by checking the project URL; however, the window exists and could lead to a transient duplicate entry.

**Fix:** In `#acceptHandshake`, ensure that duplicate peers are handled idempotently (the existing `announced` set and `#gone`/`#arrive` logic may already do this). Verify with a test.

---

## Finding 10 (Minor) – `frontend/src/net/admission.ts` `clearQueues` vs `#empty`
**Problem:** `clearQueues()` and the overflow reset both call `this.#empty(p)`, which resets `p.queue`, `p.bytes`, and `p.perDoc`. However, `clearQueues` does **not** clear the cooldown timer for the peer. If an epoch change occurs while a peer is in cooldown, the cooldown map still holds the entry, and the peer will remain blocked until it expires, even though its queue is empty. The plan says “held messages never outlive their peer’s session”, and an epoch change should drop any cooldown as part of the restart. The current `scopeChanged` does not call `forget` to clear the cooldown.

**Fix:** In `clearQueues`, also call `this.forget(id)` for each peer, or in `scopeChanged`, iterate over `#admission` peers and forget cooldowns.

---

These ten findings cover the most significant deviations, edge cases, and documentation gaps. No blocker was identified: the implementation fulfills AH‑1 through AH‑6 and matches the model within the stated bounds.
