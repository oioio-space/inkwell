import { suffixedName } from "../store/fileIndex";
import { ExternalEditError } from "../store/GoStorageAdapter";
import { checkTree, fold } from "../store/names";
import type { AsideOutcome } from "../store/protocol";
import type { Refusal, TreeEntry } from "../store/tree";
import type { FileDisk } from "./files.svelte";

const utf8 = new TextEncoder();

const hex = (b: ArrayBuffer) =>
  Array.from(new Uint8Array(b), (x) => x.toString(16).padStart(2, "0")).join("");

/**
 * A device's disk and Go's project, for the ED1 tests: what internal/project does with a file's
 * text, its ownership, its recorded content and its sync point (ClaimText, ApplyTree with its move
 * under the hash check, its checkTree on the same vectors as Go's, SetAside, WriteProjectionAt refusing
 * an unacknowledged outside edit). Text stands for
 * bytes: the file's encoding and line endings are Go's business (ED-9), tested in Go.
 */
export class FakeDisk implements FileDisk {
  /** The person's files, by path. */
  readonly files = new Map<string, string>();
  /** Go's owned files: the content it last wrote or acknowledged, and the sync point. */
  readonly records = new Map<string, { recorded: string; point: string | undefined }>();
  /** The last tree applied: path → url. */
  tree = new Map<string, string>();
  /** Every request, in order, for the order checks of ED-3: [op, path]. */
  readonly log: [string, string][] = [];
  /** Entries a tree refused. */
  refused = 0;
  /** Paths this Go refuses by name although the webview's rules accept them (other Unicode tables). */
  readonly refuseAsName = new Set<string>();
  /** Called at each claim, before Go answers (the order checks of ED-3). */
  onClaim: ((path: string) => void) | undefined;

  async readText(path: string): Promise<string | undefined> {
    return this.files.get(path);
  }
  async listPaths(): Promise<string[]> {
    return [...this.files.keys()];
  }
  async readProjection(name: string): Promise<string | undefined> {
    if (!this.records.has(name)) throw new Error(`not owned: ${name}`);
    return this.files.get(name);
  }
  async claimText(path: string, point: string, sum: Uint8Array): Promise<void> {
    this.log.push(["claim", path]);
    this.onClaim?.(path);
    const text = this.files.get(path);
    if (text === undefined) throw new Error("absent");
    const now = hex(await crypto.subtle.digest("SHA-256", utf8.encode(text)));
    if (now !== hex(sum.slice().buffer)) throw new ExternalEditError();
    this.records.set(path, { recorded: text, point });
  }
  async writeProjection(name: string, text: string, point?: string): Promise<void> {
    const own = this.records.get(name);
    if (!own) throw new Error(`not owned: ${name}`);
    const disk = this.files.get(name);
    if (disk !== undefined && disk !== own.recorded) throw new ExternalEditError();
    this.log.push(["write", name]);
    this.files.set(name, text);
    this.records.set(name, { recorded: text, point });
  }
  async setSyncPoint(name: string, point: string): Promise<void> {
    const own = this.records.get(name);
    if (!own || this.files.get(name) !== own.recorded) throw new ExternalEditError();
    own.point = point;
  }
  async owned(path: string): Promise<boolean> {
    return this.records.has(path);
  }
  /** Go's SyncPoint: refused for a file it does not own. */
  async readSyncPoint(name: string): Promise<string | undefined> {
    const own = this.records.get(name);
    if (!own) throw new Error(`not owned: ${name}`);
    return own.point;
  }
  async acknowledge(name: string, point?: string): Promise<void> {
    const text = this.files.get(name) ?? "";
    this.records.set(name, { recorded: text, point });
  }
  /**
   * ApplyTree: Go's checkTree first (a name that is not portable, a collision once case is ignored, a
   * file where a folder is needed: refused, as Go refuses them); then a renamed file moves only if
   * Inkwell wrote it and it is unchanged; no user file is taken.
   */
  async sendTree(entries: TreeEntry[]): Promise<Refusal[]> {
    this.log.push(["tree", entries.map((e) => e.path).join(",")]);
    const checked = [...entries];
    const out: Refusal[] = [];
    const bad = [
      ...checkTree(entries.map((e) => ({ path: e.path }))),
      ...entries.map((e) => e.path).filter((p) => this.refuseAsName.has(p)),
    ];
    for (const path of bad) {
      const i = checked.findLastIndex((e) => e.path === path);
      if (i < 0) continue;
      checked.splice(i, 1);
      out.push({ path, reason: "name" });
    }
    const next = new Map(checked.map((e) => [e.path, e.url ?? ""]));
    const oldBy = new Map([...this.tree].map(([p, u]) => [u, p]));
    for (const [path, url] of next) {
      const from = oldBy.get(url);
      if (from === undefined || from === path || next.has(from)) continue;
      const own = this.records.get(from);
      if (!own || this.files.get(from) !== own.recorded || this.files.has(path)) continue;
      this.files.set(path, this.files.get(from) as string);
      this.files.delete(from);
      this.records.set(path, own);
      this.records.delete(from);
    }
    for (const path of next.keys()) {
      if (this.records.has(path)) continue;
      if (this.files.has(path)) {
        out.push({ path, reason: "taken" });
        next.delete(path);
        continue;
      }
      this.records.set(path, { recorded: "", point: undefined });
    }
    this.tree = next;
    this.refused += out.length;
    return out;
  }

  /**
   * SetAside: her file no document holds moves to the first free of Go's suffixed names (n = 1..99,
   * internal/project SuffixedName) only if unchanged; « taken » only when none is free; Go owns
   * neither path. A name Go owns, compared by collision key, is skipped at every n (ED1 K review 6).
   */
  async setAside(
    path: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }> {
    this.log.push(["aside", path]);
    const first = suffixedName(path, tag, 1);
    const text = this.files.get(path);
    if (text === undefined) throw new Error("absent");
    if (this.records.has(path)) return { outcome: "notHers", name: first };
    const owned = new Set([...this.records.keys()].map(fold));
    const now = hex(await crypto.subtle.digest("SHA-256", utf8.encode(text)));
    if (now !== hex(sum.slice().buffer)) return { outcome: "changed", name: first };
    for (let n = 1; n <= 99; n++) {
      const name = suffixedName(path, tag, n);
      if (this.files.has(name) || owned.has(fold(name))) continue;
      this.files.set(name, text);
      this.files.delete(path);
      return { outcome: "moved", name };
    }
    return { outcome: "taken", name: first };
  }

  /** The person edits a file outside the app. */
  edit(path: string, text: string): void {
    this.files.set(path, text);
  }
}
