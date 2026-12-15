import { next as A } from "@automerge/automerge";
import type { Mine } from "../store/visit";
import { type ActionKind, type Heads, parseAction } from "./types";

/** One change of the document, in the order this replica applied them (causal order). */
export interface Step {
  hash: string;
  actor: string;
  /** Milliseconds, as the author's device said (a claim: never used to order anything). */
  time: number;
  deps: Heads;
  message: string | null;
  /** The number of operations in the document up to this change (its size, tombstones included). */
  maxOp: number;
}

/** Several steps of one author with no pause over 10 minutes, or one action of Inkwell's own. */
export interface Session {
  /** The hash of the first step: stable while the session grows. */
  id: string;
  actor: string;
  /** First and last step, inclusive (a carried claim at the tail is inside `to`). */
  from: number;
  to: number;
  /** The last step that is the session's own: `to`, unless a claim of someone else is carried at the tail. */
  last: number;
  /** The steps inside the session that are claims of another person, carried (CS-1); never counted. */
  carried: number[];
  /** Times, on the author's clock. */
  start: number;
  end: number;
  count: number;
  /** The heads before the session and after it. */
  before: Heads;
  after: Heads;
  /** Set for a revert, an undo, a merge: an entry of its own. */
  action?: { kind: ActionKind; label: string };
  /** Nothing but a device saying who it is: no entry to show. */
  claimOnly: boolean;
  /** The device's clock disagrees with causality (X-20): the time is shown as its device's say. */
  skewed: boolean;
}

/** The gap of quiet that ends a session. */
export const SESSION_GAP_MS = 10 * 60_000;
/** A clock this far ahead of ours is not believed. */
const FUTURE_MS = 5 * 60_000;
/** A step this much earlier than what it follows is out of order. */
const BACKWARD_MS = 60_000;

/** The actor Automerge derives for a change written at heads without the actor's latest change (D1). */
const ISOLATED = /^13b22309((?:[89a-f][0-9a-f])*[0-7][0-9a-f])(.+)$/i;

/**
 * OA-1 (E2E3d). The author of a change is `authorActor(change.actor)`: an actor `13b22309` followed by
 * LEB128(n >= 1, at most 10 bytes) and then a non-empty *B* is *B*, the actor it was derived from;
 * any other string is itself. Automerge 3.5.0 derives such an actor (`with_concurrency(n)` of
 * automerge-rs, `pub(crate)`) when `changeAt` writes at heads without the actor's latest change: an
 * outside edit merged at its base (`integrate`), a key typed while the claim lands. It is still the
 * same person writing, on every peer and in documents that already hold such changes. Stored
 * documents keep these ids forever, so this format is accepted permanently, even if an upgrade adds
 * another (D1 fails on such an upgrade: add the new format, never remove this one). Every reader of
 * change authorship goes through it, and both sides of a comparison with this device's actors do.
 */
export function authorActor(actor: string): string {
  const m = ISOLATED.exec(actor);
  const level = m?.[1];
  const base = m?.[2];
  if (!level || !base || level.length > 20) return actor;
  // A level of zero (every 7-bit group zero) is not one Automerge derives.
  for (let i = 0; i < level.length; i += 2)
    if (Number.parseInt(level.slice(i, i + 2), 16) & 0x7f) return base;
  return actor;
}

/**
 * The steps of a document, cheap: only the metadata of each change is read. With `since`, only the steps not in the
 * past of those heads.
 */
export function stepsOf(doc: A.Doc<unknown>, since: Heads = []): Step[] {
  const meta = A.getChangesMetaSince(doc, since);
  const steps: Step[] = new Array(meta.length);
  for (let i = 0; i < meta.length; i++) {
    const c = meta[i] as A.ChangeMetadata;
    steps[i] = {
      hash: c.hash,
      actor: authorActor(c.actor),
      time: c.time * 1000,
      deps: c.deps,
      message: c.message,
      maxOp: c.maxOp,
    };
  }
  return steps;
}

/**
 * Groups steps into sessions: one author, no pause over ten minutes, and an action of Inkwell's
 * (revert, undo, merge) always on its own. The order is the document's causal order, so a device
 * with a wrong clock cannot reorder anything. A session is *plain* when it is not an action (a
 * hidden `claimOnly` session is plain: it may carry a claim and stays hidden).
 *
 * - CS-1 A claim of another person than the current plain session's neither closes nor opens a
 *   session: that session carries it. `to` and `after` extend over it (every step is in exactly one
 *   session, contiguous, `after[i] === before[i+1]`); its index joins `carried`; `count`, `end`,
 *   `last`, `skewed`, `claimOnly`, `actor` and `id` do not change.
 * - CS-2 Never into an action, and never with no current session: the claim then opens its own
 *   hidden `claimOnly` session.
 * - CS-3 A carried claim never seeds its claimant's later session: their next edit opens it.
 * - CS-4 The last visit (`past`) is a causal down-set: the boundary is checked between a step and
 *   the session's last own step (`last`), never against a carried claim.
 * - CS-5 A carried claim's own time is not believed: it adds no skew, and what depends on it is
 *   judged by the time of its dependencies.
 * - CS-6 A step of another person that is not a claim closes the session; the gap is measured from
 *   `end`; the person's own claim joins and counts.
 */
export function sessionsOf(
  steps: readonly Step[],
  now = Date.now(),
  personOf: (actor: string) => string = (actor) => actor,
  /** Steps in the past of a point (the last visit): a session never spans it. */
  past?: ReadonlySet<string>,
): Session[] {
  const out: Session[] = [];
  const timeOf = new Map<string, number>();
  // The heads after each step, kept as a set; only the session boundaries are written out.
  const heads = new Set<string>();
  const snapshot = (): Heads => [...heads].sort();
  let cur: Session | undefined;
  let curAction = false;
  // The last step that is the session's own (a carried claim never is).
  let lastOwn = "";
  for (let i = 0; i < steps.length; i++) {
    const s = steps[i] as Step;
    const parsed = parseAction(s.message);
    // Saying who one is changes no text: it is part of whatever the person does, and an entry of
    // its own only when it is all they did (then the entry is hidden).
    const claim = parsed?.kind === "claim";
    const action = claim ? undefined : parsed;
    // Another person's claim, while a plain session is open: carried (CS-1, CS-2).
    if (claim && cur && !curAction && personOf(cur.actor) !== personOf(s.actor)) {
      // Its own clock is not believed (CS-5): it stands for the latest of its dependencies.
      timeOf.set(s.hash, Math.max(0, ...s.deps.map((d) => timeOf.get(d) ?? 0)));
      cur.to = i;
      cur.carried.push(i);
      for (const d of s.deps) heads.delete(d);
      heads.add(s.hash);
      continue;
    }
    const skew =
      s.time > now + FUTURE_MS || s.deps.some((d) => (timeOf.get(d) ?? 0) - s.time > BACKWARD_MS);
    timeOf.set(s.hash, s.time);
    const joins =
      cur !== undefined &&
      !action &&
      !curAction &&
      personOf(cur.actor) === personOf(s.actor) &&
      (!past || past.has(lastOwn) === past.has(s.hash)) &&
      Math.max(0, s.time - cur.end) <= SESSION_GAP_MS;
    if (joins && cur) {
      cur.to = i;
      cur.last = i;
      cur.end = Math.max(cur.end, s.time);
      cur.count++;
      cur.skewed ||= skew;
      cur.claimOnly &&= claim;
    } else {
      const edge = snapshot();
      if (cur) cur.after = edge;
      cur = {
        id: s.hash,
        actor: s.actor,
        from: i,
        to: i,
        last: i,
        carried: [],
        start: s.time,
        end: s.time,
        count: 1,
        before: edge,
        after: edge,
        skewed: skew,
        claimOnly: claim,
        ...(action ? { action } : {}),
      };
      curAction = action !== undefined;
      out.push(cur);
    }
    for (const d of s.deps) heads.delete(d);
    heads.add(s.hash);
    lastOwn = s.hash;
  }
  if (cur) cur.after = snapshot();
  return out;
}

/**
 * X04b: every device that sees a heading conflict writes the correction itself (the convergence needs
 * it), so one correction arrives as several « fix » steps with the same label (it names the cause: the
 * change kept and the changes that lost characters). The history shows it once: the first such
 * session stays, the later ones are left out.
 */
export function oneEntryPerFix(sessions: readonly Session[]): Session[] {
  const seen = new Set<string>();
  return sessions.filter((s) => {
    if (s.action?.kind !== "fix") return true;
    if (seen.has(s.action.label)) return false;
    seen.add(s.action.label);
    return true;
  });
}

/** What a device says about itself in a change of its own: who it is, and the name it writes under. */
export interface DeviceClaim {
  name: string;
  peer: string;
}

const CLAIM_MAX = 80;

/**
 * The claims of the document, by actor. A claim is read from the message of a change, and a
 * change belongs to one actor: nobody can make a claim in another actor's name. The newest wins
 * (a person who renames). It stays what it is, the word of that device: nothing says it is true.
 */
export function claimsOf(steps: readonly Step[]): Record<string, DeviceClaim> {
  const out: Record<string, DeviceClaim> = {};
  for (const s of steps) {
    const action = parseAction(s.message);
    if (action?.kind !== "claim") continue;
    try {
      const v: unknown = JSON.parse(action.label);
      const { name, peer } = v as { name?: unknown; peer?: unknown };
      if (typeof name === "string" && typeof peer === "string") {
        out[s.actor] = { name: name.slice(0, CLAIM_MAX), peer: peer.slice(0, CLAIM_MAX) };
      }
    } catch {
      // Not a claim: ignored.
    }
  }
  return out;
}

/**
 * Which person an actor is, for the grouping of steps into sessions. Only this device's own
 * actors (the ones it kept) are known to be one person: a person who reloads the page stays in
 * the same session. Any other actor is a person of its own: what a device says about itself is not
 * enough to put its edits into someone else's session, nor into mine.
 */
export const personOfMine =
  (mine: Mine | undefined) =>
  (actor: string): string =>
    mine?.has(actor) ? "me" : actor;

/** The sessions of a document, oldest first. */
export function history(doc: A.Doc<unknown>, now = Date.now(), mine?: Mine): Session[] {
  return sessionsOf(stepsOf(doc), now, personOfMine(mine));
}

/** The text of the document at some heads (empty heads: the empty document). */
export function textAt(doc: A.Doc<{ text: string }>, heads: Heads): string {
  return heads.length === 0 ? "" : A.view(doc, heads).text;
}

/** The set of steps that are in the past of `heads` (inclusive). */
export function pastOf(steps: readonly Step[], heads: Heads): Set<string> {
  const byHash = new Map(steps.map((s) => [s.hash, s] as const));
  const seen = new Set<string>();
  const todo = [...heads];
  for (let h = todo.pop(); h !== undefined; h = todo.pop()) {
    if (seen.has(h)) continue;
    seen.add(h);
    const s = byHash.get(h);
    if (s) todo.push(...s.deps);
  }
  return seen;
}

/** How many sessions, from the oldest, lie entirely in the past of `heads`. */
export function sessionsBefore(
  sessions: readonly Session[],
  steps: readonly Step[],
  heads: Heads,
): number {
  const past = pastOf(steps, heads);
  let n = 0;
  while (n < sessions.length) {
    const s = sessions[n] as Session;
    let inside = true;
    let c = 0;
    for (let i = s.from; i <= s.to && inside; i++) {
      if (s.carried[c] === i) c++;
      else inside = past.has((steps[i] as Step).hash);
    }
    if (!inside) break;
    n++;
  }
  return n;
}
