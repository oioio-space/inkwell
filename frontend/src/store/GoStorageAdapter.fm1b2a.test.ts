// @vitest-environment node
import { afterEach, expect, it, vi } from "vitest";
import { FakeGoStore } from "./fakeStore";
import { GoStorageAdapter } from "./GoStorageAdapter";
import { Op, Status } from "./protocol";

// FM1b-2a (docs/protocol/spec.md §14 point 8): Go pushes StatusDisplaced (id 0) when a projection write moved a
// file of hers to a kept name; the payload is the path, one NUL, the kept name. The webview acknowledges with
// OpAckDisplaced once the kept file is gone.

const adapters: GoStorageAdapter[] = [];
afterEach(() => {
  for (const a of adapters.splice(0)) a.close();
  vi.restoreAllMocks();
});

const until = async (cond: () => boolean) => {
  for (let i = 0; i < 500 && !cond(); i++) await new Promise((r) => setTimeout(r, 2));
  expect(cond()).toBe(true);
};

const connected = async () => {
  const go = new FakeGoStore();
  const a = new GoStorageAdapter(() => go.socket());
  adapters.push(a);
  const seen: [string, string][] = [];
  a.onDisplaced((path, kept) => seen.push([path, kept]));
  // A request opens the connection the push travels on.
  await a.load(["doc", "snapshot", "h"]);
  return { go, a, seen };
};

it("FM1b2a-T2 §14.8 the StatusDisplaced push decodes into (path, kept) for each subscriber, and ackDisplaced sends OpAckDisplaced on the path", async () => {
  const { go, a, seen } = await connected();
  go.pushDisplaced("img/a.png", "img/a (ma version).png");
  await until(() => seen.length === 1);
  expect(seen).toEqual([["img/a.png", "img/a (ma version).png"]]);
  await a.ackDisplaced("img/a.png", 1);
  expect(go.log.at(-1)).toEqual([Op.AckDisplaced, "img/a.png"]);
});

it.each([
  ["no separator", "img/a.png"],
  ["two separators", "img/a.png\0img/a (ma version).png\0x"],
  ["an empty path", "\0img/a (ma version).png"],
  ["an empty kept name", "img/a.png\0"],
])(
  "FM1b2a-T2 §14.8 a malformed Displaced payload (%s) is dropped and logged, never reported",
  async (_n, raw) => {
    const warn = vi.spyOn(console, "warn").mockImplementation(() => {});
    const { go, seen } = await connected();
    go.push(Status.Displaced, new TextEncoder().encode(raw));
    await until(() => warn.mock.calls.length === 1);
    // A good notice after it still arrives: the stream is not broken by the bad one.
    go.pushDisplaced("notes.md", "notes (ma version).md");
    await until(() => seen.length === 1);
    expect(seen).toEqual([["notes.md", "notes (ma version).md"]]);
    expect(String(warn.mock.calls[0]?.[0])).toContain("displaced");
  },
);
