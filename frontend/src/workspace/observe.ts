import { next as A } from "@automerge/automerge";
import type {
  DocHandle,
  DocHandleChangePayload,
  DocumentId,
  Repo,
} from "@automerge/automerge-repo";
import { type HDoc, parseAction } from "../history/types";
import type { LinkView } from "../net/links.svelte";
import { documentIdOf } from "../net/scope";
import { type Mine, mineOf } from "../store/visit";

/** Whether this is a development or an explicitly instrumented e2e build. */
const observing = () =>
  import.meta.env.MODE === "development" || import.meta.env.VITE_E2E_OBSERVE === "1";

/** Read-only diagnostics for development and explicitly instrumented e2e builds. */
export function observeVariantHeads(
  root: () =>
    | DocHandle<{ meta?: { variants?: readonly { name: string; url: string }[] } }>
    | undefined,
  repo: () => Repo | undefined,
): void {
  if (!observing()) return;
  (
    globalThis as typeof globalThis & { __inkwellVariantHeads?: (name: string) => string[] }
  ).__inkwellVariantHeads = (name) => {
    const url = root()
      ?.doc()
      .meta?.variants?.find((v) => v.name === name)?.url;
    const id = documentIdOf(url) as DocumentId | undefined; // DU-2 (spec §9.2.4): a peer-written variant url
    if (!id) return [];
    const handles = repo()?.handles ?? {};
    const handle = Object.hasOwn(handles, id) ? handles[id] : undefined;
    return handle?.isReady() ? [...handle.heads()].sort() : [];
  };
}

/**
 * The document as typed, from the editor state (the e2e specs read it: the DOM holds only part of
 * a long line).
 */
export function observeDocText(text: () => string | undefined): void {
  if (!observing()) return;
  (
    globalThis as typeof globalThis & { __inkwellDocText?: () => string | undefined }
  ).__inkwellDocText = text;
}

/**
 * How many writes of typed keys the paint made, and how many the deadline (TY1-6): the e2e of TY1
 * tells which one wrote.
 */
export function observeTypedWrites(writes: () => { paint: number; deadline: number }): void {
  if (!observing()) return;
  (
    globalThis as typeof globalThis & { __inkwellTypedWrites?: typeof writes }
  ).__inkwellTypedWrites = writes;
}

/**
 * The heads of the document shown, sorted: an e2e spec compares two replicas before asserting on what
 * the same heads promise (PRV-108: the same date in both exports).
 */
export function observeHeads(heads: () => readonly string[] | undefined): void {
  if (!observing()) return;
  (globalThis as typeof globalThis & { __inkwellHeads?: () => string[] }).__inkwellHeads = () =>
    [...(heads() ?? [])].sort();
}

/**
 * The save a closing window runs (workspace.saveNow): an e2e spec runs it before the page goes, to
 * check what a close keeps (SAV-03) apart from the race of a page that goes mid-save (SAV-03b).
 */
export function observeSaveNow(save: () => Promise<void>): void {
  if (!observing()) return;
  (globalThis as typeof globalThis & { __inkwellSaveNow?: () => Promise<void> }).__inkwellSaveNow =
    save;
}

/**
 * The state of the links to the peers (link metrics contract, plan section 7). `shown` is what the
 * header says right now ("synced", "sending", ...): the e2e clause SI1 samples it beside the links.
 */
export function observeLinks(view: () => LinkView[], shown: () => string = () => ""): void {
  if (!observing()) return;
  (
    globalThis as typeof globalThis & {
      __inkwellLinks?: (() => LinkView[]) & { shown?: () => string };
    }
  ).__inkwellLinks = Object.assign(() => view(), { shown });
}

/** What this page holds of its session, as the e2e of a project change reads it (PC1, rule N-11). */
export interface SessionView {
  /** The signers whose attestations the page holds. */
  signers: string[];
  /** The peers the page talks to. */
  peers: string[];
}

/**
 * The startup id of the process image that answers (the only proof of a restart, rule N-12) and
 * what the page holds of its session: the e2e of a project change asserts on them, never on timing.
 */
export function observeSession(startupId: () => Promise<string>, view: () => SessionView): void {
  if (!observing()) return;
  const g = globalThis as typeof globalThis & {
    __inkwellStartupId?: () => Promise<string>;
    __inkwellSession?: () => SessionView;
  };
  g.__inkwellStartupId = startupId;
  g.__inkwellSession = view;
}

/** A claim change this page has seen (CL1): who wrote it, whether this device did, and when it was seen. */
export interface ClaimSeen {
  actor: string;
  mine: boolean;
  /**
   * `Date.now()` when this page saw it: when the change reached its document or, `atAttach`, when the page began
   * following a document that held it already.
   */
  at: number;
  /** The change's hash: each claim change is recorded once, however often the page follows the document. */
  hash: string;
  /** Held by the document when the page began following it: written earlier, at a time this page does not know. */
  atAttach: boolean;
}

/** The claims seen so far, by document: a page follows several in its life (its own untitled one, then a shared one). */
const claimsSeen = new Map<string, ClaimSeen[]>();
/** The document the history follows now. */
let followed = "";

/**
 * The claim changes of `handle`'s document, each with the time this page saw it: other people's claims the document
 * holds when the watch starts (an earlier session's own claim is not this page's), then those its changes bring, each
 * change once (E2E4e). `window.__inkwellClaims()` gives those of the document followed now; netsim scenario 8 reports
 * them against its quiescence baseline (CL1, rule C-4). Returns what stops the watch.
 */
export function observeClaims(handle: DocHandle<HDoc>): () => void {
  if (!observing()) return () => {};
  followed = handle.url;
  const seen = claimsSeen.get(followed) ?? [];
  claimsSeen.set(followed, seen);
  (globalThis as typeof globalThis & { __inkwellClaims?: () => ClaimSeen[] }).__inkwellClaims =
    () => [...(claimsSeen.get(followed) ?? [])];
  const known = new Set(seen.map((c) => c.hash));
  const record = (doc: A.Doc<HDoc>, since: A.Heads, atAttach: boolean) => {
    // Mine as the owner judges it (a claim under an actor derived from one of mine is mine), read once a claim comes.
    let mine: Mine | undefined;
    for (const m of A.getChangesMetaSince(doc, since)) {
      if (known.has(m.hash) || parseAction(m.message)?.kind !== "claim") continue;
      mine ??= mineOf(handle.url);
      const own = mine.has(m.actor);
      if (atAttach && own) continue;
      known.add(m.hash);
      seen.push({ actor: m.actor, mine: own, at: Date.now(), hash: m.hash, atAttach });
    }
  };
  // What the document holds already, then what its changes bring; the history may attach before the load ends.
  let stopped = false;
  const seed = () => {
    if (!stopped) record(handle.doc(), [], true);
  };
  if (handle.isReady()) seed();
  else void handle.whenReady().then(seed, () => {});
  const onChange = ({ patchInfo: { before, after } }: DocHandleChangePayload<HDoc>) =>
    record(after, A.getHeads(before), false);
  handle.on("change", onChange);
  return () => {
    stopped = true;
    handle.off("change", onChange);
  };
}

/**
 * What write enforcement did on this page (`Coverage.stats`): changes removed as uncovered, messages dropped. Block NI2a:
 * the netsim clause C5 counts the silent strips, which no console warning reports.
 */
export function observeCoverageStats(
  stats: () => { removed: number; dropped: number; fragments: number; repeated: number },
): void {
  if (!observing()) return;
  (
    globalThis as typeof globalThis & {
      __inkwellCoverageStats?: () => { removed: number; dropped: number };
    }
  ).__inkwellCoverageStats = () => ({ ...stats() });
}

/**
 * FM1b-3: whether a discovery leaves `path` to a first edit: an e2e spec lists it in
 * `globalThis.__inkwellHoldDiscovery` (before the page loads) to take OP1-E3's first-edit path. Always false
 * in a build that is not instrumented.
 */
export function heldForTest(path: string): boolean {
  if (!observing()) return false;
  const held = (globalThis as typeof globalThis & { __inkwellHoldDiscovery?: unknown })
    .__inkwellHoldDiscovery;
  return Array.isArray(held) && held.includes(path);
}

/** The publications this page made, whatever workspace made them (one entry per published file: G bounds it). */
const published: [string, boolean][] = [];

/**
 * FM1b-3: records each publication as `[path, firstEdit]` behind `window.__inkwellPublished()`, so an e2e spec
 * proves which path published a file. A no-op in a build that is not instrumented.
 */
export function observePublished(): (path: string, firstEdit: boolean) => void {
  if (!observing()) return () => {};
  (
    globalThis as typeof globalThis & { __inkwellPublished?: () => [string, boolean][] }
  ).__inkwellPublished = () => [...published];
  return (path, firstEdit) => void published.push([path, firstEdit]);
}
