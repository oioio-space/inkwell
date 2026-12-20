// @vitest-environment node

import * as repoModule from "@automerge/automerge-repo";
import { generateAutomergeUrl, Repo } from "@automerge/automerge-repo";
import { type CBORValue, decodeCBOR, encodeCBOR, isNodeId, presenceName } from "@inkwell/protocol";
import { encode as arbitraryEncode } from "cbor-x";
import fc from "fast-check";
import { expect, it, vi } from "vitest";
import { Admission, parsePeerMessage } from "./admission";
import { AdmittedSet } from "./scope";
import { inventedIds, rootRef } from "./testkit";

vi.mock("@automerge/automerge-repo", { spy: true });

const context = { from: "peer", me: "me", announced: true, admitted: new Set(["doc"]) };
const request = {
  type: "request",
  senderId: "peer",
  targetId: "me",
  documentId: "doc",
  data: new Uint8Array(),
};
/**
 * Strings of any code points. fast-check builds its table for them once per process (275 to
 * 330 ms here, cached after), whichever property asks first: built here, at load, so that one-time
 * cost is not charged to the 100 runs of one property (FE1).
 */
const binaryString = fc.string({ unit: "binary" });
/** Encodes a value that conforms to the CBOR validity profile (§9.2.1). */
const encodeValid = (v: unknown) => encodeCBOR(v as CBORValue);
/** Encodes an arbitrary JS value as CBOR (may produce invalid CBOR per §9.2.1). */
const encodeArbitrary = (v: unknown) => arbitraryEncode(v);
const parseValid = (v: unknown) => parsePeerMessage(encodeValid(v), context)?.message;
const parseArbitrary = (v: unknown) => parsePeerMessage(encodeArbitrary(v), context)?.message;
it.each([
  null,
  undefined,
  4,
  [],
  {},
  { type: "unknown" },
  { type: "remote-heads-changed" },
  { ...request, data: [] },
  { ...request, senderId: "other" },
  { ...request, targetId: "other" },
  { ...request, documentId: "x".repeat(65) },
])("2 rejects %j", (v) => expect(parseArbitrary(v)).toBeUndefined());
it("2 rebuilds own fields and never throws", () => {
  expect(parseValid({ ...request, extra: "discard" })).toEqual(request);
  expect(parseArbitrary({ ...request, ["__proto__"]: {} })).toBeUndefined();
  fc.assert(
    fc.property(fc.anything(), (v) => {
      expect(() => parseArbitrary(v)).not.toThrow();
    }),
  );
  fc.assert(
    fc.property(fc.uint8Array(), (v) => {
      expect(() => parsePeerMessage(v, context)).not.toThrow();
    }),
  );
});
function ephemeral(sessionId = "a", count = 1) {
  return {
    ...request,
    type: "ephemeral",
    sessionId,
    count,
    data: encodeValid({ __presence: { type: "heartbeat" } }),
  };
}
it("2 validates handshakes and presence", () => {
  for (const v of [
    { type: "arrive", senderId: "peer", targetId: "me", peerMetadata: [] },
    { type: "arrive", senderId: "peer", targetId: "me", projectUrl: "bad" },
    { type: "arrive", senderId: "peer", targetId: "me", extra: "x".repeat(1024) },
  ])
    expect(parseValid(v)).toBeUndefined();
  for (const patch of [
    { sessionId: "x".repeat(1 << 20) },
    { count: 0 },
    { count: 1.2 },
    { sessionId: "BAD" },
    { data: encodeValid({ __presence: { type: "update", channel: "evil", value: "x" } }) },
    { data: new Uint8Array(1025) },
  ])
    expect(parseArbitrary({ ...ephemeral(), ...patch })).toBeUndefined();
});
const presenceOf = (p: unknown) => ({
  ...ephemeral(),
  data: encodeValid({ __presence: p }),
});
const fileUpdate = (value: unknown) => presenceOf({ type: "update", channel: "file", value });
const fileSnapshot = (file: unknown) =>
  presenceOf({ type: "snapshot", state: { name: "Bob", file } });
/** Variant for property tests with arbitrary (possibly invalid) inner payloads. */
const arbitraryFileSnapshot = (file: unknown) => ({
  ...ephemeral(),
  data: arbitraryEncode({ __presence: { type: "snapshot", state: { name: "Bob", file } } }),
});
const arbitraryPresenceOf = (p: unknown) => ({
  ...ephemeral(),
  data: arbitraryEncode({ __presence: p }),
});
const NODE = "0123456789abcdef0123456789abcdef";
it("2 admits a presence file that is a G node id (PF-1)", () => {
  expect(parseValid(fileUpdate(NODE))).toBeDefined();
  expect(parseValid(fileSnapshot(NODE))).toBeDefined();
});
it("2 drops a presence file that is not a node id, the whole message with it (PF-5)", () => {
  for (const file of [
    "",
    "main.typ",
    "docs/a b/é.md",
    "/etc/passwd",
    NODE.toUpperCase(),
    NODE.slice(1),
    `${NODE}0`,
    42,
    null,
    [NODE],
    { a: 1 },
    ...SPOOFING.map((c) => `${NODE.slice(2)}${c}a`),
  ]) {
    expect(parseValid(fileUpdate(file)), JSON.stringify(file)).toBeUndefined();
    expect(parseValid(fileSnapshot(file)), JSON.stringify(file)).toBeUndefined();
  }
});
/** Bidirectional and format controls that make one name or path look like another. */
const SPOOFING = [
  "\u202a",
  "\u202b",
  "\u202c",
  "\u202d",
  "\u202e",
  "\u2066",
  "\u2067",
  "\u2068",
  "\u2069",
  "\u200e",
  "\u200f",
  "\u200b",
  "\u2060",
  "\ufeff",
  "\u00ad",
  "\u061c",
];
/** The presence state an admitted snapshot carries, as the repository will decode it. */
function stateOf(msg: unknown): unknown {
  const data = (msg as { data?: Uint8Array } | undefined)?.data;
  if (!data) return undefined;
  return (decodeCBOR(data) as { __presence: { state: unknown } }).__presence.state;
}
it("2 drops a presence name with a hidden or reordering character (PF-4), the whole snapshot with it", () => {
  for (const c of SPOOFING) {
    const name = `Ali${c}ce`;
    expect(
      parseValid(presenceOf({ type: "update", channel: "name", value: name })),
      JSON.stringify(name),
    ).toBeUndefined();
    expect(
      parseValid(presenceOf({ type: "snapshot", state: { name, file: NODE } })),
      JSON.stringify(name),
    ).toBeUndefined();
  }
  for (const name of ["Alice", "Zoë", "李雷", "אבי", "مریم", "", "x".repeat(128), "👩\u200d💻"])
    expect(
      parseValid(presenceOf({ type: "update", channel: "name", value: name })),
      name,
    ).toBeDefined();
  for (const name of ["x".repeat(129), "é".repeat(65), "a\nb"])
    expect(
      parseValid(presenceOf({ type: "update", channel: "name", value: name })),
      name,
    ).toBeUndefined();
});
it("2 a snapshot with one bad key is refused whole, never repaired (PF-5, D3)", () => {
  const bad = presenceOf({
    type: "snapshot",
    state: { name: "Bob", file: NODE, anchor: "a".repeat(65), head: "h" },
  });
  expect(parseValid(bad)).toBeUndefined();
  expect(
    parseValid(presenceOf({ type: "snapshot", state: { name: "Bob", extra: 1 } })),
  ).toBeUndefined();
  const untouched = presenceOf({ type: "snapshot", state: { name: "Bob", file: NODE } });
  expect([...(parseValid(untouched) as { data: Uint8Array }).data]).toEqual([...untouched.data]);
  expect(stateOf(parseValid(presenceOf({ type: "snapshot", state: "x" })))).toBeUndefined();
});
it("2 an admitted snapshot only ever carries what the reference allows", () => {
  const value = fc.oneof(
    binaryString,
    fc.constantFrom(...SPOOFING, "main.typ", NODE, "Bob", "e\u0301"),
    fc.anything(),
  );
  fc.assert(
    fc.property(
      fc.dictionary(fc.constantFrom("name", "file", "anchor", "head", "extra"), value),
      (state) => {
        const s = stateOf(parseArbitrary(arbitraryPresenceOf({ type: "snapshot", state })));
        if (s === undefined) return;
        for (const [k, v] of Object.entries(s as Record<string, unknown>)) {
          expect(["name", "file", "anchor", "head"]).toContain(k);
          if (k === "name") expect(presenceName(v as string)).toBe(v);
          if (k === "file") expect(isNodeId(v as string)).toBe(true);
        }
      },
    ),
    { examples: [[{ name: "Ali\u202ece", file: "x\u2066.md" }], [{ name: "Bob", file: NODE }]] },
  );
});
it("2 never admits a presence file that is not a node id", () => {
  fc.assert(
    fc.property(binaryString, (file) => {
      expect(parseValid(fileUpdate(file)) !== undefined).toBe(isNodeId(file));
    }),
  );
  fc.assert(
    fc.property(fc.anything(), (file) => {
      expect(() => parseArbitrary(arbitraryFileSnapshot(file))).not.toThrow();
    }),
  );
});
it("3 P2 drops 50,000 invented ids", () => {
  const ids = inventedIds(50000, request);
  for (const i of [0, 1, 31415, 49999])
    expect(ids.bytes(i)).toEqual(encodeValid({ ...request, documentId: ids.id(i) }));
  // Counted, then one assertion: an `expect` for each id was most of what is left of the cost.
  let admitted = 0;
  for (let i = 0; i < 50000; i++) if (parsePeerMessage(ids.bytes(i), context)) admitted++;
  expect(admitted).toBe(0);
});
it("4 sticky scope caps distinct variants and changes epoch", () => {
  const repo = new Repo();
  const root = repo.create({}).url;
  const set = new AdmittedSet();
  set.setRoot(rootRef(root));
  const urls = Array.from({ length: 10000 }, () => generateAutomergeUrl());
  for (let i = 0; i < 10000; i++) set.refresh({ meta: { variants: [{ url: urls[i] }] } });
  expect(set.ids.size).toBe(257);
  const id = [...set.ids][1];
  if (!id) throw Error("missing variant");
  set.refresh({ meta: { variants: [] } });
  expect(set.has(id)).toBe(true);
  const epoch = set.epoch;
  const next = urls[0];
  if (!next) throw Error("missing root");
  set.setRoot(rootRef(next));
  expect(set.epoch).toBe(epoch + 1);
  expect(set.ids.size).toBe(1);
});
it("5 P1 rewrites sessions, enforces counts and rate, resets on down", () => {
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["peer", "bad", "honest", "p", "other"]);
  const sessions = new Set();
  let delivered = 0;
  for (let i = 0; i < 10000; i++) {
    const m = a.ephemeral("peer", ephemeral(i.toString(36)) as never);
    if (m) {
      sessions.add((m as unknown as { sessionId: string }).sessionId);
      delivered++;
    }
  }
  expect(sessions.size).toBe(1);
  expect(delivered).toBe(128);
  now = 1000;
  expect(a.ephemeral("peer", ephemeral("restart") as never)).toBeDefined();
  expect(a.ephemeral("peer", ephemeral("restart") as never)).toBeUndefined();
  a.forget("peer");
  expect(a.ephemeral("peer", ephemeral("restart") as never)).toBeDefined();
});
it("6 re-arrive bucket keeps latest pending", () => {
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["peer", "bad", "honest", "p", "other"]);
  let accepted = 0;
  for (let i = 0; i < 40; i++) if (a.arrive("peer", { i })) accepted++;
  expect(accepted).toBe(3);
  now = 20000;
  expect(a.pending("peer")).toEqual({ i: 39 });
  expect(a.pending("peer")).toBeUndefined();
});
it("7 per peer hold bounds and persistent cooldown", () => {
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["peer", "bad", "honest", "p", "other"]);
  for (let i = 0; i < 4; i++) expect(a.hold("bad", request as never)).toBe(true);
  expect(a.hold("bad", request as never)).toBe(false);
  expect(a.held("bad")).toBe(0);
  a.forget("bad");
  expect(a.blocked("bad")).toBe(true);
  expect(a.hold("honest", request as never)).toBe(true);
  now = 30000;
  expect(a.blocked("bad")).toBe(false);
});

it("7 byte limit, MaxFrame exception, isolation and exponential reset cooldown", () => {
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["peer", "bad", "honest", "p", "other"]);
  const bytes = new Uint8Array(5 * 1024 * 1024);
  expect(a.hold("bad", { ...request, data: bytes } as never)).toBe(true);
  expect(a.hold("bad", { ...request, documentId: "other", data: bytes } as never)).toBe(false);
  expect(a.hold("honest", { ...request, data: new Uint8Array(64 * 1024 * 1024) } as never)).toBe(
    true,
  );
  expect(a.drain("honest", () => "deliver").deliver).toHaveLength(1);
  for (let attempt = 0; attempt < 7; attempt++) {
    now += 600000;
    a.forget("bad");
    for (let i = 0; i < 4; i++) a.hold("bad", request as never);
    a.hold("bad", request as never);
    const expected = Math.min(600000, 60000 * 2 ** attempt);
    now += expected - 1;
    expect(a.blocked("bad")).toBe(true);
    now++;
    expect(a.blocked("bad")).toBe(false);
  }
});
it("5 rate never exceeds 192 in one second and new adapter uses a new session", () => {
  let now = 0;
  const a = new Admission(() => now);
  a.setMembers(["peer", "bad", "honest", "p", "other"]);
  let n = 0;
  for (let i = 0; i < 1000; i++) {
    now = i;
    if (a.ephemeral("p", ephemeral("a", i + 1) as never)) n++;
  }
  expect(n).toBeLessThanOrEqual(192);
  const first = a.ephemeral("other", ephemeral() as never);
  const other = new Admission(Date.now, "newadapter");
  other.setMembers(["p"]);
  const second = other.ephemeral("p", ephemeral() as never);
  expect((first as unknown as { sessionId: string }).sessionId).not.toBe(
    (second as unknown as { sessionId: string }).sessionId,
  );
});

it.each([
  { t: "hello" },
  { t: "ask" },
  { t: "take", epoch: 1 },
  { t: "state", epoch: 1, seq: 2, slide: 2, step: 0, screen: "show" },
  { t: "laser", epoch: 1, x: 5000, y: 2500 },
  { t: "laser", epoch: 1, x: 2, y: 0 },
  { t: "give", epoch: 2, to: "other" },
  { t: "deny", to: "other" },
  { t: "end", epoch: 2 },
])("admits bounded presentation messages: %j", (message) => {
  const data = encodeValid({ __present: message });
  const parsed = parseValid({ ...ephemeral(), data });
  expect(parsed).toBeDefined();
  expect(parsed && "data" in parsed ? [...(parsed.data ?? [])] : undefined).toEqual([...data]);
});
it("keeps presentation schema, size, scope and session bounds", () => {
  for (const message of [
    { t: "state", epoch: 1, seq: 1, slide: 0, step: 0, screen: "show" },
    { t: "laser", epoch: 1, x: 10001, y: 0 },
    { t: "invented" },
    { t: "give", epoch: 1, to: "x".repeat(65) },
    { t: "hello", padding: "x".repeat(1024) },
  ])
    expect(
      parseValid({ ...ephemeral(), data: encodeValid({ __present: message }) }),
    ).toBeUndefined();
  expect(
    parseArbitrary({
      ...ephemeral(),
      data: arbitraryEncode({ __present: { t: "laser", epoch: 1, x: 0.5, y: 0.5 } }),
    }),
  ).toBeUndefined();
  const m = { ...ephemeral(), data: encodeValid({ __present: { t: "hello" } }) };
  expect(parseValid({ ...m, sessionId: "BAD" })).toBeUndefined();
  expect(parseValid({ ...m, documentId: "unlisted" })).toBeUndefined();
});

it("a presentation cannot smuggle an unchecked presence payload", () => {
  expect(
    parseArbitrary({
      ...ephemeral(),
      data: encodeValid({
        __present: { t: "hello" },
        __presence: { type: "update", channel: "name", value: "x".repeat(129) },
      }),
    }),
  ).toBeUndefined();
});

it("rejects a 1 MiB variant URL before validation", () => {
  const set = new AdmittedSet();
  const validate = vi.mocked(repoModule.isValidAutomergeUrl);
  validate.mockClear();
  set.refresh({ meta: { variants: [{ url: `automerge:${"z".repeat(1024 * 1024)}` }] } });
  expect(validate).not.toHaveBeenCalled();
  validate.mockClear();
  expect(set.ids.size).toBe(0);
});
it("disconnect and accepted arrives cannot refresh peer budgets", () => {
  const a = new Admission(() => 0);
  a.setMembers(["peer", "p"]);
  for (let i = 1; i <= 128; i++)
    expect(a.ephemeral("peer", ephemeral("a", i) as never)).toBeDefined();
  for (let i = 0; i < 3; i++) {
    a.forget("peer");
    expect(a.arrive("peer", {})).toBe(true);
    expect(a.ephemeral("peer", ephemeral("new", i + 1) as never)).toBeUndefined();
  }
  for (let i = 0; i < 10000; i++) {
    a.forget("peer");
    expect(a.arrive("peer", {})).toBe(false);
    expect(a.ephemeral("peer", ephemeral("new", i + 4) as never)).toBeUndefined();
  }
});
it("an own __proto__ field in nested metadata is an ordinary key of an open map (D14), never kept", () => {
  const message = parseArbitrary({
    type: "arrive",
    senderId: "peer",
    targetId: "me",
    peerMetadata: { ["__proto__"]: { polluted: true } },
  }) as { peerMetadata: Record<string, unknown> };
  // The reference ignores the open map's content; the adapter hands the repo its own metadata only.
  expect(message.peerMetadata).toEqual({ isEphemeral: true });
  expect(Object.hasOwn(message.peerMetadata, "__proto__")).toBe(false);
  expect(({} as Record<string, unknown>).polluted).toBeUndefined();
});

// Inspect actual map sizes without exposing mutable admission state in production.
function stateMaps(run: () => void) {
  const sets = vi.spyOn(Map.prototype, "set");
  try {
    run();
    const peers = sets.mock.calls.findIndex(([, value]) => Array.isArray(value?.queue));
    const cooldowns = sets.mock.calls.findIndex(([, value]) => typeof value?.until === "number");
    return {
      peers: sets.mock.contexts[peers] instanceof Map ? sets.mock.contexts[peers] : new Map(),
      cooldowns:
        sets.mock.contexts[cooldowns] instanceof Map ? sets.mock.contexts[cooldowns] : new Map(),
    };
  } finally {
    sets.mockRestore();
  }
}
it("A14 strangers cannot consume member entries or cooldowns", () => {
  const a = new Admission(() => 0);
  a.setMembers(["member"]);
  const maps = stateMaps(() => {
    a.arrive("member", {});
    for (let i = 0; i < 2000; i++) {
      expect(a.arrive(`s${i}`, {})).toBe(false);
      expect(a.hold(`s${i}`, request as never)).toBe(false);
      expect(a.ephemeral(`s${i}`, ephemeral() as never)).toBeUndefined();
    }
  });
  expect(maps.peers.size).toBe(1);
  expect(maps.cooldowns.size).toBe(0);
});
