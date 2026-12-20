// @vitest-environment happy-dom
// FM1b-4j2b (gates/FM1b-4j2b.toml): one automerge-repo Presence per (this peer, document handle). Two real Repos over
// SimNet and the real WailsNetworkAdapter, a fake clock; Alice's side is driven by the real rootPresence, presenceSync
// and sheetPresence, Bob is a second Repo that holds a lease of his own and looks at what he is told about Alice.
import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { EditorView } from "@codemirror/view";
import { decodeCBOR } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { SimNet } from "../net/simnet";
import { advance, Kit } from "../net/testkit";
import { sheetPresence } from "../ui/sheet/presence";
import type { SheetController } from "../ui/sheet/sheet.svelte";
import { pauseClosePresence, resumeClosePresence } from "../workspace/closePage";
import { presenceSync } from "./presence";
import { leasePresence, type Person, peerRemovals, rootPresence } from "./sharedPresence";

type Doc = { text: string };
const CSV = "0123456789abcdef0123456789abcdef";
const MAIN = "fedcba9876543210fedcba9876543210";
const TEXT = "hello world";
const kit = new Kit();

afterEach(async () => {
  resumeClosePresence();
  vi.useRealTimers();
  await kit.shutdown();
  document.body.replaceChildren();
});

/** Alice's and Bob's repos linked over SimNet, one document, and what Bob is told about Alice. */
async function pair() {
  vi.useFakeTimers();
  const net = new SimNet(1);
  const a = kit.peer(net, "alice");
  const b = kit.peer(net, "bob");
  net.link("alice", "bob");
  await advance(500);
  const ha = a.repo.create<Doc>({ text: TEXT });
  const found = b.repo.find<Doc>(ha.url);
  await advance(500);
  const hb = (await found) as DocHandle<Doc>;
  await advance(1000);
  const bob = leasePresence(hb, { name: "Bob", node: MAIN });
  // What Alice's presence puts on the wire, by type (a goodbye is the one that erases a peer).
  const wire: string[] = [];
  ha.on("ephemeral-message-outbound", ({ data }) => {
    const inner = (decodeCBOR(data) as { __presence?: { type: string } }).__presence;
    if (inner) wire.push(inner.type);
  });
  const alice = () => bob.peers().find((p) => p.peerId === "alice")?.value;
  return { ha, hb, bob, wire, alice };
}

/** Samples `alice()` every 100 ms for `ms`; returns the times (ms from the start) at which `bad` holds. */
async function watch(alice: () => unknown, ms: number, bad: (state: never, at: number) => boolean) {
  const at: number[] = [];
  for (let t = 0; t < ms; t += 100) {
    await advance(100);
    if (bad(alice() as never, t)) at.push(t);
  }
  return at;
}

/** A text editor on `handle` for `me`, with its selection broadcast like the real one. */
function mount(handle: DocHandle<Doc>, me: { name: string; node?: string }) {
  let view: EditorView | undefined;
  const ed = presenceSync(handle, { id: "alice", ...me }, () => view);
  view = new EditorView({ doc: TEXT, extensions: [ed.extension], parent: document.body });
  const v = view;
  return {
    ed,
    select: (anchor: number, head: number) => v.dispatch({ selection: { anchor, head } }),
  };
}

/** The part of a SheetController `sheetPresence.broadcast` reads; a cell range at offsets 5..7 of the text. */
const stubSheet = {
  model: { offsetOf: () => 5, record: () => [{ end: 7 }], locate: () => ({ r: 0, c: 0 }) },
  primary: { r0: 0, r1: 0, c0: 0, c1: 0 },
  recordOf: () => 0,
  rowCount: 1,
  remotes: [],
  displayOf: () => undefined,
} as unknown as SheetController;

type Seen = { name: string; file?: string; anchor?: string; head?: string } | undefined;

it("FM1b4j2b-P1 App → root editor: rootPresence, then presenceSync joins with a new name and main's node, then the App releases: Bob never loses Alice's place", async () => {
  const { ha, wire, alice } = await pair();
  const release = rootPresence(ha, { name: "Alice", node: CSV }, () => {});
  await advance(1000);
  expect(alice()?.file).toBe(CSV);
  const { ed } = mount(ha, { name: "Alicia", node: MAIN });
  release(); // the App's $effect cleanup runs after the editor started
  const lost = await watch(
    alice,
    20_000,
    (s: Seen, t) => !s?.file || (t >= 1000 && (s.file !== MAIN || s.name !== "Alicia")),
  );
  expect(lost, "ms after the hand-over at which Bob lacked Alice's place or name").toEqual([]);
  expect(wire.filter((t) => t === "goodbye")).toEqual([]);
  ed.stop();
});

it("FM1b4j2b-P2 root editor → App: presenceSync, then rootPresence joins, then the editor is destroyed: Bob never loses Alice's place", async () => {
  const { ha, wire, alice } = await pair();
  const { ed } = mount(ha, { name: "Alice", node: MAIN });
  await advance(1000);
  expect(alice()?.file).toBe(MAIN);
  const release = rootPresence(ha, { name: "Alicia", node: CSV }, () => {});
  ed.stop(); // the root editor is destroyed after the App effect started
  const lost = await watch(
    alice,
    20_000,
    (s: Seen, t) => !s?.file || (t >= 1000 && (s.file !== CSV || s.name !== "Alicia")),
  );
  expect(lost, "ms after the hand-over at which Bob lacked Alice's place or name").toEqual([]);
  expect(wire.filter((t) => t === "goodbye")).toEqual([]);
  release();
});

it("FM1b4j2b-P3 a release that is not the last sends no goodbye and Bob keeps Alice; a second release of one lease changes nothing", async () => {
  const { ha, wire, alice } = await pair();
  const first = leasePresence(ha, { name: "Alice", node: CSV });
  const second = leasePresence(ha, { name: "Alice", node: CSV });
  await advance(1000);
  expect(alice()?.file).toBe(CSV);
  second.release();
  second.release();
  await advance(1000);
  expect(wire.filter((t) => t === "goodbye")).toEqual([]);
  expect(alice()?.file).toBe(CSV);
  expect(first.presence.running).toBe(true);
  first.release();
});

it("FM1b4j2b-P4 only the last release says goodbye, once; a new lease then starts a running instance; a lease taken while the page is paused sends nothing, and only the resume brings the instance back", async () => {
  const { ha, wire, alice } = await pair();
  const first = leasePresence(ha, { name: "Alice", node: CSV });
  const second = leasePresence(ha, { name: "Alice", node: CSV });
  await advance(1000);
  first.release();
  expect(wire.filter((t) => t === "goodbye")).toEqual([]);
  second.release();
  await advance(500);
  expect(wire.filter((t) => t === "goodbye")).toHaveLength(1);
  expect(alice()).toBeUndefined();
  // A new lease after the last release: a fresh, running instance that Bob sees.
  const third = leasePresence(ha, { name: "Alice", node: MAIN });
  await advance(1000);
  expect(third.presence.running).toBe(true);
  expect(alice()?.file).toBe(MAIN);
  // The page closes (Bob's instance, in this one page, as well): Alice's says goodbye. A lease joining it meanwhile
  // sends nothing and starts nothing.
  const goodbyes = wire.filter((t) => t === "goodbye").length;
  pauseClosePresence();
  expect(wire.filter((t) => t === "goodbye")).toHaveLength(goodbyes + 1);
  await advance(500);
  const sent = wire.length;
  const fourth = leasePresence(ha, { name: "Alice", node: CSV });
  fourth.place(CSV);
  await advance(1000);
  expect(wire).toHaveLength(sent);
  expect(fourth.presence.running).toBe(false);
  resumeClosePresence();
  await advance(1000);
  expect(fourth.presence.running).toBe(true);
  expect(alice()?.file).toBe(CSV); // the joining lease's place
  third.release();
  fourth.release();
  await advance(500);
  // A first lease taken while the page is paused: nothing is sent either.
  pauseClosePresence();
  const before = wire.length;
  const fifth = leasePresence(ha, { name: "Alice", node: MAIN });
  await advance(500);
  expect(wire).toHaveLength(before);
  expect(fifth.presence.running).toBe(false);
  resumeClosePresence();
  await advance(1000);
  expect(alice()?.file).toBe(MAIN);
  fifth.release();
});

/** A `pageshow` the way a browser makes it (the test DOM's PageTransitionEvent drops `persisted`). */
const pageshow = (persisted: boolean) =>
  Object.assign(new Event("pageshow"), { persisted }) as PageTransitionEvent;

it("a page restored from the bfcache resumes announcing: pagehide says goodbye once, pageshow (persisted) brings the instance back, a non-persisted pageshow does not", async () => {
  const { ha, wire, alice } = await pair();
  const lease = leasePresence(ha, { name: "Alice", node: CSV });
  await advance(1000);
  expect(alice()?.file).toBe(CSV);
  const goodbyes = wire.filter((t) => t === "goodbye").length;
  window.dispatchEvent(new Event("pagehide"));
  await advance(500);
  expect(wire.filter((t) => t === "goodbye")).toHaveLength(goodbyes + 1);
  expect(lease.presence.running).toBe(false); // Bob's own instance, in this one page, is paused too
  window.dispatchEvent(pageshow(false));
  await advance(500);
  expect(lease.presence.running).toBe(false);
  window.dispatchEvent(pageshow(true));
  await advance(1000);
  expect(lease.presence.running).toBe(true);
  expect(alice()?.file).toBe(CSV);
  lease.release();
});

it("FM1b4j2b-P5 one instance: every lease taken while one is held is the same Presence, with one ephemeral listener on the handle", async () => {
  const { ha } = await pair();
  const base = ha.listenerCount("ephemeral-message");
  const first = leasePresence(ha, { name: "Alice", node: CSV });
  expect(ha.listenerCount("ephemeral-message")).toBe(base + 1);
  const { ed } = mount(ha, { name: "Alice", node: CSV });
  const root = rootPresence(ha, { name: "Alice", node: CSV }, () => {});
  const sheet = sheetPresence(ha, { name: "Alice", node: CSV }, stubSheet);
  const second = leasePresence(ha, { name: "Alice" });
  expect(second.presence).toBe(first.presence);
  expect(ha.listenerCount("ephemeral-message")).toBe(base + 1);
  ed.stop();
  root();
  sheet.stop();
  second.release();
  expect(first.presence.running).toBe(true);
  first.release();
  expect(ha.listenerCount("ephemeral-message")).toBe(base);
});

it("FM1b4j2b-P6 the root editor leaving while the App holds: its cursor is withdrawn, the App's place restored, goodbye then snapshot, the people list back within 1 s; PF-2: no place, no cursor", async () => {
  // The root editor has a cursor; the App shows a csv.
  const { ha, wire, alice } = await pair();
  const lists: Person[][] = [];
  const release = rootPresence(ha, { name: "Alice", node: CSV }, (list) => lists.push(list));
  const { ed, select } = mount(ha, { name: "Alice", node: MAIN });
  select(1, 4);
  await advance(1000);
  expect(alice()).toMatchObject({ file: MAIN });
  expect(alice()?.anchor).toBeDefined();
  const mark = wire.length;
  lists.length = 0;
  ed.stop();
  await advance(100);
  expect(wire.slice(mark).slice(0, 2)).toEqual(["goodbye", "snapshot"]);
  await advance(900);
  expect(alice()?.file).toBe(CSV);
  expect(alice()?.anchor).toBeUndefined();
  expect(alice()?.head).toBeUndefined();
  expect(lists.some((list) => list.some((p) => p.peerId === "bob"))).toBe(true);
  release();
});

it("FM1b4j2b-P6 PF-2: the App shows a file with no node; the root editor leaves; Alice is left without a place", async () => {
  const { ha, alice } = await pair();
  const release = rootPresence(ha, { name: "Alice" }, () => {});
  const { ed } = mount(ha, { name: "Alice", node: MAIN });
  await advance(1000);
  expect(alice()?.file).toBe(MAIN);
  ed.stop();
  await advance(1000);
  expect(alice()).toMatchObject({ name: "Alice" });
  expect(alice()?.file).toBeUndefined();
  release();
});

it("FM1b4j2b-P6 PF-2: Bob's text editor on main draws no cursor of Alice once she is left without a place", async () => {
  const { ha, hb, alice } = await pair();
  const drawn: { peerId: string }[][] = [];
  const view = {
    dispatch: (t: { effects: { value: { peerId: string }[] } }) => drawn.push(t.effects.value),
  } as unknown as EditorView;
  const bobEditor = presenceSync(hb, { id: "bob", name: "Bob", node: MAIN }, () => view);
  const release = rootPresence(ha, { name: "Alice" }, () => {});
  const { ed, select } = mount(ha, { name: "Alice", node: MAIN });
  select(1, 4);
  await advance(1000);
  expect(drawn.some((d) => d.some((c) => c.peerId === "alice"))).toBe(true);
  ed.stop();
  await advance(1000);
  expect(alice()?.file).toBeUndefined();
  expect(drawn.at(-1)).toEqual([]);
  bobEditor.stop();
  release();
});

it("FM1b4j2b-P7 csv grid → text and text → grid: Bob never loses the csv's place and keeps the remaining holder's selection", async () => {
  for (const toText of [true, false]) {
    const { ha, alice } = await pair();
    const cursor = (pos: number) => A.getCursor(ha.doc(), ["text"], pos);
    const me = { name: "Alice", node: CSV };
    // The holder that arrives second is the one that stays; the one released wrote its selection last, so releasing
    // it must restore the selection of the one that stays.
    let leaving: () => void;
    let staying: () => void;
    let kept: { anchor: string | undefined; head: string | undefined };
    if (toText) {
      const grid = sheetPresence(ha, me, stubSheet);
      const { ed, select } = mount(ha, me);
      select(1, 3);
      grid.broadcast();
      kept = { anchor: cursor(1), head: cursor(3) };
      [leaving, staying] = [grid.stop, ed.stop];
    } else {
      const { ed, select } = mount(ha, me);
      const grid = sheetPresence(ha, me, stubSheet);
      grid.broadcast();
      select(1, 3);
      kept = { anchor: cursor(5), head: cursor(7) };
      [leaving, staying] = [ed.stop, grid.stop];
    }
    await advance(1000);
    expect(alice()?.file).toBe(CSV);
    leaving();
    const lost = await watch(alice, 20_000, (s: Seen) => s?.file !== CSV);
    expect(lost, "ms after the hand-over at which Bob lacked the csv's place").toEqual([]);
    expect({ anchor: alice()?.anchor, head: alice()?.head }).toEqual(kept);
    staying();
  }
});

it("WC1g removals are counted per document: Alice's goodbye on one document leaves the other document's counts at zero", async () => {
  vi.useFakeTimers();
  const net = new SimNet(1);
  const a = kit.peer(net, "alice");
  const b = kit.peer(net, "bob");
  net.link("alice", "bob");
  await advance(500);
  const one = a.repo.create<Doc>({ text: TEXT });
  const two = a.repo.create<Doc>({ text: TEXT });
  const foundOne = b.repo.find<Doc>(one.url);
  const foundTwo = b.repo.find<Doc>(two.url);
  await advance(500);
  const bobOne = (await foundOne) as DocHandle<Doc>;
  const bobTwo = (await foundTwo) as DocHandle<Doc>;
  await advance(1000);
  const leases = [bobOne, bobTwo].map((h) => leasePresence(h, { name: "Bob", node: MAIN }));
  const aliceOne = leasePresence(one, { name: "Alice", node: CSV });
  const aliceTwo = leasePresence(two, { name: "Alice", node: CSV });
  await advance(1000);
  expect(leases.map((l) => l.peers().some((p) => p.peerId === "alice"))).toEqual([true, true]);
  aliceOne.release(); // the last holder of document one: its Presence says goodbye there only
  await advance(1000);
  expect(peerRemovals(bobOne)).toEqual({ goodbyes: 1, prunings: 0, last: "goodbye" });
  expect(peerRemovals(bobTwo)).toEqual({ goodbyes: 0, prunings: 0 });
  expect(peerRemovals(undefined)).toEqual({ goodbyes: 0, prunings: 0 });
  aliceTwo.release();
  for (const l of leases) l.release();
});
