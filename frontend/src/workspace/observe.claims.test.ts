// The e2e claims observer (window.__inkwellClaims, block E2E4e, plan
// docs/plans/2026-12-16-e2e4e-claims-seen-at-attach.md): what the document holds when the page starts following it,
// then what its changes bring, each change once; an earlier session's own claim is not this page's.
import { next as A } from "@automerge/automerge";
import type { DocHandle, Repo } from "@automerge/automerge-repo";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { memoryRepo } from "../history/testkit";
import { actionMessage, type HDoc } from "../history/types";
import { rememberActor } from "../store/visit";
import { observeClaims } from "./observe";

type Seen = { actor: string; mine: boolean; at: number; hash: string; atAttach: boolean };
const claims = () => (globalThis as { __inkwellClaims?: () => Seen[] }).__inkwellClaims?.() ?? [];
const BOB = A.getActorId(A.init());
const CAROL = A.getActorId(A.init());
const ME = A.getActorId(A.init());

/** An empty document of the history's shape. */
const blank = (): HDoc => ({ text: "" });
let claimed = 0;
/** `doc` with a claim change written by `actor` on top of it, and that change's hash. */
function claimBy(doc: A.Doc<HDoc>, actor: string): { doc: A.Doc<HDoc>; hash: string } {
  const message = actionMessage("claim", JSON.stringify({ name: actor, peer: `peer-${actor}` }));
  const next = A.change(A.clone(doc, { actor }), { message }, (d) => {
    // A distinct value each time: writing the same one again makes no change.
    d.meta ??= {};
    d.meta.claimedAt = ++claimed;
  });
  return { doc: next, hash: A.getHeads(next)[0] as string };
}
/** Brings `other`'s changes into the handle, as a peer's sync does. */
const receive = (h: DocHandle<HDoc>, other: A.Doc<HDoc>) => h.update((d) => A.merge(d, other));

let repo: Repo;
beforeEach(() => {
  vi.stubEnv("MODE", "production");
  vi.stubEnv("VITE_E2E_OBSERVE", "1");
  repo = memoryRepo();
});
afterEach(async () => {
  vi.unstubAllEnvs();
  localStorage.clear();
  await repo.shutdown();
});

it("E2E4e-1 another person's claim the document holds when the watch starts is reported, seen at attach", () => {
  const h = repo.create<HDoc>(blank());
  const bob = claimBy(h.doc(), BOB);
  receive(h, bob.doc);
  const stop = observeClaims(h);
  expect(claims()).toEqual([
    { actor: BOB, mine: false, at: expect.any(Number), hash: bob.hash, atAttach: true },
  ]);
  stop();
});

it("E2E4e-2 following the same document again reports each claim once, by its hash", () => {
  const h = repo.create<HDoc>(blank());
  const bob = claimBy(h.doc(), BOB);
  receive(h, bob.doc);
  observeClaims(h)();
  const stop = observeClaims(h);
  const carol = claimBy(h.doc(), CAROL);
  receive(h, carol.doc);
  stop();
  observeClaims(h)();
  const hashes = claims().map((c) => c.hash);
  expect(hashes).toEqual([bob.hash, carol.hash]);
  expect(new Set(hashes).size).toBe(hashes.length);
});

it("E2E4e-3 a claim written after the watch starts is reported, not seen at attach", () => {
  const h = repo.create<HDoc>(blank());
  const stop = observeClaims(h);
  const bob = claimBy(h.doc(), BOB);
  receive(h, bob.doc);
  expect(claims()).toEqual([
    { actor: BOB, mine: false, at: expect.any(Number), hash: bob.hash, atAttach: false },
  ]);
  stop();
});

it("E2E4e-4 an earlier session's own claim held at attach is not reported: mine stays this session's", () => {
  const h = repo.create<HDoc>(blank());
  rememberActor(h.url, ME);
  receive(h, claimBy(h.doc(), ME).doc);
  receive(h, claimBy(h.doc(), BOB).doc);
  const stop = observeClaims(h);
  expect(claims().map((c) => c.actor)).toEqual([BOB]);
  stop();
});

/** A handle holding `doc` that becomes ready when `open` is called (the history may attach before the load ends). */
function lateHandle(doc: A.Doc<HDoc>, url: string) {
  let ready = false;
  let resolve = () => {};
  const loaded = new Promise<void>((r) => {
    resolve = r;
  });
  const handle = {
    url,
    isReady: () => ready,
    whenReady: () => loaded,
    doc: () => {
      if (!ready) throw new Error("not ready");
      return doc;
    },
    on: () => {},
    off: () => {},
  } as unknown as DocHandle<HDoc>;
  /** Makes it ready, then lets the watch's `whenReady` continuation run. */
  const open = async () => {
    ready = true;
    resolve();
    await loaded;
    await Promise.resolve();
  };
  return { handle, open };
}

it("E2E4e-5 a handle not ready at attach is read once it is, and not after the watch stopped", async () => {
  const late = lateHandle(claimBy(A.init<HDoc>(), BOB).doc, "automerge:e2e4e-late");
  const stop = observeClaims(late.handle);
  expect(claims()).toEqual([]);
  await late.open();
  expect(claims().map((c) => [c.actor, c.atAttach])).toEqual([[BOB, true]]);
  stop();

  const gone = lateHandle(claimBy(A.init<HDoc>(), CAROL).doc, "automerge:e2e4e-gone");
  observeClaims(gone.handle)();
  await gone.open();
  expect(claims()).toEqual([]);
});
