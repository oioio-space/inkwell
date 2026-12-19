// Plan §9 « Map conformance »: the K items proven at the unit layer.
import { next as A } from "@automerge/automerge";
import {
  type DocumentId,
  encodeHeads,
  generateAutomergeUrl,
  parseAutomergeUrl,
  Repo,
  stringifyAutomergeUrl,
} from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { claimsOf, stepsOf } from "../history/log";
import { headingWatch } from "../history/normalize";
import { claimActor } from "../history/people";
import { MAX_TEXT_NODES } from "../net/admission";
import { AdmittedSet } from "../net/scope";
import { SimNet } from "../net/simnet";
import { rootRef } from "../net/testkit";
import { mergeOutside } from "../store/externalSync";
import { admittedUrls, writeTextNode } from "../store/fileIndex";
import { type FileDoc, fileGenesis, isFileDoc } from "../store/genesis";
import { encodeSyncPoint } from "../store/syncPoint";
import {
  type Device,
  devices,
  live,
  nodesOf,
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

it("ED1-K11 settle and until end on the same step for the same traffic whatever the machine's load: ED1-T12's 767 messages settle within the budget with the event loop held busy, and a traffic that never ends fails on its budget", async () => {
  // A loaded machine: every event-loop turn is held busy and sees its clock jump a second.
  const realNow = Date.now.bind(Date);
  let skew = 0;
  const clock = vi.spyOn(Date, "now").mockImplementation(() => realNow() + skew);
  const hog = setInterval(() => {
    const t = performance.now();
    while (performance.now() - t < 2) {
      // busy
    }
    skew += 1000;
  }, 0);
  try {
    // ED1-T12's traffic: a published file, then 256 text nodes written into G.
    const { net, all } = await project(["a", "b"], { maxChars: 64 });
    const [a, b] = all as [Device, Device];
    await publish(net, all, a, "first.md", "1\n");
    for (let i = 1; i <= MAX_TEXT_NODES; i++) {
      const g = fileGenesis(PROJECT, `f${i}.md`, `${i}\n`);
      writeTextNode(a.index, PROJECT, `f${i}.md`, g.nodeId, g.url, { peer: "a", name: "A" });
    }
    const settled = await net.settle();
    expect(settled.messages).toBeGreaterThan(0);
    expect(settled.steps).toBeGreaterThanOrEqual(5);
    const rounds = await until(net, all, () => nodesOf(b), MAX_TEXT_NODES + 1);
    expect(rounds).toBeLessThanOrEqual(20);
    expect(skew).toBeGreaterThan(5000); // the clock ran well past the old 5 s deadline
  } finally {
    clearInterval(hog);
    clock.mockRestore();
  }

  // A traffic that never ends: two sockets answering every frame. It fails on its budget,
  // naming what is still in flight.
  const net = new SimNet(1);
  const x = net.socket("x");
  const y = net.socket("y");
  const frame = new Uint8Array([1]);
  x.onmessage = () => net.route("x", "y", frame);
  y.onmessage = () => net.route("y", "x", frame);
  net.link("x", "y");
  net.route("x", "y", frame);
  await expect(net.settle({ maxMessages: 200 })).rejects.toThrow(
    /did not settle: over 200 messages delivered; in flight: message (x→y|y→x)/,
  );
  net.detach(x as never);
  net.detach(y as never);
}, 120_000);

/**
 * ED1-T6's sequence on `seed`: Bob has read G, opens his data.csv (its genesis in his cache,
 * unpublished) and maybe types `bobTypes` into it; Alice publishes the same file and types « 1 »;
 * then Bob reads the node. Returns both devices once Bob's text is settled.
 */
async function sameFileTwice(seed: number, bobTypes = "") {
  const net = new SimNet(seed);
  const { all } = await devices(net, ["a", "b"], { start: false });
  live.push(...all);
  const [a, b] = all as [Device, Device];
  a.docs.start(a.index);
  b.set.refreshIndex(admittedUrls(b.index.doc(), undefined).slice(1));
  net.link("a", "b");
  await net.settle();
  for (const d of [a, b]) d.disk.files.set("data.csv", "a,b\n");
  const g = fileGenesis(PROJECT, "data.csv", "a,b\n");
  await openFile(b, "data.csv");
  if (bobTypes) type(b, "data.csv", bobTypes);
  await openFile(a, "data.csv");
  type(a, "data.csv", "1");
  await until(net, all, () => admittedUrls(b.index.doc(), undefined).includes(g.url), true);
  b.docs.start(b.index);
  const text = (d: Device) => d.repo.handles[g.documentId as DocumentId]?.doc()?.text;
  const want = bobTypes ? undefined : "1a,b\n";
  await until(net, all, () => [text(a) === text(b), b.disk.files.get("data.csv") === text(b)], [
    true,
    true,
  ]);
  if (want) await until(net, all, () => text(b), want);
  return { net, all, a, b, g, text };
}

const bobClaimed = (b: Device) =>
  Object.values(claimsOf(stepsOf(b.index.doc() as never))).some((c) => c.peer === "b");

it("ED1-K9 a view opened on Bob's device while Alice publishes the same file becomes the bound document once admitted: Alice's change never starts Bob's publication, and the text holds one copy", async () => {
  for (let seed = 1; seed <= 20; seed++) {
    const { a, b, g, text } = await sameFileTwice(seed);
    expect([seed, text(a), text(b), b.disk.files.get("data.csv")]).toEqual([
      seed,
      "1a,b\n",
      "1a,b\n",
      "1a,b\n",
    ]);
    // Bob never published it: G holds no claim of his, Go was asked to claim his file once (the
    // ED-15 adoption, never a publication started by Alice's change), and his bound document is hers.
    expect([seed, bobClaimed(b)]).toEqual([seed, false]);
    expect([seed, b.disk.log.filter(([op]) => op === "claim").length]).toEqual([seed, 1]);
    expect(b.docs.handleAt("data.csv")?.documentId).toBe(g.documentId);
    await shutdownLive();
  }
}, 120_000);

it("ED1-K9b Bob typed in the view before it was admitted: his keystrokes are kept, as his own publication or under ED-14/ED-15, never dropped when the view becomes the bound document", async () => {
  for (let seed = 1; seed <= 10; seed++) {
    const { a, b, text } = await sameFileTwice(seed, "2");
    const t = text(b) ?? "";
    // Both keystrokes, once each, around one copy of the file; Alice holds the same text.
    expect([seed, [...t].sort().join(""), text(a), b.disk.files.get("data.csv")]).toEqual([
      seed,
      [..."12a,b\n"].sort().join(""),
      t,
      t,
    ]);
    expect(t.endsWith("a,b\n")).toBe(true);
    await shutdownLive();
  }
}, 120_000);

it("ED1-K10 a file named in G before any device holds it is bound and written once a peer sends it", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const g = fileGenesis(PROJECT, "n.md", "N\n");
  // Alice names the node before anyone holds the document: Bob's handle is unavailable.
  writeTextNode(a.index, PROJECT, "n.md", g.nodeId, g.url, { peer: "a", name: "A" });
  await quiet(net, all);
  expect(b.repo.handles[g.documentId as DocumentId]?.inState(["unavailable", "requesting"])).toBe(
    true,
  );
  // Then Alice holds it (her file, same bytes: adopted in place, ED-15) and sends it.
  a.disk.files.set("n.md", "N\n");
  await openFile(a, "n.md");
  await until(net, all, () => b.disk.files.get("n.md"), "N\n");
  expect(b.docs.paths).toContain("n.md");
  expect((b.docs.handleAt("n.md")?.doc() as FileDoc | undefined)?.text).toBe("N\n");
});

it("ED1-K5a a claim retried after an outside edit merges through mergeOutside: a malformed point falls back to the heads, never throws", async () => {
  // The claim path: her file changes outside between the open and the first keystroke.
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  a.disk.files.set("notes.md", "a\n");
  await openFile(a, "notes.md");
  a.disk.edit("notes.md", "a\nb\n");
  type(a, "notes.md", "X");
  await until(net, all, () => b.disk.files.get("notes.md"), "Xa\nb\n");
  expect(a.disk.files.get("notes.md")).toBe("Xa\nb\n");
  // The one merge, on points that do not hold: each falls back to the document's heads.
  const repo = new Repo({ isEphemeral: true });
  try {
    for (const point of [
      "not json",
      '{"heads":"x"}',
      encodeSyncPoint(["ff".repeat(32)], "other"),
      undefined,
    ]) {
      const h = repo.create<{ text: string }>({ text: "one\n" });
      const heads = A.getHeads(h.doc());
      const merged = mergeOutside(h, point, "one\ntwo\n");
      expect([point, h.doc().text]).toEqual([point, "one\ntwo\n"]);
      expect(merged?.done?.merged.length).toBeGreaterThan(0);
      expect(merged?.heads).not.toEqual(heads);
    }
  } finally {
    await repo.shutdown();
  }
});

it("ED1-K5b a node url written with #heads is admitted, bound and projected like its bare url", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  const g = fileGenesis(PROJECT, "n.md", "N\n");
  const withHeads = stringifyAutomergeUrl({
    documentId: g.documentId as DocumentId,
    heads: encodeHeads([g.hash]),
  });
  expect(withHeads).toContain("#");
  a.disk.files.set("n.md", "N\n");
  writeTextNode(a.index, PROJECT, "n.md", g.nodeId, withHeads, { peer: "a", name: "A" });
  await openFile(a, "n.md");
  type(a, "n.md", "!");
  await until(net, all, () => b.disk.files.get("n.md"), "!N\n");
  for (const d of all) {
    expect(d.set.has(g.documentId)).toBe(true);
    expect(d.docs.paths).toEqual(["n.md"]);
    expect(d.docs.handleAt("n.md")?.documentId).toBe(g.documentId);
  }
});

it("ED1-K4a a variant forked from a file document is admitted with that document and synced on the real Repo: a late variant list is pulled (the ED1-T6 pattern)", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  await publish(net, all, a, "notes.md", "n\n");
  // Alice's variant exists before it is listed: its first frames, if any, are dropped (AH-2).
  const variant = a.repo.create<{ text: string }>({ text: "variant of notes\n" });
  await quiet(net, all);
  const file = a.docs.handleAt("notes.md");
  file?.change((d) => {
    const doc = d as { meta?: { variants?: { url: string }[] } };
    doc.meta ??= {};
    doc.meta.variants = [{ url: variant.url }];
  });
  await until(
    net,
    all,
    () => b.repo.handles[variant.documentId]?.doc()?.text,
    "variant of notes\n",
  );
  for (const d of all) {
    expect(d.set.has(variant.documentId)).toBe(true);
    expect(d.set.isBase(variant.documentId)).toBe(true); // a variant, never a file document
  }
});

it("ED1-K4b root and file variants share the 255 budget: past it no device admits one, and admission stays sticky", () => {
  const url = () => generateAutomergeUrl();
  const listing = (urls: string[]) => ({ meta: { variants: urls.map((u) => ({ url: u })) } });
  const root = url();
  const g = parseAutomergeUrl(url()).documentId;
  const file = url();
  const fileId = parseAutomergeUrl(file).documentId;
  const rootVariants = Array.from({ length: 200 }, url);
  const fileVariants = Array.from({ length: 100 }, url);
  const devicesSeen: string[][] = [];
  for (let device = 0; device < 2; device++) {
    const set = new AdmittedSet();
    set.setRoot(rootRef(root));
    set.setIndex(g);
    set.refresh(listing(rootVariants));
    expect(set.refreshIndex([file])).toEqual([fileId]);
    const added = set.refreshVariants(fileId, listing(fileVariants));
    // 200 + 55 = 255: the 256th variant is admitted by no device.
    expect(added).toHaveLength(55);
    const ids = [...rootVariants, ...fileVariants].map((u) => parseAutomergeUrl(u).documentId);
    expect(ids.filter((id) => set.has(id))).toHaveLength(255);
    expect(set.has(ids[255] as string)).toBe(false);
    // Sticky: lists that shrink take nothing back, and a freed slot is not reused for later ones.
    set.refresh(listing([]));
    expect(set.refreshVariants(fileId, listing([...fileVariants.slice(60), url()]))).toEqual([]);
    expect(ids.filter((id) => set.has(id))).toHaveLength(255);
    // A variant lists nothing: one level, as for the root.
    expect(set.refreshVariants(ids[0] as string, listing([url()]))).toEqual([]);
    devicesSeen.push(ids.filter((id) => set.has(id)));
  }
  expect(devicesSeen[0]).toEqual(devicesSeen[1]);
});

it("ED1-K7a when the aside name is taken, Go moves her file to the next free name and returns it: her file is kept, Go owns nothing, the banner names where", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  b.disk.files.set("notes.md", "bob\n");
  b.disk.files.set("notes (ma version).md", "another of bob's\n");
  await publish(net, all, a, "notes.md", "alice\n");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  await b.docs.takeTheirs("notes.md");
  await quiet(net, all);
  // Her file is kept, under the next free name; the other one is untouched.
  expect(b.disk.files.get("notes (ma version 2).md")).toBe("bob\n");
  expect(b.disk.files.get("notes (ma version).md")).toBe("another of bob's\n");
  expect(await b.disk.owned("notes (ma version 2).md")).toBe(false);
  expect(await b.disk.owned("notes (ma version).md")).toBe(false);
  // The shared version takes the path, and the banner says where hers went.
  await until(net, all, () => b.disk.files.get("notes.md"), "!alice\n");
  expect(b.docs.banners).toContainEqual({
    kind: "moved",
    path: "notes.md",
    aside: "notes (ma version 2).md",
  });
  expect(b.docs.banners.some((x) => x.kind === "homonym")).toBe(false);
});

/** SHA-256 of `text` in UTF-8, as the webview sends it to Go's SetAside. */
const sha256 = async (text: string) =>
  new Uint8Array(await crypto.subtle.digest("SHA-256", new TextEncoder().encode(text)));

it("ED1-K7b with no free name in 99, nothing moves and the banner stays", async () => {
  const { net, all } = await project();
  const [a, b] = all as [Device, Device];
  b.disk.files.set("notes.md", "bob\n");
  b.disk.files.set("notes (ma version).md", "1\n");
  for (let n = 2; n <= 99; n++) b.disk.files.set(`notes (ma version ${n}).md`, `${n}\n`);
  await publish(net, all, a, "notes.md", "alice\n");
  await until(net, all, () => b.docs.banners.some((x) => x.kind === "homonym"), true);
  await b.docs.takeTheirs("notes.md");
  await quiet(net, all);
  expect(b.disk.files.get("notes.md")).toBe("bob\n");
  expect(await b.disk.owned("notes.md")).toBe(false);
  // The banner carries the name Go answered with (ED1 K review 14), and every other file of hers
  // is untouched, never owned by Go.
  const go = await b.disk.setAside("notes.md", "ma version", await sha256("bob\n"));
  expect(go.outcome).toBe("taken");
  expect(b.docs.banners).toContainEqual(
    expect.objectContaining({
      kind: "homonym",
      path: "notes.md",
      aside: { outcome: "taken", name: go.name },
    }),
  );
  expect(b.disk.files.get("notes (ma version).md")).toBe("1\n");
  for (let n = 2; n <= 99; n++) {
    expect(b.disk.files.get(`notes (ma version ${n}).md`)).toBe(`${n}\n`);
    expect(await b.disk.owned(`notes (ma version ${n}).md`)).toBe(false);
  }
  expect(b.docs.banners.some((x) => x.kind === "moved")).toBe(false);
});

it("ED1-K3c a heading conflict merged into a closed file document is corrected without opening it, on every writing device, to one level; a reader writes no fix; one watch per handle", async () => {
  const { net, all } = await project(["a", "b", "c"]);
  const [a, b, c] = all as [Device, Device, Device];
  c.locked = true; // a reader
  c.docs.rightsChanged();
  await publish(net, all, a, "notes.typ", "= T\n", "\n");
  await until(net, all, () => c.docs.handleAt("notes.typ")?.doc()?.text, "\n= T\n");
  // Apart, Alice and Bob each raise the heading of a file nobody has open.
  for (const [x, y] of [
    ["a", "b"],
    ["a", "c"],
    ["b", "c"],
  ] as const)
    net.partition(x, y);
  type(a, "notes.typ", "=", 1);
  type(b, "notes.typ", "==", 1);
  for (const [x, y] of [
    ["a", "b"],
    ["a", "c"],
    ["b", "c"],
  ] as const)
    net.link(x, y);
  const text = (d: Device) => d.docs.handleAt("notes.typ")?.doc()?.text;
  await until(net, all, () => new Set(all.map(text)).size, 1);
  // One level: Alice's or Bob's, never the four the merge alone gives.
  expect(["\n== T\n", "\n=== T\n"]).toContain(text(a));
  // The reader wrote no fix: no change of the document carries its actor.
  const handle = c.docs.handleAt("notes.typ");
  const mine = A.getActorId(handle?.doc() as A.Doc<FileDoc>);
  expect(
    A.getChangesMetaSince(handle?.doc() as A.Doc<FileDoc>, []).some((m) => m.actor === mine),
  ).toBe(false);
  expect(headingWatch.holders(handle as never)).toBe(0);
  // One watch per handle: a second holder (the history panel) adds no watch.
  const ha = a.docs.handleAt("notes.typ") as never;
  expect(headingWatch.holders(ha)).toBe(1);
  const listeners = (
    a.docs.handleAt("notes.typ") as unknown as { listenerCount(e: string): number }
  ).listenerCount("change");
  const release = headingWatch.hold(ha);
  expect(headingWatch.holders(ha)).toBe(2);
  expect(
    (a.docs.handleAt("notes.typ") as unknown as { listenerCount(e: string): number }).listenerCount(
      "change",
    ),
  ).toBe(listeners);
  release();
  release(); // released once only
  expect(headingWatch.holders(ha)).toBe(1);
});

it("ED1-K3d the claim goes into root and file documents, never G; a claimed file document still passes isFileDoc", async () => {
  const { net, all } = await project(["a"]);
  const [a] = all as [Device];
  await publish(net, all, a, "notes.md", "n\n");
  const file = a.docs.handleAt("notes.md");
  const me = { id: "a", name: "A" };
  const before = A.getHeads(a.index.doc() as never);
  claimActor(a.index as never, me, undefined);
  expect(A.getHeads(a.index.doc() as never)).toEqual(before); // never G
  claimActor(file as never, me, undefined);
  const doc = file?.doc() as FileDoc;
  expect(typeof doc.meta?.claimedAt).toBe("number");
  expect(isFileDoc(doc)).toBe(true);
  const root = a.repo.create<FileDoc>({ text: "" });
  claimActor(root as never, me, undefined);
  expect(typeof root.doc().meta?.claimedAt).toBe("number");
});
