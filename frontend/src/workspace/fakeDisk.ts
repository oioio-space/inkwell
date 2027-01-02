import {
  blobClaimIdentity,
  blobContentString,
  blobNodeId,
  fromHex,
  toHex,
} from "@inkwell/protocol";
import { suffixedName } from "../store/fileIndex";
import type { LiftPlan, ProjectFile } from "../store/files";
import {
  ExternalEditError,
  type PutBlobResult,
  RefusedError,
  StoreError,
} from "../store/GoStorageAdapter";
import { checkTree, fold } from "../store/names";
import type { AsideOutcome, BlobState, PendingClaim, Settle } from "../store/protocol";
import { NodeType, type Refusal, type TreeEntry } from "../store/tree";
import type { FileDisk, ReadResult } from "./files.svelte";

const utf8 = new TextEncoder();

const hex = (b: ArrayBuffer) =>
  Array.from(new Uint8Array(b), (x) => x.toString(16).padStart(2, "0")).join("");
/** IG-4: the names the system litters, folded. */
const LITTER = new Set([".ds_store", "thumbs.db", "desktop.ini"]);
/** The SHA-256 of `text` (UTF-8), hex: what Go's hash checks compare. */
const sumOf = async (text: string) => hex(await crypto.subtle.digest("SHA-256", utf8.encode(text)));

/** How long a blob PutBlob took or ReviveBlob confirmed stays kept without a reference (Go's `recentFor`, an hour). */
const RECENT_MS = 60 * 60 * 1000;

/**
 * A device's disk and Go's project, for the ED1 tests: what internal/project does with a file's
 * text, its ownership, its recorded content and its sync point (ClaimText, ApplyTree with its move
 * under the hash check, its checkTree on the same vectors as Go's, SetAside, WriteProjectionAt refusing
 * an unacknowledged outside edit; FM1a: the free claim, the pending claims, the opt-out rules and the
 * listing flags, WriteBack, SetAside's rule). Text stands for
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
  /** Called once a claim is recorded, before Go answers: throw to stop the publication there (a crash). */
  afterClaim: ((path: string) => void) | undefined;
  /** Called when the mark « node written » is recorded, before Go answers. */
  afterMark: ((path: string) => void) | undefined;
  /** Go's pending claims, by path (FD-4): the claimed document and the write-ahead mark. */
  readonly claims = new Map<
    string,
    { doc: string; written: boolean; replace?: true; ifBase?: string }
  >();
  /** Paths Go retired, by path: the bytes it kept (FD-4). */
  readonly retired = new Map<string, string>();
  /**
   * Go's stat cache of the retired paths (internal/project RetiredUnchanged): the bytes a putBlob was
   * refused « retired » for. While the file still holds them, no putBlob reads it and the listing says `retired`.
   */
  readonly retiredSeen = new Map<string, Uint8Array>();
  /** This device's « Ne pas synchroniser » rules (FD-6): a file, or a folder and what is under it. */
  readonly rules: { path: string; folder: boolean }[] = [];
  /** Files whose bytes are not text (Go's decoder says so). */
  readonly binary = new Set<string>();
  /** Files Go reads as too big for a document (its read answers « large »). */
  readonly large = new Set<string>();
  /** Files that are bytes, not text (a blob file's content): by path. */
  readonly blobs = new Map<string, Uint8Array>();
  /** Go's blob store: the files PutBlob took, by hash (hex). It hashes with SHA-256: only equality matters here. */
  readonly stored = new Map<string, Uint8Array>();
  /** The project's id, which Go derives a blob claim's identity from (set by the test kit). */
  project: Uint8Array | undefined;
  /** The size over which PutBlob answers « too big » (BN-4); 100 MiB as Go's. */
  blobLimit = 100 * 1024 * 1024;
  /** The bytes of storage left to the project: PutBlob refuses past them (BN-6); unlimited by default. */
  quota = Number.POSITIVE_INFINITY;
  /** The last hashes SetReferenced gave (hex, sorted). */
  referenced: string[] = [];
  /** The blob entries of the last tree: path → hash (hex) and size, what BN-6 sends. */
  blobTree = new Map<string, { hash: string; size: number }>();
  /** The writers the last tree named (BN-7): path → peer id, for the blob entries that have one. */
  blobAuthors = new Map<string, string>();
  /**
   * The base of each blob path (BN-11): the node's `content` hash (hex) this device last wrote or published there.
   * Go's BlobState answers « edited » for other bytes while the node's `content` is still this base. Set by a test, or
   * by the settlement of a publication.
   */
  readonly bases = new Map<string, string>();
  /** Each PutBlob: its path and the node it replaces (« Garder le mien »), in order. */
  readonly puts: [string, string | undefined][] = [];
  /** Each PutBlob's base (BN-11, a publication from the path; undefined for none), in the order of {@link puts}. */
  readonly putBases: (string | undefined)[] = [];
  /** Blob paths the arrival found the folder unable to write safely (§14.8): their BlobState is « unsafe ». */
  readonly unsafeBlobs = new Set<string>();
  /** Writes Go answers with an error, by path (a folder that cannot take the write safely: « unsafe-folder »). */
  readonly writeFails = new Map<string, Error>();
  /** Called when PutBlob arrives, before Go answers (a removal that comes in during the pass). */
  onPut: ((path: string) => void) | undefined;
  /** Called once PutBlob stored and claimed the file, before Go answers: throw to stop there (a crash). */
  afterPut: ((path: string) => void) | undefined;
  /** Called once ClaimBlob recorded the claim, before Go answers (FO-6): throw to stop there (a crash). */
  afterClaimBlob: ((path: string) => void) | undefined;
  /** Called when ClaimBlob arrives, before Go judges it (FO-6): a file changed between the two requests. */
  onClaimBlob: ((path: string) => void) | undefined;
  /** Called when ReviveBlob arrives, before Go answers (a version that comes in meanwhile, BN-13). */
  onRevive: ((hash: string) => void) | undefined;
  /** Go's store besides {@link stored}: the blobs a tree named, which the arrival fetched (BN-10), with their size. */
  readonly #arrived = new Map<string, number>();
  /**
   * Go's `recent` (internal/app Files): the blobs PutBlob took or ReviveBlob confirmed, kept until this time (ms) by
   * the collector whatever SetReferenced says, until SetReferenced names them.
   */
  readonly #recent = new Map<string, number>();
  /** Whether SetReferenced came: before it, nothing is known referenced and the collector does not run (Go's `known`). */
  #known = false;
  /** Go's clock (ms), for the {@link #recent} marks. */
  now = (): number => Date.now();
  #listed = new Set<() => void>();
  #stored = new Set<() => void>();
  #displaced = new Set<(path: string, kept: string, seq: number) => void>();
  /** The paths whose Displaced notice the webview acknowledged, in order (§14.8). */
  readonly ackedDisplaced: string[] = [];
  /** Each acknowledgement: the path and the notice's number, in order. */
  readonly acks: [string, number][] = [];
  /** Go's notices not acknowledged, by number: what it sends again at each connection. */
  readonly notices = new Map<number, { path: string; kept: string }>();
  #seq = 0;

  async readText(path: string): Promise<string | undefined> {
    return this.files.get(path);
  }
  /** Paths Go cannot tell about (a refused permission, a network folder that does not answer). */
  unanswered = new Set<string>();
  async there(path: string): Promise<boolean | undefined> {
    return this.unanswered.has(path) ? undefined : this.files.has(path) || this.blobs.has(path);
  }
  async listPaths(): Promise<string[]> {
    return [...this.files.keys(), ...this.blobs.keys()];
  }
  async readProjection(name: string): Promise<string | undefined> {
    if (!this.records.has(name)) throw new Error(`not owned: ${name}`);
    return this.files.get(name);
  }
  /**
   * Go's `excluded` (checked against its vectors, internal/project/testdata/optout.json): IG-4's
   * built-ins, or this device's rules cover `path` (the file's own, or a folder above it), by
   * collision key, `\` read as `/`. `rules` stands for the store's (a dry run, or the built-ins alone).
   */
  excluded(path: string, rules: FakeDisk["rules"] = this.rules): boolean {
    const key = fold(path.replaceAll("\\", "/"));
    const parts = key.split("/");
    const name = parts.at(-1) ?? "";
    if (
      LITTER.has(name) ||
      name.endsWith("~") ||
      name.endsWith(".swp") ||
      parts.slice(0, -1).some((d) => d === ".git" || d === ".jj")
    )
      return true;
    return rules.some(
      (r) => key.startsWith(`${fold(r.path)}/`) || (!r.folder && key === fold(r.path)),
    );
  }
  async claimText(
    path: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    free: boolean,
  ): Promise<void> {
    this.log.push(["claim", path]);
    this.onClaim?.(path);
    if (this.excluded(path)) throw new RefusedError("optedOut");
    if (free && this.records.has(path)) throw new RefusedError("owned");
    const pending = this.claims.get(path);
    if (pending && pending.doc !== doc) throw new RefusedError("inFlight");
    const text = this.files.get(path);
    if (text === undefined) throw new StoreError("absent");
    const now = await sumOf(text);
    if (now !== hex(sum.slice().buffer)) throw new ExternalEditError();
    const kept = this.retired.get(path);
    if (kept !== undefined) {
      if (kept === text) throw new RefusedError("retired");
      this.retired.delete(path);
    }
    if (!pending) this.claims.set(path, { doc, written: false });
    this.records.set(path, { recorded: text, point });
    this.afterClaim?.(path);
  }
  async adoptInPlace(
    path: string,
    point: string,
    sum: Uint8Array,
    doc: string,
    aside: string,
    asideSum: Uint8Array,
  ): Promise<void> {
    this.log.push(["adopt", path]);
    if (this.excluded(path)) throw new RefusedError("optedOut");
    const copy = this.files.get(aside);
    if (!this.records.has(aside) || path === aside) throw new RefusedError("owned");
    if (copy !== undefined && (await sumOf(copy)) !== hex(asideSum.slice().buffer))
      throw new ExternalEditError();
    // The claim's own checks and record come first; the copy goes only if the claim stands.
    await this.claimText(path, point, sum, doc, true);
    this.files.delete(aside);
    this.records.delete(aside);
    this.tree.delete(aside);
    this.claims.delete(aside);
    this.emitListed();
  }
  async markNodeWritten(path: string, doc: string): Promise<void> {
    this.log.push(["mark", path]);
    const c = this.claims.get(path);
    if (!c || c.doc !== doc) throw new RefusedError("noClaim");
    c.written = true;
    this.afterMark?.(path);
  }
  async settleClaim(path: string, doc: string, outcome: Settle): Promise<void> {
    this.log.push([`settle:${outcome}`, path]);
    const c = this.claims.get(path);
    if (!c || c.doc !== doc) throw new RefusedError("noClaim");
    // FO-10: a replacement names a node that is there, it is never « taken ».
    if (outcome === "taken" && c.replace) throw new RefusedError("noClaim");
    this.claims.delete(path);
    if (outcome === "attested") {
      // BN-11: the base of a published path is consigned with the settlement, never at the write of G.
      const node = this.blobTree.get(path);
      if (c.replace && node) this.bases.set(path, node.hash);
      return;
    }
    // A replacement retired while the tree still gives the path its blob node ends alone: her file holds it (BN-5;
    // internal/project SettleClaim).
    if (c.replace && this.blobTree.has(path) && (outcome === "retired" || !c.written)) return;
    const own = this.records.get(path);
    if (outcome === "retired") this.retired.set(path, own?.recorded ?? "");
    else if (outcome !== "taken" && own && this.files.get(path) === own.recorded)
      this.files.delete(path);
    this.records.delete(path);
    this.tree.delete(path);
    this.emitListed();
  }
  async pendingClaims(): Promise<PendingClaim[]> {
    return [...this.claims].map(([path, c]) => ({
      path,
      doc: c.doc,
      written: c.written,
      ...(c.replace ? { replace: true as const } : {}),
      ...(c.ifBase === undefined ? {} : { ifBase: c.ifBase }),
    }));
  }
  /**
   * BlobState as Go answers it (BN-5, BN-10; internal/app Files.BlobState): none off a blob path of the tree,
   * absent with no file, visible for the node's bytes, unsafe for a path the arrival could not write, held for any
   * other bytes (her claimed file, an outside edit); the SHA-256 of the bytes there.
   */
  async blobState(path: string): Promise<{ state: BlobState; sum: Uint8Array; base?: Uint8Array }> {
    this.log.push(["blobState", path]);
    const node = this.blobTree.get(path);
    const bytes = this.#bytes(path);
    const sum =
      bytes === undefined
        ? new Uint8Array(32)
        : new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(bytes)));
    if (!node) return { state: "none", sum };
    if (bytes === undefined) return { state: "absent", sum };
    if (this.unsafeBlobs.has(path)) return { state: "unsafe", sum };
    if (toHex(sum) === node.hash) return { state: "visible", sum };
    const base = this.bases.get(path);
    return base !== undefined && base === node.hash
      ? { state: "edited", sum, base: fromHex(base) }
      : { state: "held", sum };
  }
  /** Whether the bytes at `path` are the ones Go retired the path for (their size and bytes unchanged since). */
  #retiredUnchanged(path: string): boolean {
    const seen = this.retiredSeen.get(path);
    const now = this.#bytes(path);
    if (seen === undefined || now === undefined || !this.retired.has(path)) return false;
    if (seen.length === now.length && seen.every((b, i) => b === now[i])) return true;
    this.retiredSeen.delete(path); // other bytes: hashed again
    return false;
  }
  /** The bytes of the file at `path`: a blob's, or a text's as UTF-8. */
  #bytes(path: string): Uint8Array | undefined {
    const text = this.files.get(path);
    return this.blobs.get(path) ?? (text === undefined ? undefined : utf8.encode(text));
  }
  /**
   * PutBlob as Go does it (BN-3, FD-4; internal/project ClaimBlob): an opted-out file is never stored;
   * the file is stored under its hash, then claimed: a path Go owns is refused unless the same claim is
   * pending (the resume), another pending claim is in flight, bytes Go retired are refused. The claim's
   * identity is `<node id>|<content>`.
   */
  async putBlob(path: string, replace?: string, ifBase?: string): Promise<PutBlobResult> {
    this.log.push(["putBlob", path]);
    this.puts.push([path, replace]);
    this.putBases.push(ifBase);
    this.onPut?.(path);
    // « Garder le mien » (BN-5): Go takes a replacement claim only for a held path.
    const judged = replace === undefined ? undefined : (await this.blobState(path)).state;
    if (judged !== undefined && judged !== "held" && judged !== "edited")
      return { ok: false, reason: "owned" };
    if (this.excluded(path)) return { ok: false, reason: "optedOut" };
    const bytes = this.#bytes(path);
    if (bytes === undefined) return { ok: false, reason: "absent" };
    if (this.#retiredUnchanged(path)) return { ok: false, reason: "retired" }; // refused without a read
    if (bytes.length > this.blobLimit)
      return { ok: false, reason: "tooBig", limit: this.blobLimit };
    const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(bytes)));
    const key = toHex(hash);
    if (!this.stored.has(key)) {
      const used = [...this.stored.values()].reduce((n, b) => n + b.length, 0);
      if (used + bytes.length > this.quota) return { ok: false, reason: "quota" };
      this.stored.set(key, bytes.slice());
    }
    const content = blobContentString({ hash: key, size: bytes.length });
    const identity = blobClaimIdentity(
      replace ?? blobNodeId(this.project as Uint8Array, key, bytes.length, path),
      content,
    );
    const pending = this.claims.get(path);
    if (pending && pending.doc !== identity) return { ok: false, reason: "inFlight" };
    if (!pending && replace === undefined && this.records.has(path))
      return { ok: false, reason: "owned" };
    const kept = this.retired.get(path);
    if (kept !== undefined) {
      if (kept === `blob:${key}`) {
        this.retiredSeen.set(path, bytes.slice());
        return { ok: false, reason: "retired" };
      }
      this.retired.delete(path);
    }
    if (!pending)
      this.claims.set(path, {
        doc: identity,
        written: false,
        ...(replace === undefined ? {} : { replace: true as const }),
        // BN-11: a publication from the path writes `content` only over the base the webview saw (Go's claimRec).
        ...(replace !== undefined && ifBase !== undefined ? { ifBase } : {}),
      });
    this.records.set(path, { recorded: `blob:${key}`, point: undefined });
    this.#recent.set(key, this.now() + RECENT_MS); // claimed: kept until G refers to it (Go's markRecent)
    this.afterPut?.(path);
    return { ok: true, hash, size: bytes.length };
  }
  /**
   * StoreBlob (spec §4.10.3, FO-6, request 1): the file's bytes stored, recent for an hour, its hash and size
   * answered; nothing is claimed. An opted-out file is never stored, a retired one is not read.
   */
  async storeBlob(path: string): Promise<PutBlobResult> {
    this.log.push(["storeBlob", path]);
    if (this.excluded(path)) return { ok: false, reason: "optedOut" };
    const bytes = this.#bytes(path);
    if (bytes === undefined) return { ok: false, reason: "absent" };
    if (this.#retiredUnchanged(path)) return { ok: false, reason: "retired" };
    if (bytes.length > this.blobLimit)
      return { ok: false, reason: "tooBig", limit: this.blobLimit };
    const hash = new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(bytes)));
    const key = toHex(hash);
    if (!this.stored.has(key)) {
      const used = [...this.stored.values()].reduce((n, b) => n + b.length, 0);
      if (used + bytes.length > this.quota) return { ok: false, reason: "quota" };
      this.stored.set(key, bytes.slice());
    }
    this.#recent.set(key, this.now() + RECENT_MS);
    return { ok: true, hash, size: bytes.length };
  }
  /**
   * ClaimBlob (spec §4.10.3, FO-6, request 2): the path claimed under the node id given, with the free claim's
   * refusals (FD-4); « absent » when the store lacks the bytes, « changed » when the file no longer holds them.
   */
  async claimBlob(
    path: string,
    nodeId: string,
    hash: string,
    size: number,
  ): Promise<{ ok: true } | Extract<PutBlobResult, { ok: false }>> {
    this.log.push(["claimBlob", path]);
    this.onClaimBlob?.(path);
    if (this.excluded(path)) return { ok: false, reason: "optedOut" };
    const identity = blobClaimIdentity(nodeId, blobContentString({ hash, size }));
    const pending = this.claims.get(path);
    if (pending && pending.doc !== identity) return { ok: false, reason: "inFlight" };
    if (!pending && this.records.has(path)) return { ok: false, reason: "owned" };
    const bytes = this.#bytes(path);
    if (bytes === undefined || !this.stored.has(hash)) return { ok: false, reason: "absent" };
    const now = toHex(new Uint8Array(await crypto.subtle.digest("SHA-256", new Uint8Array(bytes))));
    if (now !== hash) return { ok: false, reason: "changed" };
    if (this.retired.get(path) === `blob:${hash}`) {
      this.retiredSeen.set(path, bytes.slice());
      return { ok: false, reason: "retired" };
    }
    this.retired.delete(path);
    if (!pending) this.claims.set(path, { doc: identity, written: false });
    this.records.set(path, { recorded: `blob:${hash}`, point: undefined });
    this.afterClaimBlob?.(path);
    return { ok: true };
  }
  /**
   * ReviveBlob (BN-13): the stored size of blob `hash` if Go's store holds it (a blob PutBlob took, or one a tree named,
   * which the arrival fetched, BN-10, and no collection pass took since, {@link collect}), marked recent as Go does.
   */
  async reviveBlob(hash: string): Promise<number | undefined> {
    this.log.push(["reviveBlob", hash]);
    this.onRevive?.(hash);
    const size = this.#storedSize(hash);
    if (size !== undefined) this.#recent.set(hash, this.now() + RECENT_MS);
    return size;
  }
  /** BlobsHeld (BN-12): for each hash, whether the store holds the blob. */
  async blobsHeld(hashes: readonly string[]): Promise<boolean[]> {
    this.log.push(["blobsHeld", String(hashes.length)]);
    return hashes.map((h) => this.#storedSize(h) !== undefined);
  }
  #storedSize(hash: string): number | undefined {
    return this.stored.get(hash)?.length ?? this.#arrived.get(hash);
  }
  async setReferenced(hashes: Uint8Array[]): Promise<void> {
    this.log.push(["referenced", String(hashes.length)]);
    this.referenced = hashes.map(toHex).sort();
    this.#known = true;
    for (const h of this.referenced) this.#recent.delete(h); // the index has caught up
  }
  /**
   * A pass of Go's collector past its delay (internal/app Files.collect, the blob store's GC): every blob nothing
   * refers to (SetReferenced's last list, the current tree, a recent put or revive) leaves the store. None runs before
   * the first SetReferenced.
   */
  collect(): void {
    if (!this.#known) return;
    const kept = new Set([...this.referenced, ...[...this.blobTree.values()].map((e) => e.hash)]);
    const live = (h: string) => kept.has(h) || (this.#recent.get(h) ?? 0) > this.now();
    for (const h of [...this.stored.keys()]) if (!live(h)) this.stored.delete(h);
    for (const h of [...this.#arrived.keys()]) if (!live(h)) this.#arrived.delete(h);
  }
  async writeBack(path: string, readSum: Uint8Array | undefined, text: string): Promise<void> {
    this.log.push(["writeBack", path]);
    const here = this.files.get(path);
    const zero = readSum === undefined || readSum.every((b) => b === 0);
    if (here === undefined) {
      if (!zero) throw new Error("absent");
    } else if (zero || (await sumOf(here)) !== hex(readSum.slice().buffer))
      throw new ExternalEditError();
    this.files.set(path, text);
    // As Go: the record of a file it owns takes the new bytes, with no sync point.
    if (this.records.has(path)) this.records.set(path, { recorded: text, point: undefined });
  }
  /** Go's `coveringLines`: whether a lift of `path` removes the rule `r`, its own or a folder's above it. */
  #covers(r: FakeDisk["rules"][number], path: string, folder: boolean): boolean {
    const [rule, key] = [fold(r.path), fold(path)];
    // A file's rule over a name that has become a folder covers what is in it, as a folder rule does.
    return (rule === key && (folder || !r.folder)) || key.startsWith(`${rule}/`);
  }
  /** The outermost folder above `path`, or `path` itself when `folder`, that a rule names ("" for none). */
  #ruleFolder(path: string, folder: boolean): string {
    const parts = path.split("/");
    const names = parts.map((_, i) => parts.slice(0, i + 1).join("/"));
    if (!folder) names.pop();
    return names.find((n) => this.rules.some((r) => fold(r.path) === fold(n))) ?? "";
  }
  /** Go's `LiftPreview`: what a lift would free; it changes nothing. */
  async liftPreview(path: string, folder: boolean): Promise<LiftPlan> {
    const stay = this.rules.filter((r) => !this.#covers(r, path, folder));
    const freed = (await this.listFiles())
      .filter((f) => f.liftable && !this.excluded(f.path, stay))
      .map((f) => f.path);
    return { folder: this.#ruleFolder(path, folder), freed };
  }
  async setOptOut(path: string, set: boolean, folder: boolean): Promise<void> {
    this.log.push([set ? "optout" : "optin", path]);
    if (!set) {
      const stay = this.rules.filter((r) => !this.#covers(r, path, folder));
      this.rules.splice(0, this.rules.length, ...stay);
      return;
    }
    const at = this.rules.findIndex((r) => fold(r.path) === fold(path) && r.folder === folder);
    if (!folder && this.records.has(path)) throw new RefusedError("shared");
    if (at < 0) this.rules.push({ path, folder });
  }
  /** The files the listing shows: not hidden, in Go's natural order folders first. */
  async listFiles(): Promise<ProjectFile[]> {
    const sizes = new Map<string, number>([
      ...[...this.files].map(([p, t]) => [p, utf8.encode(t).length] as const),
      ...[...this.blobs].map(([p, b]) => [p, b.length] as const),
    ]);
    const visible = [...sizes].filter(([p]) => !p.split("/").some((c) => c.startsWith(".")));
    const parts = (p: string) => p.split("/");
    visible.sort(([a], [b]) => {
      const x = parts(a);
      const y = parts(b);
      for (let i = 0; i < Math.min(x.length, y.length); i++) {
        const fx = i < x.length - 1;
        const fy = i < y.length - 1;
        if (fx !== fy) return fx ? -1 : 1;
        if (x[i] !== y[i]) return (x[i] as string) < (y[i] as string) ? -1 : 1;
      }
      return x.length - y.length;
    });
    return visible.map(([path, size]) => {
      const owned = this.records.has(path);
      const optOut = !owned && this.excluded(path);
      const ruleFolder = this.#ruleFolder(path, false);
      return {
        path,
        size,
        main: path === "main.typ",
        owned,
        optOut,
        retired: !owned && this.#retiredUnchanged(path),
        ...(optOut && !this.excluded(path, []) && { liftable: true }),
        ...(ruleFolder && { ruleFolder }),
      };
    });
  }
  async read(path: string): Promise<ReadResult> {
    if (this.binary.has(path) || this.blobs.has(path)) return "binary";
    if (this.large.has(path)) return "large";
    const text = this.files.get(path);
    return text === undefined ? undefined : { text };
  }
  onListed(cb: () => void): () => void {
    this.#listed.add(cb);
    return () => this.#listed.delete(cb);
  }
  /** Go's `Listed` push: the listing changed, a pass is due (FD-12). */
  emitListed(): void {
    for (const cb of this.#listed) cb();
  }
  onStored(cb: () => void): () => void {
    this.#stored.add(cb);
    return () => this.#stored.delete(cb);
  }
  /** Go's `Stored` push: its store gained a blob (FM1b-6b). */
  pushStored(): void {
    for (const cb of this.#stored) cb();
  }
  onDisplaced(cb: (path: string, kept: string, seq: number) => void): () => void {
    this.#displaced.add(cb);
    return () => this.#displaced.delete(cb);
  }
  /**
   * Go's `Displaced` push (§14.8): her file at `path` was kept as `kept`. As Go, a notice not acknowledged yet is
   * sent again under its own number; a new one (another kept name, or one acknowledged) takes the next number.
   * Returns the number.
   */
  emitDisplaced(path: string, kept: string): number {
    let seq = [...this.notices].find(([, n]) => n.path === path && n.kept === kept)?.[0];
    if (seq === undefined) {
      seq = ++this.#seq;
      this.notices.set(seq, { path, kept });
    }
    for (const cb of this.#displaced) cb(path, kept, seq);
    return seq;
  }
  async ackDisplaced(path: string, seq: number): Promise<void> {
    this.log.push(["ackDisplaced", path]);
    this.ackedDisplaced.push(path);
    this.acks.push([path, seq]);
    if (this.notices.get(seq)?.path === path) this.notices.delete(seq);
  }
  async writeProjection(name: string, text: string, point?: string): Promise<void> {
    const own = this.records.get(name);
    if (!own) throw new Error(`not owned: ${name}`);
    const fail = this.writeFails.get(name);
    if (fail) {
      this.log.push(["writeFailed", name]);
      throw fail;
    }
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
    // FD-6: a path a rule covers that Go does not own is never materialized: the node takes another name.
    for (const e of entries)
      if (!this.records.has(e.path) && this.excluded(e.path)) {
        const i = checked.findLastIndex((x) => x.path === e.path);
        if (i >= 0) {
          checked.splice(i, 1);
          out.push({ path: e.path, reason: "excluded" });
        }
      }
    for (const path of bad) {
      const i = checked.findLastIndex((e) => e.path === path);
      if (i < 0) continue;
      checked.splice(i, 1);
      out.push({ path, reason: "name" });
    }
    // A blob entry names bytes Go fetches (arrival is FM1b-2): kept apart, it moves and claims no file here.
    this.blobTree = new Map(
      checked
        .filter((e) => e.type === NodeType.blob)
        .map((e) => [e.path, { hash: toHex(e.hash as Uint8Array), size: e.size }]),
    );
    // The arrival fetches what the store lacks; the same hash is the same bytes, whatever size an entry states.
    for (const { hash, size } of this.blobTree.values())
      if (this.#storedSize(hash) === undefined) this.#arrived.set(hash, size);
    this.blobAuthors = new Map(
      checked.flatMap((e) =>
        e.type === NodeType.blob && e.author !== undefined ? [[e.path, e.author] as const] : [],
      ),
    );
    const next = new Map(
      checked.filter((e) => e.type !== NodeType.blob).map((e) => [e.path, e.url ?? ""]),
    );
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
    const blob = this.blobs.get(path);
    if (blob !== undefined && this.blobTree.has(path)) {
      // G6, BN-5: her held file at a blob path moves aside without decoding, if its SHA-256 is still `sum`;
      // the path passes to the node (Go drops its record).
      const state = await this.blobState(path);
      if (state.state !== "held" && state.state !== "edited")
        return { outcome: "notHers", name: first };
      if (toHex(state.sum) !== hex(sum.slice().buffer)) return { outcome: "changed", name: first };
      for (let n = 1; n <= 99; n++) {
        const name = suffixedName(path, tag, n);
        if (this.blobs.has(name) || this.files.has(name)) continue;
        this.rules.push({ path: name, folder: false });
        this.blobs.set(name, blob);
        this.blobs.delete(path);
        this.records.delete(path);
        this.bases.delete(path);
        if (this.claims.get(path)?.replace) this.claims.delete(path); // « Garder le mien » retired with it
        return { outcome: "moved", name };
      }
      return { outcome: "taken", name: first };
    }
    const text = this.files.get(path);
    if (text === undefined) throw new Error("absent");
    if (this.records.has(path)) return { outcome: "notHers", name: first };
    const owned = new Set([...this.records.keys()].map(fold));
    const now = await sumOf(text);
    if (now !== hex(sum.slice().buffer)) return { outcome: "changed", name: first };
    for (let n = 1; n <= 99; n++) {
      const name = suffixedName(path, tag, n);
      if (this.files.has(name) || owned.has(fold(name))) continue;
      // FD-7: the aside name is opted out, and the rule on the original path goes with the file.
      this.rules.push({ path: name, folder: false });
      const rule = this.rules.findIndex((r) => !r.folder && fold(r.path) === fold(path));
      if (rule >= 0) this.rules.splice(rule, 1);
      this.files.set(name, text);
      this.files.delete(path);
      return { outcome: "moved", name };
    }
    return { outcome: "taken", name: first };
  }

  /**
   * UndoAside (BN-11, internal/project UndoAside): her file at a blob path, by now the node's own bytes, moves aside
   * only while it is the version this device published (the base) and still the bytes shown; anything else rejects.
   */
  async undoAside(
    path: string,
    tag: string,
    sum: Uint8Array,
  ): Promise<{ outcome: AsideOutcome; name: string }> {
    this.log.push(["undoAside", path]);
    const state = await this.blobState(path);
    const blob = this.blobs.get(path);
    if (
      blob === undefined ||
      state.state !== "visible" ||
      toHex(state.sum) !== hex(sum.slice().buffer) ||
      this.bases.get(path) !== this.blobTree.get(path)?.hash
    )
      throw new StoreError("refused");
    for (let n = 1; n <= 99; n++) {
      const name = suffixedName(path, tag, n);
      if (this.blobs.has(name) || this.files.has(name)) continue;
      this.rules.push({ path: name, folder: false });
      this.blobs.set(name, blob);
      this.blobs.delete(path);
      this.records.delete(path);
      this.bases.delete(path);
      return { outcome: "moved", name };
    }
    return { outcome: "taken", name: suffixedName(path, tag, 1) };
  }

  /** The person edits a file outside the app. */
  edit(path: string, text: string): void {
    this.files.set(path, text);
  }
}
