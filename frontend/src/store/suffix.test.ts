// K7: the one suffixed-name shape is Go's, checked on the vectors Go's TestSuffixedNameVectors reads.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { suffixedName } from "./fileIndex";

it("K7 suffixedName gives Go's SuffixedName on every vector of internal/project/testdata/suffix.json", () => {
  // Vitest runs from frontend/.
  const vectors = JSON.parse(
    readFileSync(resolve(process.cwd(), "../internal/project/testdata/suffix.json"), "utf8"),
  ) as { rel: string; label: string; n: number; want: string }[];
  expect(vectors.length).toBeGreaterThan(10);
  for (const v of vectors) expect([v, suffixedName(v.rel, v.label, v.n)]).toEqual([v, v.want]);
});
