import {
  type Chunk,
  type DocumentId,
  Repo,
  type StorageAdapterInterface,
  type StorageKey,
} from "@automerge/automerge-repo";

/** A storage in memory (tests): what a page that stores its documents keeps across a restart. */
export class MemoryStorage implements StorageAdapterInterface {
  readonly data = new Map<string, Uint8Array>();
  async load(key: StorageKey) {
    return this.data.get(key.join("/"));
  }
  async save(key: StorageKey, value: Uint8Array) {
    this.data.set(key.join("/"), value);
  }
  async remove(key: StorageKey) {
    this.data.delete(key.join("/"));
  }
  async loadRange(prefix: StorageKey): Promise<Chunk[]> {
    const p = prefix.join("/");
    return [...this.data]
      .filter(([k]) => p === "" || k === p || k.startsWith(`${p}/`))
      .map(([k, data]) => ({ key: k.split("/"), data }));
  }
  async removeRange(prefix: StorageKey) {
    for (const k of [...this.data.keys()]) if (k.startsWith(prefix.join("/"))) this.data.delete(k);
  }
  /** Go's LoadKeys. */
  async loadKeys(prefix: StorageKey): Promise<StorageKey[]> {
    return (await this.loadRange(prefix)).map((c) => c.key);
  }
  /** The documents something is stored under. */
  docs(): Set<string> {
    return new Set(
      [...this.data.keys()].filter((k) => k.includes("/")).map((k) => k.split("/")[0] as string),
    );
  }
}

/**
 * The text a fresh session on `storage` loads for `id`, through automerge-repo's storage layer: an increment whose
 * base storage lost loads no text at once, where `repo.find` would wait for a document never ready (FM1a3).
 */
export async function reloaded(
  storage: StorageAdapterInterface,
  id: DocumentId,
): Promise<string | undefined> {
  const repo = new Repo({ storage });
  try {
    return (await repo.storageSubsystem?.loadDoc<{ text?: string }>(id))?.text;
  } catch {
    return undefined;
  } finally {
    await repo.shutdown();
  }
}

/** `n` letters from a fixed linear congruential sequence: text automerge does not compress below 1 KiB (FM1a3). */
export function incompressible(n: number): string {
  let x = 1;
  return Array.from({ length: n }, () => {
    x = (x * 1103515245 + 12345) % 2 ** 31;
    return String.fromCharCode(97 + (x % 26));
  }).join("");
}
