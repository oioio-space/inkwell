# CI4b — reviews before the freeze (Opus, blind, 2026-12-02; Gemini's quota spent)

Round 1 is CI4's whole-plan review (gates/CI4a/REVIEW.md): CI4b carries its findings 2 (verification in CI), 4 (the
checks part's own job id), 5 (gotestsum package and skip proof), 9 (no credentials) and 10 (sidecar:trace, real apt
lines only).

Round 2 — CI4b's plan and gate against CI4a as merged; ten findings, all applied (the plan's « Review » section):

1. High — deleting CI3h's scripts would break the gate guard's self-test for good (the frozen gates/CI3h.toml names
   them): a closed list gates/retired.txt, CI3h its only entry, named self-test case, the gate checks the list.
2. Medium-high — the guard overrides the change needs, listed as the guard reports them, written once mise.toml and
   ci.yml are final.
3. Medium — the verification job runs `ci_image.py pinned` and `verify-pin` instead of re-implementing them.
4. Medium — `gh attestation verify --format json` prints no « Verification succeeded »: the job prints its own line
   per verified predicate, counted by the github criterion.
5. Medium — the host session bus: a session config and ready unit files shipped in .github/ci-host; linger, user
   manager start and the cgroup check kept and checked.
6. Medium — every container job runs on ubuntu-24.04, checked.
7. Medium — the split keeps test:ci's flags and protocol's -race, checked; go-test outputs ignored and cleaned.
8. Low-medium — the freeze is pushed with the code (the self-test needs the scripts and tasks it names).
9. Low — modprobe -a, every profile checked non-empty, the skip allow-list wording, every command capped.
10. Low — the ci-image job's permissions exactly contents and attestations read, checked per job.
