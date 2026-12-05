**Specification review — inkwell PQ1e / spec §8.4 (French)**  

I reviewed the specification for confidentiality, authentication, downgrade, replay, DoS, error oracles, ambiguity for independent implementers, and whether the acceptance gate misses criteria that would prove the implementation matches the spec.

The protocol is sound: the ticket is protected by a hybrid post‑quantum KEM **inside** the magic‑wormhole SPAKE2 channel, transcript binding prevents cross‑session confusion, bounds and timers limit DoS surface, and the two stated residual risks (real‑time SPAKE2 break, public‑server code burning) are explicitly documented. The formal model backs the state machine properties.  

However, two points would cause interop failures or block an independent implementer, and minor clarifications would improve the spec.

---

### Findings

#### 1. [Major] SPAKE2 implementation deviation not captured in the normative reference  
**§8.4.1, §8.4.6 (interop)**  
The spec points to `python-spake2 0.9` as the reference for the SPAKE2 key derivation, but the actual wire protocol uses `gospake2` (as bundled in `wormhole-william`), which encodes roughly one curve point in 256 on 31 bytes instead of 32. The resulting shared key `K` therefore differs from the standard python‑spake2 computation ~1/256 of the time.  
The interop note in §8.4.6 records this as “sans effet entre appareils inkwell”, but an implementer who follows the spec’s reference literally will produce incompatible messages and see unexplained `ErrWrongCode` failures. The spec **must** state that the required behaviour is the one from the internal copy of `gospake2` (commit `f4634821` of `wormhole-william`, or later if upstream merges it) and either describe the encoding difference or pin the exact dependency.

#### 2. [Major] Missing word list for the invitation code  
**§8.4.1 (code format)**  
The code consists of a nameplate and “trois mots de la liste PGP de magic-wormhole (256 mots pairs et 256 impairs, en alternance)”. Neither the list nor a precise reference (repository path, commit, or a copy) is provided. An implementer cannot generate or validate codes without the exact list. The spec must include the list (or a stable, version‑pinned pointer) so that every implementation uses the same word set and alternation rule.

#### 3. [Minor] Premature peer locking enables a trivial DoS race  
**§8.4.1 (“Le côté du pair”), §8.4.3**  
Both host and joiner lock onto the peer side as soon as the first **well‑formed** `pake` arrives from any other side (even without knowing the code). An attacker who can connect to the mailbox (e.g., by observing the nameplate) can send a syntactically correct `pake` before the legitimate peer; the host then ignores the real joiner’s messages and the code is consumed. Although the single‑use code already permits DoS by anyone who claims the nameplate, this design makes the race deterministic in favour of the first `pake`. The spec could acknowledge this trade‑off more explicitly, or consider requiring the version‑exchange key confirmation before committing to a peer. (Not a protocol flaw, but a robustness note for readers.)

#### 4. [Minor] Ambiguous “refusé par SPAKE2” condition  
**§8.4.2, §8.4.4 (pake malformed)**  
The malformed‑`pake` criteria include “refusé par SPAKE2”. Standard SPAKE2 does not reject a message at the key‑derivation step; it always produces some `K`. It is unclear what implementer‑visible check is intended here (e.g., rejecting the identity element, or an internal library error). This phrase should be clarified or removed if the other structural checks (length, `m[0]=0x53`, `m != m_own`) already cover all invalid inputs.

---

### Observations on the acceptance gate

- The gate is thorough: it freezes test vectors, runs conformance and fuzz tests, applies semantic mutants, and verifies the TLA+ model.  
- One potential gap: the spec mandates that the host reject an `X25519` public key that yields a zero shared secret (§8.4.2). The listed named tests do not include an explicit test for this check. If the `invite_v2_key` vectors do not contain a low‑order point, a dedicated test should be added; otherwise the implementation might accidentally accept such keys. (The gate’s vector‑enforcement may already cover it—worth a double‑check.)

---

### Conclusion

The protocol is well‑designed for its stated goals and the residual risks are acceptable. The two major findings are **spec‑clarity** issues that would prevent an independent, interoperable implementation; they should be fixed before freezing. The minor points are editorial improvements.

**Verdict: ACCEPT WITH CHANGES** (address findings 1 and 2).
