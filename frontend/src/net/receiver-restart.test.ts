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
import type { DocHandle } from "@automerge/automerge-repo";
import { afterEach, describe, expect, it, vi } from "vitest";
import { decodeEnvelope, Kind } from "./envelope";
import { SimNet } from "./simnet";
import { heads, Kit, real, scripted, until } from "./testkit";
import type { AdapterOptions } from "./WailsNetworkAdapter";

interface Doc {
  n: number[];
}

const kit = new Kit();
afterEach(async () => {
  vi.useRealTimers();
  await kit.shutdown();
});

/** A device of a SimNet on the real adapter, whose Message frames can be dropped on their way out. */
function device(net: SimNet, id: string, over: Partial<AdapterOptions> = {}) {
  const out = { drop: false, dropped: 0, sent: 0 };
  const d = kit.device(real, net, id, over, (data) => {
    if (decodeEnvelope(data).kind !== Kind.Message) return true;
    out.sent++;
    if (out.drop) out.dropped++;
    return !out.drop;
  });
  return { ...d, out };
}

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
});

describe("NI2br: the handshake of the adapter (P-18, §9.3)", () => {
  it("a welcome is never answered and an arrive never answered by an arrive (no ping-pong, §9.3)", () => {
    const x = scripted();
    x.handshake("arrive"); // the peer arrives: answered by a welcome, and announced
    expect(x.handshakes()).toEqual(["welcome"]);
    expect(x.events).toEqual(["up:peer"]);

    x.handshake("welcome"); // from an announced peer: no epoch ends (§9.3), no answer
    expect(x.events).toEqual(["up:peer"]);
    expect(x.handshakes()).toEqual(["welcome"]);

    x.handshake("arrive"); // again: the arrive ends the epoch, one welcome, never an arrive
    expect(x.events.slice(1)).toEqual(["down:peer", "up:peer"]);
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
