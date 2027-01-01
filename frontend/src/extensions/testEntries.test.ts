import { describe, expect, it } from "vitest";
import { builtinSources } from "./loader";

// SES1 (e): the lazy glob of the loader makes a chunk of every file it matches, in the application people install.
describe("the built-ins' code files (SES1-e)", () => {
  it("SES1-e1 hold no test", () => {
    const files = builtinSources().flatMap((s) => [...s.files].map((f) => `${s.folder}/${f}`));
    expect(files).toContain("images/native/image.ts");
    expect(files.filter((f) => /\.(test|spec)\./.test(f))).toEqual([]);
  });
});
