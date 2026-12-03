# ED1t — cross-family review before freeze (2026-12-03)

Reviewer: deepseek/deepseek-v4-pro via scripts/review-or.py. Bundle: the ED1s → ED1t diff, plan §9 « Map conformance », coherence map §7.

Applied: finding 1 (code-mutants-k runs every vitest folder), finding 5 (new test ED1-K9b: keystrokes typed before admission are never dropped). Findings 2-4 checked: the i18n files are flat key maps (fr.json top-level keys are dotted strings), the prefix match follows the « ID title » convention every ED1 test uses; kept as is.

**Verdict:** accept (the gate correctly encodes plan §9, and the cross‑family review finds no blocking defect).  
Numbered findings follow.

---

1. **minor** – `code-mutants-k` runs vitest on a subset of folders (`src/net`, `src/workspace`, `src/store`, `src/history`, `src/ui/banners`, `src/ui/history`, `src/language`, `src/preview`), whereas the full vitest criterion also covers `src/editor/csv` and `src/ui/sheet`. If any ED1‑K test lives in those two folders the mutant would never execute it, causing a false “survived” failure.  
   **Fix:** either audit that no ED1‑K test resides there and document the restriction, or – more robustly – run the same folder set as the main vitest criterion, relying on `-t "ED1-K"` to keep the runtime short.

2. **minor** – The `map` criterion’s retired‑i18n‑key check scans for `"key"` as a flat substring (e.g. `"file.readOnly"`). If the project’s JSON locale files use nested objects, the exact dotted string will not appear and the check would silently pass.  
   **Fix:** document the assumed flat‑key i18n format and enforce it, or recurse into the JSON structure to find the keys.

3. **minor** – The `map` criterion detects hand‑sliced Automerge URLs by looking for the literal `slice("automerge:".length)`. The check is brittle: if the prefix string changes, the guard becomes a false pass.  
   **Fix:** either add a comment that the regex must track the Automerge URL format, or replace it with a higher‑level check (e.g. ensure all sync‑point parsing goes through a single exported function).

4. **minor** – `code-mutants-k` matches killed tests by prefix + space (`k.startswith(p + " ")`). If a future ED1‑K title omitted the space, the mutant would be marked “survived” even when the intended test failed.  
   **Fix:** document the title format convention (e.g. `ED1‑K1a <description>`) or make the matching boundary‑agnostic (e.g. `k.startswith(p)` plus a word‑boundary check).

5. **minor (design concern)** – Plan §9 K9 drops the opened view the moment the document is admitted. If the local user had unsaved edits in that view, the text could be lost unless the external‑edit flow (K3/K6) intervenes. The K9 test does not exercise the case with local modifications.  
   **Fix:** add a test that proves local edits are preserved (e.g. moved aside) when a file becomes bound while open with unsaved changes, or explicitly document that K3/K6 handles this without data loss. If such a path is missing, a small design update is needed.

6. **informational** – No property from ED1s is weakened. The removed test « ED1 round 3 F1 » is superseded by ED1‑K7a/K7b which verify the same behaviour plus the new free‑name picker; the omitted round‑4 F5 is covered by K7’s Go tests. The README spec check now expects the new wording `TakeTheirs` in line with the retired French strings. The gate’s caps sum (7530 s) respects the new deadline (134 min → 8040 s), and every K item has at least one title‑stated test; the TS‑side mutants faithfully map to the claimed items.
