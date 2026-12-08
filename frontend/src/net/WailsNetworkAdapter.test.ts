// @vitest-environment node
import { next as A } from "@automerge/automerge";
import { type DocHandle, type DocumentId, type PeerId, Repo } from "@automerge/automerge-repo";
import { encodeCBOR } from "@inkwell/protocol";
import { afterEach, describe, expect, it } from "vitest";
import { decodeEnvelope, encodeEnvelope, encodeRoles, Kind } from "./envelope";
import { rng, SimNet } from "./simnet";
import { peerMessage } from "./testkit";
import { type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

type Doc = { text: string };

const repos: Repo[] = [];
afterEach(async () => {
  await Promise.all(repos.splice(0).map((r) => r.shutdown()));
});

function peer(net: SimNet, id: string) {
  const adapter = new WailsNetworkAdapter(() => net.socket(id), {
    reconnectDelayMs: 5,
    admitted: () => true,
  });
  const repo = new Repo({
    peerId: id as PeerId,
    network: [adapter],
    sharePolicy: async () => true,
  });
  repos.push(repo);
  const connected = new Set<string>();
  adapter.on("peer-candidate", ({ peerId }) => connected.add(peerId));
  adapter.on("peer-disconnected", ({ peerId }) => connected.delete(peerId));
  return { id, adapter, repo, connected };
}

async function until(cond: () => boolean, ms = 5000): Promise<void> {
  const deadline = Date.now() + ms;
  while (!cond()) {
    if (Date.now() > deadline) throw new Error("timed out");
    await new Promise((r) => setTimeout(r, 5));
  }
}

/**
 * Dials like `open`, but holds the peer messages Go delivers (control frames pass) until
 * released; a socket dialled after the release is not held.
 */
function holdPeerMessages(open: () => SocketLike): { open: () => SocketLike; release: () => void } {
  let held: (() => void)[] | undefined = [];
  const dial = (): SocketLike => {
    const inner = open();
    const socket: SocketLike = {
      binaryType: "",
      send: (data) => inner.send(data),
      close: () => inner.close(),
      onopen: null,
      onclose: null,
      onmessage: null,
    };
    inner.onopen = (ev) => socket.onopen?.(ev);
    inner.onclose = (ev) => socket.onclose?.(ev);
    inner.onmessage = (ev) => {
      const kind = decodeEnvelope(new Uint8Array(ev.data as ArrayBuffer)).kind;
      if (held && kind === Kind.Message) held.push(() => socket.onmessage?.(ev));
      else socket.onmessage?.(ev);
    };
    return socket;
  };
  const release = () => {
    const queue = held ?? [];
    held = undefined;
    for (const deliver of queue) deliver();
  };
  return { open: dial, release };
}

describe("WailsNetworkAdapter", () => {
  it("announces a peer only after the repo handshake", async () => {
    const net = new SimNet(1);
    const a = peer(net, "a");
    const b = peer(net, "b");
    const seen: string[] = [];
    a.adapter.on("peer-candidate", ({ peerId }) => seen.push(peerId));
    await a.adapter.whenReady();
    await b.adapter.whenReady();
    expect(seen).toEqual([]);
    net.link("a", "b");
    await until(() => seen.length >= 1);
    // The two arrives cross: each side also gets the other's welcome from a peer it announced, which ends
    // the epoch and announces the peer again (rule P-18, §9.3); the peer is "b" every time.
    await net.settle();
    expect(new Set(seen)).toEqual(new Set(["b"]));
  });

  it("emits peer-disconnected on PeerDown and re-handshakes on reconnect", async () => {
    const net = new SimNet(1);
    const a = peer(net, "a");
    peer(net, "b");
    const events: string[] = [];
    a.adapter.on("peer-candidate", ({ peerId }) => events.push(`up:${peerId}`));
    a.adapter.on("peer-disconnected", ({ peerId }) => events.push(`down:${peerId}`));
    net.link("a", "b");
    await until(() => events.length >= 1);
    await net.settle(); // the crossed arrives' extra epoch (§9.3) is over
    const first = events.length;
    net.partition("a", "b");
    net.link("a", "b");
    await until(() => events.length > first + 1);
    await net.settle();
    const again = events.slice(first);
    expect(again[0]).toBe("down:b");
    expect(again.at(-1)).toBe("up:b");
    // Every up follows a down: the peer is never announced twice in a row.
    expect(again.filter((e, i) => e === (i % 2 === 0 ? "down:b" : "up:b")).length).toBe(
      again.length,
    );
  });

  it("drops malformed frames and spoofed senders without closing", async () => {
    let socket: SocketLike | undefined;
    const fake: SocketLike = {
      binaryType: "",
      send: () => {},
      close: () => {},
      onopen: null,
      onclose: null,
      onmessage: null,
    };
    const drops: string[] = [];
    const adapter = new WailsNetworkAdapter(
      () => {
        socket = fake;
        return fake;
      },
      { onDrop: (r) => drops.push(r), admitted: () => true },
    );
    adapter.connect("me" as PeerId);
    const deliver = (b: Uint8Array) =>
      socket?.onmessage?.(new MessageEvent("message", { data: b.buffer }));
    deliver(
      encodeEnvelope({
        kind: Kind.Roles,
        peer: "me",
        payload: encodeRoles([{ peer: "mallory", role: "reader", suspended: false }]),
      }),
    );
    deliver(new Uint8Array([9, 9, 9]));
    deliver(
      encodeEnvelope({
        kind: Kind.Message,
        peer: "mallory",
        payload: encodeCBOR(peerMessage("arrive", "alice", "me", { peerMetadata: {} })),
      }),
    );
    expect(drops).toEqual(["unsupported version 9", "invalid peer message"]);
  });

  it("PRS-63 knows the role of each member from what Go reports, and tells when it changes", () => {
    let socket: SocketLike | undefined;
    const fake: SocketLike = {
      binaryType: "",
      send: () => {},
      close: () => {},
      onopen: null,
      onclose: null,
      onmessage: null,
    };
    const drops: string[] = [];
    const adapter = new WailsNetworkAdapter(
      () => {
        socket = fake;
        return fake;
      },
      { onDrop: (r) => drops.push(r), admitted: () => true },
    );
    let told = 0;
    adapter.onRoles(() => told++);
    adapter.connect("me" as PeerId);
    const deliver = (b: Uint8Array) =>
      socket?.onmessage?.(new MessageEvent("message", { data: b.buffer }));
    expect(adapter.roleOf("bob")).toBeUndefined();
    const roles = (members: Parameters<typeof encodeRoles>[0]) =>
      encodeEnvelope({ kind: Kind.Roles, peer: "me", payload: encodeRoles(members) });
    deliver(
      roles([
        { peer: "bob", role: "writer", suspended: false },
        { peer: "eve", role: "reader", suspended: false },
      ]),
    );
    expect(adapter.roleOf("bob")).toEqual({ peer: "bob", role: "writer", suspended: false });
    expect(adapter.roleOf("eve")?.role).toBe("reader");
    expect(adapter.roleOf("mallory")).toBeUndefined();
    expect(told).toBe(1);
    deliver(roles([{ peer: "bob", role: "reader", suspended: true }])); // a newer list replaces it
    expect(adapter.roleOf("bob")).toEqual({ peer: "bob", role: "reader", suspended: true });
    expect(adapter.roleOf("eve")).toBeUndefined();
    expect(drops).toEqual([]);
  });

  it("treats an arrive from an announced peer as that peer coming back", async () => {
    // The other side lost the link and began again while this one never saw it
    // go down (a stale connection): the repo must start a new sync with it.
    let socket: SocketLike | undefined;
    const fake: SocketLike = {
      binaryType: "",
      send: () => {},
      close: () => {},
      onopen: null,
      onclose: null,
      onmessage: null,
    };
    const adapter = new WailsNetworkAdapter(() => {
      socket = fake;
      return fake;
    });
    const events: string[] = [];
    adapter.on("peer-candidate", ({ peerId }) => events.push(`up:${peerId}`));
    adapter.on("peer-disconnected", ({ peerId }) => events.push(`down:${peerId}`));
    adapter.connect("me" as PeerId);
    const arrive = encodeEnvelope({
      kind: Kind.Message,
      peer: "alice",
      payload: encodeCBOR(peerMessage("arrive", "alice", "me")),
    });
    const welcome = encodeEnvelope({
      kind: Kind.Message,
      peer: "alice",
      payload: encodeCBOR(peerMessage("welcome", "alice", "me")),
    });
    const deliver = (b: Uint8Array) =>
      socket?.onmessage?.(new MessageEvent("message", { data: b.buffer }));
    deliver(
      encodeEnvelope({
        kind: Kind.Roles,
        peer: "me",
        payload: encodeRoles([{ peer: "alice", role: "writer", suspended: false }]),
      }),
    );
    deliver(arrive);
    deliver(welcome); // from an announced peer: it ends the epoch too, unanswered (rule P-18, §9.3)
    deliver(arrive);
    expect(events).toEqual(["up:alice", "down:alice", "up:alice", "down:alice", "up:alice"]);
  });

  it("signs the held heads again when a peer starts over on a link Go never saw go down", async () => {
    const sent: Uint8Array[] = [];
    let socket: SocketLike | undefined;
    const fake: SocketLike = {
      binaryType: "",
      send: (data) => sent.push(data as Uint8Array),
      close: () => {},
      onopen: null,
      onclose: null,
      onmessage: null,
    };
    const adapter = new WailsNetworkAdapter(() => {
      socket = fake;
      return fake;
    });
    adapter.connect("me" as PeerId);
    const arrive = encodeEnvelope({
      kind: Kind.Message,
      peer: "alice",
      payload: encodeCBOR(peerMessage("arrive", "alice", "me")),
    });
    const deliver = (b: Uint8Array) =>
      socket?.onmessage?.(new MessageEvent("message", { data: b.buffer }));
    const attests = () => sent.filter((f) => decodeEnvelope(f).kind === Kind.Attest).length;

    deliver(
      encodeEnvelope({
        kind: Kind.Roles,
        peer: "me",
        payload: encodeRoles([{ peer: "alice", role: "writer", suspended: false }]),
      }),
    );
    deliver(arrive);
    const doc = A.change(A.init<Doc>(), (d) => {
      d.text = "x";
    });
    const [, data] = A.generateSyncMessage(doc, A.initSyncState());
    adapter.send({
      type: "sync",
      senderId: "me" as PeerId,
      targetId: "alice" as PeerId,
      documentId: "doc" as DocumentId,
      data: data as Uint8Array,
    });
    expect(attests()).toBe(1);

    deliver(arrive); // alice started over: the attestation Go gossiped went nowhere
    expect(attests()).toBe(2);
  });

  it("hands the host's project URL to a joining peer", async () => {
    const net = new SimNet(1);
    const host = peer(net, "host");
    const guest = peer(net, "guest");
    const handle = host.repo.create<Doc>({ text: "" });
    host.adapter.setProject(handle.url);
    const learned: string[] = [];
    const removed: string[] = [];
    const off = guest.adapter.onProject((url) => removed.push(url));
    off();
    off(); // disposing twice is harmless
    guest.adapter.onProject((url) => learned.push(url));
    net.link("host", "guest");
    await until(() => learned.length > 0);
    expect(learned[0]).toBe(handle.url);
    expect(removed).toEqual([]);
  });

  it("W58a a document outside the admitted scope is not counted as shared", async () => {
    // A document the scope does not admit is never answered (the peer drops it): counted as
    // shared, it would keep the indicator on « checking » for good, as the previous root does
    // right after a join that changes the root.
    const net = new SimNet(1);
    const toA = holdPeerMessages(() => net.socket("a"));
    const adapter = new WailsNetworkAdapter(toA.open, {
      reconnectDelayMs: 5,
      admitted: (doc) => doc === "d1",
    });
    const a = new Repo({
      peerId: "a" as PeerId,
      network: [adapter],
      sharePolicy: async () => true,
    });
    repos.push(a);
    const b = peer(net, "b");
    net.link("a", "b");
    // The handshake is not symmetric in time: b announces a on a's « arrive » while b's own
    // « arrive » (or « welcome ») is still on its way to a. Under load the test once woke up in
    // that gap; the held frames force it. Only a's own announcement makes b a peer it shares with.
    await until(() => b.connected.has("a"));
    expect(adapter.announcedPeers(), "b sees a before a sees b").not.toContain("b");
    toA.release();
    await until(() => adapter.announcedPeers().includes("b"));
    const send = (documentId: string) =>
      adapter.send({
        type: "sync",
        senderId: "a" as PeerId,
        targetId: "b" as PeerId,
        documentId: documentId as DocumentId,
        data: new Uint8Array([0]),
      });
    send("d2");
    expect(adapter.heardHeads("b").has("d2"), "W58a not shared outside the scope").toBe(false);
    send("d1");
    expect(adapter.heardHeads("b").has("d1")).toBe(true);
  });

  it("NI-4 C4: counts the sync messages sent to and accepted from each peer", async () => {
    const net = new SimNet(1);
    const a = peer(net, "a");
    const b = peer(net, "b");
    expect(a.adapter.syncCounts("b")).toEqual({ sent: 0, recv: 0 });
    net.link("a", "b");
    await until(() => a.connected.has("b") && b.connected.has("a"));
    await net.settle(); // the handshake round ends (a second epoch at simultaneous connect, §9.3, would end a find in flight as unavailable; NI2bw)
    const handle = a.repo.create<Doc>({ text: "" });
    const other = await b.repo.find<Doc>(handle.url);
    const before = a.adapter.syncCounts("b");
    handle.change((d) => A.splice(d, ["text"], 0, 0, "x"));
    await until(() => other.doc()?.text === "x");
    const after = a.adapter.syncCounts("b");
    // A change costs at least one sync message sent; handshakes and ephemerals are not counted.
    expect(after.sent).toBeGreaterThan(before.sent);
    // What one side sent the other accepted, once the network is empty.
    await until(() => b.adapter.syncCounts("a").recv === a.adapter.syncCounts("b").sent);
    await until(() => a.adapter.syncCounts("b").recv === b.adapter.syncCounts("a").sent);
    expect(a.adapter.syncCounts("c")).toEqual({ sent: 0, recv: 0 });
  });

  it("NI-4 C5: converged peers exchange no sync message, and the counts survive a reconnect", async () => {
    const net = new SimNet(1);
    const a = peer(net, "a");
    const b = peer(net, "b");
    net.link("a", "b");
    await until(() => a.connected.has("b") && b.connected.has("a"));
    await net.settle(); // the handshake round ends (a second epoch at simultaneous connect, §9.3, would end a find in flight as unavailable; NI2bw)
    const handle = a.repo.create<Doc>({ text: "" });
    const other = await b.repo.find<Doc>(handle.url);
    handle.change((d) => A.splice(d, ["text"], 0, 0, "x"));
    await until(() => other.doc()?.text === "x");
    await new Promise((r) => setTimeout(r, 300)); // the tail of the exchange is not idle traffic
    const settled = { a: a.adapter.syncCounts("b"), b: b.adapter.syncCounts("a") };
    await new Promise((r) => setTimeout(r, 500));
    expect(a.adapter.syncCounts("b")).toEqual(settled.a);
    expect(b.adapter.syncCounts("a")).toEqual(settled.b);
    // Cumulative, not reset at PeerUp: a reading never goes down, so differences stay positive.
    net.partition("a", "b");
    net.link("a", "b");
    await until(() => a.connected.has("b") && b.connected.has("a"));
    expect(a.adapter.syncCounts("b").sent).toBeGreaterThanOrEqual(settled.a.sent);
    expect(a.adapter.syncCounts("b").recv).toBeGreaterThanOrEqual(settled.a.recv);
  });
});

describe("convergence under link flaps (seeded)", () => {
  const SEEDS = 20;
  for (let seed = 1; seed <= SEEDS; seed++) {
    it(`3 peers converge — seed ${seed}`, async () => {
      const net = new SimNet(seed);
      const random = rng(seed * 7919);
      const ids = ["a", "b", "c"];
      const peers = ids.map((id) => peer(net, id));
      net.link("a", "b");
      net.link("b", "c");
      net.link("a", "c");
      const [first] = peers;
      if (!first) throw new Error("no peers");
      await until(() => peers.every((p) => p.connected.size === ids.length - 1));
      await net.settle(); // the handshake round ends (a second epoch at simultaneous connect, §9.3, would end a find in flight as unavailable; NI2bw)
      const root = first.repo.create<Doc>({ text: "" });
      const handles: DocHandle<Doc>[] = await Promise.all(
        peers.map((p) => (p === first ? root : p.repo.find<Doc>(root.url))),
      );

      for (let step = 0; step < 30; step++) {
        const i = Math.floor(random() * handles.length);
        const h = handles[i];
        if (!h) continue;
        h.change((d) => {
          const pos = Math.floor(random() * (d.text.length + 1));
          A.splice(d, ["text"], pos, 0, String.fromCharCode(97 + Math.floor(random() * 26)));
        });
        if (random() < 0.2) {
          const [x, y] = [ids[Math.floor(random() * 3)], ids[Math.floor(random() * 3)]];
          if (x && y) {
            net.partition(x, y);
            if (random() < 0.7) net.link(x, y);
          }
        }
        if (random() < 0.3) await new Promise((r) => setTimeout(r, 0));
      }
      net.link("a", "b");
      net.link("b", "c");
      net.link("a", "c");
      await until(() => {
        const texts = handles.map((h) => h.doc()?.text);
        const heads = handles.map((h) => JSON.stringify(h.heads()));
        return new Set(texts).size === 1 && new Set(heads).size === 1;
      }, 60_000);
      expect(handles[0]?.doc()?.text.length).toBe(30);
    }, 65_000);
  }
});
