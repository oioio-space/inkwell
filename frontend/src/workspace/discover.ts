import { MAX_TEXT_NODES } from "../net/admission";
import type { ProjectFile } from "../store/files";
import { MAX_EDITABLE_BYTES } from "../store/limits";
import { fold, pathRefusal } from "../store/names";

/**
 * FM1a FD-1, FD-8: which files of the project folder a pass publishes (pure: no disk, no document).
 * A file found in the folder reaches every peer unless it cannot be shared; the ones that cannot are
 * never dropped silently, each is returned with its reason for the banner.
 */

/** Why a file of the folder is not shared (FD-8), in the words of the banner. */
export type NotSharedReason =
  /** This device's rule (« Ne pas synchroniser »), or a built-in exclusion (FD-6). */
  | "optedOut"
  /** ED-13: 256 text nodes, or 8 Mi loaded characters. */
  | "nodes"
  | "chars"
  /** More characters than a document holds (ADR 0028), or more bytes than a blob (BN-6). */
  | "tooBig"
  /** Its bytes are not text (ADR 0027 rule 6). */
  | "notText"
  /** The project's storage quota refuses its bytes (BN-6, « au-delà du quota du projet »). */
  | "quota"
  /** A name Go refuses. */
  | "name"
  /** Go published it once and it was removed; its bytes are unchanged (FD-4). */
  | "retired"
  /** A node of G has no free name under a folder rule of this device (FD-6). */
  | "folder"
  /** FO-3: too many ranks taken, or no time left to find a free one. */
  | "ranks";

/** A file left out, and why. */
export interface NotShared {
  path: string;
  reason: NotSharedReason;
}

/** What a pass knows of the project besides the listing. */
export interface DiscoverContext {
  /** The compile entry, never discovered (FD-1). */
  entry: string;
  /** The folded plain path of every text node of G, admitted, over the bound or refused (FD-1, FD-9). */
  taken: ReadonlySet<string>;
  /** Whether the registry keeps the type of `path` as bytes (`storage: "blob"`): a blob node, no document (BN-6). */
  isBlob: (path: string) => boolean;
}

/**
 * FD-1's conditions that need no content, in the listing's order (natural order, folders first, which
 * is also the order the bounds of FD-8 are spent in): the files to read and publish, and those left
 * out with their reason. A file Go owns, the entry and a path a node of G holds are neither: they are
 * not this pass's business (a node's path is ED-14's, FD-9).
 */
export function discoverable(
  listing: readonly ProjectFile[],
  ctx: DiscoverContext,
): { publish: ProjectFile[]; notShared: NotShared[] } {
  const publish: ProjectFile[] = [];
  const notShared: NotShared[] = [];
  for (const f of listing) {
    if (f.owned || f.path === ctx.entry) continue;
    if (f.optOut) notShared.push({ path: f.path, reason: "optedOut" });
    else if (pathRefusal(f.path)) notShared.push({ path: f.path, reason: "name" });
    else if (ctx.taken.has(fold(f.path))) continue;
    // Go retired it and its bytes are unchanged (FD-1 condition 9): a claim would be refused, so none is made.
    else if (f.retired) notShared.push({ path: f.path, reason: "retired" });
    // A blob-type file is published as a blob node (BN-6): the text bounds do not apply to it, Go's
    // PutBlob answers « trop gros » and « quota » (FD-8).
    else if (ctx.isBlob(f.path)) publish.push(f);
    else if (f.size > MAX_EDITABLE_BYTES) notShared.push({ path: f.path, reason: "tooBig" });
    else publish.push(f);
  }
  return { publish, notShared };
}

/**
 * The most entries a project tree has (Go's `project.MaxNodes`, ADR 0023: a tree over it is refused whole) and
 * the most nodes this device lets G hold when it publishes a blob: past it a file is left out with the
 * reason « nodes » of ED-13's bound.
 */
export const MAX_TREE_NODES = 10_000;

/**
 * FD-8: the room left under ED-13's two bounds, spent file by file in listing order until a bound is
 * reached; a file past a bound is left out with the bound's name.
 */
export class Budget {
  #nodes: number;
  #chars: number;
  readonly #maxChars: number;

  constructor(nodes: number, chars: number, maxChars: number) {
    this.#nodes = nodes;
    this.#chars = chars;
    this.#maxChars = maxChars;
  }

  /** Takes room for a text of `chars` characters, or says which bound stops it. */
  take(chars: number): "nodes" | "chars" | undefined {
    const bound = boundOf(this.#nodes, this.#chars, chars, this.#maxChars);
    if (bound) return bound;
    this.#nodes++;
    this.#chars += chars;
    return undefined;
  }
}

/**
 * ED-13: the bound a text of `len` characters would pass when `nodes` texts and `chars` characters
 * are held already, if any.
 */
export function boundOf(
  nodes: number,
  chars: number,
  len: number,
  maxChars: number,
): "nodes" | "chars" | undefined {
  if (nodes >= MAX_TEXT_NODES) return "nodes";
  if (chars + len > maxChars) return "chars";
  return undefined;
}
