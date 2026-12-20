// @vitest-environment node
/**
 * NI2a: a change that no attestation covers yet waits in the hold of AH-3 instead of being stripped
 * (spec §9.4 step 3); the receiver pulls the missing attestation with ATTEST_WANT at the hold and
 * every 15 s (§6.2), refuses at 30 s with a noted refusal, and asks the delivering peer for the
 * history again every 60 s until it answers (rule H). Model docs/protocol/tla/CoverageHold.tla,
 * plan docs/plans/2026-12-08-ni2a-attest-repair.md. The titles are the keys of gates/NI2a.toml.
 * Fake timers: the 15, 30 and 60 s of the spec are the real ones.
 */
import { next as A } from "@automerge/automerge";
import type { Message, PeerId } from "@automerge/automerge-repo";
import { decodeCBOR, encodeCBOR } from "@inkwell/protocol";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { HOLD_PER_DOC } from "./admission";
import {
  decodeEnvelope,
  decodeWant,
  encodeEnvelope,
  encodeHeads,
  encodeRoles,
  Kind,
} from "./envelope";
import { docIdOf } from "./testkit";
import { type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

type Doc = { text: string };

beforeEach(() => {
  vi.useFakeTimers();
});
afterEach(() => {
  vi.useRealTimers();
});

const typed = (d: A.Doc<Doc>, s: string) =>
  A.change(d, (x) => A.splice(x, ["text"], x.text.length, 0, s));
/** The honest history, and two changes of it that no writer vouches for. */
const root = A.from<Doc>({ text: "ok" });
const forgedA = typed(A.clone(root), "X");
const forgedB = typed(A.clone(root), "Y");
const changesOf = (doc: A.Doc<Doc>) => A.getChanges(root, doc);

/** An adapter over a socket the test drives by hand, with the members `peers`. */
function wire(peers: string[] = ["peer"], options: { admitted?: () => boolean } = {}) {
  const sent: Uint8Array[] = [];
  const drops: string[] = [];
  const messages: (Message & { data: Uint8Array })[] = [];
  const fake: SocketLike = {
    binaryType: "",
    send: (d) => sent.push(d),
    close: () => {},
    onopen: null,
    onclose: null,
    onmessage: null,
  };
  const adapter = new WailsNetworkAdapter(() => fake, {
    onDrop: (r) => drops.push(r),
    admitted: options.admitted ?? (() => true),
  });
  adapter.on("message", (m) => messages.push(m as Message & { data: Uint8Array }));
  adapter.connect("me" as PeerId);
  const deliver = (kind: Kind, peer: string, payload: Uint8Array = new Uint8Array()) =>
    fake.onmessage?.(
      new MessageEvent("message", { data: encodeEnvelope({ kind, peer, payload }).buffer }),
    );
  deliver(
    Kind.Roles,
    "me",
    encodeRoles(peers.map((peer) => ({ peer, role: "writer" as const, suspended: false }))),
  );
  const arrive = (peer: string) => {
    deliver(Kind.PeerUp, peer);
    deliver(
      Kind.Message,
      peer,
      encodeCBOR({
        type: "arrive",
        senderId: peer,
        targetId: "me",
        peerMetadata: { isEphemeral: true },
      }),
    );
  };
  for (const p of peers) arrive(p);
  sent.length = 0;
  const frames = () => sent.map((f) => decodeEnvelope(f));
  return {
    adapter,
    drops,
    messages,
    deliver,
    /** A sync message that `peer` sends about `doc`, carrying `changes`, as its heads say. */
    sync(peer: string, doc: string, changes: Uint8Array[], heads: string[], pad = 0) {
      // Padding: hashes it asks for (valid whatever their number), `pad` bytes of them.
      const need = Array.from({ length: Math.ceil(pad / 32) }, (_, i) =>
        i.toString(16).padStart(64, "0"),
      );
      const data = A.encodeSyncMessage({ heads, need, have: [], changes });
      deliver(
        Kind.Message,
        peer,
        encodeCBOR({ type: "sync", senderId: peer, targetId: "me", documentId: doc, data }),
      );
    },
    /** The attestation of `signer` for `doc`. */
    attest(signer: string, doc: string, heads: string[]) {
      deliver(Kind.Attested, signer, encodeHeads({ doc, heads }));
    },
    /** A history page that `peer` answers with. */
    page(peer: string, doc: string) {
      deliver(
        Kind.Message,
        peer,
        encodeCBOR({
          type: "history-page",
          senderId: peer,
          targetId: "me",
          documentId: doc,
          changes: [],
          last: true,
        }),
      );
    },
    /** The ATTEST_WANT frames sent so far. */
    wants: () =>
      frames()
        .filter((e) => e.kind === Kind.WantAttest)
        .map((e) => ({ peer: e.peer, doc: decodeWant(e.payload) })),
    /** The history-requests sent so far, as the repo messages they are. */
    histories: () =>
      frames()
        .filter((e) => e.kind === Kind.Message)
        .map((e) => ({ peer: e.peer, msg: decodeCBOR(e.payload) as Record<string, unknown> }))
        .filter((m) => m.msg.type === "history-request"),
    delivered: () =>
      messages.map((m) => A.decodeSyncMessage(m.data).changes.length).reduce((a, b) => a + b, 0),
  };
}

const hashesOf = (changes: Uint8Array[]) => changes.map((c) => A.decodeChange(c).hash);
const drop = (w: ReturnType<typeof wire>, reason: string) =>
  w.adapter.admissionDrops.get(reason) ?? 0;

describe("l'attestation d'une modification non couverte est tirée (NI2a)", () => {
  it("uncovered change waits and lands on its attestation (§9.4.3)", () => {
    const w = wire();
    const changes = changesOf(forgedA);
    w.sync("peer", "doc1", changes, A.getHeads(forgedA));
    // Nothing reaches the repo, nothing is refused: today's code stripped the change here for good.
    expect(w.messages).toHaveLength(0);
    expect(w.adapter.coverageStats.removed).toBe(0);
    expect(w.drops).toEqual([]);

    // A second message of the pair queues behind the first one (AH-4), even a covered one.
    w.sync("peer", "doc1", [], A.getHeads(root));
    expect(w.messages).toHaveLength(0);

    // The attestation arrives: the document's hold is judged again at once, in order.
    vi.advanceTimersByTime(5_000);
    w.attest("peer", "doc1", A.getHeads(forgedA));
    expect(w.messages).toHaveLength(2);
    expect(
      A.decodeSyncMessage(w.messages[0]?.data as Uint8Array).changes.map(
        (c) => A.decodeChange(c).hash,
      ),
    ).toEqual(hashesOf(changes));
    expect(w.adapter.coverageStats.removed).toBe(0);
    expect(w.drops).toEqual([]);

    // Nothing is left to wait for: no more wants, no refusal at 30 s.
    const wants = w.wants().length;
    vi.advanceTimersByTime(60_000);
    expect(w.wants()).toHaveLength(wants);
    expect(drop(w, "coverage expired")).toBe(0);
  });

  it("want at hold then every 15 s, ≤64/15 s (§6.2)", () => {
    const w = wire();
    w.sync("peer", "doc1", changesOf(forgedA), A.getHeads(forgedA));
    expect(w.wants()).toEqual([{ peer: "peer", doc: "doc1" }]); // at the hold, to the delivering peer
    vi.advanceTimersByTime(14_999);
    expect(w.wants()).toHaveLength(1);
    vi.advanceTimersByTime(1);
    expect(w.wants()).toHaveLength(2); // 15 s
    vi.advanceTimersByTime(14_999);
    expect(w.wants()).toHaveLength(2);
    vi.advanceTimersByTime(1); // 30 s: the wait ends, no third want
    expect(w.wants()).toHaveLength(2);

    // At most 64 per peer per 15 s: 70 documents wait at once, 64 are asked at once, the 6 others
    // as the cap refills, each document once.
    const many = wire();
    const docs = Array.from({ length: 70 }, (_, i) => docIdOf(i, 2));
    for (const d of docs) many.sync("peer", d, changesOf(forgedA), A.getHeads(forgedA));
    expect(many.wants()).toHaveLength(64);
    vi.advanceTimersByTime(2_000);
    expect(many.wants().map((x) => x.doc)).toEqual(docs);
    vi.advanceTimersByTime(10_000);
    expect(many.wants()).toHaveLength(70); // not asked again before 15 s
  });

  it("expiry refuses at 30 s, counted, history-request sent", () => {
    const w = wire();
    w.sync("peer", "doc1", changesOf(forgedA), A.getHeads(forgedA));
    vi.advanceTimersByTime(29_999);
    expect(drop(w, "coverage expired")).toBe(0);
    expect(w.histories()).toHaveLength(0);
    vi.advanceTimersByTime(1);
    // The refusal is counted under its reason, and what was not covered is stripped (today's path).
    expect(drop(w, "coverage expired")).toBe(1);
    expect(w.adapter.coverageStats.removed).toBe(1);
    expect(w.delivered()).toBe(0);
    // Rule H: the noted refusal sends history-request to the peer that delivered the message.
    const [h, ...rest] = w.histories();
    expect(rest).toEqual([]);
    expect(h?.peer).toBe("peer");
    expect(h?.msg).toMatchObject({
      type: "history-request",
      senderId: "me",
      targetId: "peer",
      documentId: "doc1",
      max: 4194304,
    });
  });

  it("hold bounds 4/doc 8 MiB (AH-3)", () => {
    const w = wire(["peer", "other"]);
    const changes = changesOf(forgedA);
    // Four messages of one document wait; the fifth is past the bound: the peer is reset.
    for (let i = 0; i < HOLD_PER_DOC; i++) w.sync("peer", "doc1", changes, A.getHeads(forgedA));
    expect(drop(w, "hold queue overflow")).toBe(0);
    w.sync("peer", "doc1", changes, A.getHeads(forgedA));
    expect(drop(w, "hold queue overflow")).toBe(1);
    vi.advanceTimersByTime(60_000);
    expect(drop(w, "coverage expired")).toBe(0); // the queue was emptied with the reset
    expect(w.delivered()).toBe(0);

    // 8 MiB per peer: a first message may be large, a second that goes past 8 MiB overflows.
    const big = 5 << 20;
    w.sync("other", "doc2", changes, A.getHeads(forgedA), big);
    expect(drop(w, "hold queue overflow")).toBe(1);
    w.sync("other", "doc3", changes, A.getHeads(forgedA), big);
    expect(drop(w, "hold queue overflow")).toBe(2);
  });

  it("phantom head refused, no loop", () => {
    const w = wire();
    const phantom = changesOf(forgedA);
    w.sync("peer", "doc1", phantom, A.getHeads(forgedA));
    vi.advanceTimersByTime(30_000);
    expect(drop(w, "coverage expired")).toBe(1);
    const wants = w.wants().length;
    expect(wants).toBe(2); // at the hold and at 15 s, never more

    // The same phantom head again: refused once already, it is cut at once, not waited for again.
    w.sync("peer", "doc1", phantom, A.getHeads(forgedA));
    vi.advanceTimersByTime(5 * 60_000);
    expect(w.wants()).toHaveLength(wants);
    expect(drop(w, "coverage expired")).toBe(1);
    expect(w.delivered()).toBe(0);
  });

  it("revocation refuses held changes at once", () => {
    const w = wire();
    w.sync("peer", "doc1", changesOf(forgedA), A.getHeads(forgedA));
    vi.advanceTimersByTime(3_000);
    expect(drop(w, "coverage revoked")).toBe(0);
    // The device that delivered the held change is revoked: it can never be covered by it.
    w.deliver(Kind.Revoked, "peer");
    expect(drop(w, "coverage revoked")).toBe(1);
    expect(w.delivered()).toBe(0);
    // Nothing waits any more: no want at 15 s, no refusal at 30 s, no history-request.
    const wants = w.wants().length;
    vi.advanceTimersByTime(120_000);
    expect(w.wants()).toHaveLength(wants);
    expect(drop(w, "coverage expired")).toBe(0);
    expect(w.histories()).toEqual([]);
  });

  it("expired uncovered change sends history-request, repeated every 60 s until answered", () => {
    const w = wire();
    w.sync("peer", "doc1", changesOf(forgedA), A.getHeads(forgedA));
    vi.advanceTimersByTime(30_000); // the refusal: the first history-request
    expect(w.histories()).toHaveLength(1);

    // A second change of the pair waits and expires 30 s later, inside the 60 s: no request of its own.
    w.sync("peer", "doc1", changesOf(forgedB), A.getHeads(forgedB));
    vi.advanceTimersByTime(30_000);
    expect(drop(w, "coverage expired")).toBe(2);
    expect(w.histories()).toHaveLength(1); // t = 60 s
    vi.advanceTimersByTime(29_999);
    expect(w.histories()).toHaveLength(1); // t = 89.999 s
    vi.advanceTimersByTime(1);
    expect(w.histories()).toHaveLength(2); // t = 90 s: 60 s after the last one
    vi.advanceTimersByTime(60_000);
    expect(w.histories()).toHaveLength(3); // t = 150 s: again, nobody answered

    // The peer answers with a page: the refusal is no longer noted.
    w.page("peer", "doc1");
    vi.advanceTimersByTime(10 * 60_000);
    expect(w.histories()).toHaveLength(3);
  });
});
