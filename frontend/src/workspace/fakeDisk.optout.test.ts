import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { FakeDisk } from "./fakeDisk";

/**
 * FD-6: the fake's `excluded` against Go's own vectors (internal/project/testdata/optout.json, the
 * file TestOptOutVectors reads), so that what the suites assume of Go cannot drift from Go.
 */
interface Vectors {
  cases: {
    name: string;
    rules?: { path: string; folder: boolean }[];
    paths: Record<string, boolean>;
  }[];
}

// The suites run from frontend/, the module's folder.
const vectors = JSON.parse(
  readFileSync(resolve(process.cwd(), "../internal/project/testdata/optout.json"), "utf8"),
) as Vectors;

for (const c of vectors.cases) {
  it(`FM1a-V1 FD-6 the fake disk excludes what Go's vectors say: ${c.name}`, () => {
    const disk = new FakeDisk();
    for (const r of c.rules ?? []) disk.rules.push({ path: r.path, folder: r.folder });
    for (const [path, want] of Object.entries(c.paths)) {
      expect(disk.excluded(path), path).toBe(want);
    }
  });
}

/** FM1a5: the `lift` vectors, which TestFM1A5LiftVectors and TestFM1A5LiftPreview read on Go's side. */
interface Lift {
  name: string;
  rules: { path: string; folder: boolean }[];
  tree: string[];
  path: string;
  folder: boolean;
  want: { folder: string; freed: string[]; left: string[] };
}
type Preview = (path: string, folder: boolean) => Promise<Omit<Lift["want"], "left">>;

for (const c of (vectors as unknown as { lift: Lift[] }).lift) {
  it(`FM1A5-V1 FM1A5-1 the fake disk lifts what Go's vectors say: ${c.name}`, async () => {
    const disk = new FakeDisk();
    for (const path of c.tree) disk.files.set(path, "x\n");
    for (const r of c.rules) disk.rules.push({ path: r.path, folder: r.folder });
    const preview = (disk as unknown as { liftPreview: Preview }).liftPreview.bind(disk);
    const { folder, freed } = await preview(c.path, c.folder);
    const { left, ...want } = c.want;
    expect({ folder, freed: [...freed].sort() }).toEqual(want);
    await disk.setOptOut(c.path, false, c.folder);
    const lines = disk.rules.map((r) => `/${r.path.replaceAll("[", "[[]")}${r.folder ? "/" : ""}`);
    expect(lines.sort()).toEqual(left);
  });
}
