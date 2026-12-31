// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { Status } from "./protocol";

// FM1c-1 (AR-1): Go's `Progress` push (id 0, no payload) reaches the adapter's onProgress callbacks, and a stream
// that opens again calls them once, since a push may have been lost: the page never polls.

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

it("FM1c1-V1 a Progress frame calls onProgress, not onStored; a reconnection calls it once", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  let progress = 0;
  let stored = 0;
  let told = () => {};
  /** The next call of onProgress: a signal, never a poll. */
  const next = () => new Promise<void>((resolve) => (told = resolve));
  a.onProgress(() => {
    progress++;
    told();
  });
  a.onStored(() => stored++);
  await a.load(["doc", "snapshot", "h"]);
  let pushed = next();
  go.push(Status.Progress, new Uint8Array());
  await pushed;
  expect([progress, stored]).toEqual([1, 0]);
  go.dropConnections();
  await new Promise((r) => setTimeout(r, 0)); // the fake socket reports its close in a later task
  pushed = next();
  await a.load(["doc", "snapshot", "h"]);
  await pushed;
  expect(progress).toBe(2);
});
