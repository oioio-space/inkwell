// @vitest-environment node
import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  generateAutomergeUrl,
  parseAutomergeUrl,
} from "@automerge/automerge-repo";
import { afterEach, expect, it } from "vitest";
import { MAX_TEXT_NODES, MAX_TEXT_OVERFLOW } from "../net/admission";
import { AdmittedSet } from "../net/scope";
import { rootRef } from "../net/testkit";
import { derivedFileIds, materialize, writeTextNode } from "../store/fileIndex";
import { type FileDoc, fileGenesis, type IndexDoc } from "../store/genesis";
import { type Device, PROJECT, project, publish, quiet, shutdownLive, until } from "./ed1kit";

afterEach(shutdownLive);

// Cross-family review r2 of ED1 (DeepSeek, 2026-12-03): each case is a reported finding, red on the
// state the review read when confirmed, green with the code reason when refuted.

const hexId = (n: number) => n.toString(16).padStart(32, "0");

it("ED1 review r2 1: a text node whose url a writer made malformed is no file document: G's other nodes are still admitted and projected", async () => {
  const s = (v: string) => new A.ImmutableString(v);
  const doc = {
    schema: 1,
    nodes: {
      [hexId(1)]: { type: s("text"), name: s("x.md"), parent: null, url: s("automerge:%%") },
    },
    packages: {},
  } as unknown as IndexDoc;
  expect(derivedFileIds(doc)).toEqual(new Set());
  // On a device: the malformed node arrives in G, then a valid one; the valid one is projected.
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  a.index.change((d) => {
    d.nodes[hexId(1)] = {
      type: s("text"),
      name: s("x.md"),
      parent: null,
      url: s("automerge:not-a-document"),
    } as never;
  });
  await quiet(net, all);
  await publish(net, all, a, "q.md", "1\n");
  await until(net, all, () => b.disk.files.get("q.md"), "!1\n");
});

it("ED1 review r2 2: a node no device holds as its own is placed by materialize(G) alone, the same on every device; only her own homonym keeps its plain path, on her device (ED-14)", async () => {
  const { net, all } = await project(["a", "b", "c"]);
  const [a, b, c] = all as [Device, Device, Device];
  const x = await publish(net, all, a, "f.md", "1\n");
  const g = await publish(net, all, a, "g.md", "2\n");
  // A second document of a's at f.md, with a smaller node id: a homonym of her own.
  let n = 0;
  let y = fileGenesis(PROJECT, "f.md", `y${n}\n`);
  while (y.nodeId >= x.nodeId) y = fileGenesis(PROJECT, "f.md", `y${++n}\n`);
  a.repo.import<FileDoc>(y.change, { docId: y.documentId });
  writeTextNode(a.index, PROJECT, "f.md", y.nodeId, y.url, { peer: a.id, name: "A" });
  const tree = new Map(
    materialize(a.index.doc(), undefined).map((p): [string, string] => [p.url, p.path]),
  );
  const want = [x, y, g].map((d): [string, string] => [d.url, tree.get(d.url) as string]);
  want.sort((p, q) => (p[0] < q[0] ? -1 : 1));
  // Devices holding none of them as their own: G's tree, identical.
  await until(net, all, () => b.docs.inspect().bound, want);
  await until(net, all, () => c.docs.inspect().bound, want);
  // Her device: the shared node g where G puts it; her own x keeps f.md where Go has it (ED-14).
  const mine = new Map(a.docs.inspect().bound);
  expect([mine.get(g.url), mine.get(x.url)]).toEqual([tree.get(g.url), "f.md"]);
  expect(mine.get(y.url)).not.toBe("f.md");
});

it("ED1 review r2 3: a variant reclassified as a file document counts toward the file bound: never past MAX_TEXT_NODES + MAX_TEXT_OVERFLOW", () => {
  const urls = (k: number) => Array.from({ length: k }, () => generateAutomergeUrl() as string);
  const idOf = (u: string) => parseAutomergeUrl(u as AutomergeUrl).documentId as string;
  const set = new AdmittedSet();
  set.setRoot(rootRef(generateAutomergeUrl()));
  set.setIndex(parseAutomergeUrl(generateAutomergeUrl()).documentId);
  const [v, w] = urls(2) as [string, string];
  set.refresh({ meta: { variants: [{ url: v }, { url: w }] } });
  expect(set.refreshIndex(urls(MAX_TEXT_NODES))).toHaveLength(MAX_TEXT_NODES);
  // One short of the bound, then the variant v named under its derived id takes the last place.
  expect(set.refreshIndex(urls(MAX_TEXT_OVERFLOW - 1))).toHaveLength(MAX_TEXT_OVERFLOW - 1);
  expect(set.refreshIndex([v], new Set([idOf(v)]))).toEqual([idOf(v)]);
  expect(set.isBase(idOf(v))).toBe(false);
  // At the bound: neither a new document nor another variant is taken as a file.
  expect(set.refreshIndex(urls(1))).toEqual([]);
  expect(set.refreshIndex([w], new Set([idOf(w)]))).toEqual([]);
  expect(set.isBase(idOf(w))).toBe(true);
});

it("ED1 review r2 4: a tree that leaves out the path a pending move frees deletes nothing: her outside edit at that path stays, and the new node is never written over it", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const x = await publish(net, all, a, "notes.md", "1\n");
  await until(net, all, () => b.disk.files.get("notes.md"), "!1\n");
  // Bob edits notes.md outside the app (not yet merged): Go's hash check will skip its move.
  b.disk.edit("notes.md", "bob's edit\n");
  // Alice writes another document at notes.md whose node id is smaller: by G it takes notes.md.
  let n = 0;
  let y = fileGenesis(PROJECT, "notes.md", `y${n}\n`);
  while (y.nodeId >= x.nodeId) y = fileGenesis(PROJECT, "notes.md", `y${++n}\n`);
  a.repo.import<FileDoc>(y.change, { docId: y.documentId });
  writeTextNode(a.index, PROJECT, "notes.md", y.nodeId, y.url, { peer: a.id, name: "A" });
  await quiet(net, all);
  await b.docs.refresh();
  await quiet(net, all);
  // Bob's edit is where he made it; y's text was never written there, and no tree listed y there
  // while x's file was in the way.
  expect(b.disk.files.get("notes.md")).toBe("bob's edit\n");
  expect(b.disk.log.filter(([op, p]) => op === "write" && p === "notes.md").length).toBe(1);
  expect(new Map(b.docs.inspect().bound).get(x.url)).toBe("notes.md");
  expect(new Map(b.docs.inspect().bound).get(y.url) ?? "").not.toBe("notes.md");
});
