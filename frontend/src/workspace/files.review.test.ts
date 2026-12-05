// @vitest-environment node
import { next as A } from "@automerge/automerge";
import type { AutomergeUrl, DocumentId } from "@automerge/automerge-repo";
import { afterEach, expect, it } from "vitest";
import { authorBook, sessionAuthor } from "../history/people";
import { creatorOf, materialize, writeTextNode } from "../store/fileIndex";
import { Followers } from "../store/follow";
import { fileGenesis, type IndexDoc } from "../store/genesis";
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

afterEach(shutdownLive);

// Review of ED1 (2026-12-03): each case is the defect the review named, red before its fix.

it("ED1 review 1: a G node naming a variant (or the root, or G) is never a file document", async () => {
  const { net, all, root } = await project();
  const [a, b] = all as [Device, Device];
  const variant = a.repo.create<{ text: string }>({ text: "variant" });
  for (const d of all) d.set.refresh({ meta: { variants: [{ url: variant.url }] } });
  void b.repo.find(variant.url, { allowableStates: ["ready", "requesting", "unavailable"] });
  const g = fileGenesis(PROJECT, "v.md", "x");
  writeTextNode(a.index, PROJECT, "v.md", g.nodeId, variant.url, { peer: "a", name: "A" });
  writeTextNode(a.index, PROJECT, "r.md", fileGenesis(PROJECT, "r.md", "y").nodeId, root, {
    peer: "a",
    name: "A",
  });
  await quiet(net, all);
  for (const d of [a, b]) {
    expect(d.docs.isFileDocument(variant.documentId)).toBe(false);
    expect(d.docs.paths).toEqual([]);
    expect(d.disk.files.has("v.md")).toBe(false);
  }
  // The variant still syncs: no rival-genesis refusal.
  variant.change((d) => A.splice(d, ["text"], 0, 0, "!"));
  await until(net, all, () => b.repo.handles[variant.documentId]?.doc()?.text, "!variant");
  expect(b.drops.get("rival-genesis")).toBeUndefined();
});

/** An index doc holding `nodes` (id → node fields), for materialize. */
function index(nodes: Record<string, Record<string, unknown>>): IndexDoc {
  const s = (v: unknown) => (typeof v === "string" ? new A.ImmutableString(v) : v);
  return {
    schema: 1,
    nodes: Object.fromEntries(
      Object.entries(nodes).map(([id, n]) => [
        id,
        Object.fromEntries(Object.entries(n).map(([k, v]) => [k, s(v)])),
      ]),
    ),
    packages: {},
  } as unknown as IndexDoc;
}

it("ED1 review 2: the root keeps main.typ; a suffix never lands on a taken path", () => {
  const root = "automerge:4NMNnkMhL8jXrdJ9jamS58PAVdXu" as AutomergeUrl;
  const url = (n: number) => `automerge:${"2U7QjTVDu8VfxH5mHTDBvxg"}${n}` as string;
  const id = (c: string) => c.repeat(32);
  const doc = index({
    // A peer's node named main.typ with a smaller id than the root's: the root keeps the name.
    [id("0")]: { type: "text", name: "main.typ", parent: null, url: url(1), by: "x" },
    [id("9")]: { type: "text", name: "main.typ", parent: null, url: root },
    // notes.md twice; the second's suffix « notes (222222).md » is already a plain name.
    [id("1")]: { type: "text", name: "notes.md", parent: null, url: url(2), by: "x" },
    [id("2")]: { type: "text", name: "notes.md", parent: null, url: url(3), by: "x" },
    [id("3")]: {
      type: "text",
      name: `notes (${id("2").slice(0, 6)}).md`,
      parent: null,
      url: url(4),
      by: "x",
    },
  });
  const placed = materialize(doc, root);
  const at = (u: string) => placed.find((p) => p.url === u)?.path;
  expect(at(root)).toBe("main.typ");
  expect(at(url(1))).not.toBe("main.typ");
  const paths = placed.map((p) => p.path);
  expect(new Set(paths.map((p) => p.toLowerCase())).size).toBe(paths.length);
  expect(at(url(4))).toBe(`notes (${id("2").slice(0, 6)}).md`);
  expect(at(url(3))).toBe(`notes (${id("2").slice(0, 8)}).md`);
});

it("ED1 review R2-2: main.typ is the root's whatever G names it; past the whole id a counter keeps paths apart", () => {
  const root = "automerge:4NMNnkMhL8jXrdJ9jamS58PAVdXu" as AutomergeUrl;
  const url = (n: number) => `automerge:${"2U7QjTVDu8VfxH5mHTDBvxg"}${n}` as string;
  const id = (c: string) => c.repeat(32);
  const full = id("2");
  // Every hex length of node 2's suffix, and the whole id, are already plain names in G.
  const taken = Object.fromEntries(
    [6, 8, 10, 12, 14, 16, 18, 20, 22, 24, 26, 28, 30, 32].map((n, i) => [
      `${"a".repeat(31)}${i.toString(16)}`,
      { type: "text", name: `notes (${full.slice(0, n)}).md`, parent: null, url: url(10 + i) },
    ]),
  );
  const doc = index({
    // The root's node renamed in G, and a peer's node named main.typ: the root stays main.typ.
    [id("9")]: { type: "text", name: "renamed.typ", parent: null, url: root },
    [id("0")]: { type: "text", name: "MAIN.typ", parent: null, url: url(1) },
    [id("1")]: { type: "text", name: "notes.md", parent: null, url: url(2) },
    [full]: { type: "text", name: "notes.md", parent: null, url: url(3) },
    ...taken,
  });
  const placed = materialize(doc, root);
  const at = (u: string) => placed.find((p) => p.url === u)?.path;
  expect(at(root)).toBe("main.typ");
  expect(at(url(1))).toBe(`MAIN (${id("0").slice(0, 6)}).typ`);
  expect(at(url(3))).toBe(`notes (${full} 2).md`);
  const paths = placed.map((p) => p.path.toLowerCase());
  expect(new Set(paths).size).toBe(paths.length);
});

it("ED1 review 3: an entry Go refuses (a person's file appeared there) is suffixed and shown", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  // Bob's own file appears at the path between his listing and his tree: Go refuses the entry.
  const listed = b.disk.listPaths.bind(b.disk);
  let raced = false;
  b.disk.listPaths = async () => {
    const out = await listed();
    if (!raced && b.set.ids.size >= 3) {
      raced = true;
      queueMicrotask(() => b.disk.files.set("data.csv", "bob's\n"));
    }
    return out;
  };
  await publish(net, all, a, "data.csv", "1\n");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  expect(b.disk.files.get("data.csv")).toBe("bob's\n");
  expect(b.docs.paths.filter((p) => p !== "data.csv")).toHaveLength(1);
});

it("ED1 review 5: an outside edit reported before the file is followed is merged, not lost", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "data.csv", "1\n");
  await until(net, all, () => b.disk.files.get("data.csv"), "!1\n");
  // Bob's page reloads: Go reports his outside edit before the new page follows the file.
  b.docs.stop();
  b.disk.edit("data.csv", "!1\nbob\n");
  b.docs = b.remake();
  b.docs.notify("data.csv");
  b.docs.start(b.index);
  await until(net, all, () => a.docs.handleAt("data.csv")?.doc()?.text, "!1\nbob\n");
});

it("ED1 review 9: the handle of an unpublished file leaves the repo when its view closes", async () => {
  const { all } = await project(["a"]);
  const [a] = all as [Device];
  a.disk.files.set("one.md", "1");
  a.disk.files.set("two.md", "2");
  const one = await openFile(a, "one.md");
  await openFile(a, "two.md");
  a.docs.release(); // the workspace calls it once the next view is mounted
  await expect
    .poll(() => Object.hasOwn(a.repo.handles, one.handle?.documentId as DocumentId))
    .toBe(false);
});

it("ED1 review 12: « ajouté par » is the claim of the actor that created the node, never its `by`", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const g = await publish(net, all, a, "data.csv", "1\n");
  // A field naming Bob, written into Alice's node: the history still says Alice added it.
  a.index.change((d) => {
    (d.nodes[g.nodeId] as unknown as Record<string, unknown>).by = new A.ImmutableString("b");
  });
  await quiet(net, all);
  for (const d of [a, b]) {
    const added = d.docs.genesisAuthor(g.url);
    expect(added?.hash).toBe(g.hash);
    expect(added?.claim).toEqual({ peer: "a", name: "A" });
    const dir = added ? { genesis: added } : {};
    const genesis = { id: g.hash, actor: d.docs.genesisActor, from: 0, to: 0 };
    expect(sessionAuthor(authorBook({}, dir), genesis, dir)).toMatchObject({
      name: "A",
      peer: "a",
      known: true,
    });
  }
  // A node created by an actor with no claim in G is unknown, as any unclaimed actor.
  const h = fileGenesis(PROJECT, "x.md", "x");
  b.index.change((d) => {
    d.nodes[h.nodeId] = {
      type: new A.ImmutableString("text"),
      name: new A.ImmutableString("x.md"),
      parent: null,
      url: new A.ImmutableString(h.url),
    };
  });
  const unknown = b.docs.genesisAuthor(h.url);
  expect(unknown?.claim).toBeUndefined();
  const dir = { genesis: unknown as never };
  const genesis = { id: h.hash, actor: b.docs.genesisActor, from: 0, to: 0 };
  expect(sessionAuthor(authorBook({}, dir), genesis, dir).known).toBe(false);
});

it("ED1 review 12b: a node created at older heads (a derived actor) is its author's", () => {
  const actor = "ab".repeat(16);
  const id = "c".repeat(32);
  let doc = A.change(A.init<IndexDoc>({ actor }), (d) => {
    d.schema = 1;
    d.nodes = {};
    d.packages = {};
  });
  const stale = A.getHeads(doc);
  doc = A.change(doc, (d) => {
    d.nodes["e".repeat(32)] = {
      type: new A.ImmutableString("dir"),
      name: new A.ImmutableString("later"),
      parent: null,
    };
  });
  const at = A.changeAt(doc, stale, (d) => {
    d.nodes[id] = {
      type: new A.ImmutableString("text"),
      name: new A.ImmutableString("n.md"),
      parent: null,
    };
  });
  const raw = A.getObjectId(at.newDoc.nodes[id] as object) ?? "";
  expect(raw.slice(raw.indexOf("@") + 1)).not.toBe(actor); // the derived actor, really
  expect(creatorOf(at.newDoc, id)).toBe(actor);
});

// Cross-family review (DeepSeek V4 Pro), 2026-12-03.

it("ED1 review DS-1: a homonym's suffix comes from G alone: two roster views give the same tree", async () => {
  // Carol holds neither file. FileDocs takes no member list, so no device's roster (which may name
  // Alice or Bob otherwise) enters a path: the suffix is the node id's hex, the same everywhere.
  const { net, all } = await project(["a", "b", "c"]);
  const [a, b, c] = all as [Device, Device, Device];
  b.disk.files.set("notes.md", "bob\n");
  const ga = await publish(net, all, a, "notes.md", "alice\n");
  await openFile(b, "notes.md");
  type(b, "notes.md", "?");
  const gb = fileGenesis(PROJECT, "notes.md", "bob\n");
  const loser = ga.nodeId < gb.nodeId ? gb : ga;
  const want = ["notes.md", `notes (${loser.nodeId.slice(0, 6)}).md`].sort();
  await until(net, all, () => [...c.docs.paths].sort(), want);
  expect([...c.disk.files.keys()].filter((p) => p.startsWith("notes")).sort()).toEqual(want);
}, 20_000);

it("ED1 review DS-2: a document that is not a file document is refused with the banner, never written", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  net.partition("a", "b");
  // A writer publishes bad.md, then makes its text a list: no longer `{text: string}`.
  await publish(net, all, a, "bad.md", "z");
  a.docs.handleAt("bad.md")?.change((d) => {
    (d as unknown as { text: unknown }).text = [1, 2];
  });
  await quiet(net, all);
  // Bob meets the document only now: it is refused, never bound, opened nor written.
  net.link("a", "b");
  await until(
    net,
    all,
    () => b.docs.banners.some((x) => x.kind === "invalid" && x.path === "bad.md"),
    true,
  );
  expect(b.disk.files.has("bad.md")).toBe(false);
  expect(b.docs.paths).toEqual([]);
  expect((await openFile(b, "bad.md")).handle).toBeUndefined();
  // Alice's projection writes no list: her file keeps the last text.
  expect(a.disk.files.get("bad.md")).toBe("!z");
});

it("ED1 review R2-nit: a report not acted on is forgotten when the page's followers stop", async () => {
  const { all } = await project(["a"]);
  const [a] = all as [Device];
  const followers = new Followers();
  const handle = a.repo.create<{ text: string }>({ text: "x" });
  const told: string[] = [];
  const follow = () =>
    followers.follow({
      handle,
      name: "data.csv",
      storage: a.disk,
      policy: () => "import",
      manual: () => true,
      saveDelayMs: () => 0,
      onNotice: () => {},
      onDirty: () => {},
      onFailed: () => {},
      external: () => told.push("data.csv"),
    });
  // Go reported an outside edit for the old project's file; the project changes before it is followed.
  followers.notify("data.csv");
  followers.stop();
  followers.unfollow(follow());
  expect(told).toEqual([]);
  // A report received while the page is open is still acted on when its file is followed.
  followers.notify("data.csv");
  followers.unfollow(follow());
  expect(told).toEqual(["data.csv"]);
});
