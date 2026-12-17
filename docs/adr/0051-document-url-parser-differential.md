---
status: accepted # by the cross-family specification review of FM1b-4f4 (Codex, round 2, 2026-12-17)
date: 2026-12-17
decision-makers: [integrator]
---

# The document-URL grammar's executable model is a parser differential, not TLA+ or Alloy

## Context and problem

Block FM1b-4f4 (plan `docs/plans/2026-12-17-fm1b4f4-admission-bounds.md`) gives the protocol one document-URL grammar
(spec §9.2.4, rules DU-1 to DU-4): a URL is `automerge:` and the base58check of exactly 16 bytes (the encoded id has 21
to 28 characters, so the URL has 31 to 38); a G node or variant URL may add `#heads` up to 160 characters in all. Ten
readers in Go and TypeScript applied six different rules before it. Point 9 of `docs/protocol/README.md` requires a
formal model (TLA+ or Alloy, with mutants) wherever there is state or concurrency, and otherwise the reason in an ADR.
This is that reason, and the record of the model the block uses instead.

## Decision drivers

- The defect class is a disagreement between parsers of the same string (LangSec « parser differential »), not an
  interleaving: what must be proved is that every reader accepts exactly the same set of strings.
- The grammar is a total function of one string: no state, no message order, no time, no concurrency.
- The one stateful caller, `AdmittedSet.setRoot`, gains only a precondition (a parsed `RootRef`); a refused URL makes
  no transition.
- Rule 16 of the method: each assertion at the cheapest layer that keeps its class of defect.

## Considered options

- **A TLA+ or Alloy model of the grammar.** An Alloy model of strings and base58 arithmetic would abstract away exactly
  what fails (the alphabet, leading zero bytes, the double SHA-256 checksum, lengths); TLA+ has no state to explore.
  Its mutants could only be mutants of the model, never of the parsers that disagree.
- **Extend `AdmissionHold.tla` with malformed roots.** A refused URL is a stuttering step there: the model already takes
  `setRoot` as one atomic action admitting the root, an assumption the code now meets by type (`setRoot(root: RootRef)`
  parses nothing). The extension would add states and prove nothing new.
- **A parser differential over independent implementations, with fast-check, Go fuzzing and code mutants (chosen).**

## Decision

Chosen: the parser differential, because it tests the defect class directly, on the real parsers, at the cost of
seconds. Its parts:

1. Three implementations written from the spec text alone agree on every vector of `protocol/vectors/docurl.json` and
   on the handshake vectors of `repo.json`: Go (`protocol.ParseDocumentURL`, `ParseNodeURL`), the Node generators
   (`node:crypto` and their own base58), and the gate's Python reading of DU-1/DU-2, which also checks that each vector
   is the case its name says. The TS owner (`parseDocumentUrl`, `parseNodeUrl`, on `bs58check`) runs the same vectors.
2. fast-check compares the TS owner with an oracle built on automerge-repo 2.5.6's own parser (the URL's consumer)
   plus DU's size and length rules, over arbitrary strings and structured near-misses (FM1b4f4-P1, P2; the app's
   handshake parser against the reference, A2), six fixed seeds each. This is also the TypeScript fuzzer.
3. Go's native fuzzer runs `FuzzDocumentURL` (60 s per gate run): no panic; an accepted URL is ASCII, within its
   bounds, re-encodes to itself and carries a valid checksum.
4. Code mutants (nine TS, seven Go), each killed by its named test; the vectors themselves are pinned by the gate.

### Consequences

- Good: the proof runs on the code that ships, catches a widened grammar on a library upgrade (automerge-repo 2.6's
  `automerge:<id>/path#heads` is a vector), and costs seconds.
- Bad: no exhaustive state exploration, which a stateless grammar does not need; were the grammar to gain state (a
  negotiated version, a cache with eviction semantics on the wire), this decision is to be revisited.

### Confirmation

`gates/FM1b-4f4.toml`: `structure` (the Python reference over every vector, this ADR present), `vectors-regen`,
`go-protocol`, `go-fuzz`, `vitest` (V1, P1, P2, A1, A2, B1 and the named tests), `code-mutants`, `go-mutants`.
`docs/protocol/CHANGES.md` (« Bloc FM1b-4f4 ») cites this ADR for point 9.

## More information

- LangSec, parser differentials: Momot, Bratus, Hallberg, Patterson, « The Seven Turrets of Babel », IEEE SecDev 2016,
  https://ieeexplore.ieee.org/document/7839788 ; Bratus et al., ;login: winter 2020,
  https://www.usenix.org/system/files/login/articles/login_winter20_06_bratus.pdf
- Property-based testing: https://fast-check.dev/ ; Go fuzzing: https://go.dev/doc/security/fuzz/
- Revisit if the URL grammar becomes negotiated or versioned on the wire.
