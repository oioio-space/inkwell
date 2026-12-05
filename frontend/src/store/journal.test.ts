import { next as A } from "@automerge/automerge";
import {
  type Chunk,
  type PeerId,
  Repo,
  type StorageAdapterInterface,
  type StorageKey,
} from "@automerge/automerge-repo";
import { expect, it } from "vitest";
import { type JournalStorage, SaveJournal } from "./journal";

/** A store in memory whose writes can be dropped (a POST the reload cancelled) or held (not acknowledged yet). */
class Store implements StorageAdapterInterface {
  readonly data = new Map<string, Uint8Array>();
  drop = false;
  #held: (() => void)[] | undefined;
  hold(): void {
    this.#held = [];
  }
  release(): void {
    const held = this.#held ?? [];
    this.#held = undefined;
    for (const go of held) go();
  }
  async load(key: StorageKey) {
    return this.data.get(key.join("/"));
  }
  async save(key: StorageKey, value: Uint8Array) {
    if (this.drop) return new Promise<void>(() => {});
    const held = this.#held;
    if (held) await new Promise<void>((go) => held.push(go));
    this.data.set(key.join("/"), value);
  }
  async remove(key: StorageKey) {
    this.data.delete(key.join("/"));
  }
  async loadRange(prefix: StorageKey): Promise<Chunk[]> {
    const p = prefix.join("/");
    return [...this.data]
      .filter(([k]) => k === p || k.startsWith(`${p}/`))
      .map(([k, data]) => ({ key: k.split("/"), data }));
  }
  async removeRange(prefix: StorageKey) {
    for (const k of [...this.data.keys()]) if (k.startsWith(prefix.join("/"))) this.data.delete(k);
  }
}

/** sessionStorage in memory. */
function session(): JournalStorage & { keys(): string[] } {
  const m = new Map<string, string>();
  return {
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
    keys: () => [...m.keys()],
  };
}

const repoOn = (store: Store, id: string) =>
  new Repo({ peerId: id as PeerId, network: [], storage: store });

it("SAV-03b journal: changes not acknowledged at pagehide are replayed at the next start, once", async () => {
  const store = new Store();
  const ss = session();
  const page = repoOn(store, "page1");
  const doc = page.create<{ text: string }>({ text: "juste " });
  const journal = new SaveJournal({ storage: ss, project: "P" });
  await journal.flush(page);
  // The last keystrokes' write is lost with the page (the reload cancelled its POST).
  store.drop = true;
  doc.change((d) => {
    d.text += "avant";
  });
  expect(journal.write(page)).toEqual({ written: 1, skipped: 0 });
  // The next page: the store lacks the keystrokes; the journal brings them back, then is cleared.
  store.drop = false;
  const next = repoOn(store, "page2");
  expect(await SaveJournal.replay(next, ss, "P")).toBe(1);
  expect((await next.find<{ text: string }>(doc.url)).doc().text).toBe("juste avant");
  expect(ss.keys()).toEqual([]);
  // Stored by the replay's flush: a third page reads them from the store alone.
  const third = repoOn(store, "page3");
  expect(await SaveJournal.replay(third, ss, "P")).toBe(0);
  expect((await third.find<{ text: string }>(doc.url)).doc().text).toBe("juste avant");
  await Promise.all([next.shutdown(), third.shutdown()]);
});

it("SAV-03b journal: past the cap, the most recently changed documents are journaled first and the others counted", async () => {
  const store = new Store();
  const ss = session();
  const page = repoOn(store, "page1");
  const old = page.create<{ text: string }>({ text: "" });
  const recent = page.create<{ text: string }>({ text: "" });
  const probe = new SaveJournal({ storage: session(), project: "P" });
  await probe.flush(page);
  recent.change((d) => {
    d.text = "r";
  });
  const one = probe.write(page);
  expect(one.written).toBe(1);
  const journal = new SaveJournal({ storage: ss, project: "P", cap: 600 });
  await journal.flush(page);
  old.change((d) => {
    d.text = "o".repeat(2000);
  });
  expect(journal.changed(page)).toBe(true); // the old one is noted first
  recent.change((d) => {
    d.text = "rr";
  });
  expect(journal.write(page)).toEqual({ written: 1, skipped: 1 });
  const saved = JSON.parse(ss.getItem("inkwell.journal.P") ?? "{}") as {
    entries: { id: string }[];
  };
  expect(saved.entries.map((e) => e.id)).toEqual([recent.documentId]);
  await page.shutdown();
});

it("SAV-03b journal: a journal is never applied to another project", async () => {
  const store = new Store();
  const ss = session();
  const page = repoOn(store, "page1");
  const doc = page.create<{ text: string }>({ text: "a" });
  const journal = new SaveJournal({ storage: ss, project: "P1" });
  await journal.flush(page);
  store.drop = true;
  doc.change((d) => {
    d.text = "ab";
  });
  journal.write(page);
  store.drop = false;
  const other = repoOn(store, "page2");
  expect(await SaveJournal.replay(other, ss, "P2")).toBe(0);
  expect((await other.find<{ text: string }>(doc.url)).doc().text).toBe("a");
  // P1's journal stays for P1.
  expect(ss.keys()).toEqual(["inkwell.journal.P1"]);
  await other.shutdown();
});

it("SAV-03b journal: the baseline advances only once a flush resolved (storage acknowledged it)", async () => {
  const store = new Store();
  const ss = session();
  const page = repoOn(store, "page1");
  const doc = page.create<{ text: string }>({ text: "a" });
  const journal = new SaveJournal({ storage: ss, project: "P" });
  await journal.flush(page);
  const before = journal.baseline(doc.documentId);
  doc.change((d) => {
    d.text = "ab";
  });
  store.hold();
  const flushing = journal.flush(page);
  // Not acknowledged yet: the baseline stays, and the page going now journals the change.
  expect(journal.baseline(doc.documentId)).toEqual(before);
  expect(journal.write(page)).toEqual({ written: 1, skipped: 0 });
  store.release();
  await flushing;
  expect(journal.baseline(doc.documentId)).not.toEqual(before);
  expect(journal.write(page)).toEqual({ written: 0, skipped: 0 });
  await page.shutdown();
});

it("SAV-03b journal: a document never stored is recreated from its journal", async () => {
  const store = new Store();
  const ss = session();
  const page = repoOn(store, "page1");
  const journal = new SaveJournal({ storage: ss, project: "P" });
  // Created and typed into, and the page goes before anything reached the store.
  store.drop = true;
  const doc = page.create<{ text: string }>({ text: "" });
  doc.change((d) => {
    d.text = "neuf";
  });
  expect(journal.write(page)).toEqual({ written: 1, skipped: 0 });
  store.drop = false;
  const next = repoOn(store, "page2");
  expect(await SaveJournal.replay(next, ss, "P")).toBe(1);
  const again = next.handles[doc.documentId];
  expect(again?.isReady()).toBe(true);
  expect((again?.doc() as { text: string } | undefined)?.text).toBe("neuf");
  // Stored by the replay's flush.
  const third = repoOn(store, "page3");
  expect((await third.find<{ text: string }>(doc.url)).doc().text).toBe("neuf");
  await Promise.all([next.shutdown(), third.shutdown()]);
});

it("SAV-03b journal: a document only viewed (loaded from storage, or a genesis seeded here) is never journaled", async () => {
  const store = new Store();
  const first = repoOn(store, "page1");
  const stored = first.create<{ text: string }>({ text: "stocké" });
  await first.flush();
  await first.shutdown();
  const ss = session();
  const page = repoOn(store, "page2");
  const journal = new SaveJournal({ storage: ss, project: "P" });
  journal.watch(page);
  const viewed = await page.find<{ text: string }>(stored.url);
  // A file's document seeded from its genesis: derivable, told to the journal (FileDocs onSeeded).
  const seeded = page.create<{ text: string }>({ text: "genèse" });
  journal.known(seeded.documentId, A.getHeads(seeded.doc()));
  await new Promise((r) => setTimeout(r, 0));
  expect(journal.changed(page)).toBe(false);
  expect(journal.write(page)).toEqual({ written: 0, skipped: 0 });
  // A keystroke in the viewed one is journaled.
  viewed.change((d) => {
    d.text += "!";
  });
  expect(journal.write(page)).toEqual({ written: 1, skipped: 0 });
  await page.shutdown();
});
