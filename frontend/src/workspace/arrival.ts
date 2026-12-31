/**
 * The arrival of the files (design spec §4.16.1, AR-2 to AR-8): what Go says of the files on their way, and what each
 * surface shows of it. Pure: the decision table alone.
 */
import type { GlobalSyncState } from "../net/syncIndicator";

export type ArrivalState = "queued" | "receiving" | "waiting" | "failed" | "paused";

/** A path whose visible copy is awaited (AR-2), with the version awaited there. */
export interface ArrivalFile {
  path: string;
  /** The version's BLAKE3 hash, in hex. */
  hash: string;
  size: number;
  /** The bytes of it that are here, verified. */
  held: number;
  state: ArrivalState;
}

/** Go's last answer (AR-1). */
export interface Arrival {
  awaited: readonly ArrivalFile[];
  /** The versions of the tree, and those in the store. */
  files: number;
  stored: number;
  bytes: number;
  receivedBytes: number;
  refused: readonly string[];
  sizeFaults: readonly string[];
  limit: number;
  needsConfirmation: boolean;
  /** Go has not answered a request made after the last tree (AR-6): the answer may miss a file. */
  stale?: boolean;
}

export type ArrivalRow =
  | { kind: "receiving"; percent: number }
  | { kind: "waiting"; percent: number }
  | { kind: "paused" | "failed" | "refused" | "damaged" };

export type ArrivalBar =
  | { kind: "receiving"; stored: number; files: number; bytes: number }
  | { kind: "waiting" | "notReceived"; count: number }
  | { kind: "paused"; count: number; bytes: number }
  | { kind: "failed" };

/** The integer part of what is here: 100 only when all of it is (AR-3). */
const percent = (f: ArrivalFile) => (f.held >= f.size ? 100 : Math.floor((100 * f.held) / f.size));

function rowOf(f: ArrivalFile): ArrivalRow {
  if (f.state === "paused" || f.state === "failed") return { kind: f.state };
  return { kind: f.state === "waiting" ? "waiting" : "receiving", percent: percent(f) };
}

/** What each path's row says; a refused or damaged version goes before the rest (AR-5). */
export function arrivalRows(a: Arrival | undefined): ReadonlyMap<string, ArrivalRow> {
  const rows = new Map<string, ArrivalRow>(a?.awaited.map((f) => [f.path, rowOf(f)]));
  for (const path of a?.refused ?? []) rows.set(path, { kind: "refused" });
  for (const path of a?.sizeFaults ?? []) rows.set(path, { kind: "damaged" });
  return rows;
}

/** {@link arrivalRows} for one path, without the map of all: the same order (AR-5). */
export function arrivalRow(a: Arrival | undefined, path: string): ArrivalRow | undefined {
  if (a?.sizeFaults.includes(path)) return { kind: "damaged" };
  if (a?.refused.includes(path)) return { kind: "refused" };
  const file = a?.awaited.find((f) => f.path === path);
  return file && rowOf(file);
}

/** The paths that have a row: the listed ones, then those only the arrival knows (AR-2, AR-10). */
export function arrivalPaths(
  listed: readonly string[],
  a: Arrival | undefined,
  rows = arrivalRows(a),
): string[] {
  return [...new Set([...listed, ...rows.keys()])];
}

/** The one item of the status bar, by AR-5's order; undefined when there is nothing to say. */
export function arrivalBar(a: Arrival | undefined): ArrivalBar | undefined {
  if (!a) return undefined;
  const paused = a.awaited.filter((f) => f.state === "paused");
  if (a.needsConfirmation && paused.length > 0) {
    // The missing bytes of each version once, at however many paths.
    const missing = new Map(paused.map((f) => [`${f.hash}:${f.size}`, f.size - f.held]));
    const bytes = [...missing.values()].reduce((sum, n) => sum + n, 0);
    return { kind: "paused", count: paused.length, bytes };
  }
  if (a.awaited.some((f) => f.state === "failed")) return { kind: "failed" };
  if (a.awaited.some((f) => f.state === "receiving" || f.state === "queued"))
    return { kind: "receiving", stored: a.stored, files: a.files, bytes: a.receivedBytes };
  if (a.awaited.length > 0) {
    const count = a.awaited.filter((f) => f.state === "waiting").length;
    if (count > 0) return { kind: "waiting", count };
  }
  const count = a.refused.length + a.sizeFaults.length;
  return count > 0 ? { kind: "notReceived", count } : undefined;
}

/**
 * AR-6: « Synchronisé » only once Go has answered for the last tree (`answered`) and awaits nothing. Part of the true
 * state DS-1 holds, so the header does not blink at each tree.
 */
export function arrivalSync(
  state: GlobalSyncState,
  a: Arrival | undefined,
  answered: boolean,
): GlobalSyncState {
  if (state !== "synced") return state;
  return answered && a && a.awaited.length === 0 ? "synced" : "behind";
}

/** AR-8: the quota question, while Go waits for the answer and she has not said « Plus tard ». */
export function arrivalQuestion(
  a: Arrival | undefined,
  later: boolean,
): { limit: number } | undefined {
  return a?.needsConfirmation && !later ? { limit: a.limit } : undefined;
}
