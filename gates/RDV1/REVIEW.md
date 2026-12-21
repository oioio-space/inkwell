# RDV1 — reviews

## Specification

Reviewer: Codex gpt-6-luna (high), blind, cross-family

Verified coder/websocket v1.8.15 and v1.8.16 `dial.go` (the CheckRedirect wrapper returns nil, so net/http's ten-hop
limit never applies) and Go's `net/http/client.go`; refusing every redirect fits the configured trust anchor, the
public Wormhole relay is reached directly, `internal/invite` has one dial path, the sidecar fetcher already re-checks
each hop, proxies stay the device's own configuration. Tests, mutants and the `rdv1spec` guard sound; G-1..G-4 clean;
no jargon in the UI.

Verdict: ACCEPT

Reviewer: Claude Opus 5.5 (high), blind, independent of the Codex round

Re-verified the library and net/http lines, ran the red tests (28 behavioural failures, loops of 171 939 to 214 514
requests in 10 s) and the planned fix by overlay (32/32 under -race, whole package green, goleak clean), probed the
default relay once (101 at `/v1` and `/v1/`). First verdict REVISE: one major (lint, scan-code and protocol not run
verbatim on the final freeze tree) and six minors (a wrong frozen comment on the ten-hop limit, line citations, R5's
stated reason, spec 8.4.1 wording on proxies, operator consequence for self-hosted redirects, guard count). The six
minors were applied by the drafter; the major was closed by the integrator running the three criteria verbatim on the
final tree (FREEZE.md, « Integrator runs »). Second round on the revised freeze set: see below.

Round 2 (same reviewer, on the revised freeze set): findings 1 to 7 fixed, checked line by line; the `named`
criterion's move to `heavy.sh --timeout` checked; red replayed (28 behavioural failures, 5 guards green) and the
planned fix by overlay green (32/32 under -race); G-1..G-4 clean; two cosmetic nits left for the implementation commit.

Verdict: ACCEPT
