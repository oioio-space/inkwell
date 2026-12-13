# OP1r2 — review of the superseding gate before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key; Codex absent until 2027-01-06), 2026-12-13.
Bundle: plan §5, the gate's diff against OP1r, OP1-T5, KV.Keys, the three write points, the drop, openGenesis, the old recovery.

Verdict: ACCEPT.

## Findings and what was done

1. (advisory) The session's set of marked ids must forget an id when its mark is dropped: applied (plan §5, last paragraph).
2. (advisory) Drop a marked copy that cannot go back to its file: set aside, it holds her keystrokes (the old scan kept them too).
3. (info) Once-per-device scan, deliberate difference, thresholds, test scoping and mutants: no change asked.

## Verbatim

**ACCEPT**

The redesign in §5 directly addresses the root cause of OP1r’s gate failure (violating OP1-T5 by invoking full-store listings on every start) and replaces the $O(\text{files})$ disk scan / store listing with an $O(1)$ write-ahead mark prefix check. The gate supersession maintains all criteria, adds the regression test `OP1-T5` to the unit gate, scopes test assertions cleanly, and provides full mutant coverage for the new mechanics.

---

### Review Findings

#### 1. Correctness and Completeness of Write-Ahead Marks (Plan §5)
* **Severity: Low (Advisory)**
* **Write points:** The three write points—opening an unpublished file, `#holdGenesis`, and `#storeTyped`—exhaustively cover the entry points where an unadmitted file genesis or unadmitted edits enter `Repo` or `Storage`. Awaiting the mark write before calling `openGenesis` (which seeds/imports into `Repo` and triggers debounced chunk saves) or before `storage.save` adheres strictly to ARIES/WAL write-ahead ordering: no doc chunk can reach the storage layer before the mark is persisted.
* **Removal order:** In `#dropDoc`, removing the mark *after* the copy’s chunks are dropped (and after `SAVE_WINDOW_MS` expires) is correct. If a crash occurs mid-drop, the leftover mark at startup will find no remaining chunks (`storage.loadRange([id])` is empty) and clean up the mark safely. Conversely, removing the mark before chunks would risk leaking unmarked orphan chunks on a crash.
* **Session cache invalidation:** The plan specifies recording marks "once per id and session." When `#dropDoc` drops a copy and its mark, the in-memory session tracking set must also purge `id`. Otherwise, reopening the same unpublished file later within the same session would skip re-writing the storage mark, leaving subsequent edits unprotected against a crash.
* **Non-recoverable leftover cleanup:** At start recovery, if a marked document cannot be reconciled back to disk (e.g. the disk file was externally modified or deleted while the app was closed), `#dropDoc` should be called to purge the stale doc chunks and remove the mark. Otherwise, the mark would persist and trigger redundant chunk reads on every future start.

#### 2. Fallback Scan and Deliberate Difference
* **Severity: Info**
* **Once-per-device scan:** Storing `["inkwell-op1r-scanned"]` after running the legacy disk-based scan for builds that crashed before OP1r2 mirrors OP1's `ORPHANS_PURGED` design. Because the legacy scan uses `loadRange([id])` rather than `loadKeys([])`, it respects OP1's listing bounds and never re-scans once the flag is stored.
* **Deliberate difference (FM1c removal):** Excluding G-admitted and subsequently removed documents from the write-ahead recovery is correct. An admitted document’s lifecycle is governed by the shared DAG and FM1c’s tombstone/removal semantics; restoring disk text from storage remnants was an accidental artifact of matching genesis IDs during a brute-force scan.

#### 3. Supersession Legitimacy and Test/Mutant Coverage
* **Severity: Info**
* **Thresholds & Invariants:** No coverage thresholds, timeouts, or constraints were relaxed. OP1-T5 is promoted into the unit test run (`files.op1.test.ts`), ensuring no future regression on the one-time store listing invariant.
* **Test scoping:** Scoping OP1r-R1 to a device past its one-time scan ensures the steady-state start invariant (0 disk scans, 0 genesis computations) is actively verified.
* **Mutant proof:**
  * `nomark` is caught by `OP1r-R3` (verifying mark write precedes first chunk save and is dropped on discard) and `OP1r-R2` (verifying mark-driven recovery).
  * `once` is caught by `OP1r-R4` (verifying older unmarked copies are successfully recovered once by the fallback scan).
  * `scanall` is killed by `OP1r-R1` (ensuring the legacy scan is not run on subsequent starts).
  * The vitest filter `-t OP1r-` encompasses all mutant-killing tests in `files.discover.test.ts`.