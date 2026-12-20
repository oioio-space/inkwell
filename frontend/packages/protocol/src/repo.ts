// SPDX-License-Identifier: MPL-2.0
/**
 * automerge-repo message schemas of spec §9.3-§9.6 (cddl/repo.cddl).
 *
 * `parseRepoMessage` applies the §9.2 validity profile, binds the message to
 * the authenticated sender/receiver and the admitted document set, then checks
 * the schema of its type. It never throws: an unknown message type is
 * `ignored` (N14), every other violation is `invalid` with a stable reason (the
 * vectors' `expect.reason`; the presence ones are the table of §9.5 PF-5).
 * `decodeRepoMessage` is the same decoder for a caller that prefers an
 * exception. A message for a document outside the admitted set is `undecided`
 * (AH-1, §9.4) when the set is not yet known and the type is one of the three
 * AH-1 names.
 */

import { isNodeId } from "./blobnode";
import { type CBORMap, type CBORValue, decodeCBOR, InvalidCBOR } from "./cbor";
import { hasPresenceH, PRESENCE_NAME_MAX, utf8Length } from "./presence";
import { parseDocumentUrl } from "./url";

export interface RepoContext {
  /** The peer authenticated by the transport. */
  from: string;
  /** The receiver. */
  me: string;
  /** Whether this receiver currently serves the document (a Set caller passes `set.has`). */
  admitted: (documentId: string) => boolean;
  /** Whether the admitted set is known (§9.4 AH-5); absent means known. */
  known?: boolean;
}

/** A message that passed the profile and its §9 schema. */
export interface RepoMessage {
  type: string;
  senderId: string;
  targetId: string;
  projectUrl?: string;
  documentId?: string;
  data?: Uint8Array;
  /** Change hashes of `history-request`, hex encoded. */
  have?: string[];
  max?: number;
  /** Number of changes in a `history-page`. */
  changes?: number;
  last?: boolean;
  sessionId?: string;
  count?: number;
}

/** Why a message is refused: the vectors' `expect.reason`. */
export type RepoReason = string;

export type RepoParse =
  | { kind: "message"; message: RepoMessage; undecided: boolean }
  | { kind: "ignored"; type: unknown }
  | { kind: "invalid"; reason: RepoReason };

export type RepoDecode = Exclude<RepoParse, { kind: "invalid" }>;

export class InvalidRepoMessage extends Error {
  override name = "InvalidRepoMessage";
  constructor(readonly reason: RepoReason) {
    super(reason);
  }
}

const PEER = /^[!-~]{1,64}$/;
const DOC = /^[1-9A-HJ-NP-Za-km-z]{1,64}$/;
const SESSION = /^[0-9a-z]{1,16}$/;
const HISTORY_MAX = 4194304;
/** AH-1: the only types held while the admitted set is unknown. */
const UNDECIDABLE = new Set(["sync", "request", "doc-unavailable"]);
const KNOWN = new Set([
  "sync",
  "request",
  "doc-unavailable",
  "ephemeral",
  "history-request",
  "history-page",
]);
const SCREENS = new Set(["show", "black", "white"]);
const CHANNELS = ["name", "file", "anchor", "head"];
const POS_MAX = 64;
const PRESENCE_TYPES = new Set(["heartbeat", "goodbye", "update", "snapshot"]);
/** The keys of each presence message: the four maps are closed (§9.5). */
const PRESENCE_KEYS: Readonly<Record<string, readonly string[]>> = {
  heartbeat: ["type"],
  goodbye: ["type"],
  update: ["type", "channel", "value"],
  snapshot: ["type", "state"],
};

function invalid(reason: RepoReason): never {
  throw new InvalidRepoMessage(reason);
}

function isMap(v: CBORValue | undefined): v is CBORMap {
  return v !== null && typeof v === "object" && !Array.isArray(v) && !(v instanceof Uint8Array);
}

function own(v: CBORMap, key: string): CBORValue | undefined {
  return Object.hasOwn(v, key) ? v[key] : undefined;
}

function uint(v: CBORValue | undefined, max: number): v is number {
  return typeof v === "number" && Number.isSafeInteger(v) && v >= 0 && v <= max;
}

function hex(bytes: Uint8Array): string {
  return Array.from(bytes, (x) => x.toString(16).padStart(2, "0")).join("");
}

function hasKeys(m: CBORMap, ...expected: string[]): boolean {
  if (Object.keys(m).length !== expected.length) return false;
  for (const k of expected) if (!Object.hasOwn(m, k)) return false;
  return true;
}

const epoch = (v: CBORValue | undefined) => uint(v, 2147483648);
const peer = (v: CBORValue | undefined) => typeof v === "string" && PEER.test(v);
const coord = (v: CBORValue | undefined) => uint(v, 10000);

/** N14: a key whose name starts with "!" is must-understand, at any depth. */
function critical(v: CBORValue): boolean {
  if (Array.isArray(v)) return v.some(critical);
  if (isMap(v)) {
    return Object.keys(v).some((k) => k.startsWith("!")) || Object.values(v).some(critical);
  }
  return false;
}

/** PF-5: the reason one channel value is refused, or undefined when it is allowed. */
function channelReason(key: string, value: CBORValue | undefined): RepoReason | undefined {
  switch (key) {
    case "name":
      if (typeof value !== "string") return "presence.name";
      if (utf8Length(value) > PRESENCE_NAME_MAX) return "presence.name.len";
      return hasPresenceH(value) ? "presence.name.h" : undefined;
    case "file":
      return typeof value === "string" && isNodeId(value) ? undefined : "presence.file";
    case "anchor":
      return typeof value === "string" && utf8Length(value) <= POS_MAX
        ? undefined
        : "presence.anchor";
    default:
      return typeof value === "string" && utf8Length(value) <= POS_MAX
        ? undefined
        : "presence.head";
  }
}

/**
 * PF-1 to PF-5: the PF-5 reason a presence message is refused for (the first in the table's order, values in the
 * order name, file, anchor, head), or undefined when it is allowed.
 */
function presenceReason(p: CBORMap): RepoReason | undefined {
  const type = own(p, "type");
  if (typeof type !== "string" || !PRESENCE_TYPES.has(type)) return "presence.type";
  const state = own(p, "state");
  const allowed = PRESENCE_KEYS[type] ?? [];
  if (Object.keys(p).some((k) => !allowed.includes(k))) return "presence.key";
  if (type === "snapshot" && isMap(state)) {
    const extra = Object.keys(state).find((k) => !CHANNELS.includes(k));
    if (extra !== undefined) return "presence.key";
  }
  if (type === "update") {
    const channel = own(p, "channel");
    if (typeof channel !== "string" || !CHANNELS.includes(channel)) return "presence.channel";
    return channelReason(channel, own(p, "value"));
  }
  if (type === "snapshot") {
    if (!isMap(state)) return "presence.state";
    for (const key of CHANNELS) {
      const reason = Object.hasOwn(state, key) ? channelReason(key, state[key]) : undefined;
      if (reason !== undefined) return reason;
    }
  }
  return undefined;
}

function present(m: CBORMap): boolean {
  switch (own(m, "t")) {
    case "state":
      return (
        hasKeys(m, "epoch", "screen", "seq", "slide", "step", "t") &&
        epoch(own(m, "epoch")) &&
        uint(own(m, "seq"), Number.MAX_SAFE_INTEGER) &&
        uint(own(m, "slide"), 100000) &&
        (own(m, "slide") as number) >= 1 &&
        uint(own(m, "step"), 100000) &&
        SCREENS.has(own(m, "screen") as string)
      );
    case "laser":
      return (
        hasKeys(m, "epoch", "t", "x", "y") &&
        epoch(own(m, "epoch")) &&
        ((own(m, "x") === null && own(m, "y") === null) ||
          (coord(own(m, "x")) && coord(own(m, "y"))))
      );
    case "take":
    case "end":
      return hasKeys(m, "epoch", "t") && epoch(own(m, "epoch"));
    case "hello":
    case "ask":
      return hasKeys(m, "t");
    case "give":
      return hasKeys(m, "epoch", "t", "to") && epoch(own(m, "epoch")) && peer(own(m, "to"));
    case "deny":
      return hasKeys(m, "t", "to") && peer(own(m, "to"));
    default:
      return false;
  }
}

/** A `__present` message (spec §9.5, the presenter's channel), typed. */
export type PresentMessage =
  | {
      t: "state";
      epoch: number;
      seq: number;
      slide: number;
      step: number;
      screen: "show" | "black" | "white";
    }
  | { t: "laser"; epoch: number; x: number | null; y: number | null }
  | { t: "take"; epoch: number }
  | { t: "hello" }
  | { t: "ask" }
  | { t: "give"; to: string; epoch: number }
  | { t: "deny"; to: string }
  | { t: "end"; epoch: number };

/**
 * The typed value of a `__present` key, or undefined when it is not one the reference accepts (the maps are closed,
 * D7). For a value already decoded from an ephemeral message by another CBOR reader: the same check as
 * `parseRepoMessage` applies, so the two never disagree. Never throws.
 */
export function readPresent(v: unknown): PresentMessage | undefined {
  if (v === null || typeof v !== "object" || Array.isArray(v) || v instanceof Uint8Array)
    return undefined;
  const proto = Object.getPrototypeOf(v);
  if (proto !== Object.prototype && proto !== null) return undefined;
  const m = v as CBORMap;
  if (!present(m)) return undefined;
  const n = (k: string) => own(m, k) as number;
  switch (own(m, "t")) {
    case "state":
      return {
        t: "state",
        epoch: n("epoch"),
        seq: n("seq"),
        slide: n("slide"),
        step: n("step"),
        screen: own(m, "screen") as "show" | "black" | "white",
      };
    case "laser":
      return {
        t: "laser",
        epoch: n("epoch"),
        x: own(m, "x") as number | null,
        y: own(m, "y") as number | null,
      };
    case "take":
      return { t: "take", epoch: n("epoch") };
    case "end":
      return { t: "end", epoch: n("epoch") };
    case "hello":
      return { t: "hello" };
    case "ask":
      return { t: "ask" };
    case "give":
      return { t: "give", to: own(m, "to") as string, epoch: n("epoch") };
    default:
      return { t: "deny", to: own(m, "to") as string };
  }
}

function decode(bytes: Uint8Array, ctx: RepoContext): RepoDecode {
  const value = decodeCBOR(bytes);
  if (!isMap(value)) invalid("not a map");
  if (critical(value)) invalid("unknown must-understand key");
  const type = typeof own(value, "type") === "string" ? (own(value, "type") as string) : undefined;
  const senderId = own(value, "senderId");
  const targetId = own(value, "targetId");
  if (typeof senderId !== "string" || senderId !== ctx.from) {
    invalid("senderId is not the authenticated sender");
  }
  if (typeof targetId !== "string" || targetId !== ctx.me) {
    invalid("targetId is not the receiver");
  }
  const out: RepoMessage = { type: type ?? "", senderId, targetId };

  if (type === "arrive" || type === "welcome") {
    if (bytes.length > 1024) invalid("handshake > 1024 bytes");
    const metadata = own(value, "peerMetadata");
    if (metadata !== undefined && !isMap(metadata)) invalid("peerMetadata");
    const url = own(value, "projectUrl");
    if (url !== undefined) {
      const parsed = parseDocumentUrl(url); // DU-1, DU-3 (§9.2.4)
      if (parsed === undefined) invalid("projectUrl");
      out.type = type;
      out.projectUrl = parsed.url;
    }
    return { kind: "message", message: out, undecided: false };
  }
  if (type === "remote-subscription-change" || type === "remote-heads-changed") {
    invalid("type not admitted");
  }
  if (type === undefined || !KNOWN.has(type)) return { kind: "ignored", type };
  out.type = type;

  const documentId = own(value, "documentId");
  if (typeof documentId !== "string" || !DOC.test(documentId)) invalid("documentId");
  // AH-1: a type held until the admitted set is known is judged later, once it passed every check below.
  const admitted = ctx.admitted(documentId);
  const undecided = !admitted && ctx.known === false && UNDECIDABLE.has(type);
  if (!admitted && !undecided) invalid("document not in the admitted set");
  out.documentId = documentId;
  if (type === "doc-unavailable") return { kind: "message", message: out, undecided };

  if (type === "history-request") {
    const have = own(value, "have");
    const max = own(value, "max");
    if (
      !Array.isArray(have) ||
      have.length > 256 ||
      !have.every((h) => h instanceof Uint8Array && h.length === 32)
    ) {
      invalid("have");
    }
    if (max !== HISTORY_MAX) invalid("max must be r = 4194304");
    out.have = (have as Uint8Array[]).map(hex);
    out.max = HISTORY_MAX;
    return { kind: "message", message: out, undecided: false };
  }

  if (type === "history-page") {
    const changes = own(value, "changes");
    const last = own(value, "last");
    if (
      !Array.isArray(changes) ||
      changes.length > 256 ||
      !changes.every((x) => x instanceof Uint8Array && x.length >= 1)
    ) {
      invalid("changes");
    }
    if (typeof last !== "boolean") invalid("last");
    if (changes.length === 0 && !last) {
      invalid("empty page must be the last (terminal answer)");
    }
    out.changes = changes.length;
    out.last = last;
    return { kind: "message", message: out, undecided: false };
  }

  const data = own(value, "data");
  if (!(data instanceof Uint8Array)) invalid("data is not a byte string");
  out.data = data;
  if (type !== "ephemeral") return { kind: "message", message: out, undecided };

  const sessionId = own(value, "sessionId");
  const count = own(value, "count");
  if (typeof sessionId !== "string" || !SESSION.test(sessionId)) invalid("sessionId");
  if (!uint(count, Number.MAX_SAFE_INTEGER) || count < 1) invalid("count");
  if (data.length > 1024) invalid("ephemeral data > 1024 bytes");

  const envelope = decodeCBOR(data);
  if (!isMap(envelope)) invalid("ephemeral payload");
  if (critical(envelope)) invalid("unknown must-understand key (inner payload)");
  if (Object.keys(envelope).length !== 1) invalid("envelope is a closed map with one key");
  if (Object.hasOwn(envelope, "__present")) {
    const p = envelope.__present;
    if (!isMap(p) || !present(p)) invalid("__present");
  } else {
    const p = own(envelope, "__presence");
    if (p === undefined) invalid("__presence");
    if (!isMap(p)) invalid("presence.type");
    const reason = presenceReason(p);
    if (reason !== undefined) invalid(reason);
  }
  out.sessionId = sessionId;
  out.count = count;
  return { kind: "message", message: out, undecided: false };
}

/** The one decoder of peer repo messages (spec §9.3-§9.6): never throws; the reason of a refusal is stable. */
export function parseRepoMessage(bytes: Uint8Array, ctx: RepoContext): RepoParse {
  try {
    return decode(bytes, ctx);
  } catch (err) {
    if (err instanceof InvalidRepoMessage) return { kind: "invalid", reason: err.reason };
    if (err instanceof InvalidCBOR) return { kind: "invalid", reason: err.message };
    throw err; // a fault of this decoder, never a peer's refusal
  }
}

/** {@link parseRepoMessage} for a caller that prefers an exception on a refusal. */
export function decodeRepoMessage(bytes: Uint8Array, ctx: RepoContext): RepoDecode {
  const r = parseRepoMessage(bytes, ctx);
  if (r.kind === "invalid") throw new InvalidRepoMessage(r.reason);
  return r;
}
