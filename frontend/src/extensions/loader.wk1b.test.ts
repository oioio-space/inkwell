// Block WK1b, rule W-1 (docs/plans/2026-12-20-wk1b-one-import-at-a-time.md): at most one import() of the application
// graph evaluates at a time, because WebKitGTK 2.52 (WebKit bug 242740) runs a module before a dependency that is
// still evaluating when two import() graphs evaluate at once. Each test builds its own chain and settles every
// deferred it creates.
import { describe, expect, it } from "vitest";
import { globLoader, importChain, preloadStartup } from "./loader";
import type { ManifestSource } from "./manifest";

interface Deferred<T> {
  readonly promise: Promise<T>;
  resolve(value: T): void;
  reject(error: unknown): void;
}

function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (error: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/** Lets every pending promise job run. */
const settle = () => new Promise<void>((resolve) => setTimeout(resolve, 0));

/** An importer that records its call and returns its own deferred. */
function importer(calls: string[], name: string) {
  const d = deferred<unknown>();
  return {
    ...d,
    load: () => {
      calls.push(name);
      return d.promise;
    },
  };
}

/** A built-in activated at startup whose viewer entry is `entry`. */
function startupSource(folder: string, entry: string): ManifestSource {
  return {
    origin: "builtin",
    folder,
    text: JSON.stringify({
      id: folder,
      activation: ["startup"],
      contributes: { viewers: [{ entry }] },
    }),
    files: new Set([entry]),
  };
}

describe("WK1b one application import at a time", () => {
  it("WK1b-W1 oneAtATime calls each load only after the previous one settled", async () => {
    const chain = importChain();
    const calls: string[] = [];
    const a = importer(calls, "a");
    const b = importer(calls, "b");
    const c = importer(calls, "c");
    const got = [chain(a.load), chain(b.load), chain(c.load)];
    await settle();
    expect(calls).toEqual(["a"]);
    a.resolve("A");
    await settle();
    expect(calls).toEqual(["a", "b"]);
    b.resolve("B");
    await settle();
    expect(calls).toEqual(["a", "b", "c"]);
    c.resolve("C");
    expect(await Promise.all(got)).toEqual(["A", "B", "C"]);
  });

  it("WK1b-W2 a rejected load reaches its caller and does not stop the chain", async () => {
    const chain = importChain();
    const calls: string[] = [];
    const a = importer(calls, "a");
    const b = importer(calls, "b");
    const first = chain(a.load);
    const second = chain(b.load);
    const failure = new Error("chunk failed");
    a.reject(failure);
    await expect(first).rejects.toBe(failure);
    await settle();
    expect(calls).toEqual(["a", "b"]);
    b.resolve("B");
    expect(await second).toBe("B");
  });

  it("WK1b-W3 preloadStartup imports one startup entry at a time", async () => {
    const chain = importChain();
    const calls: string[] = [];
    const one = importer(calls, "one");
    const two = importer(calls, "two");
    preloadStartup(
      { "../ext/one/native/view.ts": one.load, "../ext/two/native/view.ts": two.load },
      [startupSource("one", "native/view.ts"), startupSource("two", "native/view.ts")],
      chain,
    );
    await settle();
    expect(calls).toEqual(["one"]);
    one.resolve({});
    await settle();
    expect(calls).toEqual(["one", "two"]);
    two.resolve({});
    await settle();
  });

  it("WK1b-W4 an on-demand entry load waits for the preload in flight", async () => {
    const chain = importChain();
    const calls: string[] = [];
    const preload = importer(calls, "preload");
    const asked = importer(calls, "asked");
    const entries = {
      "../ext/one/native/view.ts": preload.load,
      "../ext/two/native/grid.ts": asked.load,
    };
    preloadStartup(entries, [startupSource("one", "native/view.ts")], chain);
    const loaded = globLoader(entries, "../ext/", chain)("two", "native/grid.ts");
    await settle();
    expect(calls).toEqual(["preload"]);
    preload.resolve({});
    await settle();
    expect(calls).toEqual(["preload", "asked"]);
    asked.resolve({ grid: true });
    expect(await loaded).toEqual({ grid: true });
  });
});
