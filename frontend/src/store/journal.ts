import { next as A } from "@automerge/automerge";
import type { AutomergeUrl, DocHandle, DocumentId } from "@automerge/automerge-repo";
import { parseRecord } from "./jsonRecord";

/**
 * A write-ahead journal of the edits Go may not have stored when the page goes (OP1, SAV-03b).
 *
 * The page's writes reach Go as HTTP POSTs; a reload cancels those still in flight, and Wails
 * retires the old page's session at the new page's first poll, so the last keystrokes' write can
 * be lost whatever the transport does. The standard answer is to save what is not yet durable,
 * synchronously, in `pagehide` (MDN, Window: pagehide event; web.dev, Page Lifecycle API:
 * « save state in pagehide or visibilitychange ») into Web Storage, which `sessionStorage` keeps
 * across a reload of the same tab (MDN, Window.sessionStorage), and to take it back at the next
 * start. What is saved is `A.saveSince(doc, baseline)`, the changes after the heads known to be
 * stored, which `A.loadIncremental` (here through `repo.import` with the document id) applies
 * again idempotently (Automerge, « Storage »: saveSince / loadIncremental).
 *
 * The baseline of a document is the heads it had just before a `flush` whose promise resolved:
 * `repo.flush` resolves once the storage acknowledged what it was given, and the store's writes
 * still owed (`pending`) are awaited with it. A document never flushed here has no baseline: its
 * whole history is journaled (a superset; a document just loaded and edited is small).
 */

/** The journal's storage: `sessionStorage`, or a test's own. */
export type JournalStorage = Pick<Storage, "getItem" | "setItem" | "removeItem">;

/** What the journal reads of the repo: its handles, and its public flush, find and import. */
export interface JournalRepo {
  readonly handles: Record<string, DocHandle<unknown>>;
  flush(documents?: DocumentId[]): Promise<void>;
  find<T>(
    id: AutomergeUrl | DocumentId,
    options?: { allowableStates?: string[] },
  ): Promise<DocHandle<T>>;
  import<T>(binary: Uint8Array, args?: { docId?: DocumentId }): DocHandle<T>;
  on(event: "doc-metrics", fn: (m: { type: string; documentId?: DocumentId }) => void): unknown;
}

/** Past this many characters of journal (4 MiB of base64), the least recently changed documents are left out. */
export const JOURNAL_CAP = 4 * 1024 * 1024;

const keyOf = (project: string) => `inkwell.journal.${project}`;

interface Saved {
  v: 1;
  project: string;
  entries: { id: string; data: string }[];
}

function toBase64(bytes: Uint8Array): string {
  let s = "";
  for (let i = 0; i < bytes.length; i += 0x8000)
    s += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(s);
}

function fromBase64(text: string): Uint8Array {
  const s = atob(text);
  const out = new Uint8Array(s.length);
  for (let i = 0; i < s.length; i++) out[i] = s.charCodeAt(i);
  return out;
}

const ready = (repo: JournalRepo) =>
  Object.values(repo.handles).filter((h) => h.isReady() && h.doc() !== undefined);

export class SaveJournal {
  readonly #storage: JournalStorage | undefined;
  readonly #project: string;
  readonly #cap: number;
  readonly #pending: () => Promise<void>;
  /** Per document id: heads known to be stored. */
  readonly #baseline = new Map<string, A.Heads>();
  /** Per document id: when its heads last differed from the baseline (for the cap's order). */
  readonly #changed = new Map<string, number>();
  #clock = 0;

  constructor(o: {
    storage: JournalStorage | undefined;
    project: string;
    cap?: number;
    /** The store's writes still owed, awaited with each flush (GoStorageAdapter.pendingWrites). */
    pending?: () => Promise<void>;
  }) {
    this.#storage = o.storage;
    this.#project = o.project;
    this.#cap = o.cap ?? JOURNAL_CAP;
    this.#pending = o.pending ?? (() => Promise.resolve());
  }

  /**
   * `heads` of `id` are durable or derivable without this page: read from storage, or a file's
   * genesis (computed again from its text). Sets the baseline if none is known yet; an older one
   * only makes the journal a larger superset.
   */
  known(id: string, heads: A.Heads): void {
    if (!this.#baseline.has(id)) this.#baseline.set(id, heads);
  }

  /**
   * Takes the baseline of every document as it is loaded from storage (the repo's public
   * `doc-metrics` « doc-loaded »), and of every document already ready now (just opened, never
   * edited yet): a document only viewed is then never journaled, nor flushed for nothing.
   */
  watch(repo: JournalRepo): void {
    repo.on("doc-metrics", (m) => {
      if (m.type !== "doc-loaded" || !m.documentId) return;
      const id = m.documentId;
      void repo.handles[id]?.whenReady().then(() => {
        const doc = repo.handles[id]?.doc() as A.Doc<unknown> | undefined;
        if (doc) this.known(id, A.getHeads(doc));
      });
    });
    for (const h of ready(repo)) this.known(h.documentId, A.getHeads(h.doc() as A.Doc<unknown>));
  }

  /** The heads known to be stored for `id` (undefined: never flushed here). */
  baseline(id: string): A.Heads | undefined {
    return this.#baseline.get(id);
  }

  /** Notes which documents differ from their baseline now (the cap keeps the latest first). */
  #note(repo: JournalRepo): DocHandle<unknown>[] {
    const out: DocHandle<unknown>[] = [];
    for (const h of ready(repo)) {
      const base = this.#baseline.get(h.documentId);
      if (base && A.equals(base, A.getHeads(h.doc() as A.Doc<unknown>))) continue;
      out.push(h);
      if (!this.#changed.has(h.documentId)) this.#changed.set(h.documentId, ++this.#clock);
    }
    return out;
  }

  /** Whether a document changed since its baseline (the idle flush runs only then). */
  changed(repo: JournalRepo): boolean {
    return this.#note(repo).length > 0;
  }

  /**
   * Flushes the ready documents now (the call starts in this tick: a `pagehide` caller keeps the
   * event's own microtasks, E2E1) and, once storage acknowledged it, advances each document's
   * baseline to the heads it had when the flush started.
   */
  async flush(repo: JournalRepo): Promise<void> {
    const handles = ready(repo);
    const heads = handles.map(
      (h) => [h.documentId, A.getHeads(h.doc() as A.Doc<unknown>)] as const,
    );
    await Promise.all([repo.flush(handles.map((h) => h.documentId)), this.#pending()]);
    for (const [id, at] of heads) {
      this.#baseline.set(id, at);
      const now = repo.handles[id]?.doc() as A.Doc<unknown> | undefined;
      if (now && A.equals(A.getHeads(now), at)) this.#changed.delete(id);
    }
  }

  /**
   * The page goes: writes, synchronously, the changes of every document after its baseline into
   * the journal, the most recently changed first, within the cap. Returns how many documents were
   * journaled and how many were left out by the cap (logged).
   */
  write(repo: JournalRepo): { written: number; skipped: number } {
    if (!this.#storage) return { written: 0, skipped: 0 };
    const changed = this.#note(repo).sort(
      (a, b) => (this.#changed.get(b.documentId) ?? 0) - (this.#changed.get(a.documentId) ?? 0),
    );
    const entries: Saved["entries"] = [];
    let size = 0;
    let skipped = 0;
    for (const h of changed) {
      const base = this.#baseline.get(h.documentId) ?? [];
      const data = toBase64(A.saveSince(h.doc() as A.Doc<unknown>, base));
      if (size + data.length > this.#cap) {
        skipped++;
        continue;
      }
      size += data.length;
      entries.push({ id: h.documentId, data });
    }
    if (skipped > 0)
      console.warn(`journal: ${skipped} changed document(s) past the cap, not journaled`);
    if (entries.length === 0) return { written: 0, skipped };
    const saved: Saved = { v: 1, project: this.#project, entries };
    try {
      this.#storage.setItem(keyOf(this.#project), JSON.stringify(saved));
    } catch (err) {
      console.warn("journal: not written:", err instanceof Error ? err.message : "failed");
      return { written: 0, skipped: skipped + entries.length };
    }
    return { written: entries.length, skipped };
  }

  /**
   * At the next start, before any view opens: applies this project's journal to the repo (each
   * document found first, so what storage holds is loaded, then the journaled changes imported over
   * it), lets the repo store them, and clears the journal once that flush resolved. A journal of
   * another project is never read. Returns how many documents it applied.
   */
  static async replay(
    repo: JournalRepo,
    storage: JournalStorage | undefined,
    project: string,
  ): Promise<number> {
    if (!storage) return 0;
    let raw: string | null = null;
    try {
      raw = storage.getItem(keyOf(project));
    } catch {
      // unreadable storage: nothing to replay
    }
    const saved = parseRecord(raw) as Saved | undefined;
    if (saved?.v !== 1 || saved.project !== project) return 0;
    const applied: DocumentId[] = [];
    for (const e of saved.entries) {
      const id = e.id as DocumentId;
      try {
        // What storage holds is loaded first (never asking the network: a document never stored
        // has nothing to find); then the journal is imported over it, or creates it (a journal
        // from empty heads is a whole save).
        await repo
          .find(id, { allowableStates: ["ready", "unavailable", "requesting"] })
          .catch(() => undefined);
        const handle = repo.import(fromBase64(e.data), { docId: id });
        if (!handle.isReady()) handle.doneLoading();
        applied.push(id);
      } catch (err) {
        console.warn(
          "journal: an entry was not applied:",
          err instanceof Error ? err.message : "failed",
        );
      }
    }
    await repo.flush(applied);
    storage.removeItem(keyOf(project));
    return applied.length;
  }
}
