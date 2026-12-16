// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { Status } from "./protocol";

// FM1b-6b: Go's `Stored` push (id 0, no payload: the store gained a blob) reaches the adapter's onStored callbacks, as
// `Listed` reaches onListed; and a stream that opens again after a close calls them once, since a push may have been
// lost in between.

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

const until = async (cond: () => boolean) => {
  for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setTimeout(r, 2));
  expect(cond()).toBe(true);
};

const tick = () => new Promise((r) => setTimeout(r, 10));

it("FM1b6b-2 a raw Stored frame (id 0, no payload) calls each onStored callback once, and no onExternal or onListed one; an unsubscribed one is not called", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  let first = 0;
  let second = 0;
  let other = 0;
  const off = a.onStored(() => first++);
  a.onStored(() => second++);
  a.onExternal(() => other++);
  a.onListed(() => other++);
  await a.load(["doc", "snapshot", "h"]);
  go.push(Status.Stored, new Uint8Array());
  await until(() => first === 1 && second === 1);
  await tick();
  expect([first, second, other]).toEqual([1, 1, 0]);
  off();
  go.pushStored();
  await until(() => second === 2);
  expect([first, other]).toEqual([1, 0]);
});

it("FM1b6b-2 after the stream closes, the reconnection made by the next request calls the callbacks once", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  let told = 0;
  a.onStored(() => told++);
  await a.load(["doc", "snapshot", "h"]);
  await tick();
  expect(told).toBe(0); // the first connection is no reconnection
  go.dropConnections();
  await tick();
  expect(told).toBe(0); // nothing until a stream opens again
  await a.load(["doc", "snapshot", "h"]);
  await until(() => told >= 1);
  await tick();
  expect(told).toBe(1);
  await a.load(["doc", "snapshot", "h"]);
  await tick();
  expect(told).toBe(1);
});
