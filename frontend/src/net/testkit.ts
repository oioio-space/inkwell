import { next as A } from "@automerge/automerge";
import { type DocHandle, type Message, type PeerId, Repo } from "@automerge/automerge-repo";
import { type CBORValue, decodeCBOR, encodeCBOR } from "@inkwell/protocol";
import { vi } from "vitest";
import type { Handshake } from "./admission";
import { decodeEnvelope, encodeEnvelope, encodeRoles, Kind } from "./envelope";
import { type RootRef, rootOf } from "./scope";
import type { SimNet } from "./simnet";
import { type AdapterOptions, type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

/** The root `url` names ({@link rootOf}), for a test that sets one: a url outside DU-1 is a broken fixture. */
export function rootRef(url: string): RootRef {
  const root = rootOf(url);
  if (!root) throw new Error(`test fixture: ${url} is not a document URL (DU-1)`);
  return root;
}

/** A simulated device: its repo, its adapter, and the peers its adapter announced. */
export interface TestPeer {
  id: string;
  adapter: WailsNetworkAdapter;
  repo: Repo;
  connected: Set<string>;
}

/** The adapter module: the real one, or a mutated copy (`withMutant` passes the copy in). */
export interface Mod {
  WailsNetworkAdapter: typeof WailsNetworkAdapter;
}
export const real: Mod = { WailsNetworkAdapter };

/** The type of a handshake frame (`arrive` or `welcome`), or undefined for any other frame. */
export function handshakeType(data: Uint8Array): "arrive" | "welcome" | undefined {
  const env = decodeEnvelope(data);
  if (env.kind !== Kind.Message) return undefined;
  const type = (decodeCBOR(env.payload) as { type: string }).type;
  return type === "arrive" || type === "welcome" ? type : undefined;
}

/** The peer events of `adapter` as `up:<id>` / `down:<id>`, in order. */
export function recordEvents(adapter: WailsNetworkAdapter): string[] {
  const events: string[] = [];
  adapter.on("peer-candidate", ({ peerId }) => events.push(`up:${peerId}`));
  adapter.on("peer-disconnected", ({ peerId }) => events.push(`down:${peerId}`));
  return events;
}

/** The heads of a document, as one string. */
export const heads = <T>(h: DocHandle<T>) => A.getHeads(h.doc()).join();

/** Moves the fake clock on by `ms`, `step` at a time, so what the timers start in between runs. */
export async function advance(ms: number, step = 20): Promise<void> {
  for (let t = 0; t < ms; t += step) await vi.advanceTimersByTimeAsync(step);
}

/**
 * An adapter of `mod` on a socket driven by hand, with the member "peer"; its handshakes are in `handshakes()`.
 * The adapter is not connected to any net: the test feeds it frames.
 */
export function scripted(mod: Mod = real, over: Partial<AdapterOptions> = {}) {
  const sent: Uint8Array[] = [];
  const socket: SocketLike = {
    binaryType: "",
    send: (data) => sent.push(data),
    close: () => {},
    onopen: null,
    onclose: null,
    onmessage: null,
  };
  const adapter = new mod.WailsNetworkAdapter(() => socket, { admitted: () => true, ...over });
  adapter.connect("me" as PeerId);
  const events = recordEvents(adapter);
  const frame = (kind: Kind, peer: string, payload: Uint8Array = new Uint8Array()) =>
    socket.onmessage?.(
      new MessageEvent("message", { data: encodeEnvelope({ kind, peer, payload }).buffer }),
    );
  frame(Kind.Roles, "me", encodeRoles([{ peer: "peer", role: "writer", suspended: false }]));
  return {
    adapter,
    events,
    handshake: (type: "arrive" | "welcome") =>
      frame(Kind.Message, "peer", encodeCBOR(peerMessage(type, "peer", "me"))),
    peerUp: () => frame(Kind.PeerUp, "peer"),
    peerDown: () => frame(Kind.PeerDown, "peer"),
    /** A message of the peer for a document that is not ready (it is held). */
    held: () =>
      frame(
        Kind.Message,
        "peer",
        encodeCBOR({
          type: "doc-unavailable",
          senderId: "peer",
          targetId: "me",
          documentId: "doc",
        }),
      ),
    /** The types of the handshakes the adapter sent. */
    handshakes: () => sent.map(handshakeType).filter((t) => t !== undefined),
    ups: () => events.filter((e) => e === "up:peer").length,
  };
}

/** Builds peers on a {@link SimNet} and shuts their repos down at the end of a test. */
export class Kit {
  #repos: Repo[] = [];

  peer(net: SimNet, id: string): TestPeer {
    const adapter = new WailsNetworkAdapter(() => net.socket(id), {
      reconnectDelayMs: 5,
      admitted: () => true,
      // The wait for an attestation (30 s in production, tested on that clock in attest-hold.test.ts)
      // is short here: these simulations judge what happens when it ends.
      coverageWaitMs: 300,
    });
    const repo = new Repo({
      peerId: id as PeerId,
      network: [adapter],
      sharePolicy: async () => true,
    });
    this.#repos.push(repo);
    const connected = new Set<string>();
    adapter.on("peer-candidate", ({ peerId }) => connected.add(peerId));
    adapter.on("peer-disconnected", ({ peerId }) => connected.delete(peerId));
    return { id, adapter, repo, connected };
  }

  /**
   * A device of a SimNet: a repo on the adapter of `mod`, with its events and the handshakes it sent. `tap` sees every
   * frame on its way out and drops it by returning false.
   */
  device(
    mod: Mod,
    net: SimNet,
    id: string,
    over: Partial<AdapterOptions> = {},
    tap?: (data: Uint8Array) => boolean,
  ) {
    const hs: string[] = [];
    const adapter = new mod.WailsNetworkAdapter(
      () => {
        const socket = net.socket(id);
        return new Proxy(socket, {
          get(target, key) {
            if (key === "send") {
              return (data: Uint8Array) => {
                if (tap?.(data) === false) return;
                const type = handshakeType(data);
                if (type) hs.push(type);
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
    const events = recordEvents(adapter);
    const repo = new Repo({
      peerId: id as PeerId,
      network: [adapter],
      sharePolicy: async () => true,
    });
    this.#repos.push(repo);
    return { id, adapter, repo, hs, events };
  }

  async shutdown(): Promise<void> {
    await Promise.all(this.#repos.splice(0).map((r) => r.shutdown()));
  }
}

/** Creates a handshake message (arrive/welcome) with required fields filled to the spec. */
export function peerMessage(
  type: Handshake["type"],
  from: string,
  to: string,
  over?: Omit<Partial<Handshake>, "peerMetadata"> & { peerMetadata?: Record<string, unknown> },
): Handshake {
  const overPeerMetadata = over?.peerMetadata ?? {};
  const msg = {
    type,
    senderId: from as PeerId,
    targetId: to as PeerId,
    peerMetadata: { isEphemeral: true, ...overPeerMetadata },
    ...over,
  };
  return msg as Handshake;
}

/** Creates a generic repo message with required fields filled to the spec. */
export function repoMessage(
  type: Message["type"],
  from: string,
  to: string,
  documentId: string,
  over?: Partial<Message>,
): Message {
  return {
    type,
    senderId: from as PeerId,
    targetId: to as PeerId,
    documentId: documentId as import("@automerge/automerge-repo").DocumentId,
    data: new Uint8Array(),
    ...over,
  };
}

/**
 * A document id for test number `i`, in the spec's base58 alphabet (§9.4, D9: no 0, I, O or l): the digits
 * of `i`, padded to `width`, written as the letters a to j.
 */
export const docIdOf = (i: number, width = 1): string =>
  String(i)
    .padStart(width, "0")
    .replace(/\d/g, (d) => String.fromCharCode(97 + Number(d)));

/**
 * The CBOR of `count` messages that differ only by an invented `documentId` (`inventedaaaaa`,
 * `inventedaaaab`, …, all of one length), as {@link encodeCBOR} gives them. The first is encoded,
 * then each other is a copy with the digits rewritten: the profile encoder costs about 21 µs a
 * message, and 50 000 of them were 90 % of a test that measures the boundary (FE1). The caller
 * checks a few against `encodeCBOR` itself (the shortcut must stay exact).
 */
export function inventedIds(count: number, message: Record<string, unknown>) {
  const width = String(count - 1).length;
  const id = (i: number) => `invented${docIdOf(i, width)}`;
  const first = encodeCBOR({ ...message, documentId: id(0) } as CBORValue);
  const want = new TextEncoder().encode(id(0));
  const start = first.findIndex((_, i) => want.every((b, k) => first[i + k] === b));
  if (start < 0) throw new Error("inventedIds: the id is not in its encoding");
  const at = start + "invented".length;
  return {
    id,
    bytes(i: number): Uint8Array {
      const out = first.slice();
      for (const [k, c] of [...docIdOf(i, width)].entries()) {
        out[at + k] = c.charCodeAt(0);
      }
      return out;
    },
  };
}

/**
 * Waits for `cond` on the fake clock: each poll moves it on by `stepMs`, so a wait of the adapter (the 20 s arrive
 * budget, the 30 s cooldown of AH-3) elapses without being waited out. `ms` bounds the virtual time, as `until`
 * bounds the real one. Needs `vi.useFakeTimers`.
 */
export async function untilFake(
  cond: () => boolean,
  ms: number,
  what: string,
  stepMs = 20,
): Promise<void> {
  for (let spent = 0; !cond(); spent += stepMs) {
    if (spent >= ms) throw new Error(what);
    await vi.advanceTimersByTimeAsync(stepMs);
  }
}

/** Polls `cond` every few milliseconds; throws `what` if it is still false after `ms`. */
export async function until(cond: () => boolean, ms = 5000, what = "timed out"): Promise<void> {
  const deadline = Date.now() + ms;
  while (!cond()) {
    if (Date.now() > deadline) throw new Error(what);
    await new Promise((r) => setTimeout(r, 5));
  }
}
