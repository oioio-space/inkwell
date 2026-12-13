import { next as A } from "@automerge/automerge";
import type { DocHandle, DocHandleChangePayload } from "@automerge/automerge-repo";
import { holdsHeads } from "../store/heads";
import { actionMessage, type HDoc } from "./types";

/**
 * X-04: two people change the level of one heading at the same time (one makes it level 2, the other
 * level 3); both add marker characters and the merge shows `====`, a level no one wrote. The
 * correction is judged from the merged state alone, so every device that sees the state decides alike
 * (docs/plans/2026-12-03-x04b-heading-watch.md; decision of 2026-12-03 in docs/autonomous-decisions.md).
 *
 * - HW-1 (when) At {@link watchHeadings} and on every `change` event whose patches touch a line's
 *   marker run, whatever `source` says (automerge-repo 2.5.6 sets `"change"` on every event). The
 *   listener never throws into the handle: an error is reported and the later listeners still run.
 * - HW-2 (conflict: a level no one wrote) A marker run is the maximal run of `=` or `#` opening a line,
 *   followed by a space or tab. A character's writer is the change that inserted it (its op id from
 *   `getCursor`). A run is in conflict when (a) two of its characters have concurrent writers and
 *   (b) it is longer than the run every one of its writers had at its own heads. All writers count:
 *   nothing is cut below a level someone wrote.
 * - HW-3 (what goes) While the run is in conflict: among the characters with a concurrent writer, the
 *   smallest raw actor wins (a derived actor is ordered by its own string), and every character whose
 *   writer is concurrent with one of the winner's writers in this run goes.
 * - HW-4 (the write) Each target op id is resolved inside the change, and deleted only if the cursor
 *   there is still that op id (a deleted character resolves to its old position). Nothing left: no
 *   change. The message names the cause: the winner's change and actor, the changes that lost.
 * - HW-5 (convergence) Deletions by op id commute; the judgment depends only on the run's op ids and
 *   the change graph, so every device judges one state alike, and a state without conflict writes nothing.
 * - HW-6 (wiring) `HistoryState.attach` arms the watch, which scans once; its stop is called at `detach`.
 * - HW-7 (cost) Characters are grouped by writer. « x is in y's past » is false at once when x's last op
 *   is not below y's first (Lamport); otherwise it reads y's past, a bit set over the changes numbered as
 *   they are indexed (no order assumed), built once per writer by a walk that stops at every change whose past is already known
 *   (a later writer's walk ends at an earlier one's), so an attach scan reads the history about once,
 *   whoever wrote the headings. The op → change index is built on first need, then extended. A
 *   writer's own run (one view per writer and line) is taken only when a free bound is inconclusive,
 *   and cached by writer and line. A run longer than {@link MAX_RUN} or with more than
 *   {@link MAX_WRITERS} writers is not judged (warned once per document).
 */

type Change = ReturnType<typeof A.getChangesMetaSince>[number];

const TEXT = ["text"];
/** HW-7: a longer run is not judged. */
export const MAX_RUN = 64;
/** HW-7: a run with more writers is not judged. */
export const MAX_WRITERS = 16;

/** Length of the marker run opening the line at `from`, 0 when the line does not open with one (HW-2). */
function runLength(text: string, from: number): number {
  const c = text[from];
  if (c !== "=" && c !== "#") return 0;
  let n = 1;
  while (text[from + n] === c) n++;
  const next = text[from + n];
  return next === " " || next === "\t" ? n : 0;
}

/** The changes of one document, by hash and by actor, and what is known of them (HW-7). */
export class ChangeIndex {
  readonly #byHash = new Map<string, Change>();
  readonly #byActor = new Map<string, Change[]>();
  /** Each change's number, in causal order (a change's past has smaller numbers). */
  readonly #id = new Map<string, number>();
  /** The past of each change asked about, by hash (see {@link ChangeIndex.inPast}). */
  readonly #past = new Map<string, Uint32Array>();
  readonly #ownRun = new Map<string, number>();
  #heads: string[] = [];
  /** A run too long or with too many writers was reported. */
  warned = false;

  /** Indexes the changes of `doc` not indexed yet. */
  cover(doc: A.Doc<unknown>): void {
    const since = holdsHeads(doc, this.#heads) ? this.#heads : [];
    for (const c of A.getChangesMetaSince(doc, since)) {
      if (this.#byHash.has(c.hash)) continue;
      this.#byHash.set(c.hash, c);
      this.#id.set(c.hash, this.#id.size);
      const list = this.#byActor.get(c.actor);
      if (!list) this.#byActor.set(c.actor, [c]);
      else {
        list.push(c);
        // Kept in `seq` order for `writerOf`'s search, whatever order the changes are indexed in.
        if ((list.at(-2) as Change).seq > c.seq) list.sort((x, y) => x.seq - y.seq);
      }
    }
    this.#heads = A.getHeads(doc);
  }

  /** The change that made the op `counter@actor`. */
  writerOf(op: string): Change | undefined {
    const at = op.indexOf("@");
    const counter = Number(op.slice(0, at));
    const list = this.#byActor.get(op.slice(at + 1)) ?? [];
    let lo = 0;
    let hi = list.length - 1;
    let found: Change | undefined;
    while (lo <= hi) {
      const mid = (lo + hi) >> 1;
      const m = list[mid] as Change;
      if (m.startOp <= counter) {
        found = m;
        lo = mid + 1;
      } else hi = mid - 1;
    }
    return found && counter <= found.maxOp ? found : undefined;
  }

  /** Whether `x` is in `y`'s past (strictly). */
  inPast(x: Change, y: Change): boolean {
    // Lamport: a change's first op is above every op of its past.
    if (x.maxOp >= y.startOp) return false;
    const id = this.#id.get(x.hash) as number;
    // A change numbered after y's past was built is not in it: y's past was all indexed by then.
    return ((this.#pastOf(y)[id >> 5] ?? 0) & (1 << (id & 31))) !== 0;
  }

  /** The past of `y`, a bit per change by causal number, built once per change asked about. */
  #pastOf(y: Change): Uint32Array {
    const known = this.#past.get(y.hash);
    if (known) return known;
    // Sized by every change indexed, not by y's number: no order of the numbering is assumed.
    const bits = new Uint32Array((this.#id.size >> 5) + 1);
    const stack = [...y.deps];
    while (stack.length > 0) {
      const h = stack.pop() as string;
      const id = this.#id.get(h) as number;
      if ((bits[id >> 5] as number) & (1 << (id & 31))) continue;
      bits[id >> 5] = (bits[id >> 5] as number) | (1 << (id & 31));
      const past = this.#past.get(h);
      // A change whose past is known: its past is ours, no need to walk it again.
      if (past)
        for (let i = 0; i < past.length; i++) bits[i] = (bits[i] as number) | (past[i] as number);
      else stack.push(...(this.#byHash.get(h) as Change).deps);
    }
    this.#past.set(y.hash, bits);
    return bits;
  }

  /** Neither is in the other's past. */
  concurrent(x: Change, y: Change): boolean {
    return x.hash !== y.hash && !this.inPast(x, y) && !this.inPast(y, x);
  }

  /**
   * The run `w` had, at its own heads, on the line of its character `op`: cached by writer and character,
   * as one change may raise several headings (it never changes).
   */
  ownRun(doc: A.Doc<HDoc>, w: Change, op: string): number {
    const key = `${w.hash} ${op}`;
    let n = this.#ownRun.get(key);
    if (n === undefined) {
      const v = A.view(doc, [w.hash]);
      const p = A.getCursorPosition(v, TEXT, op);
      n = runLength(v.text, v.text.lastIndexOf("\n", p - 1) + 1);
      this.#ownRun.set(key, n);
    }
    return n;
  }
}

/** One character to delete: its op id, and where it was when judged. */
export interface Target {
  op: string;
  at: number;
}

/** Why a run was corrected: whose level was kept, and which changes lost characters (HW-4). */
export interface Cause {
  kept: { change: string; actor: string };
  lost: string[];
}

export interface HeadingFix {
  targets: Target[];
  causes: Cause[];
}

interface Char extends Target {
  w: Change;
}

/** HW-2 (b): the run is longer than the run every one of `judged` had at its own heads. */
function longerThanEveryWriter(
  doc: A.Doc<HDoc>,
  index: ChangeIndex,
  chars: Char[],
  judged: Change[],
): boolean {
  const L = chars.length;
  // Free bound: a writer that already had every character of the run in its past wrote that level.
  if (judged.some((w) => chars.every((c) => c.w === w || index.inPast(c.w, w)))) return false;
  return judged.every((w) => L > index.ownRun(doc, w, (chars.find((c) => c.w === w) as Char).op));
}

/** HW-3 on one run; adds what goes to `fix`. */
function judgeRun(doc: A.Doc<HDoc>, index: ChangeIndex, run: Char[], fix: HeadingFix): void {
  let chars = run;
  for (;;) {
    const writers = [...new Set(chars.map((c) => c.w))];
    const contested = writers.filter((w) => writers.some((v) => index.concurrent(w, v)));
    if (contested.length === 0) return;
    const judged = writers;
    if (!longerThanEveryWriter(doc, index, chars, judged)) return;
    const winner = chars
      .filter((c) => contested.includes(c.w))
      .reduce((best, c) => (c.w.actor < best.w.actor ? c : best));
    const kept = writers.filter((w) => w.actor === winner.w.actor);
    const lost = chars.filter((c) => kept.some((k) => index.concurrent(c.w, k)));
    fix.targets.push(...lost.map(({ op, at }) => ({ op, at })));
    fix.causes.push({
      kept: { change: winner.w.hash, actor: winner.w.actor },
      lost: [...new Set(lost.map((c) => c.w.hash))],
    });
    chars = chars.filter((c) => !lost.includes(c));
  }
}

/** The correction the state of `doc` calls for (HW-2, HW-3), or undefined when there is none. */
export function judgeHeadings(doc: A.Doc<HDoc>, index: ChangeIndex): HeadingFix | undefined {
  const text: unknown = doc.text;
  if (typeof text !== "string") return undefined;
  const fix: HeadingFix = { targets: [], causes: [] };
  let covered = false;
  for (let from = 0; from < text.length; ) {
    const n = runLength(text, from);
    if (n > MAX_RUN) warnOnce(index, doc);
    else if (n > 0) {
      if (!covered) index.cover(doc);
      covered = true;
      const chars: Char[] = [];
      for (let at = from; at < from + n; at++) {
        const op = A.getCursor(doc, TEXT, at);
        const w = index.writerOf(op);
        if (w) chars.push({ op, at, w });
      }
      const writers = new Set(chars.map((c) => c.w)).size;
      if (writers > MAX_WRITERS) warnOnce(index, doc);
      else if (writers > 1 && chars.length === n) judgeRun(doc, index, chars, fix);
    }
    const nl = text.indexOf("\n", from);
    if (nl < 0) break;
    from = nl + 1;
  }
  return fix.targets.length > 0 ? fix : undefined;
}

function warnOnce(index: ChangeIndex, doc: A.Doc<HDoc>): void {
  if (index.warned) return;
  index.warned = true;
  console.warn(
    "inkwell: a heading run too long or with too many writers is left as is",
    A.getHeads(doc),
  );
}

/** Deletes the targets still in place (HW-4), inside a change. */
export function deleteTargets(d: HDoc, targets: readonly Target[]): void {
  for (const t of targets) {
    try {
      const p = A.getCursorPosition(d, TEXT, t.op);
      if (A.getCursor(d, TEXT, p) !== t.op) continue;
      A.splice(d, TEXT, p, 1, "");
    } catch {
      // An op the document no longer resolves: nothing to delete.
    }
  }
}

/** The message of the fix's change: a history entry naming the cause (HW-4). */
export function fixMessage(fix: HeadingFix): string {
  return actionMessage("fix", JSON.stringify(fix.causes));
}

/** Whose level a fix kept, read from its history label; undefined for a label of another form. */
export function fixCause(label: string): Cause["kept"] | undefined {
  try {
    const causes: unknown = JSON.parse(label);
    const kept = Array.isArray(causes)
      ? (causes[0] as Partial<Cause> | undefined)?.kept
      : undefined;
    return typeof kept?.actor === "string" && typeof kept.change === "string" ? kept : undefined;
  } catch {
    return undefined;
  }
}

/** Judges the handle's document and writes the correction it calls for; returns whether one was due. */
export function normalizeHeadings(handle: DocHandle<HDoc>, index = new ChangeIndex()): boolean {
  const fix = judgeHeadings(handle.doc(), index);
  if (!fix) return false;
  handle.change((d) => deleteTargets(d, fix.targets), { message: fixMessage(fix) });
  return true;
}

/** Whether a patch of the event lands in, or right after, the marker run of a line (HW-1). */
function touchesMarker(doc: A.Doc<HDoc>, patches: readonly A.Patch[]): boolean {
  const text: unknown = doc.text;
  if (typeof text !== "string") return false;
  // Automerge gives a text's patches in document order, each at its place in the text the earlier ones
  // left: a later patch never moves an earlier one off its line, so each position is on its line in the
  // final text (probe: 2000 random three-actor merges, no patch below the one before). An event out of
  // that order is judged. Each position costs one line lookup, so a paste of many lines stays cheap.
  const spots: number[] = [];
  let last = 0;
  for (const p of patches) {
    if (p.path[0] !== "text") continue;
    const at = p.path[1];
    if (p.path.length !== 2 || typeof at !== "number" || at < last) return true;
    last = at;
    spots.push(at);
    if (p.action === "splice")
      for (let i = p.value.indexOf("\n"); i >= 0; i = p.value.indexOf("\n", i + 1))
        spots.push(at + i + 1);
  }
  return spots.some((at) => {
    const from = text.lastIndexOf("\n", at - 1) + 1;
    const n = runLength(text, from);
    return n > 0 && at <= from + n;
  });
}

/** Reports what `fn` throws instead of throwing it into the handle (HW-1). */
function guarded(handle: DocHandle<HDoc>, fn: () => void): void {
  try {
    fn();
  } catch (e) {
    console.error("inkwell: the heading correction failed", handle.url, e);
  }
}

/** Corrects the handle's headings now and after every change that touches a marker run (HW-1, HW-6). Returns a stop function. */
export function watchHeadings(handle: DocHandle<HDoc>): () => void {
  const index = new ChangeIndex();
  const react = ({ patches, patchInfo }: DocHandleChangePayload<HDoc>) => {
    if (touchesMarker(patchInfo.after, patches)) normalizeHeadings(handle, index);
  };
  const on = (e: DocHandleChangePayload<HDoc>) => guarded(handle, () => react(e));
  handle.on("change", on);
  guarded(handle, () => normalizeHeadings(handle, index));
  return () => handle.off("change", on);
}

/**
 * The one registry of heading watches (K3c): a handle is watched once, however many hold it — each
 * follower of a file while its device may write (released when locked: a reader never writes a
 * fix, ED-11), and `HistoryState.attach` for the document attached. The watch stops with its last
 * holder. Every writing device judges the same state alike, so concurrent fixes converge (HW-5).
 */
class HeadingWatch {
  #watched = new Map<DocHandle<HDoc>, { holders: number; stop: () => void }>();

  /** Holds `handle`'s watch; the returned function releases this hold, once. */
  hold(handle: DocHandle<HDoc>): () => void {
    const w = this.#watched.get(handle);
    if (w) w.holders++;
    else this.#watched.set(handle, { holders: 1, stop: watchHeadings(handle) });
    let held = true;
    return () => {
      if (!held) return;
      held = false;
      const now = this.#watched.get(handle);
      if (!now || --now.holders > 0) return;
      this.#watched.delete(handle);
      now.stop();
    };
  }

  /** How many holds `handle`'s one watch has (0: not watched). */
  holders(handle: DocHandle<HDoc>): number {
    return this.#watched.get(handle)?.holders ?? 0;
  }
}

export const headingWatch = new HeadingWatch();
