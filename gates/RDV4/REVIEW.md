# RDV4 — blind reviews (Codex and the other families out of quota: Claude Opus, blind worker)

## Specification

Three rounds before the freeze (full report: scratch `rdv4-spec-review/report.md`; findings summarized here).
Round 1 REJECT, five must-fix, all verified against the libraries then applied: a parsable hostile address
(dns/sni/ip6zone values are free bytes except « / ») now reaches the dial in RDV4-1 with exact pinned texts; the
dial causes are a pinned closed list (dialClass, unit-tested, mutants C1-C5, and the dead errors.ErrUnsupported
branch replaced by errors.Is on swarm.ErrNoTransport); the dial wrap prints the decoded id and parseID's canonical
round-trip is cited and tested (RDV4-8); spec §8.4.4 states the chain rule (the typed cause reachable, its text
never written) instead of contradicting the frozen tests; the frame's reason is a json.RawMessage so a non-string
or missing member keeps the constant (tests number/object/absent/other_frame, mutant F6). Round 2 REJECT, one
must-fix: parseAddr printed the ticket-named peer raw — bounded through boundAddr, two exact-text cases (a quoted
canonical foreign id, a 300-byte identity-multihash id giving the placeholder), mutant P4, a structure literal.
Round 3 ACCEPT; R3-1 (the spec sentence admitted quoting the expected id, which the tests pin unquoted) applied
verbatim, with the gate's matching strings; R3-2 nits applied (the huge id checked against every chain text,
go mod tidy marking go-multihash direct).

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus 5.6, effort high), rounds 1-3, 2026-12-23

## Code

One round on the witness diff (node.go, mailbox.go, go.mod, the guard-tag removal, the committed catalogue),
blind, after the freeze. No must-fix. One SHOULD applied: parseAddr's doc comment, stranded above errBadAddr by
the edit, moved back above the function (no mutant anchor or structure literal touched). One NIT acknowledged:
boundDial omits the DialError's own top cause when per-address errors exist — as the plan specifies.

Verdict: ACCEPT
Reviewer: blind Orca worker (Claude Opus 5.6, effort medium), 2026-12-23
