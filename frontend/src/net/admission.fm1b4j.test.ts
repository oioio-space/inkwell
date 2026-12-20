// FM1b-4j2 (spec §9.4 AH-1/AH-3, §9.5 PF-1 to PF-5; plan docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md §2, §4): the app
// holds no decoder of its own. A0-A2: the adapter (`parsePeerMessage`) is the protocol's `parseRepoMessage` and rewrites
// no byte; A3, A4: the presence names and places, sent and received as node ids; A5: the `__present` reader is the
// protocol's; A6: the hold of AH-1..AH-3 through the real adapter.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { next as A, getCursor } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type DocHandle,
  generateAutomergeUrl,
  type Message,
  type PeerId,
  Presence,
  parseAutomergeUrl,
  Repo,
} from "@automerge/automerge-repo";
import type { EditorView } from "@codemirror/view";
import {
  type CBORValue,
  decodeCBOR,
  encodeCBOR,
  mainNodeId,
  parseRepoMessage,
  presenceName,
  toHex,
  type Vector,
} from "@inkwell/protocol";
import fc from "fast-check";
import { afterEach, expect, it, vi } from "vitest";
import { presenceSync } from "../editor/presence";
import { handleChannel } from "../present/channel";
import { entryPath } from "../store/fileIndex";
import { sheetPresence } from "../ui/sheet/presence";
import { workspace } from "../workspace/workspace.svelte";
import { parsePeerMessage } from "./admission";
import { encodeEnvelope, encodeRoles, Kind } from "./envelope";
import { AdmittedSet, bindScope } from "./scope";
import { peerMessage, rootRef } from "./testkit";
import { type SocketLike, WailsNetworkAdapter } from "./WailsNetworkAdapter";

vi.mock("@wailsio/runtime", () => ({ Stream: vi.fn() }));
vi.mock("../../bindings/github.com/oioio-space/inkwell/internal/app/index", () => ({
  Projects: {},
  Session: {},
  PreviewService: {},
}));

afterEach(() => {
  workspace.handle = undefined;
  workspace.hearNames([], undefined);
  vi.useRealTimers();
});

const FROM = "12D3KooWQK1wnefoLrcVHbbnf5tLzbopUd3K3bFAoJpA7YJgL5pV";
const ME = "12D3KooWDwTirQce1RRKnasT5fPVFgzXCy6SiRgSwrwPGLC7zE91";
const DOC = "4NMNnkMhL8jXrdJ9jamS58PAVdXu";
const OTHER = "2j9knpCseyhnK8izDmLpGP5WMdZQ";
const NODE = "0123456789abcdef0123456789abcdef";
const admitted = new Set([DOC]);

const ephemeral = (data: Uint8Array, documentId = DOC) => ({
  type: "ephemeral",
  senderId: FROM,
  targetId: ME,
  documentId,
  sessionId: "s1",
  count: 1,
  data,
});
const snapshot = (state: Record<string, unknown>) =>
  encodeCBOR({ __presence: { type: "snapshot", state } } as CBORValue);
const adapt = (bytes: Uint8Array, known?: boolean, announced = true) =>
  parsePeerMessage(bytes, {
    from: FROM,
    me: ME,
    announced,
    admitted,
    ...(known === undefined ? {} : { known }),
  });

/** What a Presence writes for its initial state: the real encoder's (cbor-x) bytes of each broadcast. */
function sentBy(start: (handle: DocHandle<{ text: string }>) => { stop(): void }): Uint8Array[] {
  const repo = new Repo({ isEphemeral: true });
  const handle = repo.create<{ text: string }>({ text: "" });
  const out: Uint8Array[] = [];
  handle.on("ephemeral-message-outbound", ({ data }) => out.push(data));
  start(handle).stop();
  return out;
}
const stateOfFirstSnapshot = (sent: Uint8Array[]): Record<string, unknown> | undefined => {
  for (const data of sent) {
    const p = (
      decodeCBOR(data) as { __presence?: { type: string; state: Record<string, unknown> } }
    ).__presence;
    if (p?.type === "snapshot") return p.state;
  }
  return undefined;
};

it("FM1b4j-A0 M1: the snapshot automerge-repo's Presence encodes for {name, file: <node id>} passes the adapter, delivered byte for byte", () => {
  const repo = new Repo({ isEphemeral: true });
  const handle = repo.create<{ text: string }>({ text: "" });
  const sent: Uint8Array[] = [];
  handle.on("ephemeral-message-outbound", ({ data }) => sent.push(data));
  const presence = new Presence({ handle });
  presence.start({ initialState: { name: "Alice", file: NODE } });
  presence.stop();
  const data = sent.find(
    (d) => (decodeCBOR(d) as { __presence?: { type: string } }).__presence?.type === "snapshot",
  );
  if (!data) throw new Error("Presence sent no snapshot");
  const got = adapt(encodeCBOR(ephemeral(data) as CBORValue));
  expect(got).toBeDefined();
  expect([...((got?.message as Message | undefined)?.data ?? [])]).toEqual([...data]);
  expect(got?.undecided).toBe(false);
});

// A1: the adapter against the reference, on generated messages of every type.
const nodeState = fc.constantFrom<Record<string, unknown>>(
  { name: "Alice", file: NODE },
  { name: "👩‍💻" },
  {},
  { file: NODE, anchor: "a", head: "b" },
  { name: "Bob", file: "main.typ" }, // a path: refused (PF-1)
  { name: "Bob", extra: 1 }, // one bad key: refused whole (PF-5)
  { name: "Al\u202ece" }, // H: refused (PF-4)
  { name: "a", file: NODE, anchor: "b", head: "c", extra: "d" }, // five keys
);
const innerData = fc.oneof(
  nodeState.map((s) => snapshot(s)),
  fc.constantFrom(
    encodeCBOR({ __presence: { type: "heartbeat" } }),
    encodeCBOR({ __presence: { type: "heartbeat", x: 1 } }),
    encodeCBOR({ __presence: { type: "update", channel: "file", value: NODE } }),
    encodeCBOR({ __presence: { type: "update", channel: "file", value: "main.typ" } }),
    encodeCBOR({ __present: { t: "hello" } }),
    encodeCBOR({ __present: { t: "hello", extra: 1 } }),
    encodeCBOR({ __present: { t: "laser", epoch: 1, x: null, y: null } }),
    encodeCBOR({ "!crit": 1, __presence: { type: "heartbeat" } }),
    encodeCBOR({ other: 1 }),
    new Uint8Array(1025),
  ),
  fc.uint8Array({ maxLength: 20 }),
);
const message = fc
  .record({
    type: fc.constantFrom(
      "arrive",
      "welcome",
      "sync",
      "sync",
      "request",
      "request",
      "ephemeral",
      "doc-unavailable",
      "doc-unavailable",
      "history-request",
      "history-page",
      "remote-heads-changed",
      "nothing-known",
    ),
    senderId: fc.constantFrom(FROM, FROM, FROM, FROM, "other"),
    targetId: fc.constantFrom(ME, ME, ME, ME, "other"),
    documentId: fc.constantFrom(DOC, OTHER, OTHER, OTHER, "x".repeat(65), "", "0OIl", "doc"),
    data: fc.oneof(fc.uint8Array({ maxLength: 8 }), innerData),
    sessionId: fc.constantFrom("s1", "BAD"),
    count: fc.constantFrom(1, 2, 0),
    changes: fc.array(fc.uint8Array({ minLength: 0, maxLength: 3 }), { maxLength: 3 }),
    last: fc.boolean(),
    have: fc.array(fc.uint8Array({ minLength: 32, maxLength: 32 }), { maxLength: 2 }),
    max: fc.constantFrom(4194304, 5),
    peerMetadata: fc.constantFrom({}, { isEphemeral: true }),
    critical: fc.constantFrom(false, false, false, false, true),
    known: fc.constantFrom(true, false, false, false, undefined),
    announced: fc.constantFrom(true, true, true, false),
  })
  .map((f) => {
    const base: Record<string, unknown> = {
      type: f.type,
      senderId: f.senderId,
      targetId: f.targetId,
    };
    if (f.critical) base["!x"] = 1;
    switch (f.type) {
      case "arrive":
      case "welcome":
        base.peerMetadata = f.peerMetadata;
        break;
      case "history-request":
        Object.assign(base, { documentId: f.documentId, have: f.have, max: f.max });
        break;
      case "history-page":
        Object.assign(base, { documentId: f.documentId, changes: f.changes, last: f.last });
        break;
      case "doc-unavailable":
      case "remote-heads-changed":
      case "nothing-known":
        base.documentId = f.documentId;
        break;
      case "ephemeral":
        Object.assign(base, {
          documentId: f.documentId,
          data: f.data,
          sessionId: f.sessionId,
          count: f.count,
        });
        break;
      default:
        Object.assign(base, { documentId: f.documentId, data: f.data });
    }
    return { value: base, known: f.known, announced: f.announced };
  });

for (const seed of [1, 2, 3, 4, 5, 6]) {
  it(`FM1b4j-A1 the adapter delivers exactly what parseRepoMessage accepts, holds exactly what it calls undecided, refuses the rest — seed ${seed}`, () => {
    let delivered = 0;
    let held = 0;
    fc.assert(
      fc.property(message, ({ value, known, announced }) => {
        let bytes: Uint8Array;
        try {
          bytes = encodeCBOR(value as CBORValue);
        } catch {
          return true; // not a message the CBOR profile can carry
        }
        const ref = parseRepoMessage(bytes, {
          from: FROM,
          me: ME,
          admitted: (id) => admitted.has(id),
          ...(known === undefined ? {} : { known }),
        });
        const got = adapt(bytes, known, announced);
        const handshake = value.type === "arrive" || value.type === "welcome";
        const accepted =
          ref.kind === "message" &&
          (handshake || announced) &&
          ref.message.type !== "history-request"; // decoded, but nothing answers one yet (§9.6, plan Q3)
        if (!accepted) return got === undefined;
        if (got === undefined || ref.kind !== "message") return false;
        if (got.undecided !== ref.undecided) return false;
        if (got.message.type !== ref.message.type) return false;
        if ((got.message as Message).documentId !== ref.message.documentId) return false;
        delivered++;
        if (ref.undecided) held++;
        return true;
      }),
      { seed, numRuns: 1_500 },
    );
    // Not vacuous: messages of the kinds the property compares were generated.
    expect(delivered).toBeGreaterThan(50);
    expect(held).toBeGreaterThan(5);
  }, 60_000);
}

it("FM1b4j-A2 the delivered ephemeral bytes are the received bytes; a snapshot with one bad key is refused whole (D3)", () => {
  for (const state of [
    { name: "Alice", file: NODE },
    { name: "👩‍💻", file: NODE, anchor: "a", head: "b" },
    {},
  ]) {
    const data = snapshot(state);
    const got = adapt(encodeCBOR(ephemeral(data) as CBORValue));
    expect([...((got?.message as Message | undefined)?.data ?? [])]).toEqual([...data]);
  }
  for (const state of [
    { name: "Bob", file: "main.typ" },
    { name: "Bob", file: NODE, extra: 1 },
    { name: "Al\u200eice", file: NODE },
    { name: "Bob", anchor: "a".repeat(65) },
  ]) {
    expect(
      adapt(encodeCBOR(ephemeral(snapshot(state)) as CBORValue)),
      JSON.stringify(state),
    ).toBeUndefined();
  }
});

it("FM1b4j-A3 PF-3, PF-4: a ZWJ name reaches the people list, its place resolves through G, an unknown node leaves it online without a place; the sender strips H", () => {
  // A person named « 👩‍💻 » (ZWJ is not in H): her snapshot passes the adapter, so she is heard by name.
  const name = "👩‍💻";
  expect(adapt(encodeCBOR(ephemeral(snapshot({ name, file: NODE })) as CBORValue))).toBeDefined();
  const repo = new Repo({ isEphemeral: true });
  const root = repo.create<{ text: string }>({ text: "= Root\n" });
  workspace.handle = root;
  const entry = toHex(mainNodeId(root.url));
  workspace.hearNames(
    [
      { peerId: "emma", name, file: entry },
      { peerId: "lost", name: "Lost", file: "f".repeat(32) },
      { peerId: "none", name: "None" },
    ],
    root,
  );
  expect(workspace.names).toEqual({ emma: name, lost: "Lost", none: "None" });
  expect(workspace.peerFiles).toEqual({ emma: entryPath() }); // the others: online, no place (PF-3)
  // A sender strips H (here a bidirectional override and a control) and keeps the joiner.
  const raw = "E\u202ema\u0000 👩\u200d💻";
  expect(presenceName(raw)).toBe("Ema 👩\u200d💻");
  const sent = stateOfFirstSnapshot(
    sentBy((handle) => presenceSync(handle, { id: "me", name: raw }, () => undefined)),
  );
  expect(sent).toEqual({ name: "Ema 👩\u200d💻" });
  const viaSheet = stateOfFirstSnapshot(
    sentBy((handle) => sheetPresence(handle, { name: raw }, {} as never)),
  );
  expect(viaSheet).toEqual({ name: "Ema 👩\u200d💻" });
});

it("FM1b4j-A4 PF-1, PF-2 (M4): the entry announces mainNodeId(rootUrl), a file with a node announces that id, a file without a node announces no `file`", () => {
  const repo = new Repo({ isEphemeral: true });
  const root = repo.create<{ text: string }>({ text: "= Root\n" });
  workspace.handle = root;
  const entry = toHex(mainNodeId(root.url));
  expect(workspace.nodeOf(entryPath())).toBe(entry);
  expect(workspace.pathOfNode(entry)).toBe(entryPath());
  // A file with no node here (opted out, refused, over a bound, or not yet published): none to announce.
  expect(workspace.nodeOf("opted-out.md")).toBeUndefined();
  // The senders put that node id in `file`, never a path, and nothing when there is none.
  const text = (node?: string) =>
    stateOfFirstSnapshot(
      sentBy((handle) => presenceSync(handle, { id: "me", name: "Me", node }, () => undefined)),
    );
  expect(text(entry)).toEqual({ name: "Me", file: entry });
  expect(text(NODE)).toEqual({ name: "Me", file: NODE });
  expect(text(undefined)).toEqual({ name: "Me" });
  const sheet = (node?: string) =>
    stateOfFirstSnapshot(
      sentBy((handle) => sheetPresence(handle, { name: "Me", node }, {} as never)),
    );
  expect(sheet(NODE)).toEqual({ name: "Me", file: NODE });
  expect(sheet(undefined)).toEqual({ name: "Me" });
});

// A5: the presenter's channel reads through the protocol's readPresent.
const dir = resolve(import.meta.dirname, "../../../protocol/vectors");
const presentVectors = (
  JSON.parse(readFileSync(`${dir}/repo.json`, "utf8")).vectors as Vector[]
).filter((v) => v.decoder === "repo_message" && v.id.startsWith("present-"));

it("FM1b4j-A5 `__present` reads through readPresent: every present vector the reference accepts is delivered typed, every one it refuses is dropped (D7)", () => {
  expect(presentVectors.length).toBeGreaterThan(2);
  let accepted = 0;
  let refused = 0;
  for (const v of presentVectors) {
    const ctx = v.context as { from: string; me: string; admitted: string[] };
    const bytes = Buffer.from(String(v.input_hex), "hex");
    const ref = parseRepoMessage(bytes, { ...ctx, admitted: (id) => ctx.admitted.includes(id) });
    const outer = decodeCBOR(bytes) as { data: Uint8Array };
    const envelope = decodeCBOR(outer.data) as Record<string, unknown>;
    const listeners: ((e: { senderId: string; message: unknown }) => void)[] = [];
    const handle = {
      on: (_: string, cb: (typeof listeners)[number]) => void listeners.push(cb),
      off: () => {},
      broadcast: () => {},
    };
    const heard: unknown[] = [];
    handleChannel(handle as never).subscribe((_from, m) => heard.push(m));
    for (const cb of listeners) cb({ senderId: ctx.from, message: envelope });
    const inner = envelope.__present;
    if (ref.kind === "message") {
      accepted++;
      expect(heard, v.id).toEqual([inner]);
    } else {
      refused++;
      expect(heard, v.id).toEqual([]);
    }
  }
  expect(accepted).toBeGreaterThan(0);
  expect(refused).toBeGreaterThan(0);
});

// A6: AH-1..AH-3 through the real hold queue of the adapter (the harness of admission-hold.test.ts).
const idOf = (url: AutomergeUrl) => parseAutomergeUrl(url).documentId;
const listing = (...variants: AutomergeUrl[]) => ({
  meta: { variants: variants.map((url) => ({ url })) },
});
const [, syncData] = A.generateSyncMessage(A.init(), A.initSyncState());

function holdSetup(root: AutomergeUrl) {
  const set = new AdmittedSet();
  const socket: SocketLike = {
    binaryType: "",
    send: vi.fn(),
    close: vi.fn(),
    onopen: null,
    onclose: null,
    onmessage: null,
  };
  const adapter = new WailsNetworkAdapter(() => socket, {
    admitted: set.has,
    known: () => set.known,
    ready: () => true,
  });
  const unbind = bindScope(set, adapter);
  adapter.connect("me" as PeerId);
  const frame = (kind: Kind, payload: Uint8Array, peer = "peer") =>
    socket.onmessage?.(
      new MessageEvent("message", { data: encodeEnvelope({ kind, peer, payload }).buffer }),
    );
  frame(Kind.Roles, encodeRoles([{ peer: "peer", role: "writer", suspended: false }]), "me");
  const messages: Message[] = [];
  adapter.on("message", (m) => messages.push(m));
  set.setRoot(rootRef(root));
  frame(Kind.Message, encodeCBOR(peerMessage("arrive", "peer", "me") as CBORValue));
  const deliver = (m: unknown) => frame(Kind.Message, encodeCBOR(m as CBORValue));
  return { set, adapter, deliver, messages, unbind };
}
const drops = (adapter: WailsNetworkAdapter) => Object.fromEntries(adapter.admissionDrops);
const syncFor = (documentId: string) => ({
  type: "sync",
  senderId: "peer",
  targetId: "me",
  documentId,
  data: syncData,
});

it("FM1b4j-A6 AH-1..AH-3: an undecided sync is held, then delivered exactly once when its document is admitted, or dropped and counted when it is not", () => {
  const [root, v, w] = [1, 2, 3].map(() => generateAutomergeUrl());
  if (!root || !v || !w) throw new Error();
  const x = holdSetup(root);
  expect(x.set.known).toBe(false);
  // (a) held: neither delivered, nor refused, nor counted.
  x.deliver(syncFor(idOf(v)));
  x.deliver(syncFor(idOf(w)));
  expect(x.messages).toHaveLength(0);
  expect(drops(x.adapter)).toEqual({});
  expect(x.adapter.syncCounts("peer").recv).toBe(0);
  // (b) the set becomes known and admits `v`: delivered once; a further drain delivers nothing more.
  // (c) it does not admit `w`: dropped and counted « not admitted », never delivered.
  x.set.refresh(listing(v));
  expect(x.messages.map((m) => m.documentId)).toEqual([idOf(v)]);
  expect(drops(x.adapter)).toEqual({ "not admitted": 1 });
  x.adapter.drain();
  expect(x.messages.map((m) => m.documentId)).toEqual([idOf(v)]);
  expect(drops(x.adapter)).toEqual({ "not admitted": 1 });
  expect(x.adapter.syncCounts("peer").recv).toBe(1);
  x.adapter.disconnect();
  x.unbind();
});

it("FM1b4j-A4b PF-2: a viewer created without a node announces no `file`; place(node) makes the peer see it, and withdrawing it announces the state without it", () => {
  const repo = new Repo({ isEphemeral: true });
  const handle = repo.create<{ text: string }>({ text: "" });
  const sent: Uint8Array[] = [];
  handle.on("ephemeral-message-outbound", ({ data }) => sent.push(data));
  const presence = presenceSync(handle, { id: "me", name: "Me" }, () => undefined);
  const inners = () =>
    sent.map((d) => (decodeCBOR(d) as { __presence: Record<string, unknown> }).__presence);
  expect(inners().filter((p) => p.type === "snapshot")).toEqual([
    { type: "snapshot", state: { name: "Me" } },
  ]);
  presence.place(NODE);
  expect(inners().at(-1)).toEqual({ type: "update", channel: "file", value: NODE });
  // The update passes the adapter, as the peer reads it.
  const update = sent.at(-1) as Uint8Array;
  expect(adapt(encodeCBOR(ephemeral(update) as CBORValue))).toBeDefined();
  presence.place(NODE); // unchanged: nothing more is sent
  expect(sent).toHaveLength(2);
  presence.place(undefined);
  const last = inners()
    .filter((p) => p.type === "snapshot")
    .at(-1);
  expect(last).toEqual({ type: "snapshot", state: { name: "Me" } });
  presence.stop();
  // The sheet's presence does the same.
  const sheet = sentBy((h) => {
    const p = sheetPresence(h, { name: "Me" }, {} as never);
    p.place(NODE);
    return p;
  });
  expect(sheet.some((d) => JSON.stringify(decodeCBOR(d)).includes(NODE))).toBe(true);
});

it("FM1b4j-A4b the current file's node follows a bind: nodeOf reads FileDocs through the banners the workspace refreshes", () => {
  const repo = new Repo({ isEphemeral: true });
  const root = repo.create<{ text: string }>({ text: "" });
  workspace.handle = root;
  const entry = toHex(mainNodeId(root.url));
  expect(workspace.file.node).toBe(entry);
  // A file with no node yet has none; the entry's current file keeps its node while nothing changes.
  workspace.current = "late.md";
  expect(workspace.file.node).toBeUndefined();
});

it("FM1b4j-A4d a viewer created without a node shows the cursor of a peer who announces the node it is given later", () => {
  const repo = new Repo({ isEphemeral: true });
  const handle = repo.create<{ text: string }>({ text: "hello world" });
  const drawn: { peerId: string }[][] = [];
  const view = {
    dispatch: (t: { effects: { value: { peerId: string }[] } }) => drawn.push(t.effects.value),
  } as unknown as EditorView;
  const presence = presenceSync(handle, { id: "me", name: "Me" }, () => view);
  presence.place(NODE); // the file was published after the view opened (PF-2)
  const doc = handle.doc();
  const state = {
    name: "Peer",
    file: NODE,
    anchor: getCursor(doc, ["text"], 1),
    head: getCursor(doc, ["text"], 3),
  };
  (handle as unknown as { emit: (e: string, v: unknown) => void }).emit("ephemeral-message", {
    handle,
    senderId: "peer-x",
    message: { __presence: { type: "snapshot", state } },
  });
  expect(drawn.at(-1)?.map((c) => c.peerId)).toEqual(["peer-x"]);
  // A peer on another file stays out.
  (handle as unknown as { emit: (e: string, v: unknown) => void }).emit("ephemeral-message", {
    handle,
    senderId: "peer-y",
    message: { __presence: { type: "snapshot", state: { ...state, file: "f".repeat(32) } } },
  });
  expect(drawn.at(-1)?.map((c) => c.peerId)).toEqual(["peer-x"]);
  presence.stop();
});
