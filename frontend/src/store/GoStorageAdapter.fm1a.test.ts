// @vitest-environment node
import { afterEach, expect, it } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
});

const until = async (cond: () => boolean) => {
  for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setTimeout(r, 2));
  expect(cond()).toBe(true);
};

it("FM1a-T12 FD-12 Go's Listed push (no name, no content) reaches every subscriber, once per push, and stops after the unsubscribe", async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  let first = 0;
  let second = 0;
  const off = a.onListed(() => first++);
  a.onListed(() => second++);
  // A request opens the connection the push travels on.
  await a.load(["doc", "snapshot", "h"]);
  go.pushListed();
  await until(() => first === 1 && second === 1);
  go.pushListed();
  await until(() => first === 2 && second === 2);
  off();
  go.pushListed();
  await until(() => second === 3);
  expect(first).toBe(2);
});
