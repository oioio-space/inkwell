import { next as A } from "@automerge/automerge";
import type { AutomergeUrl, DocHandle } from "@automerge/automerge-repo";
import {
  type BlobContent,
  dirNodeId,
  fromHex,
  toHex,
  tryParseBlobContent,
} from "@inkwell/protocol";
import { authorActor, type DeviceClaim } from "../history/log";
import { actionMessage } from "../history/types";
import { documentIdOf, documentOf } from "../net/scope";
import type { IndexDoc, IndexNode } from "./genesis";
import { checkTree, fold, MAX_DEPTH, pathRefusal } from "./names";
import { NODE_ID } from "./protocol";

/**
 * Reading and writing the index G (ADR 0023, ADR 0030 §3) for ED1: its text nodes, the paths they
 * materialize to, and the node a first change publishes. Pure functions of G's value, so every
 * device materializes the same tree.
 */

/** A well-formed node of G. */
export interface Node {
  id: string;
  type: "dir" | "text" | "blob";
  name: string;
  parent: string | null;
  /** A text node's document url; a blob node's `blob:<node id>` key, never an `automerge:` url. */
  url?: string;
  /** A blob node's decoded `content` (BN-1, BN-4). */
  blob?: BlobContent;
}

const TYPES = new Set(["dir", "text", "blob"]);

const scalar = (v: unknown): string | undefined =>
  typeof v === "string" ? v : v instanceof A.ImmutableString ? v.toString() : undefined;

/**
 * A blob node's `content` (BN-1, BN-4): decoded by the one grammar, and only from a scalar string.
 * In Automerge 3 a plain JS string is collaborative text, which BN-4 refuses, so a value that is not
 * an `ImmutableString` has none. Undefined for a malformed one.
 */
export function blobContentOf(node: { content?: unknown }): BlobContent | undefined {
  const v = node.content;
  if (!(v instanceof A.ImmutableString)) return undefined;
  return tryParseBlobContent(v.toString());
}

/** The blob nodes already reported as malformed: one log line each, whatever the reads (bounded). */
const reported = new Set<string>();
function warnMalformed(id: string): void {
  if (reported.has(id) || reported.size >= 1024) return;
  reported.add(id);
  console.warn(`index: blob node ${id} ignored: malformed content (BN-4)`);
}

/** The key a blob node is placed under in the text nodes' namespace: never an `automerge:` url. */
export const blobKey = (id: string): string => `blob:${id}`;

/** The well-formed nodes of G, in node-id order (a malformed one is left out). */
export function nodesOf(doc: IndexDoc | undefined): Node[] {
  const out: Node[] = [];
  for (const [id, raw] of Object.entries(doc?.nodes ?? {})) {
    if (!NODE_ID.test(id) || typeof raw !== "object" || raw === null) continue;
    const n = raw as Partial<IndexNode>;
    const type = scalar(n.type);
    const name = scalar(n.name);
    const parent = n.parent === null ? null : scalar(n.parent);
    if (!type || !TYPES.has(type) || !name || parent === undefined) continue;
    if (type === "blob") {
      // BN-4: a blob node whose content is malformed has no path and asks for nothing.
      const blob = blobContentOf(n);
      if (blob) out.push({ id, type: "blob", name, parent, url: blobKey(id), blob });
      else warnMalformed(id);
      continue;
    }
    // A node's url names its document by the one id parser (K5): `#heads` is no part of it.
    const written = scalar(n.url);
    const named = documentIdOf(written);
    const url = named ? `automerge:${named}` : written;
    out.push({ id, type: type as Node["type"], name, parent, ...(url ? { url } : {}) });
  }
  return out.sort((a, b) => (a.id < b.id ? -1 : a.id > b.id ? 1 : 0));
}

/** The ids of the documents the nodes of the index name (nodes with no document id left out). */
export function documentIdsOf(doc: IndexDoc | undefined): Set<string> {
  const ids = new Set<string>();
  for (const n of nodesOf(doc)) {
    const id = documentIdOf(n.url);
    if (id !== undefined) ids.add(id);
  }
  return ids;
}

/**
 * The urls of G's text nodes, in node-id order, the root's excluded: what the admitted set reads
 * (ED-4), which admits the first 256 of them (ED-13).
 */
export function admittedUrls(doc: IndexDoc | undefined, root: AutomergeUrl | undefined): string[] {
  return nodesOf(doc)
    .filter((n) => n.type === "text" && n.url && n.url !== root)
    .map((n) => n.url as string);
}

/**
 * The documents G names under the node id derived from them (`fileNodeId`, ADR 0047, kept by `documentOf`): each a
 * file document's own node, which a variant list cannot claim first (ED1 K review 8).
 */
export function derivedFileIds(doc: IndexDoc | undefined): Set<string> {
  const out = new Set<string>();
  for (const n of nodesOf(doc)) {
    // A url a writer made malformed names no document (K5, the one id parser): never parsed here.
    const doc = n.type === "text" ? documentOf(n.url) : undefined;
    if (doc === undefined) continue;
    if (doc.nodeId === n.id) out.add(doc.id);
  }
  return out;
}

const utf8 = new TextEncoder();
const bytes = (s: string) => utf8.encode(s).length;

/**
 * Go's SuffixedName (internal/project/names.go; vectors internal/project/testdata/suffix.json), the
 * one shape of a suffixed name (K7): « stem (label).ext » for n = 1, « stem (label n).ext » from
 * n = 2; an empty label gives the path itself for n = 1 and « stem (n).ext » after. The stem is cut
 * at a character boundary to keep the name within 255 bytes and the path within 1024; "" when no
 * stem fits.
 */
export function suffixedName(path: string, label: string, n: number): string {
  const slash = path.lastIndexOf("/");
  const dir = path.slice(0, slash + 1);
  const name = path.slice(slash + 1);
  const dot = name.lastIndexOf(".");
  let [stem, ext] = dot > 0 ? [name.slice(0, dot), name.slice(dot)] : [name, ""];
  const tag = label ? (n <= 1 ? ` (${label})` : ` (${label} ${n})`) : n <= 1 ? "" : ` (${n})`;
  const suffix = `${tag}${ext}`;
  const room = Math.min(255, 1024 - bytes(dir)) - bytes(suffix);
  if (room < 1) return "";
  while (stem && bytes(stem) > room) stem = [...stem].slice(0, -1).join("");
  return stem ? `${dir}${stem}${suffix}` : "";
}

/** `path` with « (tag) » before its extension: « notes (tag).md ». */
function tagged(path: string, tag: string): string {
  return suffixedName(path, tag, 1);
}

/**
 * A homonym's visible name (ADR 0023, ED-14): « notes (3fa9c1).md », the node id's first 6 hex. It
 * comes from G alone, never from a member's name: the member list is each device's own knowledge,
 * and two devices that name a member differently would materialize two different trees.
 */
export function suffixed(path: string, id: string): string {
  return tagged(path, id.slice(0, 6));
}

/**
 * Where the main document is projected until FM1 brings renaming it: always main.typ, whatever
 * its node in G is named, and no other node takes that path.
 */
export const MAIN_PATH = "main.typ";

/**
 * The project's compile entry (K1): the root node's path, which {@link materialize} places at
 * {@link MAIN_PATH} until FM1 lets it be renamed. The one place that says which file compiles.
 */
export function entryPath(): string {
  return MAIN_PATH;
}

/** A text or blob node as it materializes: its plain path, and the name it takes as a homonym. */
export interface Placed {
  node: Node;
  url: string;
  /** Its path, its parent folders' names included. */
  plain: string;
  /** `plain` as homonyms are compared ({@link fold}): one group of homonyms per key. */
  key: string;
  /** Its visible path: `plain`, or {@link suffixed} when another node keeps the name. */
  path: string;
  /** Whether another node keeps `plain` (a smaller id, or her own file: ED-14). */
  homonym: boolean;
  /**
   * Whether Go would refuse its path (a name that is not portable, too deep, under a folder spelled
   * otherwise or under a file: tree.go checkTree): never materialized, sent nor retried.
   */
  refused: boolean;
}

/** What this device keeps for the person's own files (ED-14): never a field of G. */
export interface Keep {
  /** Her published documents: each keeps its plain path whatever its node id. */
  urls?: ReadonlySet<string>;
  /** Paths a file of hers holds that no document holds, or where Go found one: no node takes them. */
  paths?: Iterable<string>;
  /** Nodes (urls) whose path Go refused by its own rules (a fact, ED1 round 4): never placed. */
  refused?: ReadonlySet<string>;
}

/**
 * The most counter values a homonym's suffix tries past its whole id (« notes (<id> 2).md » …): a
 * node pushed past them by chosen names is not placed (ED1 round 4, F3: bounded work per G).
 */
export const MAX_COUNTER = 16;

/**
 * Materializes G's text and blob nodes (ADR 0023), the only code that gives a node its path: each node's
 * path through its parent folders (a missing parent or a cycle attaches it at the root). The node
 * of `root` is at {@link MAIN_PATH}, which no other node takes, nor a folder of that name. Homonyms
 * are case-folded ({@link fold}, as Go's CollisionKey): among them the smallest id keeps the name
 * (her own document first, and none where a file of hers is: `keep`, ED-14), the others take
 * {@link suffixed}, whose id hex grows until the path is free; past the whole id, a counter follows
 * it (« notes (<id> 2).md »). A path Go would refuse is marked `refused` (Go's own rules:
 * store/names). A pure function of G and `keep`: no two nodes share a path, Go accepts every path
 * not refused (and any subset of them), and every device with the same `keep` materializes the
 * same tree.
 */
export function materialize(doc: IndexDoc | undefined, root?: string, keep: Keep = {}): Placed[] {
  const nodes = nodesOf(doc);
  const byId = new Map(nodes.map((n) => [n.id, n]));
  const cut = breakers(byId);
  // A path through at most MAX_DEPTH folders; deeper, Go refuses it anyway, so the walk stops
  // there (ED1 round 4, F3: a chain of 10,000 folders costs no more than a deep one).
  const pathOf = (n: Node): { path: string; deep: boolean } => {
    const names = [n.name];
    let p = n.parent && !cut.has(n.id) ? byId.get(n.parent) : undefined;
    while (p && p.type === "dir") {
      if (names.length > MAX_DEPTH) return { path: names.join("/"), deep: true };
      names.unshift(p.name);
      p = p.parent && !cut.has(p.id) ? byId.get(p.parent) : undefined;
    }
    return { path: names.join("/"), deep: false };
  };
  const mainKey = fold(MAIN_PATH);
  const taken = new Set<string>(root === undefined ? [] : [mainKey]);
  for (const p of keep.paths ?? []) taken.add(fold(p));
  // main.typ is the root's (until FM1): the smallest id naming the root; another is an ordinary node.
  const out: Placed[] = [];
  let main: Placed | undefined;
  for (const node of nodes) {
    // A blob node is placed in the text nodes' namespace (one homonym rule, ADR 0023, BN-6), under its
    // `blob:<node id>` key.
    if ((node.type !== "text" && node.type !== "blob") || !node.url) continue;
    const isMain = main === undefined && node.url === root;
    const { path: plain, deep } = isMain ? { path: MAIN_PATH, deep: false } : pathOf(node);
    const key = fold(plain);
    const under = key.split("/");
    // Not portable, too deep, under a folder named main.typ (Go would then refuse main.typ itself),
    // or refused by Go already.
    const refused =
      !isMain &&
      (deep ||
        !!pathRefusal(plain) ||
        (under.length > 1 && under[0] === mainKey) ||
        !!keep.refused?.has(node.url));
    const p: Placed = { node, url: node.url, plain, key, path: plain, homonym: false, refused };
    if (isMain) main = p;
    out.push(p);
  }
  // Who keeps each name: her own documents first, then by node id.
  const kept = (p: Placed) => keep.urls?.has(p.url) ?? false;
  for (const p of [...out.filter(kept), ...out.filter((p) => !kept(p))]) {
    if (p === main || p.refused) continue;
    p.homonym = taken.has(p.key);
    taken.add(p.key);
  }
  // Then each homonym's suffix, never on a path already taken: the id's hex grows until it is
  // free, then a counter follows the whole id.
  for (const p of out) {
    if (!p.homonym || p.refused) continue;
    let path = suffixed(p.plain, p.node.id);
    for (let n = 8; taken.has(fold(path)) && n <= 32; n += 2)
      path = tagged(p.plain, p.node.id.slice(0, n));
    for (let k = 2; taken.has(fold(path)) && k <= MAX_COUNTER + 1; k++)
      path = suffixedName(p.plain, p.node.id, k);
    if (path === "" || taken.has(fold(path))) {
      p.refused = true; // pushed past the counter's cap: not placed, shown as « unnamed »
      continue;
    }
    taken.add(fold(path));
    p.path = path;
  }
  // Last, Go's own check of the whole tree (main.typ in it): what it would refuse is not materialized.
  const sent = out.filter((p) => p !== main && !p.refused);
  const no = new Set(
    checkTree([
      ...(root === undefined ? [] : [{ path: MAIN_PATH }]),
      ...sent.map((p) => ({ path: p.path })),
    ]),
  );
  for (const p of sent) if (no.has(p.path)) p.refused = true;
  return out;
}

/**
 * The actor that created node `id` of G: the actor of the op that made its map, read from the map's
 * object id (« counter@actor »), never from a field a writer can set. Nobody writes under another's
 * actor; a change made at older heads is written under a derived actor, which {@link authorActor}
 * maps back to its author. Undefined for a node G does not hold.
 */
export function creatorOf(doc: IndexDoc | undefined, id: string): string | undefined {
  const node = doc && Object.hasOwn(doc.nodes ?? {}, id) ? doc.nodes[id] : undefined;
  if (typeof node !== "object" || node === null) return undefined;
  const objId = A.getObjectId(node);
  const at = objId?.indexOf("@") ?? -1;
  return objId && at > 0 ? authorActor(objId.slice(at + 1)) : undefined;
}

/** An op's id (`counter@actor`), split: what Automerge orders values by. */
export interface OpId {
  counter: number;
  actor: string;
}

/**
 * `ops` newest first, a sorted copy, in Automerge's winner order (BN-7, BN-12): the greater counter, then the greater
 * actor; the first is the value every peer reads.
 */
export function newestOpFirst<T extends OpId>(ops: readonly T[]): T[] {
  return ops
    .slice()
    .sort((x, y) => y.counter - x.counter || (y.actor > x.actor ? 1 : y.actor < x.actor ? -1 : 0));
}

/**
 * The whole winning `content` of node `id` of G, as written (BN-13 compares it whole, hash and size); undefined when G
 * does not hold the node or it has none.
 */
export function contentOf(doc: IndexDoc | undefined, id: string): string | undefined {
  const content = doc && Object.hasOwn(doc.nodes ?? {}, id) ? doc.nodes[id]?.content : undefined;
  return content === undefined ? undefined : String(content);
}

/** A value Automerge keeps for the `content` of a blob node, with its op id (`counter@actor`). */
interface ContentOp extends OpId {
  value: unknown;
}

/**
 * The values Automerge keeps for the `content` of node `id` of G (a write that saw them supersedes them), each with
 * its op's counter and actor, winner first: by Automerge's rule, the greatest op id (`counter@actor`, counter first,
 * then actor), the one every peer reads. Empty when G does not hold the node.
 */
function contentOps(doc: IndexDoc | undefined, id: string): ContentOp[] {
  const node = doc && Object.hasOwn(doc.nodes ?? {}, id) ? doc.nodes[id] : undefined;
  const objId = typeof node === "object" && node !== null ? A.getObjectId(node) : null;
  if (!doc || !objId) return [];
  const backend = A.getBackend(doc as A.Doc<IndexDoc>);
  const values = backend.getAll(objId, "content") as [string, unknown, string][];
  return newestOpFirst(
    values.map(([, value, opId]) => {
      const at = opId.indexOf("@");
      return { value, counter: Number(opId.slice(0, at)), actor: opId.slice(at + 1) };
    }),
  );
}

/**
 * The device that wrote the winning `content` of blob node `id` (BN-7), asked first for its bytes: the actor of the
 * winning value ({@link contentOps}), mapped back to its author ({@link authorActor}: a change at older heads carries
 * a derived actor) and to that actor's device by its claim in G's history (`claims`, {@link claimsOf}). Never the
 * node's creator: a device that replaced `content` is its writer. Undefined when G does not hold the node or the
 * actor made no claim.
 */
export function contentAuthorOf(
  doc: IndexDoc | undefined,
  id: string,
  claims: Readonly<Record<string, DeviceClaim>>,
): string | undefined {
  const best = contentOps(doc, id)[0];
  return best && Object.hasOwn(claims, authorActor(best.actor))
    ? claims[authorActor(best.actor)]?.peer
    : undefined;
}

/**
 * This device's own losing values of the `content` of blob node `id` (BN-5a), as the hashes (lower-case hex) of their
 * contents: of all the values Automerge keeps for the key ({@link contentOps}), the winner is left out, and each
 * other value is kept when its op's actor, mapped back to its author ({@link authorActor}), is claimed in G's history
 * (`claims`, {@link claimsOf}) by the device `me`. Never the node's creator nor the winner's author: the value's own
 * op says who wrote it. Latest first; empty when G does not hold the node or nothing of `me` lost (at once with a
 * single value, the common case).
 */
export function ownLostContents(
  doc: IndexDoc | undefined,
  id: string,
  claims: Readonly<Record<string, DeviceClaim>>,
  me: string,
): string[] {
  const ops = contentOps(doc, id);
  if (ops.length < 2) return [];
  const lost = new Set<string>();
  for (const op of ops.slice(1)) {
    const a = authorActor(op.actor);
    const writer = Object.hasOwn(claims, a) ? claims[a] : undefined;
    if (writer?.peer !== me) continue;
    const c = tryParseBlobContent(op.value);
    if (c) lost.add(c.hash);
  }
  return [...lost];
}

/** Whether node `id` of G was created by one of my actors (ED-14): its creator, as `mine` (store/visit) judges it. */
export function createdByMine(
  doc: IndexDoc | undefined,
  id: string,
  mine: { has(actor: string): boolean },
): boolean {
  const creator = creatorOf(doc, id);
  return creator !== undefined && mine.has(creator);
}

/**
 * The hashes G refers to (BN-3): those of its well-formed blob nodes, a size fault and the trash
 * included (a node in the trash keeps its blob until the trash is emptied), in hash order, each once.
 * What Go is told with SetReferenced, so its collector never takes a blob a node still names.
 */
export function referencedOf(doc: IndexDoc | undefined): Uint8Array[] {
  const hashes = new Set<string>();
  for (const n of nodesOf(doc)) if (n.blob) hashes.add(n.blob.hash);
  return [...hashes].sort().map(fromHex);
}

/** A text node to write: its path, its id (32 hex) and the url of its document. */
export interface NewTextNode {
  path: string;
  nodeId: string;
  url: string;
}

/** A blob node to write: its path, its id (32 hex, BN-2) and its `content` string (BN-1). */
export interface NewBlobNode {
  path: string;
  nodeId: string;
  content: string;
}

/** The most blob nodes one change of G carries (BN-6). */
export const BLOBS_PER_CHANGE = 1024;

/**
 * The most operations one change of G carries, folders included (BN-6), far under the 65 536 of the guard
 * (spec §16.2, G1): a peer refuses a change past it, hence all of G's changes.
 */
export const OPS_PER_CHANGE = 16_384;

/** Operations a new node costs: its entry in `nodes`, then `type`, `name`, `parent`, `url` or `content`, `at`. */
const OPS_PER_NODE = 6;
/** Operations a new folder node costs: its entry in `nodes`, then `type`, `name`, `parent`. */
const OPS_PER_DIR = 4;

/**
 * How many nodes writing a node at `path` would add to G, itself and the folders above it that neither G
 * nor `made` (the folder paths an earlier node of the same pass makes) holds; the folders are added to
 * `made`. Discovery uses it to stop at the tree's bound (ADR 0023).
 */
export function newNodesAt(
  doc: IndexDoc | undefined,
  projectId: Uint8Array,
  path: string,
  made: Set<string>,
  dirs = new Dirs(doc, projectId),
): number {
  let n = 1;
  for (const dir of dirsAbove(path)) {
    if (made.has(dir)) continue;
    made.add(dir);
    if (dirs.at(dir).isNew) n++;
  }
  return n;
}

/**
 * FO-9: whether node `id`, shown at `path`, changed its path in G, renamed or moved: its nominal path is another one.
 * False for a node G does not show, and for a homonym at the suffixed path G gives it. When the suffix comes from her own
 * file holding the plain path (ED-14), G alone does not tell it: such a file is still awaited.
 */
export function movedFrom(
  doc: IndexDoc | undefined,
  root: string | undefined,
  id: string,
  path: string,
): boolean {
  const at = materialize(doc, root).find((p) => p.node.id === id);
  return at !== undefined && at.plain !== path && at.path !== path;
}

/** FO-8: the smallest folder of each cycle, whose parent is ignored: one walk over the folders. */
function breakers(byId: ReadonlyMap<string, Node>): Set<string> {
  const cut = new Set<string>();
  const done = new Set<string>();
  for (const start of byId.values()) {
    if (start.type !== "dir" || done.has(start.id)) continue;
    const walk: string[] = [];
    const at = new Map<string, number>();
    let n: Node | undefined = start;
    while (n && n.type === "dir" && !done.has(n.id) && !at.has(n.id)) {
      at.set(n.id, walk.length);
      walk.push(n.id);
      n = n.parent ? byId.get(n.parent) : undefined;
    }
    const from = n && at.get(n.id);
    if (from !== undefined) cut.add(walk.slice(from).sort()[0] as string);
    for (const id of walk) done.add(id);
  }
  return cut;
}

/** The most ranks a folder or a blob tries (FO-3). */
export const MAX_RANKS = 10_000;

/** FO-5: the folders of G by nominal path, the smallest id of each; new ones take FO-2's rank. */
export class Dirs {
  readonly #byPath = new Map<string, string>();
  readonly #made = new Set<string>();
  constructor(
    readonly doc: IndexDoc | undefined,
    readonly projectId: Uint8Array,
  ) {
    const byId = new Map(nodesOf(doc).map((n) => [n.id, n]));
    const cut = breakers(byId);
    for (const d of byId.values()) {
      if (d.type !== "dir") continue;
      const names = [d.name];
      let p = d.parent && !cut.has(d.id) ? byId.get(d.parent) : undefined;
      while (p && p.type === "dir" && names.length <= MAX_DEPTH) {
        names.unshift(p.name);
        p = p.parent && !cut.has(p.id) ? byId.get(p.parent) : undefined;
      }
      const path = names.join("/");
      if (names.length <= MAX_DEPTH && !this.#byPath.has(path)) this.#byPath.set(path, d.id);
    }
  }
  /** The folder `dir`'s id, and whether G lacks it. */
  at(dir: string): { id: string; isNew: boolean } {
    const known = this.#byPath.get(dir);
    if (known) return { id: known, isNew: this.#made.has(known) };
    let id = "";
    for (let r = 1; r <= MAX_RANKS; r++) {
      id = toHex(dirNodeId(this.projectId, dir, r));
      if (!Object.hasOwn(this.doc?.nodes ?? {}, id)) break;
    }
    this.#byPath.set(dir, id);
    this.#made.add(id);
    return { id, isNew: true };
  }
}

/** The folder paths above `path`, outermost first. */
function dirsAbove(path: string): string[] {
  const parts = path.split("/");
  const out: string[] = [];
  for (let i = 0; i < parts.length - 1; i++) out.push(parts.slice(0, i + 1).join("/"));
  return out;
}

/**
 * Makes the folders above `path` in `d` once (their ids derive from their paths; `dirs` memoizes them
 * for one change): the file's name and its parent's id.
 */
function parentOf(d: IndexDoc, dirs: Dirs, path: string): { name: string; parent: string | null } {
  const parts = path.split("/");
  let parent: string | null = null;
  for (let i = 0; i < parts.length - 1; i++) {
    const dir = parts.slice(0, i + 1).join("/");
    const { id } = dirs.at(dir);
    if (!d.nodes[id])
      d.nodes[id] = {
        type: new A.ImmutableString("dir"),
        name: new A.ImmutableString(parts[i] as string),
        parent: parent === null ? null : new A.ImmutableString(parent),
      };
    parent = id;
  }
  return { name: parts.at(-1) as string, parent };
}

/**
 * ED-3 step 2: writes the nodes `texts` and `blobs` into G (a discovery pass writes all of its nodes
 * together: one sync message and one reconciliation on each peer, MF2), with the folders above each
 * (their ids derive from their paths, so two devices write the same ones). The text nodes go in one
 * change, with the blob nodes that fit; the other blob nodes follow in changes of at most
 * {@link BLOBS_PER_CHANGE} nodes and {@link OPS_PER_CHANGE} operations, folders counted (BN-6). A node's keys are all written in the change that creates it, a blob
 * node's `content` an `ImmutableString` scalar (BN-1, BN-3: never a blob node without it). A node
 * already there is left as it is (R-nodes: a node is made once). Each change carries the device's
 * claim (who it is, the name it uses: `claim`) in its message, as every history claim (X-20): the
 * history's « ajouté par » reads the node's creator and that actor's claim.
 */
export function writeNodes(
  index: DocHandle<IndexDoc>,
  projectId: Uint8Array,
  texts: readonly NewTextNode[],
  blobs: readonly NewBlobNode[],
  claim: DeviceClaim,
): void {
  const message = claimMessage(claim);
  const dirs = new Dirs(index.doc(), projectId);
  const write = (t: readonly NewTextNode[], b: readonly NewBlobNode[]) =>
    index.change(
      (d) => {
        // A node of `type` at `path`: its folders first (made once), then itself unless it is there.
        const put = (
          path: string,
          nodeId: string,
          type: string,
          keys: Pick<IndexNode, "url" | "content">,
        ) => {
          const { name, parent } = parentOf(d, dirs, path);
          if (d.nodes[nodeId]) return;
          d.nodes[nodeId] = {
            type: new A.ImmutableString(type),
            name: new A.ImmutableString(name),
            parent: parent === null ? null : new A.ImmutableString(parent),
            ...keys,
            at: Date.now(),
          };
        };
        for (const { path, nodeId, url } of t)
          put(path, nodeId, "text", { url: new A.ImmutableString(url) });
        for (const { path, nodeId, content } of b)
          put(path, nodeId, "blob", {
            content: new A.ImmutableString(content),
          });
      },
      { message },
    );
  // The blob nodes of one group of changes: the first change carries the first BLOBS_PER_CHANGE, the
  // others follow in changes of at most that many (BN-6); `texts` ride with the first change.
  const writeCounted = (texts: readonly NewTextNode[], blobs: readonly NewBlobNode[]) => {
    write(texts, blobs.slice(0, BLOBS_PER_CHANGE));
    for (let at = BLOBS_PER_CHANGE; at < blobs.length; at += BLOBS_PER_CHANGE)
      write([], blobs.slice(at, at + BLOBS_PER_CHANGE));
  };
  // The groups are bounded by the operations counted (folders included, each made once), so that a change
  // stays far under the guard (OPS_PER_CHANGE). The text nodes stay together in the first change (FD-3),
  // whatever they cost: if they alone fill it, the first group is empty.
  const doc = index.doc();
  const made = new Set<string>(); // folder paths an earlier node of this pass makes, or G holds already
  const cost = (path: string, nodeId: string): number => {
    let ops = doc.nodes[nodeId] ? 0 : OPS_PER_NODE;
    for (const dir of dirsAbove(path)) if (!made.has(dir) && dirs.at(dir).isNew) ops += OPS_PER_DIR;
    return ops;
  };
  const take = (path: string, nodeId: string): number => {
    const ops = cost(path, nodeId);
    for (const dir of dirsAbove(path)) made.add(dir);
    return ops;
  };
  let ops = 0;
  for (const t of texts) ops += take(t.path, t.nodeId);
  const groups: NewBlobNode[][] = [[]];
  for (const b of blobs) {
    let group = groups.at(-1) as NewBlobNode[];
    if (ops > 0 && ops + cost(b.path, b.nodeId) > OPS_PER_CHANGE) {
      group = [];
      groups.push(group);
      ops = 0;
    }
    ops += take(b.path, b.nodeId);
    group.push(b);
  }
  groups.forEach((group, i) => {
    writeCounted(i === 0 ? texts : [], group);
  });
}

/** ED-3 step 2 for text nodes alone: {@link writeNodes} with no blob. */
export function writeTextNodes(
  index: DocHandle<IndexDoc>,
  projectId: Uint8Array,
  nodes: readonly NewTextNode[],
  claim: DeviceClaim,
): void {
  writeNodes(index, projectId, nodes, [], claim);
}

/** ED-3 step 2 for one node: {@link writeTextNodes} of one. */
export function writeTextNode(
  index: DocHandle<IndexDoc>,
  projectId: Uint8Array,
  path: string,
  nodeId: string,
  url: string,
  claim: DeviceClaim,
): void {
  writeTextNodes(index, projectId, [{ path, nodeId, url }], claim);
}

/** The message of a change of G that carries the device's claim (X-20): who it is, and the name it writes under. */
const claimMessage = (claim: DeviceClaim): string =>
  actionMessage("claim", JSON.stringify({ name: claim.name, peer: claim.peer }));

/**
 * BN-3's replacement (« Garder le mien », BN-5, BN-11): one change of G writes the `content` of blob node `nodeId`
 * alone, an `ImmutableString` scalar; `type`, `name` and `parent` are never written again, and no node is made. The
 * change carries the device's claim, as every change of G that names a writer (X-20): BN-7 reads the writer of
 * `content` from it. A node G no longer holds is left alone. With `onlyIfHash`, the node's `content` is compared with
 * that hash inside the same change (BN-11, `LostRace`): another version, arrived since, is never overwritten. With
 * `onlyIfContent`, the whole winning value is compared, hash and size (BN-13: going back writes only over the version
 * the list showed; a size rewritten on the same hash is another version). Says whether the change wrote.
 */
export function writeContent(
  index: DocHandle<IndexDoc>,
  nodeId: string,
  content: string,
  claim: DeviceClaim,
  onlyIfHash?: string,
  onlyIfContent?: string,
): boolean {
  let wrote = false;
  index.change(
    (d) => {
      const n = Object.hasOwn(d.nodes, nodeId) ? d.nodes[nodeId] : undefined;
      if (!n || (onlyIfHash !== undefined && blobContentOf(n)?.hash !== onlyIfHash)) return;
      if (onlyIfContent !== undefined && contentOf(d, nodeId) !== onlyIfContent) return;
      n.content = new A.ImmutableString(content);
      wrote = true;
    },
    { message: claimMessage(claim) },
  );
  return wrote;
}

/** Writes the name of the node `nodeId` (FM1c-3's rename). */
export function renameNode(index: DocHandle<IndexDoc>, nodeId: string, name: string): void {
  index.change((d) => {
    const n = Object.hasOwn(d.nodes, nodeId) ? d.nodes[nodeId] : undefined;
    if (n) n.name = new A.ImmutableString(name);
  });
}
