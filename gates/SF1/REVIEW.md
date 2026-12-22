# SF1 — reviews

## Specification

Reviewer: Codex gpt-6-luna (high, round 1) and Claude Opus 5.5 (high, rounds 1 to 3), blind, as Orca workers (Codex
then ran out of quota until 2027-01-16 and Gemini until 2026-12-27: method v2 « When Codex is absent », light tier
keeps the blind Opus review)

Round 1, both REVISE. Codex: SF1-5 missed jobs that run `cmd/sidecar-fetch` directly; the DNS split (temporary versus
not-found) was wrong. Opus, 13 findings: invert the classifier (name the final faults, everything else transient), a
fault matrix h1/h2 × reset/close/cut/abort, a refused redirect and a certificate failure in SF1-3, pin the backoff
literally and saturate the shift, a synctest test of sleepCtx, nothing left in the cache after a cut body, SF1-5
following scripts transitively, the container half-restore of `~` cache paths, Retry-After, an overall deadline, 408
retried and 501/505 final, red_because matching the base, testlogs-based caps. All applied.

Round 2, Opus REVISE: replace the fixed per-archive budget by a curl-style low-speed abort plus a size-derived
deadline; drop two synthetic TLS classes net/http never returns over TCP; pin Retry-After: 0; state the cold cache
after the merge. All applied.

Round 3: each item verified (40 of 40 mutants killed, clock_lint 0, race ×3, virtual-time tests 50 runs identical,
G-1..G-4 None). Two nits: the plan's floor wording (« above » the floor; applied by the integrator) and one equivalent
mutant (an errored read ends the attempt anyway).

Verdict: ACCEPT

## Code

Reviewer: Claude Opus 5.5 (medium), blind, as an Orca worker

The implementation (internal/sidecar/fetch/fetch.go, .github/workflows/ci.yml): the classification, the low-speed
window, the watcher's lifetime, timers, bodies, the atomic counter, the %w chain through store.Write, the deadline
cause, Retry-After bounds, the jitter and the CI cache paths all checked. Replayed: go-mutants verbatim 40 of 40
killed, SidecarCache 7 OK, go test -race -count=2 OK. Nits, set aside: errors.As for *net.DNSError (the frozen D1
anchor holds that line), the URL repeated in a status error's retry log, WSAECONNREFUSED (Linux CI, bounded
retries), a transfer just above the floor cut near its end cannot finish a second attempt inside the deadline (the
documented trade-off of plan § 3).

Verdict: ACCEPT
