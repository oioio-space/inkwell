import { next as A } from "@automerge/automerge";
import { blobContentString, toHex } from "@inkwell/protocol";
import { expect, it } from "vitest";
import type { IndexDoc } from "../store/genesis";
import { UrlHistory } from "./urlHistory";

// FM1b-6b (plan docs/plans/2026-12-16-fm1b6b-versions-list-holds.md §2): UrlHistory reads G forward only, from
// ancestry (holdsHeads), and says what it did. A descendant reads what it gained; an older doc reads nothing and
// leaves what was read; a concurrent doc is read whole from cleared maps. A change is read once: no two records
// share an op.

const NODE = "0123456789abcdef0123456789abcdef";
const actor = (c: string) => c.repeat(32);

/** The `content` value numbered `n` (its hash from n, its size n + 1). */
const value = (n: number) =>
  blobContentString({
    hash: toHex(Uint8Array.from({ length: 32 }, (_, i) => (n * 13 + i) % 256)),
    size: n + 1,
  });

// Each state of the ancestry cases is a clone of its own. A doc changed in place, or through applyChanges as a
// DocHandle's doc is, shares its backend with the one it came from: the last case reads such snapshots.
const snap = (doc: A.Doc<Raw>): A.Doc<Raw> => A.clone(doc);

type Raw = { nodes: Record<string, { type: string; content: A.ImmutableString }> };

const made = (content: string): A.Doc<Raw> =>
  snap(
    A.change(A.init<Raw>({ actor: actor("1") }), { time: 1_000 }, (d) => {
      d.nodes = {};
      d.nodes[NODE] = { type: "blob", content: new A.ImmutableString(content) };
    }),
  );

const replaced = (doc: A.Doc<Raw>, content: string): A.Doc<Raw> =>
  snap(
    A.change(A.clone(doc), { time: 1_000 }, (d) => {
      (d.nodes[NODE] as { content: A.ImmutableString }).content = new A.ImmutableString(content);
    }),
  );

const fork = (doc: A.Doc<Raw>, who: string, content: string): A.Doc<Raw> =>
  replaced(A.clone(doc, { actor: who }), content);

const as = (doc: A.Doc<Raw>) => doc as unknown as A.Doc<IndexDoc>;
const ids = (h: UrlHistory) => h.versions(NODE).map((v) => `${v.counter}@${v.actor}`);

/** After a read: every id unique, and everything read equals a fresh whole read of `newest`. */
function expectWhole(h: UrlHistory, newest: A.Doc<Raw>) {
  expect(new Set(ids(h)).size).toBe(ids(h).length);
  const fresh = new UrlHistory();
  expect(fresh.update(as(newest))).toBe("whole");
  expect(ids(h)).toEqual(ids(fresh));
  expect(h.versions(NODE)).toEqual(fresh.versions(NODE));
  const none = new Set<string>();
  expect([...h.removed(none).keys()].sort()).toEqual([...fresh.removed(none).keys()].sort());
  expect([...h.removedBlobs(none).keys()].sort()).toEqual(
    [...fresh.removedBlobs(none).keys()].sort(),
  );
}

it("FM1b6b-1 a descendant is read as gained; an older doc after a newer one is unchanged and the records stay the newest doc's", () => {
  const base = made(value(1));
  const second = replaced(base, value(2));
  const third = replaced(second, value(3));
  const h = new UrlHistory();
  expect(h.update(as(base))).toBe("whole");
  expectWhole(h, base);
  expect(h.update(as(second))).toBe("gained");
  expectWhole(h, second);
  expect(h.update(as(third))).toBe("gained");
  expectWhole(h, third);
  // An older doc: nothing is read again, and what was read stays.
  expect(h.update(as(second))).toBe("unchanged");
  expectWhole(h, third);
  expect(h.update(as(base))).toBe("unchanged");
  expectWhole(h, third);
  // `#seen` stayed at the newest: the next descendant reads only its own change.
  const fourth = replaced(third, value(4));
  expect(h.update(as(fourth))).toBe("gained");
  expectWhole(h, fourth);
});

it("FM1b6b-1 two concurrent forks in turn are read whole, then the merge of one with the other is gained", () => {
  const base = made(value(1));
  const alice = fork(base, actor("a"), value(2));
  const bob = fork(base, actor("b"), value(3));
  const h = new UrlHistory();
  expect(h.update(as(alice))).toBe("whole");
  expectWhole(h, alice);
  // Bob's fork is concurrent with Alice's: read whole, not as Alice's changes plus the base again.
  expect(h.update(as(bob))).toBe("whole");
  expectWhole(h, bob);
  // Alice's fork again is concurrent with Bob's: whole again.
  expect(h.update(as(alice))).toBe("whole");
  expectWhole(h, alice);
  // The merge descends from Alice's fork: only Bob's change is read.
  const merged = snap(A.merge(A.clone(alice), bob));
  expect(h.update(as(merged))).toBe("gained");
  expectWhole(h, merged);
  expect(h.versions(NODE)).toHaveLength(3);
});

it("FM1b6b-1 a snapshot read after its document moved on (one shared backend, as a DocHandle's docs are): no change is read twice", () => {
  // The app's pass takes G's doc, awaits, then reads the history: changes received meanwhile live in the same
  // backend, and A.getChanges / A.getAllChanges read to the backend's end, past the snapshot's heads.
  let live = A.init<Raw>();
  [live] = A.applyChanges(live, A.getAllChanges(made(value(1))));
  const snapshot = live;
  const next = A.change(A.clone(made(value(1)), { actor: actor("2") }), { time: 1_000 }, (d) => {
    (d.nodes[NODE] as { content: A.ImmutableString }).content = new A.ImmutableString(value(2));
  });
  [live] = A.applyChanges(live, [A.getLastLocalChange(next) as Uint8Array]);
  const h = new UrlHistory();
  h.update(as(snapshot));
  h.update(as(live));
  expectWhole(h, snap(live));
  expect(ids(h)).toHaveLength(2);
});
