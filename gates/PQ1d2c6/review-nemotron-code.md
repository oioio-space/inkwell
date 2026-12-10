## Major Findings

1. **Verdict cache in `askcheck.go` omits connection identity from key — stale verdicts on connection migration**  
   `internal/invite/askcheck.go:37-51` — `verdictKey` hashes only `(host, provenKey, entry)`. A peer can have multiple QUIC connections proving the *same* ML-DSA key (same `provenKey`). If connection A is used for attempt 1 (cache populated), then connection A migrates/closes and connection B (same `provenKey`) is used for retry, the cache returns the attempt-1 verdict without re-comparing. Spec AV-1 requires "each IV-5 retry compares again on its own connection". The cache defeats this when connections share a proven key. The gate's `TestAskRetryRechecks` (G5) mutates `provenKey` to `nil`, not same-key-different-connection.

2. **Step 8 bypass for Redeem — no binding of ticket host to pinned key in Welcome**  
   `protocol/invite/welcome2.go:214-222` — `checkJoiner` skips step 8 when `j.Host == nil` (Redeem path). `internal/invite/flow.go:1041-1063` (`Joiner.check`) verifies the host is admin but **does not check** that `l.BoundKey(hostKey) == ticket.HostKeySHA256`. A quantum forger holding the host's Ed25519 key but not its ML-DSA key could pass link proof (impossible, link proof requires ML-DSA), but a malicious host serving a Welcome where it is admin under a *different* ML-DSA key than the ticket pins would be accepted. The ticket pin (§8.3) is only enforced at link proof, not at Welcome verification.

3. **Parser divergence: NFD combining marks act as separators, not "letters outside a-z"**  
   `protocol/fingerprint/entry.go:63-66`, `frontend/packages/protocol/src/entry.ts:40-43`, `protocol/cmd/vectors/lobby2_test.go:254-255` — All three parsers split on `!IsLetter && !IsDigit`. Combining marks (Mn, e.g., U+0301) are neither L* nor Nd, so they **separate words**. Input `"cafe\u0301 maid patient cushion"` → tokens `["cafe", "maid", "patient", "cushion"]` → reads as `"cafe"` (index 280). The spec says "a word that keeps a digit or a letter outside a-z is illegible" but the combining mark is *not kept* — it becomes a separator. Vectors don't test NFD. A user typing "café" in NFD gets silent acceptance of "cafe".

4. **Redundant `ParseEntry` calls — Argon2id computed 3× on cache miss, 1× on cache hit**  
   `internal/invite/askcheck.go:56` calls `p.CheckEntry` → `ParseEntry`; `protocol/invite/ask.go:44` `AskCheck` calls `readEntry` → `ParseEntry`; cache stores only the error, not parsed indices. On cache hit, `CheckEntry` still runs (line 56). Argon2id (64 MiB, ~55 ms) is wasted.

## Minor Findings

5. **Verdict cache is package-global with no encapsulation**  
   `internal/invite/askcheck.go:30-34` — `verdicts` struct visible to entire package; no test for LRU eviction (gate doesn't cover cache eviction).

6. **Independent runner in `protocol/cmd/vectors/lobby2_test.go` uses O(n) linear search**  
   Lines 267-271 — `refEntry` scans 2048-word list per token instead of map lookup. Test-only, but masks parser divergence risk.

7. **`strings.FieldsFuncSeq` requires Go 1.23+**  
   `protocol/fingerprint/entry.go:63` — Version dependency not declared.

8. **TS parser uses lexicographic string comparison for ASCII range check**  
   `frontend/packages/protocol/src/entry.ts:42` — `c >= "A" && c <= "Z"` compares UTF-16 code units. Correct for ASCII, but non-BMP characters split into surrogates by `[...t]`; each surrogate > "Z", so not lowered, caught by `/[^a-z]/`. Consistent with Go but fragile.

9. **E2E test flakiness acknowledged**  
   `gates/PQ1d2c6.toml:633` — Single WebKit run (`--retries=0`), mDNS timing on loopback LAN.

10. **Mutant G6 killed by `ac-forger` corpus, not by `TestAskComparesBeforeWrite` alone**  
    `internal/invite/pq1d2c6.mutants.toml:46` — G6 replaces `provenKey` with fixed key. `TestAskComparesBeforeWrite` uses honest keys; only the corpus vector `ac-forger` (wrong key) kills it. The test name suggests it tests comparison ordering, not key correctness.

---

**merge**
