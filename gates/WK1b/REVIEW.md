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

## Code

Reviewer: Claude Opus (blind, standard tier; the code diff after the smoke, with the gate's evidence)

Round 1: ACCEPT, no major finding. The reviewer confirmed:

- W-1 holds for every application `import()`: the boot order, the dialogs, the registry through `globLoader`, and
  the preloads.
- The chain cannot deadlock: it holds only the import promise, and the only top-level awaits are in the entries.
- Failed loads keep the chain running.
- Dialogs still load once, the registry keeps its messages, and the public window still never loads Automerge.

Three minor findings, all applied:

- the plan now says the measurement-build imports are chained, and only `mutant.ts` and tests are out of scope;
- the plan's « Cost » paragraph now says an on-demand load during start-up waits behind the queued preloads;
- `extensions/index.ts` (a comment only) lies outside the gate's listed surface; it is recorded in SIMPLIFY.md
  « Applied » and here.

- mchain: confirmed (`const next = load();` calls each load at once; W1 sees a, b, c together; anchor once)
- mfail: confirmed (`tail = next;` makes the next load reject unrun; W2's calls stay ["a"]; anchor once)
- mpreload: confirmed (direct `importer()` skips the chain; W3 sees both importers together; anchor once)
- mglob: confirmed (direct `importer()` starts before the preload settles; W4's order fails; anchor once)

Verdict: ACCEPT
