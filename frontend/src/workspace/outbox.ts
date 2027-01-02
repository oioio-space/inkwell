/**
 * The outbox (FD-4, FM1b-4b): the keystrokes no document may keep, as records in the storage alone, which a start
 * returns to their files; and among them the safety copies of the page that goes (FO-3, docs/protocol/spec.md §4.10.3).
 */

import type * as A from "@automerge/automerge";
import { toHex } from "@inkwell/protocol";
import type { JournalStorage } from "../store/journal";
import { parseRecord } from "../store/jsonRecord";

/**
 * FM1b-4b: the outbox, `[KEPT, id, h]` → a {@link Kept} record: `id` is the document the keystrokes came from, `h` the
 * SHA-256 of its heads then. Never a document id (FD-11).
 */
export const KEPT = "inkwell-fm1b4b-kept";

/** What her file at `path` should hold instead of `read`: keystrokes waiting for a write (FD-4, FD-11). */
export interface Kept {
  path: string;
  read: string;
  text: string;
  /** FO-3: the document a safety copy's keystrokes were written to, and its heads then. */
  landed?: { id: string; heads: A.Heads };
  /** FD-4: the shared document this return goes to, wherever its file is by then. */
  to?: string;
  /** GF-4: its file was seen gone: another one under its name is not it, unless it holds the text she typed on. */
  gone?: true;
}

const fromUtf8 = new TextDecoder();

function asKept(k: Record<string, unknown> | null | undefined): Kept | undefined {
  if (typeof k?.path !== "string" || typeof k.read !== "string" || typeof k.text !== "string")
    return undefined;
  const at = k.landed as Kept["landed"] | null;
  const landed = typeof at?.id === "string" && Array.isArray(at.heads);
  const to = typeof k.to === "string" ? { to: k.to } : {};
  return {
    path: k.path,
    read: k.read,
    text: k.text,
    ...(landed ? { landed: at } : {}),
    ...to,
    ...(k.gone === true && { gone: true as const }),
  };
}

/** A record of the outbox, or undefined for bytes that are not one. */
export function keptOf(data: Uint8Array | undefined): Kept | undefined {
  // A non-fatal decoder never throws: damaged bytes read as text that is not a record.
  return asKept(parseRecord(fromUtf8.decode(data)));
}

/** FO-3: the outbox key of the safety copy of the opening `id`. */
export const copyKey = (id: string) => [KEPT, "opening", id];
/** FO-3: the session item of the safety copies a project's page has not stored yet. */
const UNSAVED = "inkwell.kept.";

/**
 * FO-3: the safety copies of this page, by the id of their opening. One whose save Go has not acknowledged is also in
 * the tab's session, written in the same call, since a reload cuts the page's requests in flight (as store/journal.ts
 * does for the documents).
 */
export class SafetyCopies {
  readonly #copied = new Map<string, Kept>();
  readonly #unsaved = new Map<string, Kept>();
  readonly #key: string;

  constructor(
    projectId: Uint8Array,
    private readonly session: JournalStorage | undefined,
    private readonly store: {
      save(key: string[], kept: Kept): Promise<void>;
      remove(key: string[]): Promise<void>;
    },
  ) {
    this.#key = UNSAVED + toHex(projectId);
  }

  has(id: string): boolean {
    return this.#copied.has(id);
  }

  get(id: string): Kept | undefined {
    return this.#copied.get(id);
  }

  /** Writes the safety copy `id`, over its earlier version; one that fails never keeps the others out. */
  async write(id: string, kept: Kept): Promise<void> {
    this.#copied.set(id, kept);
    this.#unsaved.set(id, kept);
    this.#writeSession();
    try {
      await this.#save(id, kept);
    } catch (err) {
      console.warn("files: a safety copy not stored:", err instanceof Error ? err.name : "failed");
    }
  }

  /** The page goes: the copies whose save failed are saved again. */
  retry(): void {
    for (const [id, kept] of [...this.#unsaved]) void this.write(id, kept);
  }

  /** At the start, before anything is judged: the copies the last page of this tab could not store are stored. */
  restore(): void {
    let raw: string | null = null;
    try {
      raw = this.session?.getItem(this.#key) ?? null;
    } catch {
      // Unreadable: nothing to take back.
    }
    for (const [id, value] of Object.entries(parseRecord(raw) ?? {})) {
      const kept = asKept(value as Record<string, unknown> | null);
      if (!kept) continue;
      this.#unsaved.set(id, kept);
      // Not stored: it stays in the session, for the next start.
      void this.#save(id, kept).catch(() => {});
    }
  }

  /** The record of `id` went back to its file and left the storage: nothing of the copy `kept` remains. */
  forget(id: string, kept: Kept): void {
    this.#copied.delete(id);
    this.#acknowledged(id, kept);
  }

  /** Removes the copy `id`, if there is one. */
  async drop(id: string): Promise<void> {
    if (!this.#copied.delete(id)) return;
    this.#unsaved.delete(id);
    this.#writeSession();
    await this.store.remove(copyKey(id)).catch(() => {});
  }

  /** Removes the copies whose keystrokes are in the document `documentId`, which is about to leave the storage. */
  async dropLanded(documentId: string): Promise<void> {
    for (const [id, kept] of this.#copied) if (kept.landed?.id === documentId) await this.drop(id);
  }

  async #save(id: string, kept: Kept): Promise<void> {
    await this.store.save(copyKey(id), kept);
    this.#acknowledged(id, kept);
  }

  #acknowledged(id: string, kept: Kept): void {
    if (this.#unsaved.get(id) !== kept) return;
    this.#unsaved.delete(id);
    this.#writeSession();
  }

  #writeSession(): void {
    try {
      if (this.#unsaved.size === 0) this.session?.removeItem(this.#key);
      else this.session?.setItem(this.#key, JSON.stringify(Object.fromEntries(this.#unsaved)));
    } catch {
      // No room or no session: the storage alone has them.
    }
  }
}
