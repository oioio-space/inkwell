// @vitest-environment node
import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type DocumentId,
  encodeHeads,
  generateAutomergeUrl,
  type PeerId,
  parseAutomergeUrl,
} from "@automerge/automerge-repo";
import { encodeCBOR, fileActor, toHex } from "@inkwell/protocol";
import { afterEach, expect, it } from "vitest";
import { admittedUrls } from "../store/fileIndex";
import { type FileDoc, fileGenesis, isFileGenesis } from "../store/genesis";
import {
  type Device,
  devices,
  openFile,
  PROJECT,
  shutdown,
  type,
  until,
} from "../workspace/ed1kit";
import { rivalGenesis } from "./admission";
import { AdmittedSet } from "./scope";
import { SimNet } from "./simnet";
import { rootRef } from "./testkit";

let live: Device[] = [];
afterEach(async () => {
  await shutdown(live);
  live = [];
});

const idOf = (url: AutomergeUrl) => parseAutomergeUrl(url).documentId;

it("ED1-T4 ED-4 the admitted set is root, G, the variants and the text nodes of G; known once root and G are read", () => {
  const [root, index, variant, file, stranger] = Array.from({ length: 5 }, () =>
    generateAutomergeUrl(),
  ) as AutomergeUrl[];
  const set = new AdmittedSet();
  set.setRoot(rootRef(root as AutomergeUrl));
  set.setIndex(idOf(index as AutomergeUrl));
  expect(set.known).toBe(false);
  set.refresh({ meta: { variants: [{ url: variant }] } });
  // The root is read, G is not: still not known, the text nodes not yet admitted.
  expect(set.known).toBe(false);
  expect(set.refreshIndex([file, "not a url", `automerge:${"x".repeat(90)}`])).toEqual([
    idOf(file as AutomergeUrl),
  ]);
  expect(set.known).toBe(true);
  for (const url of [root, index, variant, file])
    expect(set.has(idOf(url as AutomergeUrl))).toBe(true);
  expect(set.has(idOf(stranger as AutomergeUrl))).toBe(false);
  expect(set.ids.size).toBe(4);
  // Within an epoch the set only grows: a node gone from G stays admitted.
  set.refreshIndex([]);
  expect(set.has(idOf(file as AutomergeUrl))).toBe(true);
  // G read first, then the root: known only once both are.
  const other = new AdmittedSet();
  other.setRoot(rootRef(generateAutomergeUrl()));
  other.setIndex(idOf(index as AutomergeUrl));
  other.refreshIndex([]);
  expect(other.known).toBe(false);
  other.refresh(undefined);
  expect(other.known).toBe(true);
});

/** A sync message carrying `changes` (encoded), as a repo would send it. */
function syncWith(changes: Uint8Array[]): Uint8Array {
  return A.encodeSyncMessage({ heads: [], need: [], have: [], changes });
}

it("ED1-T5 ED-5 a change with deps [] that is not the document's genesis is refused and counted", async () => {
  const g = fileGenesis(PROJECT, "data.csv", "a,b\n");
  const aF = toHex(fileActor(PROJECT));
  const anchor = {
    actor: aF,
    isGenesis: (c: Parameters<typeof isFileGenesis>[2]) => isFileGenesis(PROJECT, g.documentId, c),
  };
  // The genesis and a device's later change pass.
  let doc = A.load<FileDoc>(g.change);
  doc = A.change(A.clone(doc, { actor: "aa".repeat(16) }), (d) => A.splice(d, ["text"], 0, 0, "x"));
  expect(rivalGenesis(syncWith(A.getAllChanges(doc)), anchor)).toBe(false);
  // The same, as a whole document in one chunk (what Automerge 3 sends a peer that has nothing).
  expect(rivalGenesis(syncWith([A.save(doc)]), anchor)).toBe(false);
  // A rival genesis: deps [], another actor or another text.
  const rival = A.getLastLocalChange(
    A.change(A.init<FileDoc>({ actor: "bb".repeat(16) }), { time: 0 }, (d) => {
      d.text = "forged";
    }),
  ) as Uint8Array;
  expect(rivalGenesis(syncWith([rival]), anchor)).toBe(true);
  expect(rivalGenesis(syncWith([A.save(A.load(rival))]), anchor)).toBe(true);
  // A second change by aF is refused too.
  const second = A.getLastLocalChange(
    A.change(A.load<FileDoc>(g.change, { actor: aF }), (d) => A.splice(d, ["text"], 0, 0, "y")),
  ) as Uint8Array;
  expect(rivalGenesis(syncWith([g.change, second]), anchor)).toBe(true);
  // Fail closed (review DS-3): a change chunk that does not decode refuses its message.
  const garbled = g.change.slice();
  garbled.fill(0xff, 14); // past the chunk header: its checksum no longer holds
  expect(rivalGenesis(syncWith([g.change, garbled]), anchor)).toBe(true);

  // Through the adapter: Bob drops Alice's rival frame, counts it, and keeps the real document.
  const net = new SimNet(5);
  const { all } = await devices(net, ["a", "b"]);
  live = all;
  const [a, b] = all as [Device, Device];
  net.link("a", "b");
  await net.settle();
  a.disk.files.set("data.csv", "a,b\n");
  await openFile(a, "data.csv");
  type(a, "data.csv", "1");
  await until(net, all, () => b.docs.handleAt("data.csv")?.doc()?.text, "1a,b\n");
  const before = b.docs.handleAt("data.csv")?.heads();
  const frame = encodeCBOR({
    type: "sync",
    senderId: "a",
    targetId: "b",
    documentId: g.documentId,
    data: syncWith([rival]),
  });
  net.inject("b", "a" as PeerId, frame);
  await net.settle();
  expect(b.drops.get("rival-genesis")).toBe(1);
  expect(b.docs.handleAt("data.csv")?.heads()).toEqual(before);
});

it("ED1-T6 ED-6 a cached handle admitted late: B's opened genesis is in the cache, A's first frame is dropped, B reads the node; find alone starts no sync (hasPeer false, heads unequal), shareConfigChanged makes both sides equal", async () => {
  const net = new SimNet(6);
  const { all } = await devices(net, ["a", "b"], { start: false });
  live = all;
  const [a, b] = all as [Device, Device];
  a.docs.start(a.index);
  // Bob has read G (no node yet): his set is known. His reading of the node comes later.
  b.set.refreshIndex(admittedUrls(b.index.doc(), undefined).slice(1));
  net.link("a", "b");
  await net.settle();
  // Both hold the same file: Bob opens his, so its genesis handle is in his cache, not admitted.
  for (const d of [a, b]) d.disk.files.set("data.csv", "a,b\n");
  const g = fileGenesis(PROJECT, "data.csv", "a,b\n");
  await openFile(b, "data.csv");
  expect(b.repo.handles[g.documentId as DocumentId]?.isReady()).toBe(true);
  expect(b.set.has(g.documentId)).toBe(false);
  expect(b.set.known).toBe(true);
  // When Bob's scope change has found the newly admitted document (find alone), before
  // shareConfigChanged runs: no sync with Alice, heads unequal.
  const states: { hasPeer: boolean; equal: boolean }[] = [];
  const share = b.repo.shareConfigChanged.bind(b.repo);
  b.repo.shareConfigChanged = () => {
    if (b.set.has(g.documentId) && states.length === 0) {
      const sync = b.repo.synchronizer.docSynchronizers[g.documentId as DocumentId];
      states.push({
        hasPeer: sync?.hasPeer("a" as PeerId) ?? false,
        equal:
          JSON.stringify(b.repo.handles[g.documentId as DocumentId]?.heads()) ===
          JSON.stringify(a.repo.handles[g.documentId as DocumentId]?.heads()),
      });
    }
    share();
  };
  // Alice publishes: her frames for the document reach Bob before he reads the node (AH-2).
  await openFile(a, "data.csv");
  type(a, "data.csv", "1");
  await until(net, all, () => admittedUrls(b.index.doc(), undefined).includes(g.url), true);
  // Dropped as outside a known set (AH-2, parsePeerMessage: #not-admitted): Bob still has the genesis only.
  expect(b.drops.get("invalid peer message") ?? 0).toBeGreaterThan(0);
  expect(b.repo.handles[g.documentId as DocumentId]?.heads()).toEqual(encodeHeads([g.hash]));
  // Bob reads the node: the scope change pulls the document.
  b.docs.start(b.index);
  await until(net, all, () => b.repo.handles[g.documentId as DocumentId]?.doc()?.text, "1a,b\n");
  expect(states).toEqual([{ hasPeer: false, equal: false }]);
  expect(b.repo.handles[g.documentId as DocumentId]?.heads()).toEqual(
    a.repo.handles[g.documentId as DocumentId]?.heads(),
  );
});
