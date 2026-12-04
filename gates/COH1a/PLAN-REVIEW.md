## Cross-family review — COH1a

**Verdict:** ACCEPT WITH CHANGES (blocking and major findings must be resolved before gate freeze)

---

### (1) Owners and duplicates
Owners are correctly assigned to the single-responsibility concepts. The duplicate inventories are thorough; slices target all listed copies.  
**Minor concern:** For a8 the set `owned ∪ followed` is central, but “owned” is never defined in the plan. Its scope changes how many files are watched and could surprise an integrator later. *(§1, a8)*

### (2) Slice order and “merge alone” safety
With one exception the order a1–a9 is safe — later slices can rebase onto earlier ones and each coherently unifies one concept.  
**Major:** a8 is gated on FW1 (the file‑watcher overhaul). The list a1…a9 does **not** contain FW1, yet a8’s text says “after FW1”. Merging a8 alone would break `main` because it relies on FW1’s new watcher internals. The plan must either insert FW1 before a8 in the sequence or fold FW1’s changes into a8. *(§3 a8, §4 D5)*

### (3) Soundness of decisions D1–D7
All decisions are sound; the reasoning is backed by references.
- **D2 (base58check in Go):** following the Automerge‑repo reference with stdlib SHA‑256 gives real URL validation; no concern.
- **D3 (file‑tree bounds as protocol rows):** placing bounds in `limits.json` ensures every implementation rejects the same shapes — correct for Byzantine peers. A minor point: the protocol change is mentioned but versioning / mixed‑cluster behaviour is not discussed. *(§4 D3)*
- **D5 (watch only owned∪followed):** matches the intended owner and resource limits. It does **not** miss edits a person expects to see — files that are not open and not owned will be read fresh when opened; real‑time notification for them is unnecessary. *(§4 D5)*
- **D6 (atomic write):** the POSIX recipe (temp+fsync+rename+dir‑fsync) is correctly specified, macOS `F_FULLFSYNC` is accounted for, and unifying the sidecar/fetch writes is the right call. *(§4 D6)*

### (4) Missing gate criteria
The plan defines strict gates: every slice must pass lint, `pregate`, unit tests, `map` scan, and **complete slices** must additionally include vectors, a fuzz target ≥ 60 s, and killed code‑mutants.

**Blocking:**
- **a5 (roles) & a6 (limits) are marked “complete”** but their slice descriptions lack the required fuzz targets (and, for a5, vectors in `protocol/vectors`). Without them the gate cannot prove the peer‑facing rules are robust. The plan must add, for example, `FuzzParseRole` for a5, fuzz on limit‑checking for a6, and the corresponding vectors/code‑mutants. *(§3 a5, a6; §3 preamble)*

**Minor:**
- The `map` pattern list for a5 is not detailed — risk that some duplicate remains unscanned. *(§3 a5)*
- New UI flows introduced in a8 (external‑edit toast) and a9 (Insert menu / Problems text read) have existing e2e specs listed, but the plan does not explicitly require **new** e2e tests for these flows. The touched screens might not be fully covered by the legacy specs. *(§2, §3 a8/a9)*

---

### Required changes for ACCEPT
1. **a5, a6:** Specify the missing fuzz targets (and vectors for a5); add them to the gate criteria.
2. **a8 sequence:** Insert FW1 before a8 in the slice order, or declare that a8 will absorb the FW1 changes.
3. **Clarify “owned”** in a8’s watcher set definition (minor, but removes ambiguity).
4. **Confirm new e2e tests** for a8 and a9 UI interactions, or justify why existing specs are sufficient.

With these adjustments the plan is ready for freeze.
