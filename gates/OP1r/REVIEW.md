# OP1r — review of the plan and the gate before the freeze

Reviewer: Gemini (gemini-3.8-flash, API key; Codex absent until 2027-01-06), 2026-12-13, round 1.
Bundle: plan, gate, the code it replaces, Automerge's hasHeads (3.5.0) and Rust sources, the Node measurements.

Verdict: ACCEPT.

## Findings and what was done

1. (minor) Titles must read `<ID> <description>`: the tests are named so.
2. (minor) The `origin` mutant is killed when either OP1r-R2 or FM1a-T4 fails: intended (the control run proves both exist and pass).
3. (minor) The unit report keyed by title could hide a failure under a title shared across files: applied, every assertion is judged.

## Verbatim


The plan and gate for OP1r are exceptionally well-researched, cleanly designed, and rigorous. The bisect and benchmark evidence definitively pinpoint both root causes; the proposed replacements preserve exact semantics while eliminating the performance cliffs; and the gate criteria provide airtight verification with meaningful mutation tests, no vacuous checks, and strict adherence to rule G-1 cap budgets.

---

### Verification Summary

1. **Root causes proven by evidence**:
   - **C1**: Bisected to `db45ba9`. CPU profiles attribute ~250 ms to `attach → getChangeByHash`. Node benchmarks confirm `ChangeCollector::for_hashes` decodes the full 1 MiB change on present heads (247 ms vs 0.01 ms). Replacing `hasHeads` recovers EX0-E2 to 98 ms and OP1-E2 to 65 ms.
   - **C2**: CPU marks isolate a 551 ms startup freeze during `ex0:read` caused by `#recoverAtStart` generating full Automerge genesis docs for files that are already admitted.

2. **Design correctness**:
   - `getChangeMetaByHash` vs `A.hasHeads`:
     - *Present head*: `meta_for_hashes` locates the hash in `change_graph` without decoding ops (0.09 ms vs 247 ms; truthy metadata object vs truthy change).
     - *Absent head*: not in `change_graph`, returns `None`/`undefined` in both.
     - *Staged head*: staged changes reside in `self.staged`, not `self.change_graph`. Both return `None`/`undefined` (`false`).
     - *Empty list*: `[].every(...)` returns `true`, identical to `hasHeads(doc, [])`.
     - *Bad / undecodable hashes*: Wasm parsing throws `RangeError` on invalid change hash in both.
     - The replacement is semantically exact and orders of magnitude cheaper.
   - **Start recovery inverse scan**:
     - Scans stored IDs via `storage.loadKeys([])` and immediately filters out any ID in `admitted` or `repo.handles`.
     - Reads unadmitted leftovers without the repo, checks `doc.origin` against owned/opted-out files, reads disk text, and checks `genesis.documentId === id`.
     - Recovers the exact same set as before (an unadmitted genesis matching current disk text) while avoiding all disk reads and doc creations during normal clean starts. Storage adapters lacking `loadKeys` cleanly fall back to the existing loop.

3. **Gate analysis**:
   - **Red on main**: `unit` fails (`OP1r-*` tests absent, `hasHeads` called from 4 files); `code-mutants` fails (catalogue absent, control run fails); `perf` fails (EX0-E2 and OP1-E2 fail 200 ms budget); `simplify-report` fails (missing report).
   - **Real tools & budgets**: Uses Vitest runner, Playwright in exclusive heavy slot, and Python validators. Total timeout caps sum to 3,430 s (under `max_minutes = 58` / 3,480 s, Rule G-1).
   - **Mutants**: All 4 mutants directly test the core invariants (`decodes`, `staged`, `scanall`, `origin`), and all killer tests are validated in the unmutated control run.

---

### Numbered Findings

#### 1. Test Title Naming Convention (Minor)
Both the `unit` criterion (`t.startswith(name + " ")`) and `code-mutants` (`named(title, prefixes)` checking `startswith(p + " ")`) require test titles to be formatted strictly as `<ID> <description>` (space-separated, e.g. `OP1r-H1 present head`). Titles formatted with colons or brackets (e.g. `OP1r-H1: present head` or `[OP1r-H1] present head`) will be ignored and cause the gate to fail. Ensure test titles in `src/store/heads.test.ts` and `src/workspace/files.discover.test.ts` strictly use a trailing space after the ID.

#### 2. Disjunctive Mutation Killing for `origin` (Minor)
In `code-mutants`, `need_kill["origin"] = ["OP1r-R2", "FM1a-T4"]`. The killer check `hit = [k for k, v in status.items() if v == "failed" and named(k, need_kill[m["id"]])]` evaluates to true if *either* `OP1r-R2` or `FM1a-T4` fails under the mutant. The unmutated control run verifies that *both* tests exist and pass (`killers = sorted(...)`), so neither test is vacuous. However, if the intent is that *both* tests must fail to kill the `origin` mutant, `all(...)` should be required instead of `any(...)`. If either failing is sufficient, the current logic is fine.

#### 3. Test Title Collision in Unit Report Parsing (Minor)
In `unit`, assertion results are collected into a dictionary keyed by test title:
```python
res = {a["title"]: a["status"] for t in r["testResults"] for a in t["assertionResults"]}
```
If two tests across different test files in the suite share an identical assertion title, later results overwrite earlier ones. While all named `OP1r-*` and `FM1a-*` tests have globally unique names, checking `bad = [f"{a['title']}: {a['status']}" for t in r["testResults"] for a in t["assertionResults"] if a["status"] not in ...]` would avoid relying on title uniqueness across the entire Vitest run.