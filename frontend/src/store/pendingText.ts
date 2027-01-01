import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { applyEdits, type Edit, splicePieces } from "./chunked";
import { textOf } from "./genesis";
import { writeAtHandle } from "./writeAt";

const PATH = ["text"];

/** What making the document gives: its handle, and the heads at which it holds the text first read. */
export interface Made<D> {
  handle: DocHandle<D>;
  base: A.Heads;
}

/**
 * Builds the document of a pending text. `wait()` resolves once the page is idle (true), at once
 * when an edit asks for the document (true), or when the view left with nothing typed (false: the
 * build stops there, nothing made); `wait(true)`, for an edit or the leaving only.
 */
export type MakeDoc<D> = (
  wait: (typed?: boolean) => Promise<boolean>,
) => Promise<Made<D> | undefined>;

/** Told that the view leaves its document; what it returns runs once the text is this pending's again. */
export type TakenBack = () => (() => void) | undefined;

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

/** An anchor is its document's: the number of the document it was made on, then the anchor there. */
const ANCHOR = /^(\d+)\|(.*)$/s;
/** One made before that document existed: its position then, and the edits made before it. */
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
 *
 * A document that will not be the file's leaves the view the way it came ({@link PendingText.takeBack},
 * FD-4): in one call, its text is read for the last time and the next edit waits for another document.
 */
export class PendingText<D = { text: string }> {
  /** The text the next document holds first: the waiting edits come after it. */
  #read: string;
  #text: string;
  #queue: Edit[] = [];
  #handle: DocHandle<D> | undefined;
  /** The heads at which the document holds the text this pending showed last: where the provisional anchors land. */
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
  #make: MakeDoc<D>;
  /** The build under way, or ended; an edit made after one that ended with nothing asks for another. */
  #ready!: Promise<DocHandle<D> | undefined>;
  #ended = false;
  /** The number of that build: one the view no longer waits for lands nowhere. */
  #builds = 0;
  /** The number of the document the view is on, or will be: every anchor names it. */
  #document = 0;
  #leaving = new Set<TakenBack>();
  #listeners = new Set<(handle: DocHandle<D>) => void>();

  /**
   * How long the view stays shown before its document is built (OP1): a file glanced at while the
   * person goes through files is never built, whose build (0.5–1 s of work and tens of MB for a
   * 1 MiB file) would slow the next file's opening.
   */
  readonly #dwellMs: number;
  #dwell: ReturnType<typeof setTimeout> | undefined;

  constructor(text: string, make: MakeDoc<D>, idle: Idle = afterPaintIdle, dwellMs = DWELL_MS) {
    this.#read = text;
    this.#text = text;
    this.#idle = idle;
    this.#dwellMs = dwellMs;
    this.#make = make;
    this.#build();
  }

  #build(): void {
    this.#ended = false;
    const build = ++this.#builds;
    this.#ready = this.#make((typed) => this.#wait(typed)).then(
      (made) => {
        if (build !== this.#builds) return this.#closed ? undefined : this.#ready;
        this.#ended = made === undefined;
        return made ? this.#land(made) : undefined;
      },
      (err: unknown) => {
        if (build === this.#builds) this.#ended = true; // it gave nothing: the next edit asks again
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

  /** Runs `fn` with each document once made (now if one is); returns a function that stops it. */
  onReady(fn: (handle: DocHandle<D>) => void): () => void {
    this.#listeners.add(fn);
    if (this.#handle) fn(this.#handle);
    return () => this.#listeners.delete(fn);
  }

  /**
   * Runs `fn` each time the view must leave its document, still there ({@link takeBack}): an editor gives it, in
   * that call, the keys it still held, and edits this text again. What `fn` returns runs once the text is here
   * again: an anchor is taken anew there. Returns a function that stops it.
   */
  onTakenBack(fn: TakenBack): () => void {
    this.#leaving.add(fn);
    return () => this.#leaving.delete(fn);
  }

  /**
   * FD-4: the document will not be the file's. In this call its text is read for the last time and it takes no other
   * edit: the next ones wait here for the document `make` builds. Returns that text, which the caller gives back to
   * the file. An anchor on the document left is refused from then on (an undo of the grid that needs it too). A
   * document not in place yet held none of the waiting edits: they wait on, after the text returned.
   */
  takeBack(make: MakeDoc<D>): string {
    this.#leaveDocument();
    this.#urgent = this.#queue.length > 0;
    this.#make = make;
    this.#build();
    return this.#read;
  }

  /** The view leaves the document, if one is in place: its text is this pending's from now on. */
  #leaveDocument(): void {
    const after = [...this.#leaving].map((fn) => fn());
    if (this.#handle) this.#takeText();
    for (const run of after) run?.();
  }

  /** The document's text becomes this one's, and every anchor on that document is refused. */
  #takeText(): void {
    this.#text = this.text();
    this.#read = this.#text;
    this.#document++;
    this.#handle = undefined;
    this.#shown = undefined;
    this.#queue = [];
    this.#cursors.clear();
  }

  /** Whether the view left ({@link leave}) and was not shown again since ({@link back}). */
  get left(): boolean {
    return this.#left;
  }

  /** The view is shown again. */
  back(): void {
    this.#left = false;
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
   * FD-6, FD-11: the file turns out opted out here, or changes name (FD-7), so no document will ever take these
   * keystrokes (a document of its bytes is a peer's). Synchronously: the view leaves the document it may be on
   * ({@link takeBack}), the waiting edits are dropped from the queue and returned as the text they make, the view is
   * told (it turns read-only before any await) and every later edit is ignored. The caller writes that text to the
   * file.
   */
  close(): string {
    if (this.#closed) return this.#text;
    this.#leaveDocument();
    const text = this.#text;
    this.#queue = [];
    this.#builds++;
    this.#closed = true;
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
    if (this.#ended) this.#build(); // the view had left with nothing typed: it was still on the screen
  }

  /** A stable anchor on the character at `pos`, following later edits of this document. */
  cursor(pos: number): string {
    const handle = this.#handle;
    const at = handle ? A.getCursor(handle.doc(), PATH, pos) : `~${this.#queue.length}:${pos}`;
    return `${this.#document}|${at}`;
  }

  /**
   * Where `anchor` is now. One of another document is refused: every genesis of a project has the same author, so it
   * would name some other character here.
   */
  resolve(anchor: string): number {
    const [, number, cursor = ""] = ANCHOR.exec(anchor) ?? [];
    if (Number(number) !== this.#document) throw new Error("an anchor of another document");
    const handle = this.#handle;
    const m = PROVISIONAL.exec(cursor);
    if (!m) return handle ? A.getCursorPosition(handle.doc(), PATH, cursor) : 0;
    const at = mapThrough(Number(m[2]), this.#queue.slice(Number(m[1])));
    if (!handle) return at;
    const doc = handle.doc();
    let real = this.#cursors.get(cursor);
    if (real === undefined) {
      const then = this.#shown ? A.view(doc, this.#shown) : doc;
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
   * painted (`typed`: only once an edit asks for it); false once the view left with nothing typed.
   */
  #wait(typed = false): Promise<boolean> {
    if (this.#urgent) return Promise.resolve(true);
    if (this.#left) return Promise.resolve(false);
    return new Promise<boolean>((resolve) => {
      this.#wake = () => {
        this.#wake = undefined;
        resolve(this.#urgent || !this.#left);
      };
      if (typed) return;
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
    const queue = this.#queue;
    if (queue.length > 0 && textOf(handle.doc()) !== undefined) {
      this.#shown = writeAtHandle(handle, base, splicePieces<D>(queue, PATH)) ?? base;
    } else this.#shown = base;
    this.#handle = handle;
    for (const fn of this.#listeners) fn(handle);
    return handle;
  }
}
