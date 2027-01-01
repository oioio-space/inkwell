import type { Plugin } from "vite";

/**
 * What only tests use: a file of ours whose name holds the word « test » (view.test.ts, grammars.testkit.ts,
 * AskJoinTestHarness.svelte) or ends in « .spec », and the packages that run tests. Rollup's graph cannot say it: what
 * is in the build is there because the application imports it.
 */
const TEST_FILE = /(?:^|[._-])test|[a-z]Test|\.spec\./;
const TEST_PACKAGE = /\/node_modules\/(?:vitest|@vitest|happy-dom)\//;
const onlyTests = (id: string) =>
  id.includes("/node_modules/")
    ? TEST_PACKAGE.test(id)
    : TEST_FILE.test(id.replace(/\?.*$/, "").replace(/^.*\//, ""));

/** Fails a build whose output holds a module that only tests use, and names each. */
export const noTestModules = (): Plugin => ({
  name: "inkwell-no-test-modules",
  apply: "build",
  generateBundle(_options, bundle) {
    const found = Object.values(bundle).flatMap((c) =>
      c.type === "chunk" ? c.moduleIds.filter(onlyTests) : [],
    );
    if (found.length) this.error(`test modules in the build:\n${found.join("\n")}`);
  },
});
