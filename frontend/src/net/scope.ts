import {
  type AutomergeUrl,
  type DocumentId,
  isValidAutomergeUrl,
  parseAutomergeUrl,
} from "@automerge/automerge-repo";

import { MAX_BASE, MAX_PROJECT_URL_LENGTH, MAX_TEXT_NODES, MAX_TEXT_OVERFLOW } from "./admission";

/** The part of a root document the admitted set reads: its list of variants. */
export type ScopeDoc = { meta?: { variants?: readonly { url?: unknown }[] } };

/**
 * The document a peer-written url names, the one id parser (K5): a valid url whose document part is
 * no longer than a project url; its `#heads` part names a version, never another document (I-12).
 * Undefined otherwise.
 */
export function documentIdOf(url: unknown): string | undefined {
  if (typeof url !== "string") return undefined;
  const at = url.indexOf("#");
  if ((at < 0 ? url.length : at) > MAX_PROJECT_URL_LENGTH || !isValidAutomergeUrl(url))
    return undefined;
  const id = parseAutomergeUrl(url).documentId;
  return id.length > 64 ? undefined : id;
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
    const root = this.#root && parseAutomergeUrl(this.#root).documentId;
    return this.#baseIds.has(id) && id !== root && id !== this.#index;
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
  setRoot(url: AutomergeUrl): void {
    if (url === this.#root) return;
    this.#root = url;
    this.epoch++;
    this.#known = false;
    this.#rootRead = false;
    this.#indexRead = false;
    this.#index = undefined;
    this.#ids.clear();
    this.#baseIds.clear();
    this.#ids.add(parseAutomergeUrl(url).documentId);
    this.#baseIds.add(parseAutomergeUrl(url).documentId);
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
    if (this.#root) this.refreshVariants(parseAutomergeUrl(this.#root).documentId, doc);
  }
  /**
   * The one reader of `meta.variants` (K4, spec §4.10.1): reads the variants listed by `owner`, the
   * root or an admitted file document (never a variant: one level), and returns those newly
   * admitted. Root and file variants share one budget of 255 ({@link MAX_BASE}), first come and
   * sticky; a document already admitted keeps what it was admitted as (round 3, B3). The first
   * reading of the root makes it read.
   */
  refreshVariants(owner: string, doc: ScopeDoc | undefined): string[] {
    const isRoot = this.#root !== undefined && owner === parseAutomergeUrl(this.#root).documentId;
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
  url: AutomergeUrl,
  find: (url: AutomergeUrl) => Promise<H>,
  index?: DocumentId,
): Promise<H | undefined> {
  admitted.setRoot(url);
  if (index) admitted.setIndex(index); // known once G is read too (ED-4)
  const epoch = admitted.epoch;
  let handle: H;
  try {
    handle = await find(url);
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
