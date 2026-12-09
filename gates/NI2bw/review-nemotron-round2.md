### 1. **MAJOR: `#scheduleReset` doesn't implement `ResetSkipsAnnounced` — sends `arrive` from live epoch**
**File:** `frontend/src/net/WailsNetworkAdapter.ts:636-645`
```typescript
#scheduleReset(from: PeerId): void {
    if (this.#pendingTimers.has(from)) return;
    this.#pendingTimers.set(
      from,
      setTimeout(() => {
        this.#pendingTimers.delete(from);
        this.#sendHandshake(from, "arrive");  // ← NO check for #announced
      }, this.#admission.retryAfter(from)),
    );
  }
```
The model (`NoSilentLoss.tla:524-531`, `ResetSkipsAnnounced == TRUE`) requires the cooldown timer to send **no `arrive` if the peer is announced again** (a handshake accepted after cooldown began an epoch after everything was dropped). The symmetric model `NoSilentLossSym` with mutant `ResetBare` found a silent loss exactly from this path (depth 18). The code sends `arrive` unconditionally, violating §9.3 "À la fin de cette pause, le côté n'envoie **pas** d'`arrive` si le pair est de nouveau annoncé".

---

### 2. **MAJOR: `#acceptHandshake` doesn't implement `LateAnswer == "restart"` — never restarts dropper's session**
**File:** `frontend/src/net/WailsNetworkAdapter.ts:672-681`
```typescript
#acceptHandshake(from: PeerId, hs: Handshake): void {
    this.#admission.reset(from);  // ← empties hold queue HERE
    if (this.#announced.delete(from)) {
      this.#gone(from);
      ...
    }
    if (hs.type === "arrive") this.#sendHandshake(from, "welcome");  // ← ALWAYS answers welcome
    this.#announce(from, hs);
  }
```
The model (`NoSilentLoss.tla:257-283`, `LateAnswer == "restart"`) requires: a **retried** `arrive` (accepted by `#schedulePending`'s timer) whose acceptance **dropped held messages** (`held[q] # {}` before reset) is **not answered by `welcome`** — the dropper restarts its own session (`#restart`: `#gone`, peer unannounced, own `arrive`). The code has no such logic; it always sends `welcome`. Mutant `WelcomeIgnored` (late retry answered by `welcome`) violates `NoSilentLoss` in the model.

---

### 3. **MAJOR: No tracking of "dropped held messages" at acceptance**
**File:** `frontend/src/net/admission.ts:377-383` (reset) + `WailsNetworkAdapter.ts:673`
```typescript
reset(id: string): void {
    const p = this.#peers.get(id);
    if (!p) return;
    delete p.session;
    p.count = 0;
    this.#empty(p);  // ← clears queue, no return of "was non-empty"
  }
```
The model defines `dropped == held[q] # {}` (hold queue non-empty **at acceptance, before reset empties it**). The code's `reset()` / `#empty()` returns `void` — no signal to the caller whether data was dropped. Without this, the late-arrive restart rule (finding 2) cannot be implemented.

---

### 4. **MAJOR: No `await`/`fresh`/`starts` tracking — `OneEpochPerOpen` and `Answered` unenforced in code**
**File:** `frontend/src/net/WailsNetworkAdapter.ts` — no such state exists
The model tracks `await[p]` (own `arrive` unanswered), `fresh[p]` (own `arrive` sent, no handshake accepted since), `starts[p]` (epochs started this handshake round) to enforce `OneEpochPerOpen` (`starts[p] <= 1`) and `Answered` (`await[p] ~> ~await[p]`). The code has **none of this**; it announces the peer immediately in `#announce` (line 867) on any accepted handshake, with no notion of "our own `arrive` is unanswered". The rejected candidate `AwaitNoCross` (wait for `welcome` before announce) deadlocks in the model; the code's current behavior (announce on peer's `arrive` even while ours is unanswered) matches the adopted rule, but **without the ghost state there is no mechanical enforcement** of "at most one epoch per round" — a future change could regress it silently.

---

### 5. **MAJOR: `#restart` / `OwnRestart` missing `RearriveWhileAwaiting` logic**
**File:** `frontend/src/net/WailsNetworkAdapter.ts:146-150`
```typescript
#restart(peer: PeerId): void {
    this.#announced.delete(peer);
    this.#gone(peer);
    this.#sendHandshake(peer, "arrive");
  }
```
The model (`NoSilentLost.tla:372-395`, `RearriveWhileAwaiting == TRUE`) sends a new `arrive` on own restart **even while a previous `arrive` is unanswered** (covers lost `welcome`: mutant `LostWelcomeNoRetry` → `Answered`). The code does send a new `arrive`, but without `await` tracking (finding 4) it cannot *know* whether one is unanswered, and the model's `OwnRestart` has a branch `IF blk[p] \/ (await[p] /\ ~RearriveWhileAwaiting)` that the code doesn't mirror. The property `Answered` is only checked in TLA, not in code.

---

### 6. **MINOR: Gate `ts-named` criterion satisfiable by stub tests**
**File:** `gates/NI2bw.toml:165-243`
The criterion checks that 11 specific test titles exist in `one-epoch.test.ts` and 4 rewritten tests have exact assertions. A test file with empty `it("NI2bw: ...", () => {})` bodies would pass the title check; the assertion checks (e.g., `expect(seen).toEqual(["b"])`) are only verified by a regex on the source text, not by running the test and checking the *result* of the assertion. A test that asserts `expect(true).toBe(true)` with the right title would pass.

---

### 7. **MINOR: Gate `no-settle` uses hardcoded line numbers from `f76b840`**
**File:** `gates/NI2bw.toml:254-314`, lines 265-278
```python
GONE = [
    (WAN, "await until(() => seen.length >= 1);", 'expect(seen).toEqual(["b"]);', 1),  # :90
    (WAN, "await until(() => events.length >= 1);", "const first = events.length;", 1),  # :103
    ...
]
```
Line numbers (`:90`, `:103`, etc.) are from commit `f76b840`. If the file has been reformatted or lines added/removed, the `prev`/`nxt` strings may not be found at the expected positions, causing false failures or (worse) false passes if the strings appear elsewhere. The criterion should use semantic anchors, not line numbers.

---

### 8. **MINOR: Gate `ts-mutants` doesn't verify mutants actually break the test logic**
**File:** `gates/NI2bw.toml:316-380`
The criterion checks that `withMutant` calls exist with tags NW1-NW6 and are followed by `.rejects.toThrow(/§9.3|P-18/)`. It does **not** verify that the mutant edit actually changes the behavior (e.g., the mutant could be a no-op like `s/arrive/arrive/`). The "kill" is assumed because the test passes, but a mutant that doesn't alter semantics would also "pass" the `.rejects.toThrow` check if the test's assertion is broad enough.

---

### 9. **MINOR: Gate `spec` criterion checks text presence, not semantic correctness**
**File:** `gates/NI2bw.toml:53-106`
Checks for substrings like `"propriété OneEpochPerOpen, mutants WelcomeResets et AnnounceOnSend"` in `spec.md`. A spec that *mentions* the property but defines it incorrectly would pass. No cross-check with the TLA model's actual property definitions.

---

### 10. **MINOR: Gate `tla` verdict-count check can pass if runs are skipped**
**File:** `gates/NI2bw.toml:108-163`
```python
bad = [] if len(want) == 26 else [f"{len(want)} verdicts listed, want 26"]
```
If `scripts/tla-check.sh` silently skips a run (e.g., TLC crashes on one config), the log may still contain 26 lines if some mutant violations are missing but others are duplicated. The check verifies *exact line match* against `want`, but if a sound run fails to run, its `✓` line is missing → caught. However, if a mutant run *passes* (should violate), its `✓` line would be missing → also caught. The risk is a mutant that *should* violate but doesn't because the model constant overrides are wrong (e.g., `WelcomeRestarts == FALSE` in base model but mutant doesn't override it back to `TRUE`). The criterion checks base model rule lines (lines 147-153) but not that each mutant cfg actually overrides the intended operator.

---

**freeze**
