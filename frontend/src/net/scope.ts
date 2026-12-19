import type { AutomergeUrl, DocumentId } from "@automerge/automerge-repo";
import {
  fileNodeId,
  MAX_NODE_URL_LENGTH,
  parseDocumentUrl,
  parseNodeUrl,
  toHex,
} from "@inkwell/protocol";
import { remember } from "../store/bounded";

import { MAX_BASE, MAX_TEXT_NODES, MAX_TEXT_OVERFLOW } from "./admission";

/** The part of a root document the admitted set reads: its list of variants. */
export type ScopeDoc = { meta?: { variants?: readonly { url?: unknown }[] } };

/**
 * Longest url {@link documentOf} reads, the node-url bound (DU-2, spec §9.2.4): every acceptable url is kept, and a
 * longer one is refused before any decoding (D6).
 */
export const MAX_ID_URL_LENGTH = MAX_NODE_URL_LENGTH;
/**
 * Most urls whose answers {@link documentOf} keeps: a whole tree's (10 000 nodes, MAX_TREE_NODES, and
 * {@link MAX_BASE} variants), rounded up to a power of two, so that a scan of the tree never evicts what
 * it reads next. At most 16 384 keys of 160 UTF-16 units: about 5 MiB of keys, whatever a peer writes.
 */
export const MAX_ID_URLS = 16_384;

/**
 * A document a url names: its id, and the id of the text node it would be in G (`fileNodeId`, ADR 0047), as hex.
 * Both are strings, so an answer every caller shares cannot be written (FM1b-4f1, item B).
 */
export type DocumentRef = { readonly id: string; readonly nodeId: string };

/** The answers of {@link documentOf}, oldest first (a `Map` iterates in insertion order). */
const answers = new Map<string, DocumentRef | undefined>();

/** The answer of {@link documentOf}, computed: the owner's node-url parser (DU-2) and one hash. */
function decode(url: string): DocumentRef | undefined {
  const doc = parseNodeUrl(url);
  return doc && { id: doc.documentId, nodeId: toHex(fileNodeId(doc.binary)) };
}

/**
 * The document a peer-written url names, the one id parser (K5): a node url (DU-2, spec §9.2.4, `parseNodeUrl`); its
 * `#heads` part names a version, never another document (I-12). Undefined otherwise. A url is decoded once: the
 * answer for a url of at most {@link MAX_ID_URL_LENGTH} characters is kept, for {@link MAX_ID_URLS} urls at most, the
 * oldest dropped first; the index's reconciliation reads the same urls after every change (FM1b-4e). A longer url is
 * refused without a decode. The map is module-wide: a peer cycling more than {@link MAX_ID_URLS} distinct urls, or
 * several open projects, lowers the hit rate to the cost of a decode per call, never to a wrong answer.
 */
export function documentOf(url: unknown): DocumentRef | undefined {
  if (typeof url !== "string" || url.length > MAX_ID_URL_LENGTH) return undefined;
  if (answers.has(url)) return answers.get(url);
  const doc = decode(url);
  remember(answers, url, doc, MAX_ID_URLS);
  return doc;
}

/** The id of the document a peer-written url names ({@link documentOf}). */
export function documentIdOf(url: unknown): string | undefined {
  return documentOf(url)?.id;
}

declare const rootBrand: unique symbol;
/**
 * A root, parsed (DU-1, spec §9.2.4): built only by {@link rootOf}, so a string never reaches
 * {@link AdmittedSet.setRoot} and its epoch change cannot fail halfway (§3.3 of the FM1b-4f4 plan).
 */
export type RootRef = {
  readonly url: AutomergeUrl;
  readonly id: DocumentId;
  readonly [rootBrand]: true;
};

/** The root `url` names when it is a document URL (DU-1, `parseDocumentUrl`), undefined otherwise (DU-3). */
export function rootOf(url: unknown): RootRef | undefined {
  const doc = parseDocumentUrl(url);
  return doc && ({ url: doc.url, id: doc.documentId } as unknown as RootRef);
}

/**
 * The interim admitted set (§4.10, §4.10.1): root ∪ G ∪ variants(root) ∪ T ∪ variants(T), T the
 * text nodes of G.
 * Admission is sticky until the project changes. The set is **known** once the epoch's root has
 * been read, and G too when the epoch has one (ED-4), or once no root will be read in that epoch
 * (AH-5, spec §9.4): until then a message for a document outside it is undecided, held rather than
 * refused (AH-1). Becoming known, and growing, are changes its listeners hear.
 */
export class AdmittedSet {
  #ids = new Set<string>();
  /** The root, G and the variants: what {@link MAX_BASE} bounds. */
  #base = 0;
  /** Their ids: never a file document, whatever a node of G names (ED-4). */
  #baseIds = new Set<string>();
  #files = 0;
  #root?: AutomergeUrl;
  /** The root's document id, read once by {@link setRoot}. */
  #rootId?: string;
  #index: string | undefined;
  #rootRead = false;
  #indexRead = false;
  epoch = 0;
  #known = false;
  #listeners = new Set<() => void>();
  get ids(): ReadonlySet<string> {
    return this.#ids;
  }
  get known(): boolean {
    return this.#known;
  }
  has = (id: string): boolean => this.#ids.has(id);
  /** Whether `id` is the root, G or a variant: never a file document. */
  isBase = (id: string): boolean => this.#baseIds.has(id);
  /** Whether `id` was admitted as a variant (base, neither the root nor G). */
  #isVariant(id: string): boolean {
    return this.#baseIds.has(id) && id !== this.#rootId && id !== this.#index;
  }
  onChange(cb: () => void): () => void {
    this.#listeners.add(cb);
    return () => {
      this.#listeners.delete(cb);
    };
  }
  #changed(): void {
    for (const cb of this.#listeners) cb();
  }
  setRoot(root: RootRef): void {
    if (root.url === this.#root) return;
    this.#root = root.url;
    this.epoch++;
    this.#known = false;
    this.#rootRead = false;
    this.#indexRead = false;
    this.#index = undefined;
    this.#ids.clear();
    this.#baseIds.clear();
    this.#rootId = root.id; // parsed by rootOf: nothing here can fail
    this.#ids.add(this.#rootId);
    this.#baseIds.add(this.#rootId);
    this.#base = 1;
    this.#files = 0;
    this.#changed();
  }
  /**
   * The epoch's index G (ED-4): admitted at once; from now on the set is known only once G is read
   * too ({@link refreshIndex}). Called right after {@link setRoot}, before any reading.
   */
  setIndex(id: DocumentId): void {
    if (this.#index === id || this.#ids.has(id)) return;
    this.#index = id;
    this.#ids.add(id);
    this.#baseIds.add(id);
    this.#base++;
    this.#changed();
  }
  #settleReading(): boolean {
    const known = this.#rootRead && (this.#index === undefined || this.#indexRead);
    if (known === this.#known) return false;
    this.#known = known;
    return true;
  }
  /** Reads the root's variants; the first reading of an epoch makes the root read. */
  refresh(doc: ScopeDoc | undefined): void {
    if (this.#rootId !== undefined) this.refreshVariants(this.#rootId, doc);
  }
  /**
   * The one reader of `meta.variants` (K4, spec §4.10.1): reads the variants listed by `owner`, the
   * root or an admitted file document (never a variant: one level), and returns those newly
   * admitted. Root and file variants share one budget of 255 ({@link MAX_BASE}), first come and
   * sticky; a document already admitted keeps what it was admitted as (round 3, B3). The first
   * reading of the root makes it read.
   */
  refreshVariants(owner: string, doc: ScopeDoc | undefined): string[] {
    const isRoot = this.#rootId !== undefined && owner === this.#rootId;
    if (!isRoot && (!this.#ids.has(owner) || this.#baseIds.has(owner))) return [];
    let changed = false;
    if (isRoot) {
      this.#rootRead = true;
      changed = this.#settleReading();
    }
    const added: string[] = [];
    for (const variant of doc?.meta?.variants ?? []) {
      if (this.#base >= MAX_BASE) break;
      const id = documentIdOf(variant?.url);
      if (id === undefined || this.#ids.has(id)) continue;
      this.#baseIds.add(id);
      this.#ids.add(id);
      this.#base++;
      added.push(id);
    }
    if (changed || added.length > 0) this.#changed();
    return added;
  }
  /**
   * Reads G's text nodes (ED-4, ED-13): `urls` are their urls in node-id order, the root's, G's and
   * the variants' left out by the caller. The target is the first {@link MAX_TEXT_NODES}, the same on
   * every device. Admission is sticky: a node admitted earlier stays, so a device that admitted a
   * node before a smaller id arrived holds a bounded overflow ({@link MAX_TEXT_OVERFLOW}). The first
   * reading makes G read. Returns the documents newly admitted, as files.
   *
   * `derived` are the documents G names under the node id derived from them (`fileNodeId`): a file
   * document's own node. One of them listed earlier as a variant is that file document (ED1 K review
   * 8): a variant list cannot take a file's predictable genesis id before it is published, on any
   * device, whatever the order it read them in. The reverse is closed by ED-5: a document admitted
   * as a file whose first change is not its genesis has every change refused, so naming a real
   * variant so gains nothing a writer could not do by removing it from its list.
   */
  refreshIndex(urls: readonly unknown[], derived: ReadonlySet<string> = new Set()): string[] {
    this.#indexRead = true;
    const changed = this.#settleReading();
    const added: string[] = [];
    for (const url of urls.slice(0, MAX_TEXT_NODES)) {
      if (this.#files >= MAX_TEXT_NODES + MAX_TEXT_OVERFLOW) break;
      const id = documentIdOf(url);
      if (id === undefined) continue;
      if (this.#ids.has(id)) {
        if (derived.has(id) && this.#isVariant(id)) {
          this.#baseIds.delete(id);
          this.#base--;
          this.#files++;
          added.push(id);
        }
        continue;
      }
      this.#ids.add(id);
      this.#files++;
      added.push(id);
    }
    if (changed || added.length > 0) this.#changed();
    return added;
  }
  /**
   * Makes the set known as it is (the root only, or empty) when no root will be read in `epoch`;
   * nothing when a newer epoch has started, so a late failure never settles a newer root.
   */
  settle(epoch: number): void {
    if (epoch !== this.epoch || this.#known) return;
    this.#known = true;
    this.#changed();
  }
}

/**
 * Loads a root's scope, the one way the workspace opens a root (AH-5): the root is admitted at
 * once, its variants once it is read. A root that cannot be read settles its epoch with the root
 * only, so what is held gets judged, then the error goes on. Resolves to the root's handle, or to
 * undefined when a newer root took over meanwhile (its own load reads it).
 */
export async function openScope<H extends { doc(): ScopeDoc | undefined }>(
  admitted: AdmittedSet,
  root: RootRef,
  find: (url: AutomergeUrl) => Promise<H>,
  index?: DocumentId,
): Promise<H | undefined> {
  admitted.setRoot(root);
  if (index) admitted.setIndex(index); // known once G is read too (ED-4)
  const epoch = admitted.epoch;
  let handle: H;
  try {
    handle = await find(root.url);
  } catch (error) {
    admitted.settle(epoch);
    throw error;
  }
  if (epoch !== admitted.epoch) return undefined;
  admitted.refresh(handle.doc());
  return handle;
}

/**
 * ED-6: the set grew, so the device pulls each newly admitted document. A peer's first message for
 * it, dropped before its node was read (AH-2), is never sent again: the device asks for it
 * (`ensure`, a `find`), and re-evaluates the share of every document with every peer
 * (`shareConfigChanged`), which starts the sync of a handle `find` returns from the cache without
 * syncing (an opened genesis, not yet published: automerge-repo 2.5.6 `Repo.js:398`,
 * `CollectionSynchronizer.reevaluateDocumentShare`).
 */
export function pullAdmitted(
  repo: { shareConfigChanged(): void },
  ids: Iterable<string>,
  ensure: (id: string) => void,
): void {
  for (const id of ids) ensure(id);
  repo.shareConfigChanged();
}

/** What {@link bindScope} drives: the adapter's two admission hooks. */
export interface ScopeSink {
  scopeChanged(): void;
  drain(): void;
}

/**
 * Keeps an adapter's admission in step with the set (AH-2, AH-6): on a new epoch the adapter drops
 * what it holds and restarts its peers' sessions; on every change the held messages are judged, in
 * the change's own task. Installed before any other listener of the set. Returns the unbinding.
 */
export function bindScope(admitted: AdmittedSet, adapter: ScopeSink): () => void {
  let epoch = admitted.epoch;
  return admitted.onChange(() => {
    if (epoch !== admitted.epoch) {
      epoch = admitted.epoch;
      adapter.scopeChanged();
    }
    adapter.drain();
  });
}
