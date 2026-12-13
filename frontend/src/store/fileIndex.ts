import { next as A } from "@automerge/automerge";
import { type AutomergeUrl, type DocHandle, parseAutomergeUrl } from "@automerge/automerge-repo";
import { dirNodeId, fileNodeId, toHex } from "@inkwell/protocol";
import { authorActor, type DeviceClaim } from "../history/log";
import { actionMessage } from "../history/types";
import { documentIdOf } from "../net/scope";
import type { IndexDoc, IndexNode } from "./genesis";
import { checkTree, fold, MAX_DEPTH, pathRefusal } from "./names";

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
  url?: string;
}

const NODE_ID = /^[0-9a-f]{32}$/;
const TYPES = new Set(["dir", "text", "blob"]);

const scalar = (v: unknown): string | undefined =>
  typeof v === "string" ? v : v instanceof A.ImmutableString ? v.toString() : undefined;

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
 * The documents G names under the node id derived from them (`fileNodeId`, ADR 0047): each a file
 * document's own node, which a variant list cannot claim first (ED1 K review 8).
 */
export function derivedFileIds(doc: IndexDoc | undefined): Set<string> {
  const out = new Set<string>();
  for (const n of nodesOf(doc)) {
    // A url a writer made malformed names no document (K5, the one id parser): never parsed here.
    const id = n.type === "text" ? documentIdOf(n.url) : undefined;
    if (id === undefined) continue;
    const { binaryDocumentId } = parseAutomergeUrl(`automerge:${id}` as AutomergeUrl);
    if (toHex(fileNodeId(binaryDocumentId)) === n.id) out.add(id);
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

/** A text node as it materializes: its plain path, and the name it takes as a homonym. */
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
 * Materializes G's text nodes (ADR 0023), the only code that gives a node its path: each node's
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
  // A path through at most MAX_DEPTH folders; deeper, Go refuses it anyway, so the walk stops
  // there (ED1 round 4, F3: a chain of 10,000 folders costs no more than a deep one).
  const pathOf = (n: Node): { path: string; deep: boolean } => {
    const names = [n.name];
    const seen = new Set([n.id]);
    let p = n.parent ? byId.get(n.parent) : undefined;
    while (p && p.type === "dir" && !seen.has(p.id)) {
      if (names.length > MAX_DEPTH) return { path: names.join("/"), deep: true };
      seen.add(p.id);
      names.unshift(p.name);
      p = p.parent ? byId.get(p.parent) : undefined;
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
    if (node.type !== "text" || !node.url) continue;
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

/** Whether node `id` of G was created by one of my actors (ED-14): its creator, as `mine` (store/visit) judges it. */
export function createdByMine(
  doc: IndexDoc | undefined,
  id: string,
  mine: { has(actor: string): boolean },
): boolean {
  const creator = creatorOf(doc, id);
  return creator !== undefined && mine.has(creator);
}

/** A text node to write: its path, its id (32 hex) and the url of its document. */
export interface NewTextNode {
  path: string;
  nodeId: string;
  url: string;
}

/**
 * ED-3 step 2: writes the text nodes `nodes` into G in one change (a discovery pass writes all of
 * its nodes at once: one sync message and one reconciliation on each peer, MF2), with the folders
 * above each (their ids derive from their paths, so two devices write the same ones). A node
 * already there is left as it is (R-nodes: a node is made once). The change carries the device's
 * claim (who it is, the name it uses: `claim`) in its message, as every history claim (X-20): the
 * history's « ajouté par » reads the node's creator and that actor's claim.
 */
export function writeTextNodes(
  index: DocHandle<IndexDoc>,
  projectId: Uint8Array,
  nodes: readonly NewTextNode[],
  claim: DeviceClaim,
): void {
  const message = actionMessage("claim", JSON.stringify({ name: claim.name, peer: claim.peer }));
  index.change(
    (d) => {
      for (const { path, nodeId, url } of nodes) {
        const parts = path.split("/");
        let parent: string | null = null;
        for (let i = 0; i < parts.length - 1; i++) {
          const dir = parts.slice(0, i + 1).join("/");
          const id = toHex(dirNodeId(projectId, dir));
          if (!d.nodes[id])
            d.nodes[id] = {
              type: new A.ImmutableString("dir"),
              name: new A.ImmutableString(parts[i] as string),
              parent: parent === null ? null : new A.ImmutableString(parent),
            };
          parent = id;
        }
        if (d.nodes[nodeId]) continue;
        d.nodes[nodeId] = {
          type: new A.ImmutableString("text"),
          name: new A.ImmutableString(parts.at(-1) as string),
          parent: parent === null ? null : new A.ImmutableString(parent),
          url: new A.ImmutableString(url),
          at: Date.now(),
        };
      }
    },
    { message },
  );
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
