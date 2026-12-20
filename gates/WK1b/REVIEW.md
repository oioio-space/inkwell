# WK1b review

## Specification

Reviewer: Claude Opus (blind, standard tier; the plan and gates/WK1b.toml before the freeze)

Round 1: REJECT. Two major findings:

1. FM1b-4j2b's frozen `github` criterion could not pass on its own tree. Resolved: both gates run on the same final
   tree with one candidate run on `candidate/fm1b4j2b-<N>`, so no frozen check is removed (plan, « Merge with
   FM1b-4j2b »).
2. The `walk252` cap was not measured. Resolved: a persistent Go cache, a measured red walk, and the cap raised to
   1200 s.

Seven minor findings were also applied:

- a memory cap on the container;
- the `.then` imports and lazy globs are now caught by `structure`;
- no `editor/setup` exemption;
- a stricter `vitest` checker, with a floor of 694 tests;
- the chain holds only `import()`, through an `importChain()` factory;
- the dialogs are wrapped in their `loaders` map.

Round 2: ACCEPT. One minor fix was applied: the Proof table names the four frozen mutants. One point was left as is:
the `perf-start` checker has no `timeout`, as in earlier gates, and it only reads one JSON file.

Verdict: ACCEPT
