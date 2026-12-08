// @vitest-environment node
import { next as A } from "@automerge/automerge";
import {
  type DocHandle,
  type Message,
  NetworkAdapter,
  type PeerId,
  type PeerMetadata,
  Repo,
} from "@automerge/automerge-repo";
import { afterEach, describe, expect, it } from "vitest";
import { until } from "./testkit";

// NI2br: does a restart of a peer's sync session (peer-disconnected then peer-candidate, as
// WailsNetworkAdapter does on PeerDown/PeerUp) make the SENDER resend changes the receiver never got?
// Pinned automerge-repo 2.5.6: DocSynchronizer.beginSync round-trips the sync state through
// encodeSyncState/decodeSyncState (DocSynchronizer.js:192), which keeps only sharedHeads.
// These two tests run BARE automerge-repo, with no WailsNetworkAdapter: a sender restart resends, a receiver-only
// restart does not. The protocol's handshake is what restarts the sender when the receiver restarts (rule P-18,
// spec §9.3): receiver-restart.test.ts proves it on the real adapters.

interface Doc {
  n: number[];
}

/** A pipe end whose outbound messages can be dropped, and whose session with a peer can be restarted. */
class PipeAdapter extends NetworkAdapter {
  other?: PipeAdapter;
  dropOut = false;
  sent: Message[] = [];
  dropped = 0;
  #ready = false;
  isReady() {
    return this.#ready;
  }
  async whenReady() {}
  connect(peerId: PeerId, peerMetadata?: PeerMetadata) {
    this.peerId = peerId;
    this.peerMetadata = peerMetadata ?? {};
    this.#ready = true;
  }
  send(message: Message) {
    this.sent.push(message);
    if (this.dropOut) {
      this.dropped++;
      return;
    }
    const to = this.other;
    setTimeout(() => to?.emit("message", message), 1);
  }
  disconnect() {}
  /** Announces the other end as a new candidate (the "PeerUp" of WailsNetworkAdapter). */
  announce() {
    this.emit("peer-candidate", {
      peerId: this.other?.peerId as PeerId,
      peerMetadata: { isEphemeral: true },
    });
  }
  /** The "PeerDown then PeerUp" of the session restart. */
  restart() {
    this.emit("peer-disconnected", { peerId: this.other?.peerId as PeerId });
    this.announce();
  }
}

const repos: Repo[] = [];
afterEach(async () => {
  await Promise.all(repos.splice(0).map((r) => r.shutdown()));
});

async function pair() {
  const a = new PipeAdapter();
  const b = new PipeAdapter();
  a.other = b;
  b.other = a;
  const mk = (id: string, adapter: PipeAdapter) => {
    const r = new Repo({
      peerId: id as PeerId,
      network: [adapter],
      sharePolicy: async () => true,
    });
    repos.push(r);
    return r;
  };
  const ra = mk("A", a);
  const rb = mk("B", b);
  await until(() => a.isReady() && b.isReady());
  a.announce();
  b.announce();
  const ha: DocHandle<Doc> = ra.create<Doc>({ n: [0] });
  const hb = await rb.find<Doc>(ha.url);
  await until(() => A.getHeads(hb.doc()).join() === A.getHeads(ha.doc()).join());
  return { a, b, ha, hb };
}
const heads = (h: DocHandle<Doc>) => A.getHeads(h.doc()).join();

/** Counts the sync messages of `m` that carry at least one change (not bare handshakes). */
const carrying = (m: Message[]) =>
  m.filter(
    (x) =>
      (x.type === "sync" || x.type === "request") &&
      A.decodeSyncMessage(x.data as Uint8Array).changes.length > 0,
  );

describe("NI2br: bare automerge-repo (no handshake) and the restart of a sync session", () => {
  it("bare automerge-repo: a sender restart resends the dropped changes", async () => {
    const { a, b, ha, hb } = await pair();
    a.dropOut = true;
    ha.change((d) => d.n.push(1));
    ha.change((d) => d.n.push(2));
    await until(() => a.dropped >= 1);
    await new Promise((r) => setTimeout(r, 100));
    expect(heads(hb)).not.toBe(heads(ha)); // B never got them
    a.dropOut = false;
    // Without any restart, nothing is resent on its own.
    await new Promise((r) => setTimeout(r, 200));
    expect(heads(hb)).not.toBe(heads(ha));
    const before = a.sent.length;
    a.restart(); // only A's adapter: PeerDown(B) + PeerUp(B)
    await until(() => heads(hb) === heads(ha), 3000, "B did not converge after A restarted");
    expect(a.sent.length).toBeGreaterThan(before);
    expect(carrying(a.sent.slice(before)).length).toBeGreaterThan(0);
    expect(hb.doc().n).toEqual([0, 1, 2]);
    void b;
  });

  it("bare automerge-repo: a receiver-only restart resends nothing (the protocol's arrive is what restarts the sender)", async () => {
    const { a, b, ha, hb } = await pair();
    a.dropOut = true;
    ha.change((d) => d.n.push(1));
    ha.change((d) => d.n.push(2));
    await until(() => a.dropped >= 1);
    await new Promise((r) => setTimeout(r, 100));
    expect(heads(hb)).not.toBe(heads(ha));
    a.dropOut = false;
    const before = a.sent.length;
    b.restart(); // only B's adapter: PeerDown(A) + PeerUp(A); A's adapter is untouched
    await new Promise((r) => setTimeout(r, 1500));
    // eslint-disable-next-line no-console
    console.log(
      `RECEIVER-restart: converged=${heads(hb) === heads(ha)} A sent ${a.sent.length - before} msgs after, ` +
        `${carrying(a.sent.slice(before)).length} carrying data; B n=${JSON.stringify(hb.doc().n)}`,
    );
    // The sender is untouched, so its state still claims the changes were sent: they are not resent.
    expect(carrying(a.sent.slice(before)).length).toBe(0);
    expect(heads(hb)).not.toBe(heads(ha));
  });
});
