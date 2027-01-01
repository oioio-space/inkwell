// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { fileGenesis } from "../store/genesis";
import {
  at,
  nodesOf,
  openFile,
  PROJECT,
  project,
  quiet,
  shutdownLive,
  startAll,
  until,
} from "./ed1kit";

afterEach(shutdownLive);

// FO-2, FO-4: the judgement taken again before a copy is seeded is the search's own. A removed node's document stays
// admitted (ED-4), so judging by admission gave the same rank for ever and the view never got its document.
// Since FM1b-4k the document of an open file goes past a removed rank: what she types makes her file a new one.
it("FM1c2a1-L1 FO-2 FO-4 opening and typing in a file whose rank G shows removed gets a document, never that one's", async () => {
  const p = await project(["a", "b"], { discover: true, start: false });
  const [a, b] = p.all as [(typeof p.all)[number], (typeof p.all)[number]];
  a.disk.files.set("notes.md", "x\n");
  startAll(p.all);
  await until(p.net, p.all, () => at(b, "notes.md"), "x\n");
  await quiet(p.net, p.all);
  const removed = fileGenesis(PROJECT, "notes.md", "x\n");
  b.index.change((g) => {
    delete g.nodes[removed.nodeId];
  });
  await until(p.net, p.all, () => nodesOf(a), 0);
  await quiet(p.net, p.all);
  // A file with the removed node's bytes, on a device that has no record of it: G alone tells.
  a.disk.files.set("notes.md", "x\n");
  a.disk.records.delete("notes.md");
  a.disk.retired.delete("notes.md");
  const view = await openFile(a, "notes.md");
  view.pending?.edit([{ at: 0, remove: 0, put: "typed " }]);
  await view.pending?.ready();
  await until(p.net, p.all, () => at(b, "notes.md"), "typed x\n");
  await quiet(p.net, p.all);
  expect(view.pending?.text()).toBe("typed x\n");
  expect(at(a, "notes.md")).toBe("typed x\n");
  expect(Object.keys(a.index.doc().nodes)).not.toContain(removed.nodeId);
  expect(nodesOf(a)).toBe(1);
  expect(a.docs.handleAt("notes.md")?.documentId).not.toBe(removed.documentId);
});
