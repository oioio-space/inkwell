import { next as A } from "@automerge/automerge";
import type { DocumentId, StorageKey } from "@automerge/automerge-repo";
import { generateAutomergeUrl, parseAutomergeUrl, Repo } from "@automerge/automerge-repo";
import { describe, expect, it } from "vitest";
import { incompressible, MemoryStorage, reloaded } from "../workspace/memoryStorage";

// FM1a3: automerge-repo 2.5.6 keeps a document's last saved heads after removeDoc, so a document removed and imported
// again in the same session is not saved again (same heads), or is saved as an increment on a base storage no longer
// holds (other heads). The pnpm patch makes removeDoc leave a heads floor and forget the chunk list (after upstream
// PR #772; plan docs/plans/2026-12-14-fm1a3-removedoc-heads.md).
class Memory extends MemoryStorage {
  #held?: Promise<void>;
  /** Holds every single-key remove until the returned release: a compaction that finishes late. */
  hold(): () => void {
    let release = () => {};
    this.#held = new Promise((r) => {
      release = r;
    });
    return release;
  }
  override async remove(key: StorageKey) {
    await this.#held;
    await super.remove(key);
  }
  chunks(id: DocumentId) {
    return [...this.data.keys()].filter((k) => k.startsWith(`${id}/`));
  }
}

type Doc = { text: string };

/** An empty storage, its repo's storage layer and a new document id. */
function fresh() {
  const storage = new Memory();
  const repo = new Repo({ storage });
  const subsystem = repo.storageSubsystem;
  if (!subsystem) throw new Error("no storage subsystem");
  const { documentId: id } = parseAutomergeUrl(generateAutomergeUrl());
  return { storage, repo, subsystem, id };
}

/** A document saved, then removed from the repo and from the storage, as the app's #dropDoc does. */
async function removed(text: string) {
  const storage = new Memory();
  const repo = new Repo({ storage });
  const handle = repo.create<Doc>({ text });
  await repo.flush();
  const id = handle.documentId;
  const binary = A.save(handle.doc() as A.Doc<Doc>);
  await repo.removeFromCache(id);
  await repo.storageSubsystem?.removeDoc(id);
  expect(storage.chunks(id)).toEqual([]);
  return { storage, repo, id, binary };
}

describe("FM1a3", () => {
  it("FM1a3-1: a document removed then imported again with the same heads is saved again", async () => {
    const { storage, repo, id, binary } = await removed("kept");
    repo.import<Doc>(binary, { docId: id });
    await repo.flush([id]);
    expect(storage.chunks(id).length).toBeGreaterThan(0);
    expect(await reloaded(storage, id)).toBe("kept");
    await repo.shutdown();
  });

  it("FM1a3-2: a document removed then imported again with more changes is saved whole", async () => {
    // Past the 1 KiB snapshot under which automerge-repo always compacts: a smaller document is saved whole anyway.
    const base = incompressible(4096);
    const { storage, repo, id, binary } = await removed(base);
    const next = A.change(A.load<Doc>(binary), (d) =>
      A.splice(d, ["text"], base.length, 0, " and more"),
    );
    repo.import<Doc>(A.save(next), { docId: id });
    await repo.flush([id]);
    expect(await reloaded(storage, id)).toBe(`${base} and more`);
    await repo.shutdown();
  });

  it("FM1a3-3: a compaction that ends after the removal cannot mark the document saved", async () => {
    const { storage, repo, subsystem, id } = fresh();
    const first = A.from<Doc>({ text: "a" });
    await subsystem.saveDoc(id, first);
    const second = A.change(first, (d) => A.splice(d, ["text"], 1, 0, "b"));
    const release = storage.hold();
    // The compaction writes its snapshot, then waits to remove the first one; the removal erases both meanwhile.
    const late = subsystem.saveDoc(id, second);
    await subsystem.removeDoc(id);
    expect(storage.chunks(id)).toEqual([]);
    release();
    await late;
    await subsystem.saveDoc(id, second);
    expect(storage.chunks(id).length).toBeGreaterThan(0);
    expect(await reloaded(storage, id)).toBe("ab");
    await repo.shutdown();
  });

  it("FM1a3-4: an empty document removed then saved again is stored", async () => {
    const { storage, repo, subsystem, id } = fresh();
    const empty = A.init<Doc>();
    await subsystem.saveDoc(id, empty);
    expect(storage.chunks(id).length).toBeGreaterThan(0);
    await subsystem.removeDoc(id);
    expect(storage.chunks(id)).toEqual([]);
    await subsystem.saveDoc(id, empty);
    expect(storage.chunks(id).length).toBeGreaterThan(0);
    await repo.shutdown();
  });

  it("FM1a3-5: after a removal, compaction counts only what storage holds", async () => {
    const { storage, repo, subsystem, id } = fresh();
    const base = A.from<Doc>({ text: incompressible(4096) });
    await subsystem.saveDoc(id, base);
    await subsystem.removeDoc(id);
    // Saved again whole (one snapshot), then an increment larger than it and smaller than two of it: the next save
    // compacts, unless a forgotten copy of the snapshot is still counted.
    await subsystem.saveDoc(id, base);
    const grown = A.change(base, (d) => A.splice(d, ["text"], 0, 0, incompressible(3000)));
    const snapshot = A.save(base).length;
    const increment = A.saveSince(grown, A.getHeads(base)).length;
    expect(increment > snapshot && increment < 2 * snapshot).toBe(true);
    await subsystem.saveDoc(id, grown);
    expect(storage.chunks(id).length).toBe(2);
    await subsystem.saveDoc(
      id,
      A.change(grown, (d) => A.splice(d, ["text"], 0, 0, "x")),
    );
    expect(storage.chunks(id).length).toBe(1);
    await repo.shutdown();
  });
});
