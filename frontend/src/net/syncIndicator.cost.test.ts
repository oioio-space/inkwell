import { next as A } from "@automerge/automerge";
import * as fc from "fast-check";
import { describe, expect, it } from "vitest";
import {
  type Observed,
  type ObservedDoc,
  type PeerSyncState,
  peerSyncState,
} from "./syncIndicator";

// SI2 (docs/plans/2026-12-13-si2-sync-indicator-cost.md): the indicator's verdict is the SI1 rule, at
// a cost that does not walk the history of documents whose heads already match the peer's.

type Doc = { text: string };
const FILES = 250;
const SIZE = 14_000;

/**
 * A document of `size` characters as the page holds it: loaded from its saved bytes (storage or
 * sync), where `hasHeads` costs most (about 4 ms at 14 KB, 285 ms at 1 MiB, on every call).
 */
function big(i: number, size = SIZE): A.Doc<Doc> {
  const built = A.change(A.from<Doc>({ text: "" }), (d) => {
    A.splice(d, ["text"], 0, 0, `${i}`.padEnd(size, "y"));
  });
  return A.load<Doc>(A.save(built));
}

const peer = (docs: Map<string, ObservedDoc>): Observed => ({
  announced: true,
  docs,
  pendingMsgs: 0,
  oldestPendingMs: 0,
});

const sameHeads = (a: readonly string[], b: readonly string[]) =>
  a.length === b.length && [...a].sort().join() === [...b].sort().join();

/** The SI1 rule, written plainly: the oracle the faster peerSyncState must agree with. */
function reference(o: Observed): PeerSyncState {
  if (!o.announced) return "offline";
  const docs = [...o.docs.values()];
  if (docs.length === 0 || docs.some((d) => d.mine === undefined || d.theirs === null))
    return "checking";
  const known = docs as { mine: A.Doc<unknown>; theirs: readonly string[] }[];
  if (known.some((d) => !A.hasHeads(d.mine, [...d.theirs]))) return "behind";
  if (known.some((d) => !sameHeads(A.getHeads(d.mine), d.theirs))) return "sending";
  return "synced";
}

const elapsed = (f: () => void) => {
  const t = performance.now();
  f();
  return performance.now() - t;
};

// Building the documents by load takes seconds (more under fe:check's parallel load); only the
// peerSyncState calls are measured, against their own ceilings.
describe("SI2 sync indicator cost", () => {
  it("SI2-1 one peerSyncState over 250 synced documents of 14 KB stays under 50 ms", () => {
    const docs = new Map<string, ObservedDoc>();
    for (let i = 0; i < FILES; i++) {
      const mine = big(i);
      docs.set(`d${i}`, { mine, theirs: A.getHeads(mine) });
    }
    const o = peer(docs);
    // The first call is the measured one: a warm cache must not hide a missing equality shortcut.
    let got: PeerSyncState | undefined;
    expect(elapsed(() => (got = peerSyncState(o)))).toBeLessThan(50);
    expect(got).toBe("synced");
  });

  it("SI2-4 one peerSyncState over 1000 synced documents of 14 KB stays under 100 ms (W108)", () => {
    const docs = new Map<string, ObservedDoc>();
    for (let i = 0; i < 1000; i++) {
      const mine = big(i);
      docs.set(`d${i}`, { mine, theirs: A.getHeads(mine) });
    }
    const o = peer(docs);
    let got: PeerSyncState | undefined;
    expect(elapsed(() => (got = peerSyncState(o)))).toBeLessThan(100);
    expect(got).toBe("synced");
  });

  it("SI2-5 one peerSyncState over three synced loaded documents of 1 MiB stays under 50 ms", () => {
    // The CI shard 4 starvation (run 49095150274): three 1 MiB files shared by FM1a's discovery.
    const docs = new Map<string, ObservedDoc>();
    for (let i = 0; i < 3; i++) {
      const mine = big(i, 1 << 20);
      docs.set(`d${i}`, { mine, theirs: A.getHeads(mine) });
    }
    const o = peer(docs);
    let got: PeerSyncState | undefined;
    expect(elapsed(() => (got = peerSyncState(o)))).toBeLessThan(50);
    expect(got).toBe("synced");
  });

  it("SI2-3 a second refresh over 250 unchanged documents ahead of the peer stays under 50 ms", () => {
    const docs = new Map<string, ObservedDoc>();
    for (let i = 0; i < FILES; i++) {
      const before = big(i);
      const mine = A.change(before, (d) => {
        A.splice(d, ["text"], 0, 0, "z");
      });
      docs.set(`d${i}`, { mine, theirs: A.getHeads(before) });
    }
    const o = peer(docs);
    expect(peerSyncState(o)).toBe("sending");
    expect(elapsed(() => peerSyncState(o))).toBeLessThan(50);
  });

  it("SI2-2 peerSyncState gives the verdict of the SI1 rule on random documents and heard heads", () => {
    // A small history per document: each version is a snapshot object that the peer may have heard.
    const histories = Array.from({ length: 3 }, (_, i) => {
      const versions = [A.from<Doc>({ text: `${i}` })];
      for (let k = 0; k < 3; k++)
        versions.push(
          A.change(versions[k] as A.Doc<Doc>, (d) => {
            A.splice(d, ["text"], 0, 0, `${k}`);
          }),
        );
      // A sibling the local copy never saw: its heads are unknown here (« behind »).
      const other = A.change(
        A.clone(versions[1] as A.Doc<Doc>, { actor: "ab".repeat(16) }),
        (d) => {
          A.splice(d, ["text"], 0, 0, "other");
        },
      );
      // A merge of both branches: two heads, so heard heads may come in either order.
      versions.push(A.merge(A.clone(versions[3] as A.Doc<Doc>), other));
      return { versions, other };
    });
    const heard = fc.oneof(
      fc.constant<"none">("none"),
      fc.constant<"empty">("empty"),
      fc.constant<"unknown">("unknown"),
      fc.constant<"reversed">("reversed"),
      fc.constant<"duplicated">("duplicated"),
      fc.integer({ min: 0, max: 4 }),
    );
    const docSpec = fc.record({
      mine: fc.option(fc.integer({ min: 0, max: 4 }), { nil: undefined }),
      theirs: heard,
    });
    fc.assert(
      fc.property(
        fc.array(fc.array(docSpec, { minLength: 3, maxLength: 3 }), { minLength: 1, maxLength: 4 }),
        (rounds) => {
          // Several rounds over the same snapshot objects: a verdict kept for one heard heads must not
          // answer for another.
          for (const specs of rounds) {
            const docs = new Map<string, ObservedDoc>();
            specs.forEach((s, i) => {
              const h = histories[i] as (typeof histories)[number];
              const theirs =
                s.theirs === "none"
                  ? null
                  : s.theirs === "empty"
                    ? []
                    : s.theirs === "unknown"
                      ? A.getHeads(h.other)
                      : s.theirs === "reversed"
                        ? [...A.getHeads(h.versions[4] as A.Doc<Doc>)].reverse()
                        : s.theirs === "duplicated"
                          ? [
                              ...A.getHeads(h.versions[3] as A.Doc<Doc>),
                              ...A.getHeads(h.versions[3] as A.Doc<Doc>),
                            ]
                          : A.getHeads(h.versions[s.theirs] as A.Doc<Doc>);
              docs.set(`d${i}`, {
                mine: s.mine === undefined ? undefined : h.versions[s.mine],
                theirs,
              });
            });
            const o = peer(docs);
            expect(peerSyncState(o)).toBe(reference(o));
          }
        },
      ),
      { numRuns: 300 },
    );
  });
}, 60_000);
