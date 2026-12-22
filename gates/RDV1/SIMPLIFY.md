Reviewer: Claude Opus 5.5 (worker)

# RDV1 /simplify

Scope: the RDV1 implementation diff against HEAD 4a4dd53b (`internal/invite/mailbox.go`: `rendezvousClient`, the
dial's options and the 3xx case; `internal/invite/rdv1_test.go`: the freeze guard removed, one comment reflowed).
Angles: reuse, simplification, efficiency, altitude; skills go-style-guide, vuln-guard, secret-guard. The code is the
plan's « Fix » word for word; every mutant anchor of `rdv1.mutants.toml` (R1-R7) is still found exactly once.

## Applied

- [done] `dialMailbox`, the 3xx case: the trailing comment « Location is not ours to say » becomes « its Location is
  never quoted », which states the rule (spec §8.4.4, RDV1-3) instead of hinting at it. The R6 anchor covers only the
  `case` expression and still matches once.
- [done] Integrator, at `done`: `internal/invite/rdv1.mutants.toml` lacked the `file` key that every code mutant
  catalogue carries (`scripts/code_mutants.py --check`, run by `lint:mutants`), so the repository-wide replay check
  failed on its seven entries. Each entry now names `internal/invite/mailbox.go`, the file the frozen go-mutants
  criterion already mutates; the criterion ignores the key, so its verdict is unchanged. The freeze did not run that
  check: the same gap FR1 closes by rehearsing a freeze on the machine.

## Set aside

- [obsolete: the only other redirect policy, `internal/sidecar/fetch/fetch.go:205`, re-checks each hop against a
  pinned host; RDV1 refuses every hop, and the plan rejects per-hop re-checking (mutant R3)] a shared « no redirect »
  client helper. One dial site (criterion structure) does not justify a shared package.
- [obsolete: one division, read once per dial, and the same predicate `net/http` uses for redirects] spelling the 3xx
  test as `resp.StatusCode >= 300 && resp.StatusCode < 400`; `/100 == 3` is shorter and is mutant R6's anchor.
- [obsolete: the 142-column line 137 (the bind `send`) predates the diff; not in scope] line length.
- Server bytes in the other handshake errors (`%v` of the library error) → RDV2, already filed in `PROGRESS.md`.

## Verified

- [done] Reuse: no helper in `cmd/` or `internal/` builds a non-following `http.Client` (grep `CheckRedirect`,
  `ErrUseLastResponse`).
- [done] Efficiency: `rendezvousClient` is one package-level value; its `CheckRedirect` closure captures nothing; with
  a nil `Transport` it shares `http.DefaultTransport`'s pool; coder/websocket copies the client per dial (a struct copy).
- [done] Altitude: the root cause (coder/websocket's `cloneWithDefaults` replaces `CheckRedirect` by one returning nil)
  is removed at the only dial site, with no per-status special case; the criterion structure keeps that site unique.
- [done] vuln-guard: the body is closed before the switch; the refusal quotes only the status code; `checkURL` still
  vets the one URL dialed; no proxy or TLS setting changes (`DefaultTransport`). secret-guard: no secret, token or
  server byte added to errors or logs. go-style-guide: doc comments on both new identifiers, gofmt clean.
- [done] Gate criteria re-run verbatim from `gates/RDV1.toml` on the final tree (after the applied change), one after
  the other, 2026-12-21, while two other heavy jobs (FR1 mutants, P2PT3) held heavy.sh slots, so durations include
  slot waits:
  - spec: exit 0, 0.0 s;
  - structure: exit 0, 0.0 s;
  - named: exit 0, 201.9 s (28 behavioural named tests and the 5 RDV1-5 guards passed, under -race);
  - go-mutants: exit 0, 3.4 s (R1-R6 killed by TestRDV1_1RedirectRefused, R7 by TestRDV1_3RefusalCarriesNoLocation);
  - protocol: exit 0, 0.5 s;
  - scan-code: exit 0, 3.9 s;
  - inventory: exit 0, 5.0 s;
  - tests: exit 123, 788.3 s. Every selected package passes, `internal/invite` included (13.4 s), except
    `internal/transport/p2p`. There the failure was `TestUpgradeLateLinkClosed/kept_renewed_circuit` (« Connect
    through the relay again: … failed to dial »), not `TestResumedLinkKeepsHybrid`. `internal/transport/p2p` does not
    import `internal/invite` (`go list -deps`), so the RDV1 diff cannot reach it. The same test, re-run alone 10 times
    (`heavy.sh … go test -count=10 -short -run TestUpgradeLateLinkClosed ./internal/transport/p2p/`), passed 10/10. It
    is an intermittent p2p failure under load, like the P2PT2 regression: a relay redial after a disconnect matches
    what P2PT2's peerstore guard (forget a peer after its last disconnect) touches. Its cause is not proven here →
    P2PT3.
