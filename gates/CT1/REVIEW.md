# CT1 — reviews

## Specification

Reviewer: Claude Opus 5.5 (high), blind, as an Orca worker (Codex quota out until 2027-01-16 and Gemini until
2026-12-27: method v2 « When Codex is absent », standard tier keeps the blind Opus review)

Round 1, REVISE: root cause proven (a 1 ms /proc sampler with no synchronisation point; 13 to 19 red runs of 20 on one
CPU) and removed by a synchronous observation at tinymist's initialize answer; CT1-2's glibc barrier fixture is a sound
clone3-fallback proof; failing rather than skipping on glibc < 2.34 is right. Findings: the mutants map did not require
every subtest MS14 and MC1 already kill (typst's threads under F lost their gated proof); the taskset exception was not
recorded; the defect criterion should print its hit count; the residual missed non-glibc hosts. All four applied.

Round 2: each point verified, criteria replayed (mutants red on the base for the right reason, green with the witness
overlay in 61.9 s; defect 19 of 20), G-1..G-4 None; one wording nit in plan § 8, applied by the integrator.

Verdict: ACCEPT

## Code

Reviewer: Claude Opus 5.5 (medium), blind, as an Orca worker

The "threads" fixture (internal/sidecar/probe_fixtures_test.go): a barrier of n + 1 with two phases keeps every thread
alive during the /proc/self/status read, the exact threads = n + 1 equality makes it non-vacuous, and every error path
exits loudly. Replayed: one-cpu 20 of 20 green with no skip (glibc 2.44), mutants criterion exit 0 (control passes,
MS14 fails raw, glibc and tinymist, MC1 fails all four). Nits applied by the integrator: pthread_barrier_init's result
is checked (exit 5), the worker returns NULL.

Verdict: ACCEPT
