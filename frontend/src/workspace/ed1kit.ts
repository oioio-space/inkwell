import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type DocHandle,
  type DocumentId,
  type PeerId,
  Repo,
  type StorageAdapterInterface,
} from "@automerge/automerge-repo";
import { blobContentString, toHex } from "@inkwell/protocol";
import { expect } from "vitest";
import { actionMessage } from "../history/types";
import { AdmittedSet } from "../net/scope";
import { shareAdmitted } from "../net/sharing";
import { SimNet } from "../net/simnet";
import { rootRef } from "../net/testkit";
import { WailsNetworkAdapter } from "../net/WailsNetworkAdapter";
import type { Notice } from "../store/externalSync";
import { admittedUrls, nodesOf as nodesFrom } from "../store/fileIndex";
import { Followers } from "../store/follow";
import {
  type FileDoc,
  fileGenesis,
  type IndexDoc,
  indexGenesis,
  openGenesis,
} from "../store/genesis";
import { type JournalStorage, SaveJournal } from "../store/journal";
import type { Idle } from "../store/pendingText";
import { type Mine, mineInMemory } from "../store/visit";
import { FakeDisk } from "./fakeDisk";
import { type FileDisk, FileDocs, type FileView } from "./files.svelte";
import { BootstrapLoader } from "./loader";

/** The project id of the ED1 tests (32 bytes). */
export const PROJECT = Uint8Array.from({ length: 32 }, (_, i) => 255 - i);

/** One device of an ED1 test: its repo, its admitted set, its disk and its file documents. */
export interface Device {
  id: string;
  repo: Repo;
  set: AdmittedSet;
  adapter: WailsNetworkAdapter;
  disk: FakeDisk;
  docs: KitDocs;
  /** The device's followed files: its projections, `writeAll` and per-file dirtiness (K2). */
  followers: Followers;
  /** ED-11: set to make the device a reader (or suspended, removed, sealed). */
  locked: boolean;
  manual: boolean;
  notices: { path: string; notice: Notice | null }[];
  /** Messages the adapter dropped, by reason. */
  drops: Map<string, number>;
  /** G, imported from its genesis. */
  index: DocHandle<IndexDoc>;
  /**
   * The actors this device wrote G under, kept across {@link remake} as the workspace keeps them (store/visit): what
   * FileDocs judges hers. A test that writes G on the device's handle itself adds its actor ({@link mineInG}).
   */
  mine: Mine & { add(actor: string): void };
  /** A new FileDocs over the same repo and disk, not started: a page reload. */
  remake: () => KitDocs;
}

/**
 * A device's FileDocs, whose `open` also takes a path alone, as the suites written before OP1 call
 * it: the text is then read from the device's disk first, as the workspace reads it, and the
 * document asked for now, as a first keystroke would ({@link openFile}).
 */
export type KitDocs = FileDocs & { open(path: string, text?: string): Promise<FileView> };

function kitDocs(disk: FakeDisk, docs: FileDocs): KitDocs {
  const open = docs.open.bind(docs);
  docs.open = async (path: string, text?: string) => {
    if (text !== undefined) return open(path, text);
    const read = await disk.readText(path);
    if (read === undefined) return { path, readOnly: true };
    const view = await open(path, read);
    const handle = view.pending ? await view.pending.ready() : view.handle;
    return handle ? { ...view, handle } : view;
  };
  return docs as KitDocs;
}

/**
 * Builds devices over `net` sharing the root `root` (created by the first), each with G imported
 * from its deterministic genesis and FileDocs following it. The caller links them.
 */
export async function devices(
  net: SimNet,
  ids: string[],
  opts: {
    start?: boolean;
    maxChars?: number;
    /** The device's storage (none by default): a page that stores its documents (OP1). */
    storage?: (id: string) => StorageAdapterInterface | undefined;
    /** When a pending file's document is built (OP1): the next macrotask by default. */
    idle?: Idle;
    /** FM1a: the devices run discovery passes. Off by default: the ED1 suites predate it. */
    discover?: boolean;
    /** FM1a: FileDocs' timer (FD-3's hold), a controlled clock in tests. */
    later?: (run: () => void, ms: number) => () => void;
    /** FM1c-2a1 (FO-3): the clock (ms) that bounds a search of ranks. */
    now?: () => number;
    /** FM1a: the registry keeps this path's type as bytes (FM1b). */
    isBlob?: (path: string) => boolean;
    /** FM1a: IG-4's check, the files the compile entry uses. */
    usedByEntry?: (path: string) => boolean;
    /** FM1b-3: the paths a discovery leaves to a first edit. */
    held?: (path: string) => boolean;
    /** FM1b-3: each publication, by path, and whether a first edit made it. */
    onPublished?: (device: string, path: string, firstEdit: boolean) => void;
    /** FM1c-1 (AR-6): what FileDocs says of the tree it owes Go. */
    onTreeDue?: (due: boolean) => void;
    /** FM1c-2a1: the project's root, for a page started again on it (none: the first device creates it). */
    root?: AutomergeUrl;
    /** FM1c-2a1: what a page started again finds: her disk with Go's records, and the actors she wrote G under. */
    found?: Pick<Device, "disk" | "mine">;
    /** FM1c-2a1: what stands between the page and Go's disk, `disk` by default ({@link line}). */
    wire?: (disk: FakeDisk) => FileDisk;
    /** FM1c-2a1 (FO-3): the tab's session storage, its journal replayed before anything starts. */
    session?: JournalStorage;
    /** The view asked to open its file again. */
    onReopen?: (path: string) => void;
    /** FM1b-4k: whether `locked` says her rights, or only that they are not known yet. */
    rightsKnown?: () => boolean;
  } = {},
): Promise<{ all: Device[]; root: AutomergeUrl }> {
  const all: Device[] = [];
  let root = opts.root;
  for (const id of ids) {
    const set = new AdmittedSet();
    let repo: Repo | undefined;
    let loader: BootstrapLoader | undefined;
    let docs: KitDocs | undefined;
    const drops = new Map<string, number>();
    const adapter = new WailsNetworkAdapter(() => net.socket(id), {
      admitted: set.has,
      known: () => set.known,
      ready: (doc) =>
        !!repo?.handles[doc as DocumentId]?.inState(["ready", "requesting", "unavailable"]),
      load: (doc) => loader?.ensure(doc),
      onDrop: (reason) => drops.set(reason, (drops.get(reason) ?? 0) + 1),
      fileAnchor: (doc) =>
        docs?.isFileDocument(doc)
          ? {
              actor: docs.genesisActor,
              isGenesis: (c) => docs?.isGenesis(doc, c) ?? false,
            }
          : undefined,
    });
    const storage = opts.storage?.(id);
    repo = new Repo({
      peerId: id as PeerId,
      network: [adapter],
      ...(storage ? { storage } : {}),
      isEphemeral: true,
      shareConfig: shareAdmitted(set),
    });
    loader = new BootstrapLoader(repo, set, () => adapter.drain());
    root ??= repo.create({ text: "" }).url;
    set.setRoot(rootRef(root));
    const g = indexGenesis(PROJECT, root);
    set.setIndex(g.documentId);
    set.refresh(undefined);
    const index = await openGenesis<IndexDoc>(repo, g, storage);
    if (opts.session) await SaveJournal.replay(repo, opts.session, toHex(PROJECT));
    const disk = opts.found?.disk ?? new FakeDisk();
    disk.project = PROJECT;
    const wired = opts.wire?.(disk) ?? disk;
    const followers = new Followers();
    const device: Device = {
      id,
      repo,
      set,
      adapter,
      disk,
      followers,
      docs: undefined as unknown as KitDocs,
      locked: false,
      manual: false,
      notices: [],
      drops,
      index,
      mine: opts.found?.mine ?? mineInMemory(),
      remake: () => {
        throw new Error("not ready");
      },
    };
    const l = loader;
    const r = repo;
    const top = root as AutomergeUrl;
    const make = (): KitDocs =>
      kitDocs(
        disk,
        new FileDocs({
          repo: r,
          projectId: PROJECT,
          me: id,
          name: () => id.toUpperCase(),
          actors: device.mine,
          root: top,
          disk: wired,
          admitted: set,
          locked: () => device.locked,
          manual: () => device.manual,
          saveDelayMs: () => 0,
          policy: () => "import",
          idle: opts.idle ?? nextTask,
          dwellMs: 0,
          discover: opts.discover ?? false,
          ...(opts.later ? { later: opts.later } : {}),
          ...(opts.now ? { now: opts.now } : {}),
          ...(opts.isBlob ? { isBlob: opts.isBlob } : {}),
          ...(opts.usedByEntry ? { usedByEntry: opts.usedByEntry } : {}),
          ...(opts.held ? { held: opts.held } : {}),
          ...(opts.onPublished
            ? { onPublished: (path: string, first: boolean) => opts.onPublished?.(id, path, first) }
            : {}),
          ...(storage ? { storage } : {}),
          ...(opts.session ? { session: opts.session } : {}),
          ...(opts.onReopen ? { onReopen: opts.onReopen } : {}),
          ...(opts.rightsKnown ? { rightsKnown: opts.rightsKnown } : {}),
          ...(opts.onTreeDue ? { onTreeDue: opts.onTreeDue } : {}),
          onNotice: (path, notice) => device.notices.push({ path, notice }),
          ensure: (doc) => l.ensure(doc),
          followers,
          ...(opts.maxChars === undefined ? {} : { maxChars: opts.maxChars }),
        }),
      );
    docs = make();
    device.remake = make;
    device.docs = docs;
    if (opts.start !== false) docs.start(index);
    all.push(device);
  }
  return { all, root: root as AutomergeUrl };
}

/**
 * The page's line to Go: each request passes until it is cut, the page gone. `cut(n)`: the next `n` requests still
 * reach Go, no later one does nor is ever answered. `slow`: the requests wait, in order, until it is false again.
 */
export function line() {
  let left = Number.POSITIVE_INFINITY;
  let free = Number.POSITIVE_INFINITY;
  let held: (() => void)[] = [];
  let gone = () => {};
  const wrap = <T extends object>(target: T): T =>
    new Proxy(target, {
      get(t, key) {
        const v = Reflect.get(t, key, t) as unknown;
        if (typeof v !== "function") return v;
        if (String(key).startsWith("on")) return v.bind(t);
        return async (...args: unknown[]) => {
          if (free <= 0) await new Promise<void>((go) => held.push(go));
          else free--;
          if (left <= 0) return new Promise(() => {});
          if (--left === 0) gone();
          return v.apply(t, args);
        };
      },
    });
  return {
    wrap,
    /** `dead`: called with the last request that passes, or now. */
    cut(after = 0, dead = () => {}) {
      left = after;
      gone = dead;
      if (after === 0) dead();
    },
    /** Go answers `after` more requests, then none until the next call. */
    hold(after = Number.POSITIVE_INFINITY) {
      free = after;
      const go = held;
      held = [];
      for (const run of go) run();
    },
  };
}

/**
 * The page of `d` is gone and a new one starts on what she has: a new repo over `opts.storage`, the same disk with
 * Go's records, the same project. The caller cuts the old page's line first ({@link line}), or ends its work;
 * `seen` is given the device before its FileDocs starts.
 */
export async function startAgain(
  net: SimNet,
  all: Device[],
  d: Device,
  root: AutomergeUrl,
  opts: Parameters<typeof devices>[2] = {},
  seen?: (next: Device) => void,
): Promise<Device> {
  const peers = net.linkedTo(d.id);
  for (const p of peers) net.partition(d.id, p);
  d.docs.stop();
  d.adapter.disconnect();
  const found = { disk: d.disk, mine: d.mine };
  const made = await devices(net, [d.id], { ...opts, start: false, root, found });
  const next = made.all[0] as Device;
  all[all.indexOf(d)] = next;
  live[live.indexOf(d)] = next;
  seen?.(next);
  for (const p of peers) net.link(d.id, p);
  next.docs.start(next.index);
  return next;
}

/** The writes a test makes on `d`'s handle of G are the device's own, as FileDocs' writes are (ED-14, BN-12, BN-14). */
export function mineInG(d: Device): void {
  d.mine.add(A.getActorId(d.index.doc()));
}

/**
 * Opens `path` on `d` as the workspace does: its text read once, then given to FileDocs (OP1); the
 * document of a file shown on its text is asked for now, as a first keystroke would.
 */
export function openFile(d: Device, path: string): Promise<FileView> {
  return d.docs.open(path);
}

/** The page's idle time in tests: the next macrotask, never a frame (no paint here). */
export const nextTask = (run: () => void): (() => void) => {
  const id = setTimeout(run, 0);
  return () => clearTimeout(id);
};

/** Shuts every device down. */
export async function shutdown(all: Device[]): Promise<void> {
  for (const d of all) d.docs.stop();
  await Promise.all(all.map((d) => d.repo.shutdown()));
}

/** Types `text` at the start of the file document open at `path` on `d`. */
export function type(d: Device, path: string, text: string, at = 0): void {
  const handle = d.docs.handleAt(path);
  if (!handle) throw new Error(`${d.id}: ${path} is not open`);
  handle.change((doc) => A.splice(doc, ["text"], at, 0, text));
}

/** The devices a test made, shut down by {@link shutdownLive} after it. */
export const live: Device[] = [];

/** Shuts down the devices of the test that ends. */
export async function shutdownLive(): Promise<void> {
  await shutdown(live.splice(0));
}

export async function project(
  ids = ["a", "b"],
  opts: Parameters<typeof devices>[2] = {},
  seed = 1,
) {
  const net = new SimNet(seed);
  const { all, root } = await devices(net, ids, opts);
  live.push(...all);
  for (let i = 0; i < ids.length; i++)
    for (let j = i + 1; j < ids.length; j++) net.link(ids[i] as string, ids[j] as string);
  await net.settle();
  return { net, all, root };
}

/** Waits until the network is quiet and every device's file work is done. */
export async function quiet(net: SimNet, all: Device[]) {
  for (let i = 0; i < 3; i++) {
    await net.settle();
    await Promise.all(all.map((d) => d.docs.settled()));
  }
}

/** `toEqual`'s equality, as a value. */
function reached<T>(got: T, want: T): boolean {
  try {
    expect(got).toEqual(want);
    return true;
  } catch {
    return false;
  }
}

/** What the devices have done so far: Go's requests, G's heads, the documents held. Equal twice, nothing is happening. */
function activity(all: Device[]): string {
  return all
    .map((d) => {
      const g = d.index.doc();
      return `${d.disk.log.length}:${g ? A.getHeads(g).join() : ""}:${Object.keys(d.repo.handles).length}`;
    })
    .join("|");
}

/** Rounds in a row with no activity at all after which waiting is futile: the network and every queue are idle. */
const IDLE_ROUNDS = 3;

/**
 * Lets the network and the file work run, a quiet round at a time, until `read` gives
 * `want`; after `maxRounds` rounds, or `IDLE_ROUNDS` rounds in which nothing at all happened
 * (the signal that nothing more will), it fails on the last value read. Bounded by rounds,
 * never by the clock (method v2 rule 16).
 */
export async function until<T>(
  net: SimNet,
  all: Device[],
  read: () => T,
  want: T,
  { maxRounds = 20 } = {},
): Promise<number> {
  let seen = activity(all);
  let idle = 0;
  let rounds = 0;
  for (let round = 1; round <= maxRounds; round++) {
    rounds = round;
    await quiet(net, all);
    if (reached(read(), want)) return round;
    const now = activity(all);
    idle = now === seen ? idle + 1 : 0;
    seen = now;
    if (idle >= IDLE_ROUNDS) break;
  }
  expect(read(), `not reached after ${rounds} quiet rounds`).toEqual(want);
  return rounds;
}

/** The files G names: its text nodes (the root's excluded) and its blob nodes. */
export const nodesOf = (d: Device) =>
  admittedUrls(d.index.doc(), undefined).length - 1 + blobNodesOf(d).length;

/** The well-formed blob nodes of G (BN-1). */
export const blobNodesOf = (d: Device) => nodesFrom(d.index.doc()).filter((n) => n.type === "blob");

/** `a` publishes `path` holding `text`, then types `typed` at its start. */
export async function publish(
  net: SimNet,
  all: Device[],
  a: Device,
  path: string,
  text: string,
  typed = "",
) {
  a.disk.files.set(path, text);
  await openFile(a, path);
  type(a, path, typed || "!");
  await until(net, all, () => a.disk.files.get(path), (typed || "!") + text);
  return fileGenesis(PROJECT, path, text);
}

/** A controlled clock for FileDocs' timers (its `later` option): `tick(ms)` runs what falls due. */
export function clock() {
  let now = 0;
  const timers: { at: number; run: () => void; live: boolean }[] = [];
  return {
    later: (run: () => void, ms: number) => {
      const t = { at: now + ms, run, live: true };
      timers.push(t);
      return () => {
        t.live = false;
      };
    },
    tick(ms: number) {
      now += ms;
      for (const t of timers)
        if (t.live && t.at <= now) {
          t.live = false;
          t.run();
        }
    },
  };
}

/** Starts the devices' discovery once their disks are filled: a page opened on a folder that has files. */
export function startAll(all: Device[]): void {
  for (const d of all) d.docs.start(d.index);
}

/** The text a device's disk holds at `path`. */
export const at = (d: Device, path: string) => d.disk.files.get(path);

/** The devices of a crash test: only Alice stores her documents. */
export const alone =
  <S>(storage: S) =>
  (id: string): S | undefined =>
    id === "a" ? storage : undefined;

/** A page that stored a document of `path` with `typed` at its start and then went away (a crash): its genesis and doc. */
export async function crashed(
  storage: StorageAdapterInterface,
  path: string,
  text: string,
  typed: string,
): Promise<{ g: ReturnType<typeof fileGenesis>; doc: A.Doc<FileDoc> }> {
  const g = fileGenesis(PROJECT, path, text);
  const before = new Repo({ peerId: "old" as PeerId, network: [], storage });
  const h = before.import<FileDoc>(A.save(g.doc), { docId: g.documentId });
  h.change((d) => A.splice(d, ["text"], 0, 0, typed));
  const doc = h.doc() as A.Doc<FileDoc>;
  await before.flush();
  await before.shutdown();
  return { g, doc };
}

/** The bytes of a test blob file: `n` bytes of a pattern that depends on `seed`. */
export const blobBytes = (seed: number, n = 8): Uint8Array =>
  Uint8Array.from({ length: n }, (_, i) => (seed * 31 + i) % 251);

/** The `content` of `b` as the fake Go stores it (SHA-256 stands for BLAKE3: only equality matters), with `size`. */
export async function blobContentOf(b: Uint8Array, size = b.length) {
  const hash = toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(b))));
  return { hash, content: blobContentString({ hash, size }) };
}

/** Bob's device (actor `bob`) writes `content` on the blob node `nodeId`, under his claim, and `a` merges it. */
export function bobWrites(a: Device, nodeId: string, content: string, bob = "bb".repeat(16)): void {
  a.index.update((doc) => {
    const fork = A.change(
      A.clone(doc, { actor: bob }),
      { message: actionMessage("claim", JSON.stringify({ name: "Bob", peer: "b" })) },
      (d) => {
        (d.nodes[nodeId] as unknown as { content: A.ImmutableString }).content =
          new A.ImmutableString(content);
      },
    );
    return A.merge(doc, fork);
  });
}
