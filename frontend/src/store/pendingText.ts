import { next as A } from "@automerge/automerge";
import { type DocHandle, decodeHeads, encodeHeads } from "@automerge/automerge-repo";
import { applyEdits, chunkEdits, type Edit, spliceAll } from "./chunked";
import { textOf } from "./genesis";

const PATH = ["text"];

/** What making the document gives: its handle, and the heads at which it holds the text first read. */
export interface Made<D> {
  handle: DocHandle<D>;
  base: A.Heads;
}

/**
 * Builds the document of a pending text. `wait()` resolves once the page is idle (true), at once
 * when an edit asks for the document (true), or when the view left with nothing typed (false: the
 * build stops there, nothing made).
 */
export type MakeDoc<D> = (wait: () => Promise<boolean>) => Promise<Made<D> | undefined>;

/** Waits for an idle moment after the next paint; returns a function that cancels the wait. */
export type Idle = (run: () => void) => () => void;

/** The page's idle time after the next paint; a timer where `requestIdleCallback` is missing. */
export const afterPaintIdle: Idle = (run) => {
  let cancel = () => {};
  const frame = requestAnimationFrame(() => {
    if (typeof requestIdleCallback === "function") {
      const id = requestIdleCallback(run, { timeout: 1000 });
      cancel = () => cancelIdleCallback(id);
    } else {
      const id = setTimeout(run, 0);
      cancel = () => clearTimeout(id);
    }
  });
  return () => {
    cancelAnimationFrame(frame);
    cancel();
  };
};

/** The view's default dwell before its document is built (see {@link PendingText}). */
export const DWELL_MS = 1000;

/** An anchor made before the document existed: its position then, and the edits made before it. */
const PROVISIONAL = /^~(\d+):(\d+)$/;

/** `pos` after `edits`, each in the coordinates the previous ones left; a deleted place goes after the insert. */
function mapThrough(pos: number, edits: readonly Edit[]): number {
  let p = pos;
  for (const e of edits) {
    if (p >= e.at + e.remove) p += e.put.length - e.remove;
    else if (p >= e.at) p = e.at + e.put.length;
  }
  return p;
}

/**
 * The text of a file shown before its document exists (OP1, plan §6): the view opens on the text
 * read from the disk, at once and editable (ED-12); the document is built after the first paint,
 * in idle time, and kept in memory (nothing is stored before the first change, ED-2). An edit made
 * before it is ready is never dropped (K9b): it is kept, in order, shown at once, the build is
 * asked for now, and the edits are written as of the text first read, at the document's base heads,
 * in one change (ADR 0028's cut for big additions), so the first change publishes it (ED-3).
 * Anchors taken before then follow the edits made after them and become Automerge cursors.
 */
export class PendingText<D = { text: string }> {
  #text: string;
  #queue: Edit[] = [];
  #handle: DocHandle<D> | undefined;
  /** The heads once the waiting edits are written: where the provisional anchors land. */
  #written: A.Heads | undefined;
  /** The heads at which the document holds the text this pending showed last. */
  #shown: A.Heads | undefined;
  #cursors = new Map<string, string>();
  #urgent = false;
  #wake: (() => void) | undefined;
  #cancelIdle: (() => void) | undefined;
  readonly #idle: Idle;
  #left = false;
  /** Closed for good: no edit is taken, no document will take them (see {@link close}). */
  #closed = false;
  #closing = new Set<() => void>();
  /** The view's first content is painted: the build may start in the next idle moment. */
  #painted = false;
  #onPainted: (() => void) | undefined;
  #ready: Promise<DocHandle<D> | undefined>;
  #listeners = new Set<(handle: DocHandle<D>) => void>();

  /**
   * How long the view stays shown before its document is built (OP1): a file glanced at while the
   * person goes through files is never built, whose build (0.5–1 s of work and tens of MB for a
   * 1 MiB file) would slow the next file's opening.
   */
  readonly #dwellMs: number;
  #dwell: ReturnType<typeof setTimeout> | undefined;

  constructor(text: string, make: MakeDoc<D>, idle: Idle = afterPaintIdle, dwellMs = DWELL_MS) {
    this.#text = text;
    this.#idle = idle;
    this.#dwellMs = dwellMs;
    this.#ready = make(() => this.#wait()).then(
      (made) => (made ? this.#land(made) : undefined),
      (err: unknown) => {
        console.warn("pending text:", err instanceof Error ? err.message : "failed");
        return undefined;
      },
    );
  }

  /** The document once made; undefined before, or if the view left before anything was typed. */
  get handle(): DocHandle<D> | undefined {
    return this.#handle;
  }

  /** Resolves with the document once made (asking for it now), undefined if it never will be. */
  ready(): Promise<DocHandle<D> | undefined> {
    this.#hurry();
    return this.#ready;
  }

  /** Runs `fn` with the document once made (now if it is); returns a function that stops it. */
  onReady(fn: (handle: DocHandle<D>) => void): () => void {
    if (this.#handle) {
      fn(this.#handle);
      return () => {};
    }
    this.#listeners.add(fn);
    return () => this.#listeners.delete(fn);
  }

  /**
   * Once the document is built: the heads at which it holds the text shown until then (the read
   * text and the edits made before), which a view moving onto the document reconciles from.
   */
  get heads(): A.Heads | undefined {
    return this.#shown;
  }

  /** The text: the read one with the waiting edits, then the document's. */
  text(): string {
    return this.#handle ? (textOf(this.#handle.doc()) ?? "") : this.#text;
  }

  /** Edits waiting for the document (each in the coordinates the previous ones left). */
  get waiting(): number {
    return this.#handle ? 0 : this.#queue.length;
  }

  /** True once {@link close}d: the view takes no more keystroke. */
  get closed(): boolean {
    return this.#closed;
  }

  /**
   * FD-6, FD-11: the file turns out opted out here, so no document will ever take these keystrokes
   * (a document of its bytes is a peer's). Synchronously: the waiting edits are dropped from the
   * queue and returned as the text they make, the view is told (it turns read-only before any
   * await) and every later edit is ignored. The caller writes that text to the file.
   */
  close(): string {
    const text = this.text();
    if (this.#handle || this.#closed) return text;
    this.#closed = true;
    this.#queue = [];
    for (const fn of this.#closing) fn();
    this.#closing.clear();
    return text;
  }

  /** Runs `fn` once, when the pending text is {@link close}d; returns a function that stops it. */
  onClosed(fn: () => void): () => void {
    if (this.#closed) {
      fn();
      return () => {};
    }
    this.#closing.add(fn);
    return () => this.#closing.delete(fn);
  }

  /** Applies `edits` (in order, each in the coordinates the previous ones left) as one change. */
  edit(edits: readonly Edit[]): void {
    if (edits.length === 0 || this.#closed) return;
    const handle = this.#handle;
    if (handle) {
      // A document that is not `{text: string}` takes no edit (ED1 round 4, B2).
      if (textOf(handle.doc()) !== undefined)
        applyEdits(handle as unknown as DocHandle<{ text: string }>, edits, PATH);
      return;
    }
    let text = this.#text;
    for (const e of edits) text = text.slice(0, e.at) + e.put + text.slice(e.at + e.remove);
    this.#text = text;
    this.#queue.push(...edits);
    this.#hurry();
  }

  /** A stable anchor on the character at `pos`, following later edits. */
  cursor(pos: number): string {
    const handle = this.#handle;
    if (handle) return A.getCursor(handle.doc(), PATH, pos);
    return `~${this.#queue.length}:${pos}`;
  }

  /** Where `cursor` is now. */
  resolve(cursor: string): number {
    const handle = this.#handle;
    const m = PROVISIONAL.exec(cursor);
    if (!m) return handle ? A.getCursorPosition(handle.doc(), PATH, cursor) : 0;
    const at = mapThrough(Number(m[2]), this.#queue.slice(Number(m[1])));
    if (!handle) return at;
    const doc = handle.doc();
    let real = this.#cursors.get(cursor);
    if (real === undefined) {
      const then = this.#written ? A.view(doc, this.#written) : doc;
      if (at >= (textOf(then)?.length ?? 0)) return textOf(doc)?.length ?? 0;
      real = A.getCursor(then, PATH, at);
      this.#cursors.set(cursor, real);
    }
    return A.getCursorPosition(doc, PATH, real);
  }

  /**
   * The view says its first content is on screen: from then on the build goes on in the page's
   * idle moments (never before: the build would delay the first paint by its whole length).
   */
  shown(): void {
    if (this.#painted || this.#dwell !== undefined) return;
    const go = () => {
      this.#dwell = undefined;
      this.#painted = true;
      const run = this.#onPainted;
      this.#onPainted = undefined;
      run?.();
    };
    if (this.#dwellMs <= 0) go();
    else this.#dwell = setTimeout(go, this.#dwellMs);
  }

  /**
   * The page goes (OP1): the edits waiting are written now, in this call, into the document `make`
   * builds at once, so the flush that follows stores them in the event's own microtasks, as any
   * typed key (E2E1). Nothing to do once the document is built, or with no edit waiting.
   */
  writeNow(make: () => Made<D>): void {
    if (this.#handle || this.#queue.length === 0) return;
    this.#land(make());
  }

  /** The view left: the build stops, unless an edit waits (it is written, never dropped). */
  leave(): void {
    this.#left = true;
    if (this.#queue.length > 0) this.#hurry();
    else this.#wakeUp();
  }

  #hurry(): void {
    this.#urgent = true;
    this.#wakeUp();
  }

  #wakeUp(): void {
    clearTimeout(this.#dwell);
    this.#dwell = undefined;
    this.#cancelIdle?.();
    this.#cancelIdle = undefined;
    this.#onPainted = undefined;
    this.#wake?.();
  }

  /**
   * One step of the build: now when urgent, else at the page's next idle moment once the view is
   * painted; false once the view left with nothing typed.
   */
  #wait(): Promise<boolean> {
    if (this.#urgent) return Promise.resolve(true);
    if (this.#left) return Promise.resolve(false);
    return new Promise<boolean>((resolve) => {
      this.#wake = () => {
        this.#wake = undefined;
        resolve(this.#urgent || !this.#left);
      };
      const later = () => {
        this.#cancelIdle = this.#idle(() => {
          this.#cancelIdle = undefined;
          this.#wake?.();
        });
      };
      if (this.#painted) later();
      else this.#onPainted = later;
    });
  }

  #land({ handle, base }: Made<D>): DocHandle<D> {
    // Already written now (the page went, `writeNow`): the build that ends later adds nothing.
    if (this.#handle) return this.#handle;
    const queue = this.#queue;
    if (queue.length > 0 && textOf(handle.doc()) !== undefined) {
      let heads = base;
      for (const batch of chunkEdits(queue)) {
        const next = handle.changeAt(encodeHeads(heads), (d) => spliceAll(d, PATH, batch));
        if (next) heads = decodeHeads(next);
      }
      this.#written = heads;
    }
    this.#shown = this.#written ?? base;
    this.#handle = handle;
    for (const fn of this.#listeners) fn(handle);
    this.#listeners.clear();
    return handle;
  }
}
