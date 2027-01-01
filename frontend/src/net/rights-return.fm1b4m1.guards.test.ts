// @vitest-environment node
import { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { Coverage } from "./coverage";
import { decodeEnvelope, encodeRoles, Kind } from "./envelope";
import { SimNet } from "./simnet";
import { heads, Kit, real } from "./testkit";

// FM1b-4m1 (docs/protocol/spec.md §9.4 « Droit rendu »): the sister paths of the tests of
// rights-return.fm1b4m1.test.ts, each the one test of a line of the rule.

type Doc = { text: string };
const kit = new Kit();
const WAIT_MS = 50;
beforeEach(() => {
  vi.useFakeTimers({ toFake: ["Date"] });
});
afterEach(async () => {
  vi.useRealTimers();
  await kit.shutdown();
});

const type = (h: DocHandle<Doc>, s: string) =>
  h.change((d) => A.splice(d as A.Doc<Doc>, ["text"], h.doc().text.length, 0, s));

/** Lets the net run, a quiet round at a time, until `ok`; bounded by rounds and steps, never by the clock. */
async function until(net: SimNet, ok: () => boolean, what: string): Promise<void> {
  for (let round = 0; round < 25 && !ok(); round++) await net.settle({ maxSteps: 120 });
  expect(ok(), what).toBe(true);
}

/**
 * `ids` hold one document of the second one's, whose lead is the first. `attests` counts the attestations each one
 * asked Go for; `socket` gives the socket of one, to hand it a member list the simulated network cannot say.
 */
async function devices(ids: readonly string[]) {
  const net = new SimNet(1);
  // SimNet's socket can also be handed a frame: SocketLike does not say it.
  type Handed = ReturnType<SimNet["socket"]> & {
    deliver(kind: Kind, peer: string, payload: Uint8Array): void;
  };
  const sockets = new Map<string, Handed>();
  const open = net.socket.bind(net);
  net.socket = (peer) => {
    const socket = open(peer);
    sockets.set(peer, socket as Handed);
    return socket;
  };
  const attests = new Map<string, number>();
  const refused = new Set<string>();
  const all = ids.map((id) =>
    kit.device(
      real,
      net,
      id,
      {
        coverageWaitMs: WAIT_MS,
        onDrop: (r) => {
          if (r.startsWith("coverage ")) refused.add(id);
        },
      },
      (data) => {
        if (decodeEnvelope(data).kind === Kind.Attest) attests.set(id, (attests.get(id) ?? 0) + 1);
        return true;
      },
    ),
  );
  for (const [i, a] of ids.entries()) for (const b of ids.slice(i + 1)) net.link(a, b);
  await net.settle();
  const [, second] = all;
  const his = (second as (typeof all)[0]).repo.create<Doc>({ text: "one " });
  const handles = await Promise.all(
    all.map((d) => (d === second ? his : d.repo.find<Doc>(his.url))),
  );
  await until(net, () => new Set(handles.map(heads)).size === 1, "the document did not spread");
  await net.settle();
  /** The date goes on until each of `who` refused something for want of its coverage. */
  const refusedBy = async (who: string[]) => {
    refused.clear();
    await until(
      net,
      () => {
        vi.setSystemTime(Date.now() + WAIT_MS);
        return who.every((id) => refused.has(id));
      },
      "nothing was refused",
    );
    await net.settle();
  };
  const hs = () => all.map((d) => d.hs.length);
  return { net, all, his, handles, refusedBy, hs, attests, sockets };
}

describe("FM-1b-4m1 §9.4 « Droit rendu »", () => {
  it("FM1b4m1-X5 a refusal made before anyone attested the document does not outlive the return", () => {
    const root = A.from<Doc>({ text: "" });
    const honest = A.change(root, (d) => A.splice(d, ["text"], 0, 0, "a"));
    const forged = A.change(A.clone(root), (d) => A.splice(d, ["text"], 0, 0, "X"));
    const msg = A.encodeSyncMessage({
      heads: A.getHeads(forged),
      need: [],
      have: [],
      changes: A.getChanges(root, forged),
    });
    const cov = new Coverage();
    cov.filter("doc", "p", msg, true); // nobody attested the document: a stray refusal
    cov.regained();
    cov.attested("w", "doc", A.getHeads(honest));
    expect(cov.filter("doc", "p", msg), "waited for again").toBe("uncovered");
  });

  it("FM1b4m1-X6 a suspension lifted is a right given back: she attests what she holds again", async () => {
    const { net, all, sockets, attests } = await devices(["alice", "bob"]);
    const list = async (suspended: boolean) => {
      sockets.get("bob")?.deliver(
        Kind.Roles,
        "bob",
        encodeRoles(
          all.map((d) => ({
            peer: d.id,
            role: "writer" as const,
            suspended: d.id === "bob" && suspended,
          })),
        ),
      );
      await net.settle();
    };
    await list(true);
    const before = attests.get("bob");
    await list(false);
    expect(attests.get("bob")).toBeGreaterThan(before ?? 0);
  });

  it("FM1b4m1-X7 what she typed without the right starts the sessions over once, not at every later return", async () => {
    const { net, his, refusedBy, hs } = await devices(["alice", "bob", "carol"]);
    net.demote("bob", "alice");
    net.announceMembers();
    type(his, "two ");
    await refusedBy(["alice", "carol"]);
    net.promote("bob", "alice");
    await net.settle();
    net.demote("bob", "alice");
    net.announceMembers();
    await net.settle();
    const before = hs();
    net.promote("bob", "alice");
    await net.settle();
    expect(hs()).toEqual(before);
  });

  it("FM1b4m1-X8 nothing is sent to a peer that left since a message of theirs was cut", async () => {
    const { net, all, his, refusedBy } = await devices(["alice", "bob"]);
    net.demote("bob", "alice");
    net.announceMembers();
    type(his, "two ");
    await refusedBy(["alice"]);
    net.partition("alice", "bob");
    await net.settle();
    const alice = all[0] as (typeof all)[0];
    const before = alice.hs.length;
    net.promote("bob", "alice", ["alice"]);
    await net.settle();
    expect(alice.hs.length).toBe(before);
  });
});
