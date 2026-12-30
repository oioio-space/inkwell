import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { EditorState, type Extension, Prec, type Transaction } from "@codemirror/state";
import { EditorView, ViewPlugin } from "@codemirror/view";
import { profileNativeStage } from "../perf/nativeDispatch";
import { applyEdits, type Edit, splicePieces } from "../store/chunked";
import { holdsHeads } from "../store/heads";
import { growthRefused } from "../store/limits";
import { writeAt } from "../store/writeAt";
import { afterNextPaint } from "../ui/afterPaint";
import { applyAmPatchesToCm, isReconcileTx, reconcileAnnotationType } from "./amPatches";

export { isReconcileTx, reconcileAnnotationType };

/** An editor's typed edits the document has not received yet (they wait for the paint). */
interface Waiting {
  readonly waiting: boolean;
  flush(): void;
  confirm(): void;
  /** Runs `fn` once what waits is in the document. */
  onceWritten(fn: () => void): void;
}
const editorsOf = new WeakMap<object, Set<Waiting>>();
const editorOfView = new WeakMap<EditorView, Waiting>();
/** Every live editor, whatever its document: the page writes them all as it goes. */
const live = new Set<Waiting>();
const writes = { paint: 0, deadline: 0 };

/** The scheduled writes of typed keys so far, by what made them: the paint or the deadline (TY1-6). */
export function typedWrites(): Readonly<typeof writes> {
  return { ...writes };
}

/**
 * Writes now the keys typed in the editors of `handle` that wait for the paint. Call it before
 * reading the document with the editor's offsets, or writing to it at them, outside a shortcut or
 * a click (those already flush).
 */
export function flushTyped(handle: DocHandle<unknown>): void {
  for (const editor of editorsOf.get(handle) ?? []) editor.flush();
}

/** Writes now the keys typed in every editor of the page, whatever its document: the page is going. */
export function flushAllTyped(strict = false): void {
  for (const editor of live) {
    editor.flush();
    if (strict) editor.confirm();
  }
}

const waitingEditor = (handle: DocHandle<unknown>): Waiting | undefined =>
  [...(editorsOf.get(handle) ?? [])].find((e) => e.waiting);

/** Whether keys typed in an editor of `handle` are not in the document yet (a key waits, or a rebase is in flight). */
export function typingWaits(handle: DocHandle<unknown>): boolean {
  return waitingEditor(handle) !== undefined;
}

/** Runs `fn` once the keys typed in every editor of `handle` are in the document: now if none wait. */
export function whenWritten(handle: DocHandle<unknown>, fn: () => void): void {
  const editor = waitingEditor(handle);
  if (editor) editor.onceWritten(() => whenWritten(handle, fn));
  else fn();
}

/**
 * Runs `fn` once the keys typed in `view` are in its document: now if none wait, or if `view` has
 * no document. For a reader of the document reacting to a typed key (the language service).
 */
export function whenTypedWritten(view: EditorView, fn: () => void): void {
  const editor = editorOfView.get(view);
  if (editor?.waiting) editor.onceWritten(() => whenTypedWritten(view, fn));
  else fn();
}

// Keys that only type text (or prepare it): the edit they make may wait for the paint. Any other
// key may run a command that reads or writes the document, so what waits is written first.
const PREFIX_KEYS = new Set(["Shift", "CapsLock", "AltGraph", "Dead", "Process", "Unidentified"]);
const typesText = (e: KeyboardEvent): boolean =>
  e.isComposing ||
  PREFIX_KEYS.has(e.key) ||
  (e.key.length === 1 && !e.ctrlKey && !e.metaKey && !e.altKey);

const profiled = <T>(work: () => T): T =>
  import.meta.env.VITE_PERF_NATIVE === "1" ? profileNativeStage("automerge-ui", work) : work();

/** Typed edits that could not be written: the document is the source of truth, say what is lost. */
function reportLost(edits: readonly Edit[], error: unknown): void {
  const chars = edits.reduce((n, e) => n + e.put.length, 0);
  console.error(`amSync: ${chars} typed characters were not written to the document`, error);
}

/**
 * The editor's side of a document, in place of `automergeSyncPlugin`: the same two-way
 * reconciliation, plus what the size gate asks (ADR 0028):
 *
 * - a local edit that would take the text past 4 Mi characters is refused before anything is
 *   written (`onRefused` tells the person); a peer's growth is applied, since refusing it would
 *   break convergence, and the text only gets read-only where it is shown;
 * - an addition of more than 64 Ki characters (a paste) goes into the document in changes of
 *   64 Ki, 7 bytes of WASM per character instead of 300, on every write path.
 *
 * A typed key is written after the next paint (PERF-TYPE-native), so its handler only updates the
 * editor; a window that paints writes one change per frame (TY1-4). Until then the editor is ahead
 * of the document: a shortcut, a click, leaving the editor or the page write it first;
 * `flushTyped` and `whenWritten` are for other readers. A window that stops painting writes it at
 * the deadline of {@link afterNextPaint}, so every reader waiting for typed text sees it by then
 * (TY1-5), during a composition too: what is composed so far is written and the composition goes
 * on (TY1-7).
 */
export function amSync({
  handle,
  path,
  onRefused,
  from,
}: {
  handle: DocHandle<{ text: string }>;
  path: string[];
  onRefused?: (chars: number) => void;
  /**
   * The heads at which the document holds the editor's text, when it is not the document's own
   * (an editor that ran on a file's text before its document was built, OP1): what the document
   * holds beyond them is brought into the editor at once.
   */
  from?: A.Heads;
}): Extension {
  if (!handle.isReady()) {
    throw new Error("ensure the handle is ready before initializing the sync");
  }
  const gate = sizeGate(onRefused);
  // Set by CodeMirror's DOM input path (a typed character) just before it dispatches, which it
  // does synchronously: a handler that swallows the key leaves no flag for a later transaction.
  let typed = false;
  const typing = Prec.highest(
    EditorView.inputHandler.of(() => {
      typed = true;
      queueMicrotask(() => {
        typed = false;
      });
      return false;
    }),
  );
  const plugin = ViewPlugin.fromClass(
    class implements Waiting {
      reconciledHeads = from ?? A.getHeads(handle.doc());
      isProcessingCmTransaction = false;
      // Local edits not yet in the document, in order, in the coordinates of reconciledHeads.
      pending: Edit[] = [];
      failed = false;
      // Voids the scheduled write of what waits; undefined when none is scheduled.
      cancelScheduled: (() => void) | undefined;
      // The waiting edits are being written concurrently with a change that came in; `local` is
      // set, to the heads of the last change written, when the handle runs that write.
      rebase: { local?: A.Heads } | undefined;
      afterWrite: Array<() => void> = [];
      constructor(readonly view: EditorView) {
        handle.on("change", this.onChange);
        view.contentDOM.addEventListener("blur", this.flush);
        document.addEventListener("visibilitychange", this.flush);
        window.addEventListener("pagehide", this.flush);
        // Captured, so it runs before the command the key or the click starts.
        window.addEventListener("keydown", this.onKey, true);
        window.addEventListener("pointerdown", this.flush, true);
        const editors = editorsOf.get(handle) ?? new Set<Waiting>();
        editorsOf.set(handle, editors.add(this));
        editorOfView.set(view, this);
        live.add(this);
        // Out of the constructor: a view's update may not dispatch.
        if (from && !A.equals(from, A.getHeads(handle.doc()))) queueMicrotask(this.onChange);
      }
      get waiting() {
        return this.pending.length > 0 || this.rebase !== undefined;
      }
      onceWritten(fn: () => void) {
        this.afterWrite.push(fn);
      }
      confirm() {
        if (this.failed || this.waiting || this.view.composing) {
          throw new Error("editor input could not be confirmed");
        }
      }
      update(update: { transactions: readonly Transaction[] }) {
        // Only the typed insert itself waits; anything else in the same update (a paste, an undo,
        // a command) is written now, after what waits.
        const deferred =
          typed &&
          update.transactions.every(
            (tr) => !tr.docChanged || isReconcileTx(tr) || tr.isUserEvent("input.type"),
          );
        typed = false;
        collectEdits(update.transactions, this.pending);
        if (this.pending.length === 0) return;
        if (deferred && document.visibilityState === "visible") this.schedule();
        else this.flush();
      }
      onKey = (e: KeyboardEvent) => {
        if (!typesText(e)) this.flush();
      };
      schedule() {
        this.cancelScheduled ??= afterNextPaint((by) => {
          writes[by]++;
          this.flush();
        });
      }
      /** What waits is being written otherwise: the scheduled write is void (TY1-3). */
      unschedule() {
        this.cancelScheduled?.();
        this.cancelScheduled = undefined;
      }
      /** Writes the waiting edits as one change (several for a big paste, ADR 0028). */
      flush = () => {
        this.unschedule();
        if (this.pending.length === 0) return;
        const edits = this.pending;
        this.pending = [];
        // Changes made here are ignored by the listener below.
        this.isProcessingCmTransaction = true;
        try {
          profiled(() => applyEdits(handle, edits, path));
          this.reconciledHeads = A.getHeads(handle.doc());
        } catch (error) {
          this.failed = true;
          reportLost(edits, error);
        } finally {
          this.isProcessingCmTransaction = false;
        }
        this.written();
      };
      /**
       * Runs the callbacks waiting for the write once the current call ends (a microtask), never
       * during it: a flush may run inside a CodeMirror update (this plugin's, or another's calling
       * flushTyped), where a callback that dispatches is forbidden and the view answers by
       * disabling this plugin for good. The write itself is already done.
       */
      written() {
        const fns = this.afterWrite;
        this.afterWrite = [];
        if (fns.length > 0)
          queueMicrotask(() => {
            for (const fn of fns) fn();
          });
      }
      onChange = () => {
        if (this.isProcessingCmTransaction || !handle.isReady()) return;
        const current = A.getHeads(handle.doc());
        if (this.rebase) {
          // Until the handle has run the concurrent write below, the editor already shows it.
          const local = this.rebase.local;
          if (!local) return;
          this.rebase = undefined;
          this.reconcile(local, current);
          this.written();
          return;
        }
        if (A.equals(current, this.reconciledHeads)) return;
        if (this.pending.length > 0) this.rebaseWaiting();
        else this.reconcile(this.reconciledHeads, current);
      };
      /**
       * Another change came in while typed edits wait. They are written as of the text the editor
       * shows (reconciledHeads), concurrently with that change, cut as every write (ADR 0028); once
       * they land, the editor receives only what the other change adds to them. Inside a "change"
       * listener the handle may run the write now or right after the listeners: either way, the
       * heads of the written changes are known exactly, not guessed from the document's history.
       */
      rebaseWaiting() {
        this.unschedule();
        const edits = this.pending;
        const base = this.reconciledHeads;
        this.pending = [];
        const rebase: { local?: A.Heads } = {};
        this.rebase = rebase;
        try {
          handle.update((doc) => {
            if (!holdsHeads(doc, base)) {
              this.recover(doc, edits, new Error("the document no longer has the edits' base"));
              return doc;
            }
            try {
              return profiled(() => {
                const pieces = splicePieces<{ text: string }>(edits, path);
                const written = writeAt(doc, base, pieces);
                rebase.local = written.heads ?? base;
                return written.doc;
              });
            } catch (error) {
              // writeAt leaves the document untouched when a piece throws (ES1, W3).
              this.recover(doc, edits, error);
              return doc;
            }
          });
        } catch (error) {
          this.recover(handle.doc(), edits, error);
        }
      }
      /**
       * The waiting edits cannot be written where they were typed (the document was replaced by
       * one without that history, or refuses changes): the editor takes the document's text, the
       * single source of truth, and the lost keys are reported.
       */
      recover(doc: A.Doc<{ text: string }>, edits: readonly Edit[], error: unknown) {
        this.rebase = undefined;
        reportLost(edits, error);
        const text = path.reduce<unknown>((o, k) => (o as Record<string, unknown>)?.[k], doc);
        this.view.dispatch({
          changes: { from: 0, to: this.view.state.doc.length, insert: String(text ?? "") },
          annotations: reconcileAnnotationType.of({}),
        });
        this.reconciledHeads = A.getHeads(doc);
        this.written();
      }
      reconcile(from: A.Heads, to: A.Heads) {
        applyAmPatchesToCm(this.view, path, A.diff(handle.doc(), from, to));
        this.reconciledHeads = to;
      }
      destroy() {
        try {
          this.flush();
        } finally {
          handle.off("change", this.onChange);
          this.view.contentDOM.removeEventListener("blur", this.flush);
          document.removeEventListener("visibilitychange", this.flush);
          window.removeEventListener("pagehide", this.flush);
          window.removeEventListener("keydown", this.onKey, true);
          window.removeEventListener("pointerdown", this.flush, true);
          editorsOf.get(handle)?.delete(this);
          live.delete(this);
          this.written();
        }
      }
    },
  );
  return [gate, typing, plugin];
}

/** Appends the local transactions' edits, each in the coordinates the previous ones left. */
/**
 * The size gate of a local edit (ADR 0028): one that would take the text past 4 Mi characters is
 * refused before anything is written (`onRefused` tells the person); a reconciliation never is.
 */
export function sizeGate(onRefused?: (chars: number) => void): Extension {
  return EditorState.transactionFilter.of((tr) => {
    if (!tr.docChanged || isReconcileTx(tr)) return tr;
    if (!growthRefused(tr.startState.doc.length, tr.newDoc.length)) return tr;
    onRefused?.(tr.newDoc.length);
    return [];
  });
}

/** The edits `transactions` made, in order, each in the coordinates the previous ones left. */
export function collectEdits(transactions: readonly Transaction[], edits: Edit[]): void {
  for (const tr of transactions) {
    if (isReconcileTx(tr) || tr.changes.empty) continue;
    tr.changes.iterChanges((fromA, toA, fromB, _toB, inserted) => {
      edits.push({ at: fromB, remove: toA - fromA, put: inserted.toString() });
    });
  }
}
