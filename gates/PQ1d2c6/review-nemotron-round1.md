## Adversarial review of PQ1d2c6 (spec, model, draft gate), round 1

Reviewer: NVIDIA Nemotron 3 Ultra (`nvidia/nemotron-3-ultra-550b-a55b:free`, OpenRouter through opencode, read-only on the
step-1 worktree), 2026-12-09. Raw findings as returned (tool-call log omitted).

### Spec defects

**1. (Major) TOCTOU between comparison and write — spec requires "avant d'en écrire le premier octet" but not atomicity**  
`docs/protocol/spec.md:3243-3247` (AV-1): "avant d'en écrire le premier octet, l'appareil qui rejoint calcule... et les compare... Égaux : il écrit l'Ask." The spec mandates ordering but not atomicity. The TLA model's `Check` action (lines 116-125) does both atomically. In real code, a gap exists between `AskCheck` and `framing.Write` where the TLS connection could renegotiate or be migrated. Current `internal/invite/flow.go:926-927` writes the Ask immediately with no comparison at all.

**2. (Major) Entry illegible path — spec says "ne connecte rien" but the joiner flow connects first**  
`docs/protocol/spec.md:3256-3257`: "une saisie illisible ne connecte rien et n'envoie rien." Plan §1: `ParseEntry` first, "coded `ask-words-illegible`, nothing connected." But `internal/invite/flow.go:914-948` (`Joiner.call`) opens the lobby stream and writes the request (line 927) *before* any entry parsing. The `AskJoin.svelte` (lines 56-91) calls `Session.Ask` directly with no `verify` phase. The spec's data flow (§ "Data flow (joiner)") says `ParseEntry` → `enter connects`, but the code does the reverse.

**3. (Minor) Short-word exact-match rule could confuse users**  
`docs/protocol/spec.md:3271`: "un mot plus court désigne l'entrée qui lui est égale" — `act` matches only `act` (index 19), not `action` (20). Vector `en-short-not-prefix` tests this. A user typing `act` expecting `action` gets a silent mismatch (indices differ). The spec provides no UX guidance for this.

---

### Model defects

**4. (Major) Model assumes atomic check-and-write; no TOCTOU state**  
`docs/protocol/tla/AskMutual.tla:116-125`: `Check` action computes `match`, `go`, `written`, and updates `asked`/`hreq`/`jst` in one atomic step. No intermediate state where comparison passed but write hasn't occurred. A real implementation has a gap; the model cannot catch a TOCTOU where the connection's proven key changes between check and write.

**5. (Major) Step-8 property binds to current connection's key, not the compared key**  
`docs/protocol/tla/AskMutual.tla:189`: `KeptBindsCompared == kept.bound = jc.key`. Spec §8.9.3 step 8 requires "la clé dont la personne a vérifié les mots (AV-1)". If a retry (IV-5) lands on a different connection (adversary relays), `jc.key` is the new connection's key, but the person's entry was compared against the *first* connection's key. The model's `RecheckOnRetry` (line 61) forces re-check on each attempt, so they coincide *if* the model executes correctly — but the property doesn't express the spec rule directly; it expresses "bound key = current connection's key".

**6. (Minor) Model bounds (MaxTries=3, MaxLoss=2) smaller than spec (RetryAttempts=4)**  
`docs/protocol/tla/AskMutual.cfg:10-11` vs `protocol/invite/decide.go:20` (`RetryAttempts = transport.LobbyRetryAttempts`, value 4). Exhaustive check at lower bounds may miss liveness bugs that appear only at higher bounds (e.g., `JoinEnds` fairness).

---

### Gate defects

**7. (Major) `go-mutants` cap (480 s) not rehearsed; mutation testing on `internal/app` can add 60 s cold build**  
`docs/plans/drafts/pq1d2c6/gate-timings.md`: "go-mutants... not rehearsed... estimate 2-4 min... a cold `internal/app` build can add 60 s". The gate's sum (2320 s = 38.7 min) leaves only 6.3 min margin; an unrehearsed 480 s cap risks timeout.

**8. (Minor) `regression` criterion excludes full `internal/transport/p2p` under `-race` (9 min 50 s timeout)**  
`docs/plans/drafts/pq1d2c6/gate-timings.md`: whole p2p suite under `-race` did not finish. Gate runs only `Lobby|LinkProof|Proven` subset. The full suite runs in `mise run ci` but not in the block gate — a regression in untested p2p code could slip through.

**9. (Minor) `vectors-match-draft` checks exact IDs/expectations but not that generators derive words from spec text (independent runner)**  
`gates/PQ1d2c6.toml:262-264` greps that the independent runner *does not import* `protocol/fingerprint|invite`, but doesn't verify it actually re-implements SHA-256/Argon2id/BIP-39 from the spec. A copy-paste of the reference implementation would pass the grep.

---

### Residual risk claims

**10. (Major) 44-bit grind estimate "30 GPU-years" likely 5-10× too high (actual ~3-6 GPU-years on H100)**  
`docs/plans/2026-12-09-pq1d2c6-mutual-words.md:97-101` and `docs/protocol/spec.md:3297-3299`: estimate assumes memory bandwidth bound (3.35 TB/s ÷ 192 MiB ≈ 17k H/s). Real Argon2id (t=1, m=64 MiB, p=1) on H100 achieves ~100k-200k H/s (hashcat benchmarks), giving 2^44 / 150k ≈ 3.5 GPU-years. The residual is understated; a targeted device can be attacked faster than claimed.

**11. (Minor) Residual (4) "chemin des mots" social engineering acknowledged but not mitigated**  
`docs/protocol/spec.md:3302-3304`: "une personne qui saisit des mots que lui dicte un autre que l'hôte, sans les lire sur son écran, n'est pas protégée." This is inherent to SAS without a commitment round (which was rejected per W104). Correctly documented, not understated.

---

**Ranking:** 4 major, 7 minor.

**Verdict: fix first** — The TOCTOU (1,4), entry-illegible ordering (2), step-8 binding gap (5), and underestimated grind estimate (10) need resolution before freezing the gate.
