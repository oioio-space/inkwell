// @vitest-environment node
import {
  type AutomergeUrl,
  generateAutomergeUrl,
  parseAutomergeUrl,
} from "@automerge/automerge-repo";
import { expect, it } from "vitest";
import { AdmittedSet, openScope, type ScopeDoc } from "./scope";
import { rootRef } from "./testkit";

const idOf = (url: AutomergeUrl) => parseAutomergeUrl(url).documentId;
const listing = (...variants: AutomergeUrl[]): ScopeDoc => ({
  meta: { variants: variants.map((url) => ({ url })) },
});
const handle = (doc: ScopeDoc | undefined) => ({ doc: () => doc });

it("E2E3b-T5 AH-5 the set becomes known after the root's first reading or when the root cannot be read", async () => {
  const [root, variant, other] = [
    generateAutomergeUrl(),
    generateAutomergeUrl(),
    generateAutomergeUrl(),
  ];

  // A new set is not known; a root makes it loading again; its first reading makes it known.
  const set = new AdmittedSet();
  let told = 0;
  set.onChange(() => told++);
  expect(set.known).toBe(false);
  set.setRoot(rootRef(root));
  expect(set.known).toBe(false);
  set.refresh(listing(variant));
  expect(set.known).toBe(true);
  expect(set.has(idOf(variant))).toBe(true);
  // Becoming known is a change the listeners hear, even with no new document.
  const before = told;
  const empty = new AdmittedSet();
  let emptyTold = 0;
  empty.onChange(() => emptyTold++);
  empty.setRoot(rootRef(root));
  empty.refresh(listing());
  expect(empty.known).toBe(true);
  expect(emptyTold).toBe(2); // the root, then known
  set.setRoot(rootRef(other));
  expect(set.known).toBe(false);
  expect(told).toBe(before + 1);

  // A missing document (a root that holds nothing yet) reads as an empty listing.
  set.refresh(undefined);
  expect(set.known).toBe(true);
  expect([...set.ids]).toEqual([idOf(other)]);

  // settle(epoch) settles the current epoch only, and only once.
  const settling = new AdmittedSet();
  settling.settle(settling.epoch); // no root at all: known and empty (a start that opens none)
  expect(settling.known).toBe(true);
  expect(settling.ids.size).toBe(0);
  settling.setRoot(rootRef(root));
  settling.settle(settling.epoch - 1); // an older epoch: nothing
  expect(settling.known).toBe(false);

  // openScope: the root's first reading makes the set known with its variants.
  const opened = new AdmittedSet();
  const h = await openScope(opened, rootRef(root), async () => handle(listing(variant)));
  expect(h?.doc()).toEqual(listing(variant));
  expect(opened.known).toBe(true);
  expect([...opened.ids].sort()).toEqual([idOf(root), idOf(variant)].sort());

  // openScope: a root that cannot be read settles the set with the root only.
  const failing = new AdmittedSet();
  await expect(
    openScope(failing, rootRef(root), async () => {
      throw new Error("unreadable");
    }),
  ).rejects.toThrow("unreadable");
  expect(failing.known).toBe(true);
  expect([...failing.ids]).toEqual([idOf(root)]);

  // openScope: an older open that fails late never settles the newer root's epoch.
  const racing = new AdmittedSet();
  let failOld: (e: Error) => void = () => {};
  const old = openScope(
    racing,
    rootRef(root),
    () =>
      new Promise<ReturnType<typeof handle>>((_, reject) => {
        failOld = reject;
      }),
  );
  let resolveNew: (h: ReturnType<typeof handle>) => void = () => {};
  const newer = openScope(
    racing,
    rootRef(other),
    () =>
      new Promise<ReturnType<typeof handle>>((resolve) => {
        resolveNew = resolve;
      }),
  );
  failOld(new Error("late"));
  await expect(old).rejects.toThrow("late");
  expect(racing.known).toBe(false);
  resolveNew(handle(listing(variant)));
  expect(await newer).toBeDefined();
  expect(racing.known).toBe(true);
  expect(racing.has(idOf(variant))).toBe(true);

  // openScope: an older open that succeeds late does not read its root into the newer epoch.
  const stale = new AdmittedSet();
  let resolveOld: (h: ReturnType<typeof handle>) => void = () => {};
  const slow = openScope(
    stale,
    rootRef(root),
    () =>
      new Promise<ReturnType<typeof handle>>((resolve) => {
        resolveOld = resolve;
      }),
  );
  stale.setRoot(rootRef(other));
  resolveOld(handle(listing(variant)));
  expect(await slow).toBeUndefined();
  expect(stale.known).toBe(false);
  expect(stale.has(idOf(variant))).toBe(false);
});
