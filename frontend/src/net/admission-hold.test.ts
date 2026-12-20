// @vitest-environment node
/**
 * E2E3b: a message whose admission is not yet decidable is held, then judged (plan
 * docs/plans/2026-12-01-e2e3b-admission-hold.md, rules AH-1..AH-6; model
 * docs/protocol/tla/AdmissionHold.tla). One test per rule, and the defect's deterministic
 * reproduction (R1).
 */
import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type DocumentId,
  generateAutomergeUrl,
  type Message,
  type PeerId,
  parseAutomergeUrl,
  Repo,
} from "@automerge/automerge-repo";
import { type CBORValue, decodeCBOR, encodeCBOR } from "@inkwell/protocol";
import { afterEach, expect, it, vi } from "vitest";
import { BootstrapLoader } from "../workspace/loader";
import { Admission, HOLD_BYTES, HOLD_COUNT, HOLD_FLOOR, HOLD_PER_DOC } from "./admission";
import { decodeEnvelope, encodeEnvelope, encodeRoles, Kind } from "./envelope";
import { AdmittedSet, bindScope } from "./scope";
import { shareAdmitted } from "./sharing";
import { SimNet } from "./simnet";
import { observePeers, peerSyncState } from "./syncIndicator";
import { docIdOf, peerMessage, rootRef } from "./testkit";
import { type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

afterEach(() => {
  vi.useRealTimers();
});

const idOf = (url: AutomergeUrl) => parseAutomergeUrl(url).documentId;
const listing = (...variants: AutomergeUrl[]) => ({
  meta: { variants: variants.map((url) => ({ url })) },
});
/** A real sync payload (no change): it passes write enforcement, so a delivery is observable. */
const [, syncData] = A.generateSyncMessage(A.init(), A.initSyncState());
const docMessage = (type: "sync" | "request" | "doc-unavailable", documentId: string) =>
  type === "doc-unavailable"
    ? { type, senderId: "peer", targetId: "me", documentId }
    : { type, senderId: "peer", targetId: "me", documentId, data: syncData };
const presence = (documentId: string, count: number) => ({
  type: "ephemeral",
  senderId: "peer",
  targetId: "me",
  documentId,
  sessionId: "cursor",
  count,
  data: encodeCBOR({ __presence: { type: "heartbeat" } }),
});

/**
 * One adapter (« me ») over a fake socket, wired to an admitted set as the workspace wires it
 * (bindScope first), with « peer » a member. The root is set before the peer arrives, so the
 * epoch change of setup restarts nobody.
 */
function setup(root: AutomergeUrl, ready: (id: string) => boolean = () => true) {
  const set = new AdmittedSet();
  const socket: SocketLike = {
    binaryType: "",
    send: vi.fn(),
    close: vi.fn(),
    onopen: null,
    onclose: null,
    onmessage: null,
  };
  const load = vi.fn();
  const adapter = new WailsNetworkAdapter(() => socket, {
    admitted: set.has,
    known: () => set.known,
    ready,
    load,
  });
  const unbind = bindScope(set, adapter);
  adapter.connect("me" as PeerId);
  const frame = (kind: Kind, payload: Uint8Array, peer = "peer") =>
    socket.onmessage?.(
      new MessageEvent("message", { data: encodeEnvelope({ kind, peer, payload }).buffer }),
    );
  frame(Kind.Roles, encodeRoles([{ peer: "peer", role: "writer", suspended: false }]), "me");
  const deliver = (message: unknown) => frame(Kind.Message, encodeCBOR(message as CBORValue));
  const messages: Message[] = [];
  adapter.on("message", (m) => messages.push(m));
  const up = vi.fn();
  adapter.on("peer-candidate", up);
  const down = vi.fn();
  adapter.on("peer-disconnected", down);
  set.setRoot(rootRef(root));
  deliver(peerMessage("arrive", "peer", "me"));
  expect(up).toHaveBeenCalledTimes(1);
  /** The handshakes this adapter wrote to the peer, decoded. */
  const handshakes = () =>
    vi
      .mocked(socket.send)
      .mock.calls.map(([f]) => decodeEnvelope(f))
      .filter((env) => env.kind === Kind.Message)
      .map((env) => decodeCBOR(env.payload) as { type: string; projectUrl?: string })
      .filter((m) => m.type === "arrive" || m.type === "welcome");
  return { set, adapter, socket, load, deliver, frame, messages, up, down, handshakes, unbind };
}
const drops = (adapter: WailsNetworkAdapter) => Object.fromEntries(adapter.admissionDrops);
const kinds = (messages: Message[]) => messages.map((m) => `${m.type}:${m.documentId}`);

it("E2E3b-T1 AH-1 an undecided sync, request or doc-unavailable is held; an ephemeral one for a document not admitted is dropped", () => {
  vi.useFakeTimers(); // the ephemeral budget does not refill meanwhile
  const [root, v1, v2, v3] = [1, 2, 3, 4].map(() => generateAutomergeUrl());
  if (!root || !v1 || !v2 || !v3) throw Error();
  const x = setup(root);
  expect(x.set.known).toBe(false);
  x.deliver(docMessage("sync", idOf(v1)));
  x.deliver(docMessage("request", idOf(v2)));
  x.deliver(docMessage("doc-unavailable", idOf(v3)));
  // Held: neither delivered nor refused, nor counted as received; nothing asked of the loader.
  expect(x.messages).toHaveLength(0);
  expect(drops(x.adapter)).toEqual({});
  expect(x.adapter.syncCounts("peer").recv).toBe(0);
  expect(x.load).not.toHaveBeenCalled();
  // An ephemeral message for a document not admitted is dropped at once, before any rate budget.
  x.deliver(presence(idOf(v1), 1));
  expect(drops(x.adapter)).toEqual({ "invalid peer message": 1 });
  for (let count = 2; count <= 129; count++) x.deliver(presence(idOf(root), count));
  expect(x.messages.filter((m) => m.type === "ephemeral")).toHaveLength(128); // the whole budget
  // The root's listing makes them admitted: the held messages come out, in order.
  x.set.refresh(listing(v1, v2, v3));
  expect(kinds(x.messages.filter((m) => m.type !== "ephemeral"))).toEqual([
    `sync:${idOf(v1)}`,
    `request:${idOf(v2)}`,
    `doc-unavailable:${idOf(v3)}`,
  ]);
  expect(x.adapter.syncCounts("peer").recv).toBe(2);
  x.adapter.disconnect();
});

it("E2E3b-T2 AH-2 once known, a held message is delivered if admitted and ready, dropped and counted if refused", () => {
  const [root, v, slow, foreign, late] = [1, 2, 3, 4, 5].map(() => generateAutomergeUrl());
  if (!root || !v || !slow || !foreign || !late) throw Error();
  let slowReady = false;
  const x = setup(root, (id) => id !== idOf(slow) || slowReady);
  x.deliver(docMessage("sync", idOf(v)));
  x.deliver(docMessage("request", idOf(foreign)));
  x.deliver(docMessage("sync", idOf(slow)));
  x.deliver(docMessage("request", idOf(v)));
  // Not known yet: judging does nothing, whoever asks.
  x.adapter.drain();
  expect(x.messages).toHaveLength(0);
  expect(drops(x.adapter)).toEqual({});
  expect(x.adapter.syncCounts("peer").recv).toBe(0);
  // Known: admitted and ready → delivered in order; never admitted → dropped, counted; admitted
  // but not ready → kept, its loading asked.
  x.set.refresh(listing(v, slow));
  expect(kinds(x.messages)).toEqual([`sync:${idOf(v)}`, `request:${idOf(v)}`]);
  expect(drops(x.adapter)).toEqual({ "not admitted": 1 });
  expect(x.adapter.syncCounts("peer").recv).toBe(2);
  slowReady = true;
  x.adapter.drain();
  expect(kinds(x.messages).at(-1)).toBe(`sync:${idOf(slow)}`);
  expect(x.adapter.syncCounts("peer").recv).toBe(3);
  // Once known, a message for a document outside the set is refused at once, as before.
  x.deliver(docMessage("sync", idOf(late)));
  expect(drops(x.adapter)).toEqual({ "not admitted": 1, "invalid peer message": 1 });
  x.adapter.drain();
  expect(x.messages).toHaveLength(3);
  x.adapter.disconnect();
});

it("E2E3b-T3 AH-3 the hold's three bounds; an overflow empties the queue and resets the peer", () => {
  expect([HOLD_PER_DOC, HOLD_COUNT, HOLD_BYTES, HOLD_FLOOR]).toEqual([4, 4 * 529, 8 << 20, 1024]);
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["doc", "count", "floor", "release", "honest"]);
  const msg = (documentId: string, size = 0) =>
    ({ ...docMessage("sync", documentId), data: new Uint8Array(size) }) as unknown as Message;
  // Per (peer, document): four, then an overflow that empties the queue and starts the cooldown.
  for (let i = 0; i < HOLD_PER_DOC; i++) expect(a.hold("doc", msg("d"))).toBe(true);
  expect(a.hold("doc", msg("other"))).toBe(true);
  expect(a.holds("doc", "d")).toBe(true);
  expect(a.hold("doc", msg("d"))).toBe(false);
  expect(a.held("doc")).toBe(0);
  expect(a.holds("doc", "d")).toBe(false);
  expect(a.retryAfter("doc")).toBe(30000);
  // Per peer in count: 4 × 529 messages for invented ids, whatever their number.
  for (let i = 0; i < HOLD_COUNT; i++)
    expect(a.hold("count", msg(`invented${docIdOf(i, 4)}`))).toBe(true);
  expect(a.hold("count", msg("one-more"))).toBe(false);
  expect(a.held("count")).toBe(0);
  // Per peer in bytes, each message charged at least the floor: an empty one still costs.
  expect(a.hold("floor", msg("big", HOLD_BYTES - HOLD_FLOOR / 2))).toBe(true);
  expect(a.hold("floor", msg("empty"))).toBe(false);
  expect(a.blocked("floor")).toBe(true);
  // Judging releases the bytes and the per-document count of what leaves the queue.
  expect(a.hold("release", msg("big", HOLD_BYTES - HOLD_FLOOR / 2))).toBe(true);
  for (let i = 1; i < HOLD_PER_DOC; i++) expect(a.hold("release", msg("big"))).toBe(false);
  now += 600000;
  a.forget("release");
  expect(a.hold("release", msg("big", HOLD_BYTES - HOLD_FLOOR / 2))).toBe(true);
  expect(a.drain("release", () => "deliver").deliver).toHaveLength(1);
  expect(a.hold("release", msg("big", HOLD_BYTES - HOLD_FLOOR / 2))).toBe(true);
  expect(a.drain("release", () => "refuse").refused).toHaveLength(1);
  for (let i = 0; i < HOLD_PER_DOC; i++) expect(a.hold("release", msg("big"))).toBe(true);
  expect(a.held("release")).toBe(HOLD_PER_DOC);
  expect(a.hold("honest", msg("d"))).toBe(true); // the others are untouched

  // In the adapter: a flood of undecided messages for invented ids overflows once, the peer is
  // reset (gone, cooldown), nothing reaches the repo, and nothing is left to judge.
  vi.useFakeTimers();
  const root = generateAutomergeUrl();
  const x = setup(root);
  for (let i = 0; i <= HOLD_COUNT; i++)
    x.deliver(docMessage("doc-unavailable", `invented${docIdOf(i, 4)}`));
  expect(drops(x.adapter)).toEqual({ "hold queue overflow": 1 });
  expect(x.down).toHaveBeenCalledTimes(1);
  expect(x.adapter.announcedPeers()).toEqual([]);
  x.set.refresh(listing());
  x.adapter.drain();
  expect(x.messages).toHaveLength(0);
  expect(drops(x.adapter)).toEqual({ "hold queue overflow": 1 });
  // The cooldown ends with a re-arrival.
  const before = x.handshakes().length;
  vi.advanceTimersByTime(30000);
  expect(
    x
      .handshakes()
      .slice(before)
      .map((h) => h.type),
  ).toEqual(["arrive"]);
  x.adapter.disconnect();
});

it("E2E3b-T4 AH-4 a message is never delivered past an older held one of the same peer and document", () => {
  const [root, v] = [generateAutomergeUrl(), generateAutomergeUrl()];
  let ready = false;
  const x = setup(root, (id) => id !== idOf(v) || ready);
  x.set.refresh(listing(v));
  expect(x.set.known).toBe(true);
  // Admitted, not ready: held, its loading asked.
  x.deliver(docMessage("request", idOf(v)));
  expect(x.messages).toHaveLength(0);
  expect(x.load).toHaveBeenCalledWith(idOf(v));
  // The document becomes ready, and a frame for the pair arrives before anyone drained: the held
  // message is judged first, in the same task, then the frame.
  ready = true;
  x.deliver(docMessage("sync", idOf(v)));
  expect(kinds(x.messages)).toEqual([`request:${idOf(v)}`, `sync:${idOf(v)}`]);
  // Not ready again: a frame for a pair still held waits behind it, never past it.
  ready = false;
  x.deliver(docMessage("sync", idOf(v)));
  x.deliver(docMessage("doc-unavailable", idOf(v)));
  expect(x.messages).toHaveLength(2);
  ready = true;
  x.adapter.drain();
  expect(kinds(x.messages).slice(2)).toEqual([`sync:${idOf(v)}`, `doc-unavailable:${idOf(v)}`]);
  // Undecided and held, then known and ready: the next frame of the pair comes after it.
  const w = generateAutomergeUrl();
  const y = setup(root);
  y.deliver(docMessage("request", idOf(w)));
  y.set.settle(y.set.epoch - 1); // an older epoch settles nothing
  y.deliver(docMessage("sync", idOf(w)));
  expect(y.messages).toHaveLength(0);
  y.set.refresh(listing(w));
  expect(kinds(y.messages)).toEqual([`request:${idOf(w)}`, `sync:${idOf(w)}`]);
  x.adapter.disconnect();
  y.adapter.disconnect();
});

it("E2E3b-T6 AH-6 an epoch change restarts the sync sessions of the announced peers", () => {
  const [root, next, v] = [generateAutomergeUrl(), generateAutomergeUrl(), generateAutomergeUrl()];
  const x = setup(root);
  x.deliver(docMessage("sync", idOf(v))); // held while the root is loading
  const before = x.handshakes().length;
  // The workspace announces the new project before it sets the root.
  x.adapter.setProject(next);
  x.set.setRoot(rootRef(next));
  // The repo forgot its sync state with the peer, which was asked to arrive again with the new
  // project; what was held for the old epoch is gone.
  expect(x.down).toHaveBeenCalledTimes(1);
  expect(x.adapter.announcedPeers()).toEqual([]);
  expect(x.handshakes().slice(before)).toEqual([
    expect.objectContaining({ type: "arrive", projectUrl: next }),
  ]);
  // The peer's welcome opens the new session: the repo meets it again.
  x.deliver(peerMessage("welcome", "peer", "me"));
  expect(x.up).toHaveBeenCalledTimes(2);
  expect(x.adapter.announcedPeers()).toEqual(["peer"]);
  x.set.refresh(listing(v));
  expect(x.messages).toHaveLength(0); // the old epoch's held message never comes out
  // A refresh within the epoch restarts nobody.
  x.set.refresh(listing(v, generateAutomergeUrl()));
  expect(x.down).toHaveBeenCalledTimes(1);
  // Unbound, the set no longer drives the adapter.
  x.unbind();
  x.set.setRoot(rootRef(root));
  expect(x.down).toHaveBeenCalledTimes(1);
  x.adapter.disconnect();
});

/** A SimNet that notes which documents went from one device to another, in order. */
class TracedNet extends SimNet {
  readonly docs: string[] = [];
  override route(from: string, to: string, payload: Uint8Array): void {
    const m = decodeCBOR(payload) as { type?: string; documentId?: string } | null;
    if (m?.type === "sync" && m.documentId) this.docs.push(`${from}>${to}:${m.documentId}`);
    super.route(from, to, payload);
  }
}

/** A device wired as the workspace wires it: admitted set, bindScope first, share and loader. */
function device(net: SimNet, id: string) {
  const set = new AdmittedSet();
  let repo: Repo | undefined;
  let loader: BootstrapLoader | undefined;
  const adapter = new WailsNetworkAdapter(() => net.socket(id), {
    reconnectDelayMs: 5,
    admitted: set.has,
    known: () => set.known,
    ready: (doc) =>
      !!repo &&
      Object.hasOwn(repo.handles, doc) &&
      !!repo.handles[doc as DocumentId]?.inState(["ready", "requesting", "unavailable"]),
    load: (doc) => loader?.ensure(doc),
  });
  const r = new Repo({
    peerId: id as PeerId,
    network: [adapter],
    isEphemeral: true,
    shareConfig: shareAdmitted(set),
  });
  repo = r;
  const l = new BootstrapLoader(r, set, () => adapter.drain());
  loader = l;
  bindScope(set, adapter);
  set.onChange(() => {
    r.shareConfigChanged();
    for (const doc of set.ids) l.ensure(doc);
  });
  /** The sync state this device's header would show for the peer. */
  const state = (peer: string) => {
    const seen = observePeers(
      adapter,
      (doc) => {
        const h = Object.hasOwn(r.handles, doc) ? r.handles[doc as DocumentId] : undefined;
        return h?.isReady() ? h.doc() : undefined;
      },
      () => undefined,
      set.has,
    ).get(peer);
    return seen ? peerSyncState(seen) : "offline";
  };
  return { set, adapter, repo: r, state };
}

it("E2E3b-R1 the host's variant sync before the guest's refresh: both indicators end synced", async () => {
  vi.useFakeTimers();
  const net = new TracedNet(31);
  const host = device(net, "h");
  const guest = device(net, "g");
  try {
    // Both hold the root R and its variant V, with equal heads.
    type Root = { text: string; meta: { variants: { url: AutomergeUrl }[] } };
    const variant = host.repo.create<{ text: string }>({ text: "variant" });
    const root = host.repo.create<Root>({ text: "root", meta: { variants: [] } });
    root.change((d) => {
      d.meta.variants.push({ url: variant.url });
    });
    guest.repo.import<Root>(A.save(root.doc()), { docId: root.documentId });
    guest.repo.import<{ text: string }>(A.save(variant.doc()), { docId: variant.documentId });
    // The host's set is known; the guest's holds the root and has not read it yet.
    host.set.setRoot(rootRef(root.url));
    host.set.refresh(root.doc());
    guest.set.setRoot(rootRef(root.url));
    await vi.advanceTimersByTimeAsync(10);
    net.link("h", "g");
    await vi.advanceTimersByTimeAsync(2000);
    // The host's sync for V reached the guest before the guest read its root.
    expect(net.docs).toContain(`h>g:${variant.documentId}`);
    expect(guest.set.known).toBe(false);
    expect(guest.adapter.admissionDrops.get("invalid peer message") ?? 0).toBe(0);
    // The guest reads its root (workspace.open()'s refresh), then time passes.
    guest.set.refresh((await guest.repo.find<Root>(root.url)).doc());
    await vi.advanceTimersByTimeAsync(61_000);
    expect(guest.adapter.heardHeads("h").get(variant.documentId)).toEqual(
      [...A.getHeads(variant.doc())].sort(),
    );
    expect({ guest: guest.state("h"), host: host.state("g") }).toEqual({
      guest: "synced",
      host: "synced",
    });
  } finally {
    await Promise.all([host.repo.shutdown(), guest.repo.shutdown()]);
  }
}, 30_000);
