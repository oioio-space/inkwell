# LF0c — blind review before the freeze (Opus, 2026-12-01; Gemini's quota spent)

Checklist: the cause and the rule against every CommonMark list-item case and the incremental parser's fragment reuse;
whether each criterion can pass with the real tools and is red for the right reason; anything weakened or missing.

Verdict on the cause and the rule: confirmed. `@lezer/markdown` 1.8.1 `dist/index.js:269` uses `bl.children.length ==
1`, so a pending paragraph does not count but a reused one does. Clearing `bl.blankFirstLine` in the non-blank branch of
`DefaultSkipMarkup[ListItem]` when the indent passes is correct for lazy continuation, nested lists, a following sibling
marker, and `1. \n\n   a` (example 280); fragment reuse stays sound (the first line of a reused range still goes through
the container check, which clears the flag, before `takeNodes`). The incremental tree is the correct one.

Findings (all applied before the freeze):

1. Major — the lockfile stores the patch's sha256 (`pnpm-lock.yaml:12`, `patch_hash=` entries): any patch change fails
   `--frozen-lockfile`. → the plan names the lockfile; criterion `lockfile` checks the hash equals the patch's.
2. Major — `vitest`, `upstream-red`, `equivalence` tested `node_modules`, not the committed patch; the `.cjs` build was
   never run. → criterion `patch-applied`: the committed patch applied to the `npm pack` copy, `cmp` with both
   installed builds.
3. Major — LF0c-1 only asserted incremental == fresh. → it asserts the expected tree too.
4. Medium — `npm pack` needs the network and nothing checked the download. → integrity against the lockfile,
   `--prefer-offline`, and the plan says a network failure is not the intended red.
5. Medium — `@lezer/markdown` is not a direct dependency nor hoisted. → resolved through `createRequire` from
   `@codemirror/lang-markdown`.
6. Medium — only examples 278–280. → every list example of CommonMark 0.31.2 §5.2–§5.3, vendored with its SHA-256;
   the library's own tests are not in its npm package (a gap, written in SIMPLIFY.md).
7. Minor — `grep -c LF0c ≥ 2` passes on a comment alone. → superseded by finding 2's byte equality.

No other parser runs this code: the Typst highlighter is a separate package.
