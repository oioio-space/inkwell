// @vitest-environment node
/**
 * NI2br (rule P-18, spec §8.7.3 and §9.3; model docs/protocol/tla/NoSilentLoss.tla): whoever sees a loss restarts
 * ITS OWN session, and the handshake restarts the other side. A receiver that saw a loss restarts (Go: Node.Resync,
 * which the webview sees as PeerDown then PeerUp); its `arrive` makes the sender's adapter end the epoch (#gone), so
 * the sender's repo drops its sync state and sends again what the receiver lacks. These tests run the real adapters
 * and repos (automerge 3.5.0, automerge-repo 2.5.6) on SimNet, and the adapter's handshake and its clocks on scripted
 * sockets. The titles are the keys of gates/NI2br.toml. Fake timers fake `performance` too, and `setSystemTime` moves
 * `Date` only.
 */
import { next as A } from "@automerge/automerge";
import { type DocHandle, type PeerId, Repo } from "@automerge/automerge-repo";
import { decodeCBOR, encodeCBOR } from "@inkwell/protocol";
import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeEnvelope, encodeEnvelope, encodeRoles, Kind } from "./envelope";
import { SimNet } from "./simnet";
import { peerMessage, until, untilFake } from "./testkit";
import { type AdapterOptions, type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

interface Doc {
  n: number[];
}

const repos: Repo[] = [];
afterEach(async () => {
  vi.useRealTimers();
  await Promise.all(repos.splice(0).map((r) => r.shutdown()));
});

/** A device of a SimNet: a repo on the real adapter, whose Message frames can be dropped on their way out. */
function device(net: SimNet, id: string, over: Partial<AdapterOptions> = {}) {
  const out = { drop: false, dropped: 0, sent: 0 };
  const adapter = new WailsNetworkAdapter(
    () => {
      const socket = net.socket(id);
      return new Proxy(socket, {
        get(target, key) {
          if (key === "send") {
            return (data: Uint8Array) => {
              if (decodeEnvelope(data).kind === Kind.Message) {
                out.sent++;
                if (out.drop) {
                  out.dropped++;
                  return;
                }
              }
              target.send(data);
            };
          }
          const value = Reflect.get(target, key);
          return typeof value === "function" ? value.bind(target) : value;
        },
      });
    },
    { reconnectDelayMs: 5, admitted: () => true, coverageWaitMs: 300, ...over },
  );
  const repo = new Repo({
    peerId: id as PeerId,
    network: [adapter],
    sharePolicy: async () => true,
  });
  repos.push(repo);
  return { id, adapter, repo, out };
}

const heads = (h: DocHandle<Doc>) => A.getHeads(h.doc()).join();

/** Two linked devices, the document of A held by both. */
async function pair(net: SimNet, over: Partial<AdapterOptions> = {}) {
  const a = device(net, "A");
  const b = device(net, "B", over);
  net.link("A", "B");
  await net.settle(); // the handshakes: each repo has the other announced
  const ha: DocHandle<Doc> = a.repo.create<Doc>({ n: [0] });
  const hb = await b.repo.find<Doc>(ha.url);
  await until(() => heads(hb) === heads(ha));
  await net.settle();
  return { a, b, ha, hb };
}

describe("NI2br: whoever sees a loss restarts its own session (P-18)", () => {
  it("a receiver-only restart makes the sender resend through the real adapters (P-18)", async () => {
    const net = new SimNet(1);
    const { a, ha, hb } = await pair(net);
    a.out.drop = true; // what A sends is lost on its way (a loss only B's transport could see)
    ha.change((d) => d.n.push(1));
    ha.change((d) => d.n.push(2));
    await until(() => a.out.dropped >= 1);
    await net.settle();
    a.out.drop = false;
    expect(heads(hb)).not.toBe(heads(ha)); // B never got them, and A believes it sent them
    net.restartSession("B", "A"); // B's transport saw the loss: only B restarts, A's side is not told
    await until(() => heads(hb) === heads(ha), 5000, "B did not converge after its own restart");
    expect(hb.doc().n).toEqual([0, 1, 2]);
  });

  it("witness: the receiver's arrive lost, the sender resends nothing (the handshake is load-bearing)", async () => {
    const net = new SimNet(2);
    const { a, b, ha, hb } = await pair(net);
    a.out.drop = true;
    ha.change((d) => d.n.push(1));
    await until(() => a.out.dropped >= 1);
    await net.settle();
    a.out.drop = false;
    const before = a.out.sent;
    b.out.drop = true; // B's `arrive` never leaves
    net.restartSession("B", "A");
    b.out.drop = false;
    await net.settle();
    await new Promise((r) => setTimeout(r, 300));
    expect(a.out.sent).toBe(before); // A heard nothing and sent nothing
    expect(heads(hb)).not.toBe(heads(ha));
  });

  it("a late welcome from an announced peer restarts the session: the held change a retried arrive dropped is resent (§9.3)", async () => {
    vi.useFakeTimers();
    const advance = async (ms: number, step = 20) => {
      for (let t = 0; t < ms; t += step) await vi.advanceTimersByTimeAsync(step);
    };
    const net = new SimNet(3);
    let yReady = true;
    const x = device(net, "X");
    const y = device(net, "Y", { ready: () => yReady });
    net.link("X", "Y");
    await advance(500); // the handshakes
    const hx = x.repo.create<Doc>({ n: [0] });
    const found = y.repo.find<Doc>(hx.url);
    await advance(500);
    const hy = await found;
    await untilFake(() => heads(hy) === heads(hx), 5000, "Y never got the document");

    // Y's budget of `arrive` for X is spent (3, then one per 20 s): X's next restart is refused and kept.
    for (let i = 0; i < 2; i++) {
      net.restartSession("X", "Y");
      await advance(200);
    }
    net.restartSession("X", "Y");
    await advance(200);
    expect(y.adapter.admissionDrops.get("re-arrive rate")).toBe(1);

    // A welcome of Y, older than that restart, reaches X after it: X holds Y announced again, and sends.
    net.inject("X", "Y", encodeCBOR(peerMessage("welcome", "Y", "X")));
    await advance(200);
    hx.change((d) => d.n.push(7)); // a full exchange first: X has nothing in flight when it sends the next change
    await untilFake(() => heads(hy) === heads(hx), 3000, "Y never got the first change");
    yReady = false; // Y's repo is not ready for the document: it holds what X sends
    hx.change((d) => d.n.push(1));
    await advance(1000);
    expect(heads(hy)).not.toBe(heads(hx));

    // The retry accepts the kept `arrive` 20 s after its refusal: Y drops what it held, and its `welcome`
    // reaches X, which holds Y announced: only that welcome can make X send the change again.
    yReady = true;
    await advance(20000, 100);
    await untilFake(
      () => heads(hy) === heads(hx),
      10000,
      "Y never got the change a retried arrive dropped",
    );
    expect(hy.doc().n).toEqual([0, 7, 1]);
  });
});

/** An adapter on a socket the test drives by hand, with the member "peer"; its frames are in `sent`. */
function scripted() {
  const sent: Uint8Array[] = [];
  const socket: SocketLike = {
    binaryType: "",
    send: (data) => sent.push(data),
    close: () => {},
    onopen: null,
    onclose: null,
    onmessage: null,
  };
  const adapter = new WailsNetworkAdapter(() => socket, { admitted: () => true });
  adapter.connect("me" as PeerId);
  const events: string[] = [];
  adapter.on("peer-candidate", ({ peerId }) => events.push(`up:${peerId}`));
  adapter.on("peer-disconnected", ({ peerId }) => events.push(`down:${peerId}`));
  const deliver = (kind: Kind, peer: string, payload: Uint8Array) =>
    socket.onmessage?.(
      new MessageEvent("message", { data: encodeEnvelope({ kind, peer, payload }).buffer }),
    );
  deliver(Kind.Roles, "me", encodeRoles([{ peer: "peer", role: "writer", suspended: false }]));
  const handshake = (type: "arrive" | "welcome") =>
    deliver(Kind.Message, "peer", encodeCBOR(peerMessage(type, "peer", "me")));
  /** The types of the handshakes the adapter sent. */
  const handshakes = () =>
    sent
      .map((f) => decodeEnvelope(f))
      .filter((e) => e.kind === Kind.Message)
      .map((e) => (decodeCBOR(e.payload) as { type: string }).type)
      .filter((t) => t === "arrive" || t === "welcome");
  return {
    adapter,
    events,
    handshake,
    handshakes,
    ups: () => events.filter((e) => e === "up:peer").length,
  };
}

describe("NI2br: the handshake of the adapter (P-18, §9.3)", () => {
  it("a welcome is never answered and an arrive never answered by an arrive (no ping-pong, §9.3)", () => {
    const x = scripted();
    x.handshake("arrive"); // the peer arrives: answered by a welcome, and announced
    expect(x.handshakes()).toEqual(["welcome"]);
    expect(x.events).toEqual(["up:peer"]);

    x.handshake("welcome"); // from an announced peer: the epoch ends, announced again, no answer
    expect(x.events).toEqual(["up:peer", "down:peer", "up:peer"]);
    expect(x.handshakes()).toEqual(["welcome"]);

    x.handshake("arrive"); // again: one welcome, never an arrive
    expect(x.events.slice(3)).toEqual(["down:peer", "up:peer"]);
    expect(x.handshakes()).toEqual(["welcome", "welcome"]);
    x.adapter.disconnect();
  });

  it("a kept arrive is retried until accepted, even when no token is back when the timer fires (§9.3)", () => {
    vi.useFakeTimers();
    const x = scripted();
    for (let i = 0; i < 3; i++) x.handshake("arrive"); // the budget: 3, then one per 20 s
    expect(x.ups()).toBe(3);
    x.handshake("arrive"); // refused, kept, retried in 20 s
    expect(x.ups()).toBe(3);
    // A clock that reads a hair behind its timer (a coarsened one): the retry finds 0.99999 token.
    const now = performance.now.bind(performance);
    let lag = 0;
    vi.spyOn(performance, "now").mockImplementation(() => now() - lag);
    lag = 0.5;
    vi.advanceTimersByTime(20000);
    expect(x.ups()).toBe(3); // no token yet: not accepted, and not forgotten
    vi.advanceTimersByTime(20000);
    expect(x.ups()).toBe(4); // the re-armed retry accepted it
    x.adapter.disconnect();
  });

  it("the arrive budget runs on a monotonic clock: a wall clock stepped back an hour does not delay the retry (§9.3)", () => {
    vi.useFakeTimers();
    const x = scripted();
    for (let i = 0; i < 4; i++) x.handshake("arrive"); // the fourth is kept
    expect(x.ups()).toBe(3);
    vi.setSystemTime(Date.now() - 3_600_000); // the wall clock steps back; the monotonic one does not
    vi.advanceTimersByTime(20000);
    expect(x.ups()).toBe(4);
    x.adapter.disconnect();
  });
});
