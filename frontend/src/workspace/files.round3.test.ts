// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { fileActor, toHex } from "@inkwell/protocol";
import { afterEach, expect, it } from "vitest";
import { authorActor, history } from "../history/log";
import { authorBook, sessionAuthor } from "../history/people";
import { rivalGenesis } from "../net/admission";
import { writeTextNode } from "../store/fileIndex";
import { type FileDoc, fileGenesis, isFileGenesis, openGenesis } from "../store/genesis";
import { NodeType } from "../store/tree";
import {
  type Device,
  openFile,
  PROJECT,
  project,
  publish,
  quiet,
  shutdownLive,
  type,
  until,
} from "./ed1kit";
import { FakeDisk } from "./fakeDisk";

afterEach(shutdownLive);

// Third review of ED1 (2026-12-03): each case is a finding, red on the state the review read.

/** A text whose genesis at `path` has a node id above (`above`) or below `than`'s. */
function textWith(path: string, than: string, above: boolean): string {
  for (let i = 0; ; i++) {
    const text = `${i}\n`;
    const id = fileGenesis(PROJECT, path, text).nodeId;
    if (above ? id > than : id < than) return text;
  }
}

/** Every published file of `d` has a path of its own (no two urls share one, even case-folded). */
const distinct = (d: Device) => {
  const paths = d.docs.paths.map((p) => p.toLowerCase());
  return new Set(paths).size === paths.length;
};

// « ED1 round 3 F1 » is superseded by ED1-K7a (files.map.test.ts): Go picks the next free aside name.

it("ED1 round 3 F2: a change under an actor derived from aF is a rival genesis, and only the genesis change gets the « ajouté par » claim", () => {
  const g = fileGenesis(PROJECT, "data.csv", "a,b\n");
  const aF = toHex(fileActor(PROJECT));
  const anchor = {
    actor: aF,
    isGenesis: (c: Parameters<typeof isFileGenesis>[2]) => isFileGenesis(PROJECT, g.documentId, c),
  };
  // A writer under aF changes the text, then writes at the genesis heads: Automerge derives an actor.
  const genesis = A.load<FileDoc>(g.change, { actor: aF });
  const later = A.change(genesis, (d) => A.splice(d, ["text"], 0, 0, "y"));
  const at = A.changeAt(later, A.getHeads(genesis), (d) => A.splice(d, ["text"], 0, 0, "forged"));
  const forged = A.getChanges(later, at.newDoc).find(
    (c) => A.decodeChange(c).actor !== aF,
  ) as Uint8Array;
  const actor = A.decodeChange(forged).actor;
  expect(actor).not.toBe(aF); // a derived actor, really
  expect(authorActor(actor)).toBe(aF);
  expect(
    rivalGenesis(
      A.encodeSyncMessage({ heads: [], need: [], have: [], changes: [g.change, forged] }),
      anchor,
    ),
  ).toBe(true);

  // The history: the genesis alone is « ajouté par » the node's creator; the forged change is nobody's.
  const bob = A.change(A.merge(A.clone(at.newDoc, { actor: "bb".repeat(16) }), later), (d) =>
    A.splice(d, ["text"], 0, 0, "b"),
  );
  const sessions = history(bob);
  const dir = {
    genesis: { hash: A.decodeChange(g.change).hash as string, claim: { peer: "a", name: "A" } },
  };
  const book = authorBook({}, dir);
  const first = sessions.find((s) => s.id === dir.genesis.hash);
  expect(first && sessionAuthor(book, first, dir)).toMatchObject({ name: "A", known: true });
  const others = sessions.filter((s) => s !== first && authorActor(s.actor) === aF);
  expect(others.length).toBeGreaterThan(0);
  for (const s of others) expect(sessionAuthor(book, s, dir).known).toBe(false);
});

it("ED1 round 3 F3: a document admitted as a file stays one when its node is repointed: its rival geneses are still refused", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  const g = fileGenesis(PROJECT, "x.md", "x");
  // The node names a document this device never received, then a writer points it elsewhere.
  writeTextNode(a.index, PROJECT, "x.md", g.nodeId, g.url, { peer: "a", name: "A" });
  await quiet(net, all);
  expect(a.set.has(g.documentId)).toBe(true);
  a.index.change((d) => {
    (d.nodes[g.nodeId] as { url: unknown }).url = new A.ImmutableString(
      fileGenesis(PROJECT, "y.md", "y").url,
    );
  });
  await quiet(net, all);
  expect(a.set.has(g.documentId)).toBe(true); // admission is sticky (ED-4)
  expect(a.docs.isFileDocument(g.documentId)).toBe(true);
  expect(a.docs.isFileDocument(a.index.documentId)).toBe(false);
});

it("ED1 round 3 F4: her own file keeps the plain path where the winner's 6-hex suffix is already a node's path: every file has a path of its own", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const alice = "alice\n";
  const winner = fileGenesis(PROJECT, "notes.md", alice);
  const bob = textWith("notes.md", winner.nodeId, true);
  // A node already holds the winner's 6-hex suffix as a plain name; Bob's own notes.md is there.
  b.disk.files.set("notes.md", bob);
  await publish(net, all, a, `notes (${winner.nodeId.slice(0, 6)}).md`, "taken\n");
  await publish(net, all, a, "notes.md", alice);
  await openFile(b, "notes.md");
  type(b, "notes.md", "!");
  await until(net, all, () => b.docs.paths.length, 3);
  expect(distinct(b)).toBe(true);
  expect(b.disk.files.get("notes.md")).toBe(`!${bob}`);
  expect(b.disk.files.get(`notes (${winner.nodeId.slice(0, 6)}).md`)).toBe("!taken\n");
  const theirs = b.docs.banners.find((x) => x.kind === "homonym" && x.path === "notes.md");
  expect(theirs && "theirs" in theirs && b.disk.files.get(theirs.theirs)).toBe(`!${alice}`);
}, 20_000);

it("ED1 round 3 F5: a case-folded homonym: her « notes.md » keeps its path, with the banner, when « Notes.md » wins", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const bob = "bob\n";
  const mine = fileGenesis(PROJECT, "notes.md", bob);
  const alice = textWith("Notes.md", mine.nodeId, false);
  await publish(net, all, b, "notes.md", bob);
  await publish(net, all, a, "Notes.md", alice);
  await until(net, all, () => b.docs.paths.length, 2);
  expect(b.disk.files.get("notes.md")).toBe(`!${bob}`);
  expect(b.docs.banners.some((x) => x.kind === "homonym" && x.path === "notes.md")).toBe(true);
  expect(distinct(b)).toBe(true);
  expect(distinct(a)).toBe(true);
}, 20_000);

it("ED1 round 3 F6: a node whose name Go refuses is never sent nor retried, and is shown", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "ok.md", "1\n");
  // A writer names a file document's node « a:b.md »: no folder on Windows can hold it.
  // K10: a file document comes from its genesis, never `repo.create`.
  const g = fileGenesis(PROJECT, "a:b.md", "x");
  await openGenesis<FileDoc>(a.repo, g);
  writeTextNode(a.index, PROJECT, "a:b.md", g.nodeId, g.url, { peer: "a", name: "A" });
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "unnamed"), true);
  const sent = () => b.disk.log.filter(([op, paths]) => op === "tree" && paths.includes("a:b.md"));
  expect(sent()).toEqual([]);
  const trees = b.disk.log.length;
  await quiet(net, all);
  await quiet(net, all);
  expect(b.disk.log.length).toBe(trees); // nothing retried
  expect(b.disk.refused).toBe(0);
  expect(b.disk.files.get("ok.md")).toBe("!1\n");
});

it("ED1 round 3 F7: a deleted `text` key is refused, never projected as an empty file", async () => {
  const { net, all } = await project();
  const [a] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "z");
  a.docs.handleAt("data.csv")?.change((d) => {
    delete (d as Partial<FileDoc>).text;
  });
  await quiet(net, all);
  expect(a.disk.files.get("data.csv")).toBe("!z");
});

it("ED1 round 3 F8: the fake disk refuses the tree entries Go's checkTree refuses", async () => {
  const disk = new FakeDisk();
  const text = (path: string) => ({
    path,
    type: NodeType.text,
    url: `automerge:${path}`,
    size: 0,
    main: false,
  });
  expect(
    await disk.sendTree([text("CON.md"), text("a.md"), text("A.md"), text("ok/x.md")]),
  ).toHaveLength(2);
  expect([...disk.tree.keys()].sort()).toEqual(["A.md", "ok/x.md"]);
});

it("ED1 round 3 F9: ED-13 counts the characters of text documents only: a bound document whose text is not a string leaves the bound in force", async () => {
  const { net, all } = await project(["a"], { maxChars: 10 });
  const [a] = all as [Device];
  await publish(net, all, a, "bad.md", "z");
  a.docs.handleAt("bad.md")?.change((d) => {
    // Not a string: a map whose `length` is a writer's number, which a count of `.text.length` adds.
    (d as unknown as { text: unknown }).text = { length: -1_000_000 };
  });
  await quiet(net, all);
  a.disk.files.set("big.md", "x".repeat(20));
  const view = await openFile(a, "big.md");
  expect(view.readOnly).toBe(true);
  expect(a.docs.banners).toContainEqual({ kind: "bound", path: "big.md", bound: "chars" });
});
