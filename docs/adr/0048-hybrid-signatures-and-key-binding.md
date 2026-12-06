---
status: proposed
date: 2026-12-06
decision-makers: [Mathieu]
---

# Hybrid signatures (RFC 10073 composite ML-DSA-65 + Ed25519) with an algorithm byte, and member lists hybrid from their genesis: a device's ML-DSA key is carried by the op that admits it

## Context and problem

The user decided on 2026-12-05 (`docs/design/decisions-utilisatrice.md`) that every key exchange and every signature
is hybrid: the classical algorithm and its NIST post-quantum standard together. PQ1a, PQ1b and PQ1e made the key
exchanges hybrid. Signatures were Ed25519 only (spec §3.3): a quantum computer that breaks Ed25519 would let anyone sign
as any device, forge member-list ops (§4.1) and attestations (§4.3), and take over a project. Plan:
`docs/plans/2026-12-05-pq1-post-quantum.md`, slice PQ1c.

Three questions: (1) how to combine ML-DSA and Ed25519, naming the algorithm so it can change again without a downgrade
path; (2) a device is its Ed25519 key (PeerID, seniority, roles), and libp2p has no post-quantum identity (specs issues
#710, #711); (3) how a member list moves from classical to hybrid signatures.

### Two rejected rounds: mixing classical and hybrid ops in one list

Both earlier designs kept existing classical lists and migrated them; both were reviewed by two other model families
(Gemini, DeepSeek; files `review-pq1c-*.md` of the integrator's scratchpad, 2026-12-06):

- **Round 1** (self-authored `Bind` op in the list graph; D-1 « a classical op of a bound key counts only if it
  precedes every binding »; F-1 « two bindings freeze the key »): rejected (Gemini reject, DeepSeek accept with
  changes). A backdated or concurrent Bind retroactively voided committed ops (re-admitting removed members, cascading
  through Add chains, rolling a v1 creator back to an empty list); a frozen senior admin could never be removed; any
  member could exhaust the 1024-op list with concurrent Binds; the `format` policy op deadlocked with born-hybrid
  policy ops; a frontier-only Welcome broke the lobby's verification.
- **Round 2** (bindings as flat objects in a SET 6; admin checkpoint ops sealing bindings and the classical history;
  effective binding by the most senior sealer): DeepSeek accept, Gemini accept with changes but 4 blocking and 5 major
  findings — a single Byzantine writer could split or deadlock set 6's bounded storage; a fixed-point paradox between
  the seal and §4.9 rule 3(b) for a concurrent classical exit; a later admin's first checkpoint could resurrect classical
  ops; a senior's late seal could override a key's self-seal retroactively; an ex-admin could bloat set 6 past the
  Welcome's bound; contradictions on the `sigalg` offset and on the v3 creator's checkpoint.

Every finding came from the same cause: two signature regimes in one list, and rules to say which op belongs to which.
Per method v2 rule 3, after two review rounds this called for a design decision, not more rules.

## Decision drivers

- The user's decisions: hybrid signatures (2026-12-05); **no mixing at all** (2026-12-06): every member list hybrid from
  its genesis, classical lists and ops refused; a wire break is acceptable (no published release; her test projects
  will be re-created).
- Reuse a standard with test vectors (spec §22, N15).
- Keep the fold of §4.9 unchanged; keep the rules few enough to state, model and implement without ambiguity.
- Threat model: fully Byzantine writers, trusted admins in place (§17), plus a future quantum adversary that forges
  Ed25519 but not ML-DSA.

## Considered options

**Signature construction.** A1 RFC 10073 composite `COMPSIG-MLDSA65-Ed25519-SHA512`, our domain as context (chosen:
standards track, Appendix E vectors, weak non-separability, both halves in Go 1.27, verified here against Appendix E);
A2 two independent signatures (no Label binding, strippable); A3 ML-DSA-65 alone (not hybrid); A4 ML-DSA-87 (+1.3 KB);
A5 FN-DSA (FIPS 206 not final); A6 research non-separable schemes (Silithium, ePrint 2025/2059).

**Algorithm identification.** B1 `sigalg u8`, second byte of every new object, inside the signed bytes, registry §20.10
(chosen: RFC 7696 §2.1, §2.4); B2 one object version per algorithm; B3 COSE_Sign1 (a second envelope, spec §22).

**Identity.** C1 keep the Ed25519 key and add an ML-DSA-65 key (chosen); C2 re-key every device under a composite key
(PeerID lost); C3 wait for libp2p post-quantum identities.

**Where the ML-DSA key is bound, and how lists become hybrid.**
- M1 round 1: a self-authored Bind op in the list, classical history voided relative to it (rejected, above).
- M2 round 2: flat binding objects sealed by admin checkpoints (rejected, above).
- **M3 no mixing: a v3 genesis; every op composite; the device's ML-DSA key carried by the op that admits it (the
  genesis for the creator, an Add for the others) and bound by that admin-signed op; classical ops and lists refused**
  (chosen, the user's decision).

**Proof of possession in the Add.** P1 none (chosen: the joiner's key comes in its lobby request, over a link that
the hybrid key exchange encrypts but Ed25519 authenticates — PQ1e seals only the ticket, host to joiner, not the
request; the admin answers for the key as for the role it grants; a proof signed by the device adds nothing against an
Ed25519 forger, who would sign it under its own ML-DSA key; the real fix is post-quantum authentication of the host:
PQ1d2 pins SHA-256 of the host's ML-DSA key in the v2 ticket, PQ1f authenticates links); P2 the device's composite
signature over (ProjectID, key) in the Add (+3373 B per Add, no gain against the adversary that matters).

**Welcome.** J1 frontier only (unverifiable, rejected by both reviews); **J3 the full list streamed op by op under a
measured bound** (chosen: the joiner verifies everything as today).

## Decision

Chosen: **A1 + B1 + C1 + M3 + P1 + J3**. Normative text: spec §3.5, §4.11, §4.12; model
`docs/protocol/alloy/KeyBinding.als`.

1. **`sigalg`** (§3.5, §20.10): 1 = Ed25519 (never written), 2 = composite; second byte of every new object, inside the
   signed bytes; 0 or 1 is malformed, an unassigned value makes the object ignored before anything else is read. Context
   `"inkwell/" ‖ domain ‖ "/v2"`; the Ed25519 half keeps the exact verdict of §3.2-§3.3.
2. **Op v3** (§4.11.1): the v2 fields, `sigalg` second, and `key` (the subject's ML-DSA-65 key) in the genesis and in
   every Add; ≤ 16 384 bytes.
3. **Rules** (§4.11.3): **R-0** only composite ops, a v1/v2 op is malformed; `boundKey(S, K)` is the one key that the
   admissions of K **standing in S** (§4.9 rule 3 on S) carry, without those a standing Remove of K follows; **K-1** an
   op is verified under `boundKey(past(o), author)`, refused if it does not exist (a removed admin's Add binds nothing,
   round-3 review B1); **K-2** an Add carrying another key than `boundKey(past(add), K)` is refused, and a standing
   Remove clears it, so a device may come back under the same PeerID with a new key (B2); a SetRole needs a bound key.
   An op whose parents are missing is verified under `boundKey(current list, author)` before it is buffered, else
   dropped (as §12 and `protocol/trust` do). The fold of §4.9 is unchanged. No binding object, no checkpoint, no freeze,
   no seniority rule.
4. **Attestations** (§4.12): version 2 only, under the signer's bound key.
5. **Compatibility** (§4.11.5, §4.11.7, §1.4.4): v3 replaces v1/v2 inside `core/2`, with no optional capability (a
   security rule is not negotiated, §5.4) and no major bump (no published release; PQ1b and PQ1e already cut old
   nodes); on the wire a v1/v2 op is malformed (violation); on disk a v1/v2 list is refused with a clear message
   (« liste classique : projet à recréer »). The Welcome carries the full list, streamed op by op under `/inkwell/lobby/2.0.0`
   (PQ1d2), ≤ 16 MiB.

**Deviation from RFC 10073 §3.1 and §9.3** (component keys must not be reused): the Ed25519 half is the identity key,
which also signs the libp2p TLS certificate (`"libp2p-tls-handshake:" ‖ …`) and, until PQ1d2, legacy objects
(`"inkwell/" ‖ d ‖ "/v1" ‖ 0x00 ‖ …`). The message families start with prefixes none of which is a prefix of another, so
an Ed25519 signature of one never verifies in another (RFC 10073 §9.4); a stripped half is evidence of the composite and
never a valid v1 signature (vectors `composite-ed25519-half-over-m-prime`, `composite-ed25519-half-not-v1`); and a list
accepts no classical op (R-0). Reason: C1.

### Review items of round 2, and their fate

| Item (Gemini round 2) | Answer |
|---|---|
| Blocking 1, set 6 split or deadlock by a Byzantine writer | no set 6 |
| Blocking 2, seal vs §4.9 rule 3(b) fixed point | no seal; §4.9 unchanged |
| Blocking 3, `sigalg` offset in attestation v2 | `sigalg` is the second byte everywhere, §4.12 aligned |
| Blocking 4, v3 creator's checkpoint | no checkpoint; the genesis carries the creator's key |
| Major 5-6, resurrection, retroactive senior seal | no mixing, nothing to resurrect or seal |
| Major 7, ex-admin bloats set 6 past the Welcome bound | no set 6; Welcome bound recomputed on the list alone |
| Major 8, Welcome ordering and validation | op by op in causal order, each verified as read (§4.11.7; wire format in PQ1d2) |
| Major 9, model scope and omitted rules | the model now has three rules and checks them at scope 5 |

### Review items of round 3 (Gemini accept with changes, DeepSeek accept), applied

B1 binding over standing admissions only (`RemovedAdminBindsNothing`, mutant « over all stored admissions »); B2 a
standing Remove clears the binding (`ReadmittedWithNewKey`, `NoImpersonation` still holds); M1 signature checked before
an op is buffered; M2 the lobby request's Ed25519-only authentication stated as a residual, host key pinning planned in
PQ1d2; M3 `boundKey` defined normatively; M4 v1/v2 malformed on the wire, v3 inside `core/2`; minors: no SetRole without
a bound key, `seen` lists required on cuts, Welcome aborts on any refused op and the joiner checks its own key, IV-8
recalibration in PQ1d2, §3.3 verdict applied to `M'` without the v1 prefix, `author_key_hex` is the ML-DSA key.

### Consequences

- Good: the rules fit in three lines; every op of a device admitted with its own key is that device's, even against a
  quantum adversary (`NoImpersonation`); no classical op is ever stored (`NoClassical`); a device's key never changes
  (`OneKeyPerDevice`); no retroactivity, freeze, deadlock or extra set exists to attack.
- Less good, **a wire break**: existing lists are refused and projects must be re-created (accepted by the user; no
  published release synchronises).
- Less good, **sizes** (spec §16, `protocol/testdata/limits.json`: `MaxOpV3Bytes` 16 384, `MaxAttestationV2Bytes` 8192,
  `CompositeSignatureBytes` 3373, `BoundKeyBytes` 1952, `MaxWelcomeV2Bytes` 16 MiB, `MaxWelcomeV2ObjectBytes` 16 384): an
  op grows from ≈ 200 B to ≈ 3.5 KiB, an Add to ≈ 5.5 KiB (at most 11 714 B), a sealed list of 1024 ops to ≈ 3.5 MiB
  (worst 12 MB); the Welcome ≈ 1 MB for 64 devices and 200 ops, streamed (PQ1d2).
- Less good, **CPU** (measured for the plan, Go 1.27.4, indicative): composite sign ≈ 450 µs, verify ≈ 160 µs, against
  33 µs for Ed25519; a sealed list ≈ 165 ms to verify, hence a verdict cache by op hash (PQ1d2).
- **Residuals** (§4.11.6): (1) an admin that writes a key the device does not hold (a mistaken invitation, or a joiner's
  request hijacked by breaking the invitation channel, §8.4.6) lets that key's holder sign as the device until it is
  removed (`MisboundKeySigns`); (2) two concurrent admissions of one device with different keys make every op of it that
  sees both refused: remove and re-admit, possibly with a new key (`ConflictRefused`, `ReadmittedWithNewKey`); (3)
  links, hence the lobby host that receives a newcomer's key, stay Ed25519-authenticated until PQ1d2 (host ML-DSA key
  pinned in the v2 ticket) and PQ1f; change signatures follow G12's slice.

### Confirmation

- Spec §1.4.4, §3.5, §4.11 (ten points), §4.12, §6.1, §16.1 row, §17, §20.10, §21, §22, §23; `CHANGES.md` « Bloc PQ1c ».
- Model `KeyBinding.als` (scope 5): checks `NoImpersonation`, `NoClassical`, `OneKeyPerDevice`,
  `RemovedAdminBindsNothing`; four satisfiable
  explorations; five mutants caught (`scripts/alloy_check.py`, README).
- Vectors `protocol/vectors/hybrid.json` (proposed), an independent reference runner (`hybrid_test.go`) and its own
  mutants (gate criterion `runner-mutants`), RFC 10073 Appendix E.
- Gate `gates/PQ1c.toml`; the codecs come with PQ1d1 (`protocol/sig`) and PQ1d2 (`protocol/trust` v3, Welcome v2,
  lobby key request), whose gates enforce these vectors.

## More information

Sources (read 2026-12-05 and 2026-12-06):
- RFC 10073 (Nov 2026), Composite ML-DSA: §2.2, §3.2-§3.3, §4, §9.2-§9.4, Appendix E,
  <https://www.rfc-editor.org/rfc/rfc10073.html>.
- FIPS 204, ML-DSA, <https://nvlpubs.nist.gov/nistpubs/FIPS/NIST.FIPS.204.pdf>; Go 1.27 `crypto/mldsa`.
- NIST IR 8547 final (2026-10-27): Ed25519 deprecated after 2030, disallowed after 2035,
  <https://nvlpubs.nist.gov/nistpubs/ir/2026/NIST.IR.8547.pdf>; summaries
  <https://www.helpnetsecurity.com/2026/10/28/nist-post-quantum-cryptography-migration-roadmap/>,
  <https://postquantum.com/security-pqc/nist-ir-8547-final/>.
- ANSSI, follow-up position paper on post-quantum cryptography (Dec 2023),
  <https://cyber.gouv.fr/sites/default/files/document/follow_up_position_paper_on_post_quantum_cryptography.pdf>.
- BSI TR-02102-1 (hybrid, category 3 or 5), <https://postquantum.com/security-pqc/bsi-tr-02102-cryptographic-guideline-update/>.
- RFC 7696 (BCP 201), algorithm agility, §2.1, §2.4, <https://www.rfc-editor.org/rfc/rfc7696.html>.
- libp2p specs issues #710, #711, <https://github.com/libp2p/specs/issues/711>.
- Silithium, IACR ePrint 2025/2059, <https://eprint.iacr.org/2025/2059>.

Re-examine when: libp2p gains post-quantum identities (C2); FIPS 206 is final (a smaller `sigalg`); ML-DSA weakens (a new
`sigalg` and new lists, not a mixed list).
