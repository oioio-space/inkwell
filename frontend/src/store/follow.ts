import type { DocHandle } from "@automerge/automerge-repo";
import { SvelteMap, SvelteSet } from "svelte/reactivity";
import { ExternalSync, type Notice, type SyncStorage } from "./externalSync";
import { ExternalEditError, isUnsafeFolder, NotTextError } from "./GoStorageAdapter";
import { type Projection, type ProjectionSink, startProjection } from "./projection";
import type { ExternalPolicy } from "./settings.svelte";

/**
 * One way any project file's document is kept on disk (main.typ and every ED1 file alike): its
 * projection (saving, by the person's save mode), its outside-edit merge (B1), and what goes wrong
 * (a write refused, a file too big to take in), each reported to the caller.
 */
export interface FollowOptions {
  handle: DocHandle<{ text: string }>;
  /** The project file, relative to the project folder. */
  name: string;
  storage: SyncStorage & ProjectionSink;
  policy: () => ExternalPolicy;
  /** Saving waits for Ctrl+S. */
  manual: () => boolean;
  /** The pause after typing before an automatic write, in ms. */
  saveDelayMs: () => number;
  /** What the file holds at start, when it is not written then (Ctrl+S mode). */
  known?: string | undefined;
  /** The file has no copy on disk: it is written once at start, in every save mode. */
  absent?: boolean;
  /** Where an older version kept the sync point (main.typ only). */
  legacyKey?: string;
  onNotice: (notice: Notice | null) => void;
  onDirty: (dirty: boolean) => void;
  /** A write failed (not for a file edited outside: its notice asks the person), or, with undefined, succeeded. */
  onFailed: (err: unknown | undefined) => void;
  /** The file is too big to take in (ADR 0028), or with undefined is small again. */
  onBig?: (text: string | undefined) => void;
  /** What an outside edit of this file does; default: the merge. ED1 routes a reader's elsewhere. */
  external?: (sync: ExternalSync) => void;
}

/** A followed file: its projection and its merge. */
export interface Follower {
  readonly name: string;
  readonly projection: Projection;
  readonly sync: ExternalSync;
  /** Go reported an outside edit of the file. */
  external(): void;
  stop(): void;
}

function start(o: FollowOptions): Follower {
  let projection: Projection | undefined;
  const sync = new ExternalSync({
    handle: o.handle,
    name: o.name,
    storage: o.storage,
    projection: () => projection,
    policy: o.policy,
    manual: o.manual,
    onNotice: o.onNotice,
    ...(o.onBig ? { onBig: o.onBig } : {}),
    notText: (err) => (err instanceof NotTextError ? err : undefined),
    ...(o.legacyKey ? { legacyKey: o.legacyKey } : {}),
  });
  projection = startProjection(o.handle, o.storage, {
    name: o.name,
    schedule: () => (o.manual() ? undefined : o.saveDelayMs()),
    known: o.known,
    ...(o.absent ? { absent: true } : {}),
    onDirty: o.onDirty,
    onError: (err) => {
      // A refused write means the file was edited outside: the notice already asks the person.
      if (!(err instanceof ExternalEditError)) o.onFailed(err);
    },
    onWritten: () => o.onFailed(undefined),
    // Neither an outside edit nor a folder that cannot take the write safely (§14.8) is tried again by
    // itself: the next change of the document writes again.
    retryable: (err) => !(err instanceof ExternalEditError) && !isUnsafeFolder(err),
  });
  const p = projection;
  return {
    name: o.name,
    projection: p,
    sync,
    external: () => (o.external ? o.external(sync) : sync.notify(o.name)),
    stop() {
      p.stop();
      sync.stop();
    },
  };
}

/**
 * The files followed in one page, by path, and the outside-edit reports Go sent for a file not
 * followed yet: one place for every file, so a report never waits in a buffer of its own nor gets
 * lost. Go reports a content once (internal/project/watch.go); a report that arrives before its
 * file is followed (the page still starting, a document still loading) is kept here and acted on
 * when the file is followed.
 *
 * It is the one owner of each path's follower state (K2, K3a): its dirtiness and its failed write,
 * reactive, and whether its notice is still the path's. Only the follower now at a path speaks for
 * it, and a follower that leaves its path (unfollowed, moved, replaced) takes its state with it: a
 * question it raised is withdrawn (its `onNotice(null)`), never left on the path for the next
 * follower's sync to answer (ED1 K review 3).
 */
export class Followers {
  #by = new Map<string, { f: Follower; o: FollowOptions }>();
  #pending = new Set<string>();
  #dirty = new SvelteSet<string>();
  #failed = new SvelteMap<string, unknown>();

  /** Go says `name` was edited (or removed) outside. */
  notify(name: string): void {
    const f = this.#by.get(name)?.f;
    if (f) f.external();
    else this.#pending.add(name);
  }

  /**
   * Takes back the report kept for `name`, which no follower took: whether there was one. A blob path's report is
   * not a follower's: FileDocs takes it once the tree places the path (BN-8, §14.8).
   */
  takePending(name: string): boolean {
    return this.#pending.delete(name);
  }

  /** Follows a file (replacing who followed that path); a report already received is acted on. */
  follow(o: FollowOptions): Follower {
    const before = this.#by.get(o.name);
    if (before) this.#leave(before);
    let f: Follower | undefined;
    // Only the follower now at that path speaks for it (during `start`, the one starting).
    const speaks = () => f === undefined || this.#by.get(o.name)?.f === f;
    f = start({
      ...o,
      onDirty: (dirty) => {
        if (!speaks()) return;
        if (dirty) this.#dirty.add(o.name);
        else this.#dirty.delete(o.name);
        o.onDirty(dirty);
      },
      onFailed: (err) => {
        if (!speaks()) return;
        if (err === undefined) this.#failed.delete(o.name);
        else this.#failed.set(o.name, err);
        o.onFailed(err);
      },
      onNotice: (notice) => {
        if (speaks()) o.onNotice(notice);
      },
    });
    this.#by.set(o.name, { f, o });
    if (this.#pending.delete(o.name)) f.external();
    return f;
  }

  /** Stops following `f`. */
  unfollow(f: Follower): void {
    const at = this.#by.get(f.name);
    if (at?.f === f) this.#leave(at);
    else f.stop();
  }

  /** `at` leaves its path: stopped, and its dirtiness, failure and notice go with it. */
  #leave(at: { f: Follower; o: FollowOptions }): void {
    this.#by.delete(at.f.name);
    at.f.stop();
    this.#dirty.delete(at.f.name);
    if (this.#failed.delete(at.f.name)) at.o.onFailed(undefined);
    at.o.onNotice(null);
  }

  /** Whether the file at `name` differs from its disk copy (its follower's last `onDirty`). */
  dirty(name: string): boolean {
    return this.#dirty.has(name);
  }

  /** Why the last write of the file at `name` failed; undefined if it did not (K2: unsavedOf). */
  failed(name: string): unknown {
    return this.#failed.get(name);
  }

  /** The follower of the file at `name`, if one follows it. */
  at(name: string): Follower | undefined {
    return this.#by.get(name)?.f;
  }

  /**
   * K2, the one « write all files »: flushes every followed file's projection, the root's among
   * them. Export, Ctrl+S and an automatic close all write through it.
   */
  async writeAll(): Promise<void> {
    await Promise.all([...this.#by.values()].map(({ f }) => f.projection.flush()));
  }

  /**
   * Stops every follower and forgets the reports not acted on: they were about this page's project,
   * and the next project's file at the same path is another file.
   */
  stop(): void {
    for (const { f } of this.#by.values()) f.stop();
    this.#by.clear();
    this.#pending.clear();
    this.#dirty.clear();
    this.#failed.clear();
  }
}
