# E2E3j — blind review before the freeze (Opus, 2026-12-03; standard tier, Gemini's quota spent)

Verdict: the core design holds — a carried claim cannot misattribute text (the tracker, `changeBetween` and the diff
view read only the text path; a claim writes only `meta.claimedAt`); `claimsOf` reads steps, not sessions.

Findings (8, all applied; the plan's « Review » section gives each change):

1. Medium — a fast-clock claim carried into a session would mark it skewed: a carried claim's clock is ignored (CS-5);
   P1 compares skewed and claimOnly; named test and mutant.
2. Medium — the last visit is a causal down-set, not a prefix: the visit check compares a step with the session's last
   own step (CS-4); P1 generates causal graphs with `pastOf`; T4b.
3. Medium — the claimant who also edits: a carried claim never starts its claimant's later session (CS-3); T8, P2 with
   an explicit reference grouping; `#owedFrom` stays correct through `claims[actor]`.
4. Medium — a real-app proof of the defect: E2E3j-E1 in history.spec.ts (Bob typing steadily while Alice's claim
   arrives), WebKit, five repeats, no retry; EX0b1-E1 stays E2E3c's proof.
5. Low — « plain » defined; T1 renamed and asserts the session count per position.
6. Low — the graph row sits at the session's last own step (`last`), not at a carried claim; graph test.
7. Low — the trace is a committed fixture; the dependency probe is a named vitest on Automerge 3.5.0.
8. Low — mutant copies under .task/e2e3j, never /tmp.

Integrator's note for the implementation: the fixture's claims are identified by their `inkwell:claim:` change
messages (present in the traces, decoded during the diagnosis), not by timing.
