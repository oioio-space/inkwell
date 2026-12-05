// @vitest-environment node
import { readFileSync, realpathSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { next as A } from "@automerge/automerge";
import { type AutomergeUrl, type PeerId, Repo } from "@automerge/automerge-repo";
import { fileActor, fromHex, toHex } from "@inkwell/protocol";
import { expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { type FileDoc, fileGenesis, indexGenesis, isFileGenesis, openGenesis } from "./genesis";

type Vector = {
  id: string;
  context: {
    project_id_hex: string;
    path?: string;
    text?: string;
    other_path?: string;
    root_url?: string;
  };
  expect: Record<string, unknown> & { other?: Record<string, string> };
};
// The corpus is found through the real frontend folder (node_modules is a link to it in the gate's
// mutant copies, which hold frontend/ alone).
const frontend = dirname(
  realpathSync(fileURLToPath(new URL("../../node_modules", import.meta.url))),
);
const corpus = JSON.parse(
  readFileSync(join(frontend, "..", "protocol", "vectors", "filegenesis.json"), "utf8"),
) as { vectors: Vector[] };
const vector = (id: string) => corpus.vectors.find((v) => v.id === id) as Vector;
const bytesOf = (g: { actor: string; change: Uint8Array; hash: string; documentId: string }) => ({
  actor_hex: g.actor,
  change_hex: toHex(g.change),
  change_hash: g.hash,
  document_id: g.documentId,
});

it("ED1-V1 ED-1 the file genesis vector: bytes, documentId and node id; an empty file; two paths with the same content give two documents", () => {
  for (const id of ["FILE-GENESIS-1", "FILE-GENESIS-2", "FILE-GENESIS-3"]) {
    const v = vector(id);
    const project = fromHex(v.context.project_id_hex);
    const g = fileGenesis(project, v.context.path as string, v.context.text as string);
    expect({ ...bytesOf(g), node_id: g.nodeId }).toEqual({
      actor_hex: v.expect.actor_hex,
      change_hex: v.expect.change_hex,
      change_hash: v.expect.change_hash,
      document_id: v.expect.document_id,
      node_id: v.expect.node_id,
    });
    // The id is checkable from the change alone (ED-5).
    expect(isFileGenesis(project, g.documentId, A.decodeChange(g.change))).toBe(true);
    if (v.expect.other) {
      const o = fileGenesis(project, v.context.other_path as string, v.context.text as string);
      expect(o.documentId).toBe(v.expect.other.document_id);
      expect(o.documentId).not.toBe(g.documentId);
      expect(o.nodeId).not.toBe(g.nodeId);
    }
  }
  // An empty file is an empty text.
  const empty = vector("FILE-GENESIS-2");
  const doc = A.load<FileDoc>(
    fileGenesis(fromHex(empty.context.project_id_hex), "empty.txt", "").change,
  );
  expect(doc.text).toBe("");
  expect(doc.origin?.toString()).toBe("empty.txt");
});

it("ED1-V2 ED-1 the index G genesis vector (ADR 0030 §3): bytes and documentId", () => {
  const v = vector("G-GENESIS-1");
  const g = indexGenesis(fromHex(v.context.project_id_hex), v.context.root_url as AutomergeUrl);
  expect({ ...bytesOf(g), main_node_id: g.mainNodeId }).toEqual({
    actor_hex: v.expect.actor_hex,
    change_hex: v.expect.change_hex,
    change_hash: v.expect.change_hash,
    document_id: v.expect.document_id,
    main_node_id: v.expect.main_node_id,
  });
  const c = A.decodeChange(g.change);
  expect([c.seq, c.startOp, c.time, c.deps]).toEqual([1, 1, 0, []]);
});

const project = Uint8Array.from({ length: 32 }, (_, i) => i * 3);

it("ED1-T1 ED-1 the changes after the genesis carry the device's actor, never aF", async () => {
  const aF = toHex(fileActor(project));
  const repos = ["a", "b"].map((id) => new Repo({ peerId: id as PeerId, network: [] }));
  try {
    const g = fileGenesis(project, "notes.md", "# Notes\n");
    for (const repo of repos) {
      const handle = await openGenesis<FileDoc>(repo, g);
      handle.change((d) => A.splice(d, ["text"], 0, 0, `${repo.peerId} `));
      handle.change((d) => A.splice(d, ["text"], 0, 0, "x"));
    }
    const [a, b] = repos.map((r) => r.handles[g.documentId]?.doc() as A.Doc<FileDoc>);
    const merged = A.merge(A.clone(a as A.Doc<FileDoc>), b as A.Doc<FileDoc>);
    const changes = A.getAllChanges(merged).map((c) => A.decodeChange(c));
    // One genesis, shared by both devices: the only change of aF.
    expect(changes.filter((c) => c.actor === aF).map((c) => c.hash)).toEqual([g.hash]);
    expect(changes.filter((c) => c.actor !== aF)).toHaveLength(4);
    expect(merged.text.endsWith("# Notes\n")).toBe(true);
    expect(merged.text.split("# Notes")).toHaveLength(2); // never duplicated
  } finally {
    await Promise.all(repos.map((r) => r.shutdown()));
  }
});

it("ED1-C1 automerge-repo 2.5.6 import(genesis, {docId}) over a stored document keeps its later changes", async () => {
  const store = new FakeGoStore();
  const g = fileGenesis(project, "data.csv", "a,b\n");
  // A first session adopts the file, edits it, and stores it.
  const first = new Repo({
    peerId: "a" as PeerId,
    network: [],
    storage: new GoStorageAdapter(() => store.socket()),
  });
  const h1 = await openGenesis<FileDoc>(first, g);
  h1.change((d) => A.splice(d, ["text"], 4, 0, "1,2\n"));
  // Over the cached handle, import merges: the later change stays.
  first.import(g.change, { docId: g.documentId });
  expect(h1.doc()?.text).toBe("a,b\n1,2\n");
  await first.flush();
  await first.shutdown();
  // A new session imports the genesis again over the stored document: nothing is lost.
  const storage = new GoStorageAdapter(() => store.socket());
  const second = new Repo({ peerId: "a" as PeerId, network: [], storage });
  try {
    // What is stored is read through the repo (no @hidden storage API, OP1 decision 2).
    const h2 = await openGenesis<FileDoc>(second, g, storage);
    expect(h2.isReady()).toBe(true);
    expect(h2.doc()?.text).toBe("a,b\n1,2\n");
    // And a find of the same id returns the same document.
    expect((await second.find<FileDoc>(g.url)).doc().text).toBe("a,b\n1,2\n");
  } finally {
    await second.shutdown();
  }
});
