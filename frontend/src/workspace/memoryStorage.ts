import type { Chunk, StorageAdapterInterface, StorageKey } from "@automerge/automerge-repo";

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
