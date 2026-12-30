import { expect, it } from "vitest";
import { FakeDisk } from "./fakeDisk";

/** FM1A5-1, FM1A5-3: the fake lifts, and names as ruled folder, a file's rule whose name is now a folder, as Go does. */
it.each([
  { ruled: "notes", path: "notes/a.md", folder: false, freed: "notes/a.md" },
  { ruled: "notes", path: "notes", folder: true, freed: "notes/a.md" },
  { ruled: "Haut/Notes", path: "haut/notes/sub/a.md", folder: false, freed: "haut/notes/sub/a.md" },
])("a file rule over the folder $ruled is lifted from $path", async (c) => {
  const disk = new FakeDisk();
  disk.rules.push({ path: c.ruled, folder: false });
  disk.files.set(c.freed, "x\n");
  const ruled = c.path.slice(0, c.ruled.length);
  expect((await disk.listFiles())[0]?.ruleFolder).toBe(ruled);
  expect(await disk.liftPreview(c.path, c.folder)).toEqual({ folder: ruled, freed: [c.freed] });
  await disk.setOptOut(c.path, false, c.folder);
  expect(disk.rules).toEqual([]);
});
