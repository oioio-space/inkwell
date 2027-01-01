// @vitest-environment node
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { build, type PluginOption } from "vite";
import { afterEach, describe, expect, it } from "vitest";
import config from "../../vite.config";
import { noTestModules } from "./noTestModules";

const dirs: string[] = [];
afterEach(() => {
  for (const dir of dirs.splice(0)) rmSync(dir, { recursive: true, force: true });
});

/** A real (tiny) Vite build of a page whose main.js imports each of `files`; its refusal, "" when it passes. */
async function refusal(files: string[], load: "static" | "dynamic" = "static"): Promise<string> {
  const root = mkdtempSync(join(tmpdir(), "no-test-modules-"));
  dirs.push(root);
  const page = files.map((f) => (load === "static" ? `import "./${f}";` : `import("./${f}");`));
  for (const [file, text] of [
    ["index.html", '<script type="module" src="./main.js"></script>'],
    ["main.js", `${page.join("\n")}\nconsole.log("page");\n`],
    ...files.map((f) => [f, `console.log(${JSON.stringify(f)});\n`]),
  ] as [string, string][]) {
    mkdirSync(dirname(join(root, file)), { recursive: true });
    writeFileSync(join(root, file), text);
  }
  return build({
    root,
    configFile: false,
    logLevel: "silent",
    plugins: [noTestModules()],
    build: { outDir: join(root, "out"), minify: false },
  }).then(
    () => "",
    (e: Error) => e.message,
  );
}

describe("noTestModules: the build refuses what only tests use (SES1-e)", () => {
  it.each([
    "view.test.ts",
    "view.fm1c1.test.ts",
    "page.spec.ts",
    "test-setup.ts",
    "ui/testkit.svelte.ts",
    "history/testkit.ts",
    "editor/grammars.testkit.ts",
    "ui/AskJoinTestHarness.svelte",
    "ui/search/testprops.svelte.ts",
    "node_modules/vitest/index.js",
    "node_modules/@vitest/expect/index.js",
    "node_modules/happy-dom/index.js",
  ])("SES1-e2 %s is refused by its name", async (file) => {
    expect(await refusal([file])).toContain(file.replace("node_modules/", ""));
  });

  it("SES1-e3 a test loaded only on demand is refused too", async () => {
    expect(await refusal(["lazy.test.ts"], "dynamic")).toContain("lazy.test.ts");
  });

  it("SES1-e4 names that only look like a test's pass", async () => {
    expect(
      await refusal([
        "latest.ts",
        "testing/page.ts",
        "node_modules/attest/test.js",
        "contest.spec-sheet.ts",
      ]),
    ).toBe("");
  });

  const names = (plugins: unknown) =>
    [plugins as PluginOption].flat(3).map((p) => (p && "name" in p ? p.name : ""));

  it("SES1-e5 the application's own config carries it", () => {
    expect(names(config.plugins)).toContain(noTestModules().name);
  });

  // Vite builds each worker apart, with the plugins of `worker.plugins` alone.
  it("SES1-e6 so do its workers' builds", () => {
    expect(names(config.worker?.plugins?.())).toContain(noTestModules().name);
  });
});
