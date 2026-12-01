import {
  type AutomergeUrl,
  isValidAutomergeUrl,
  parseAutomergeUrl,
} from "@automerge/automerge-repo";

import { MAX_PROJECT_URL_LENGTH } from "./admission";

/** The part of a root document the admitted set reads: its list of variants. */
export type ScopeDoc = { meta?: { variants?: readonly { url?: unknown }[] } };

/**
 * Interim root listing (§4.10). Admission is sticky until the project changes. The set is
 * **known** once the epoch's root has been read, or once no root will be read in that epoch
 * (AH-5, spec §9.4): until then a message for a document outside it is undecided, held rather
 * than refused (AH-1). Becoming known is a change its listeners hear.
 */
export class AdmittedSet {
  #ids = new Set<string>();
  #root?: AutomergeUrl;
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
    this.#ids.clear();
    this.#ids.add(parseAutomergeUrl(url).documentId);
    this.#changed();
  }
  /** Reads the root's variants; the first reading of an epoch makes the set known. */
  refresh(doc: ScopeDoc | undefined): void {
    let changed = !this.#known;
    this.#known = true;
    for (const variant of doc?.meta?.variants ?? []) {
      if (this.#ids.size >= 257) break;
      const url = variant?.url;
      if (
        typeof url !== "string" ||
        url.length > MAX_PROJECT_URL_LENGTH ||
        !isValidAutomergeUrl(url)
      )
        continue;
      const id = parseAutomergeUrl(url).documentId;
      if (id.length > 64 || this.#ids.has(id)) continue;
      this.#ids.add(id);
      changed = true;
    }
    if (changed) this.#changed();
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
): Promise<H | undefined> {
  admitted.setRoot(url);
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
