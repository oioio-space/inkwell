---
status: accepted # accepted by the integrator after the cross-family review of FM1b-4j1's specification and gate
date: 2026-12-20
decision-makers: [integrator]
---

# The repo message decoder's executable model is a parser differential, as for the document URL (ADR 0051)

## Context and problem

Block FM1b-4j (plan `docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md`) gives peer repo messages one decoder per
language in the protocol module (`parseRepoMessage` of `@inkwell/protocol`, `repo.Decode` of `protocol/repo`), which
the app calls instead of its own copy (`frontend/src/net/admission.ts`). The plan's §0 counts fifteen points where the
app's copy and the reference read the same bytes differently (D1-D15): the presence `file` channel, the snapshot's
key count, one bad key filtered and the map re-encoded, lengths in UTF-16 units against UTF-8 bytes, a hidden-character
rule that follows each engine's Unicode tables, open against closed `__present` maps, `!` keys, the `documentId`
alphabet, which types are held as undecided (AH-1). Spec §9.5 now fixes the presence schema (PF-1 to PF-5, the pinned
set H). Point 9 of `docs/protocol/README.md` asks for a TLA+ or Alloy model with mutants wherever there is state or
concurrency, and otherwise the reason in an ADR. [ADR 0051](0051-document-url-parser-differential.md) gave that reason
for the document-URL grammar only; this ADR extends it to the repo message schema.

## Decision drivers

- The defect class is a parser differential (LangSec): two decoders that accept different sets of byte strings, or
  read different values from the same bytes. It is not an interleaving.
- The decoder is a total function of (bytes, context): the context (authenticated sender, receiver, admission
  predicate, whether the admitted set is known) is an input, not state the decoder keeps. The stateful parts around it
  (epochs §9.3, the hold AH-1 to AH-6, budgets) stay in the adapter and are already modelled
  (`docs/protocol/tla/AdmissionHold.tla`, `docs/protocol/tla/NoSilentLoss.tla`).
- AH-1 applied as written makes fewer message kinds undecidable (`history-page` is no longer held by the app);
  `AdmissionHold.tla` is type-agnostic, so the new behaviour is a subset of the modelled ones.
- Rule 16 of the method: each assertion at the cheapest layer that keeps its class of defect.

## Considered options

- **A TLA+ or Alloy model of the schema.** Alloy could state « closed map, at most four keys, `file` matches the node
  grammar », but it abstracts away what actually diverged (CBOR encodings, UTF-8 against UTF-16 lengths, Unicode
  ranges, key order and duplicates); TLA+ has no state to explore. Its mutants would mutate the model, never the two
  decoders that disagree.
- **Extending `AdmissionHold.tla` with message kinds.** The model already treats a message as an opaque decidable or
  undecidable item; adding kinds proves that fewer held kinds still satisfy its properties, which a subset of
  behaviours already implies.
- **Generating both decoders from the CDDL.** No maintained generator emits validating TypeScript and Go (zcbor: C
  only; cddl-codegen: Rust/WASM; cddl2ts: types without validation; cddlc: « do not use in production »;
  draft-jod-cbor-codegen: an individual draft). Running Go's decoder in the webview as WASM would leave one
  implementation, losing the second independent reading the differential and ADR 0034's P-VEC rely on, and would add
  a copy per message across the JS-WASM boundary and a `wasm-unsafe-eval` CSP.
- **A parser differential over independent implementations, with property tests, Go fuzzing and code mutants
  (chosen).**

## Decision

Chosen: the parser differential, as in ADR 0051, because it tests the defect class on the decoders that ship. Its
parts:

1. Three implementations written from the spec text agree on every `repo_message` vector of
   `protocol/vectors/repo.json`: Go (`protocol/repo`), the generator's own decoder
   (`protocol/cmd/repo-vectors/main.cjs`, its own deterministic encoder and validity profile), and the TS reference
   (`@inkwell/protocol`). The vectors gain the presence cases of spec §9.5 (`file` as a node id, a path refused, the
   edges of each range of H, ZWJ and ZWNJ accepted, extra and `!` keys, UTF-8 lengths) and the undecided cases of
   AH-1 (draft: `docs/plans/drafts/fm1b4j1/vectors.md`).
2. One conformance step for both languages (`protocol/vectors/step.json`), and a registry in which every decoder of
   the corpus has a TS check or a ledger entry naming its block: no vector is skipped by a lower default.
3. fast-check, six fixed seeds: `parseRepoMessage` never throws and gives `decodeRepoMessage`'s verdict; in FM1b-4j2,
   the app's adapter delivers exactly what the reference accepts and holds exactly its undecided messages, over
   generated messages of every type. This is the TypeScript fuzzer.
4. Go's native fuzzer runs `FuzzRepoMessage`, seeded with the vectors: no panic; an accepted presence obeys PF-1 to
   PF-5.
5. Code mutants (TS and Go catalogues: `file` channel dropped, five keys allowed, ZWJ refused, a range edge of H off by
   one, `history-page` undecided, a bad key filtered instead of refused, the TS step default lowered), each killed by
   its named test; gremlins on `protocol/repo` and `protocol/conformance` at 95 % or more.

### Consequences

- Good: the proof runs on the code that ships, catches a decoder that widens or narrows on a library or engine
  upgrade (H is a pinned list, `protocol/testdata/presence-h.json`, derived by a script from the SHA-256-pinned Unicode 16.0.0 data files and tested against every code point in both languages, not `\p{…}`), and costs seconds.
- Bad: no exhaustive state exploration, which a stateless decoder does not need; H is a table to bump by hand when the
  protocol moves to a newer Unicode version. Should the decoder gain state (a negotiated schema version, a per-peer
  cache that changes verdicts), this decision is to be revisited.

### Confirmation

`gates/FM1b-4j1.toml` (to freeze): `structure` (this ADR present, §9.5 and `repo.cddl` carry PF-1 to PF-5),
`vectors-regen`, `go-protocol`, `go-fuzz`, `vitest-protocol` (FM1b4j-S1, R1, N1, P1), `code-mutants`, `go-mutants`.
`docs/protocol/CHANGES.md` (« Bloc FM1b-4j1 ») cites this ADR for point 9.

## More information

- Parser differentials: Momot, Bratus, Hallberg, Patterson, « The Seven Turrets of Babel », IEEE SecDev 2016,
  https://ieeexplore.ieee.org/document/7839788 ; ADR 0051 (this repo).
- CDDL generators considered: https://github.com/NordicSemiconductor/zcbor , https://github.com/dcSpark/cddl-codegen ,
  https://npmjs.com/package/cddl2ts , https://github.com/HannesKimara/cddlc ,
  https://datatracker.ietf.org/doc/draft-jod-cbor-codegen/
- PRECIS FreeformClass and nicknames (controls and default-ignorable code points disallowed, join controls
  contextual): RFC 8264 §4.3, §9.8, §9.12, §9.13, https://www.rfc-editor.org/rfc/rfc8264.html ; RFC 8266,
  https://www.rfc-editor.org/rfc/rfc8266.html
- Unicode 16.0 `Default_Ignorable_Code_Point`: https://www.unicode.org/Public/16.0.0/ucd/DerivedCoreProperties.txt ;
  `\p{…}` follows the engine's Unicode version: https://developer.mozilla.org/en-US/docs/Web/JavaScript/Guide/Regular_Expressions/Unicode_property_escapes
- Bidirectional spoofing: Trojan Source, CVE-2021-42574, https://trojansource.codes/
- Known-failure ledgers and their staleness: WebKit test262 expectations, https://bugs.webkit.org/show_bug.cgi?id=202429
