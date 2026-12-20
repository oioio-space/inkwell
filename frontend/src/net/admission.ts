import { next as A } from "@automerge/automerge";
import type { Message, PeerId } from "@automerge/automerge-repo";
import { parseRepoMessage } from "@inkwell/protocol";
import { authorActor } from "../history/log";
import { chunkChanges, splitChunks } from "./coverage";

export type Handshake = {
  type: "arrive" | "welcome";
  senderId: PeerId;
  targetId: PeerId;
  peerMetadata: { isEphemeral: true } & Record<string, unknown>;
  projectUrl?: import("@automerge/automerge-repo").AutomergeUrl;
};
export type Context = {
  from: string;
  me: string;
  announced: boolean;
  admitted: ReadonlySet<string>;
  admittedFn?: (id: string) => boolean;
  /**
   * Whether the admitted set is known (AH-5). While it is not, a `sync`, `request` or
   * `doc-unavailable` for a document outside it is undecided rather than refused (AH-1). Absent
   * means known: nothing is held.
   */
  known?: boolean;
};
/**
 * A message that passed every check. `undecided` (AH-1): its document is outside the admitted set
 * while that set is not known yet, so it is held until the set is, then judged.
 */
export type Parsed = { message: Handshake | Message; undecided: boolean };

/**
 * Decode untrusted bytes: the protocol's one decoder (`parseRepoMessage`, spec §9.3-§9.6) decides
 * what is valid, undecided (AH-1) or refused; this adapter adds only the `announced` check (§9.3
 * epochs) and the shape the repo takes. The bytes of a message are never rewritten: what is
 * delivered is what was received. Never throws; undefined is a refusal.
 */
export function parsePeerMessage(payload: Uint8Array, c: Context): Parsed | undefined {
  let r: ReturnType<typeof parseRepoMessage>;
  try {
    r = parseRepoMessage(payload, {
      from: c.from,
      me: c.me,
      admitted: c.admittedFn ?? ((id) => c.admitted.has(id)),
      ...(c.known === undefined ? {} : { known: c.known }),
    });
  } catch {
    return;
  }
  // `ignored` (an unknown type, N14) and `invalid` both deliver nothing.
  if (r.kind !== "message") return;
  const m = r.message;
  if (m.type === "arrive" || m.type === "welcome") {
    const message: Handshake = {
      type: m.type,
      senderId: m.senderId as PeerId,
      targetId: m.targetId as PeerId,
      peerMetadata: { isEphemeral: true },
      ...(m.projectUrl ? { projectUrl: m.projectUrl as NonNullable<Handshake["projectUrl"]> } : {}),
    };
    return { message, undecided: false };
  }
  if (!c.announced) return;
  // history-request is decoded by the reference but nothing answers one yet (§9.6; the app only sends them).
  if (m.type === "history-request") return;
  const message = {
    type: m.type,
    senderId: m.senderId,
    targetId: m.targetId,
    documentId: m.documentId,
    ...(m.data ? { data: m.data } : {}),
    ...(m.sessionId === undefined ? {} : { sessionId: m.sessionId, count: m.count }),
  } as unknown as Message;
  return { message, undecided: r.undecided };
}
type Bucket = { tokens: number; at: number };
type Peer = {
  ephemeral: Bucket;
  arrive: Bucket;
  /** The ATTEST_WANT requests sent to this peer (spec §6.2, §16.1). */
  want: Bucket;
  /** The deadline of each held message that waits for its coverage (spec §9.4 step 3). */
  waits: Map<Message, number>;
  /** How many of those messages wait, per document: `waits(id, doc)` in O(1). */
  waitDocs: Map<string, number>;
  session?: string;
  count: number;
  pending?: unknown;
  /** Held messages, oldest first, with their charged bytes and their count per document. */
  queue: Message[];
  bytes: number;
  perDoc: Map<string, number>;
};
/** The hold's bounds (spec §9.4, AH-3): per (peer, document), per peer in count, in bytes. */
export const HOLD_PER_DOC = 4;
/**
 * How long a message that no attestation covers yet waits for one (spec §9.4 step 3, rule H): 30 s,
 * then it is refused.
 */
export const COVERAGE_WAIT_MS = 30_000;
/** ATTEST_WANT requests sent to one peer per period, and the period (spec §6.2, §16.1). */
export const WANTS_PER_PERIOD = 64;
export const WANT_PERIOD_MS = 15_000;
/** The root, G and the variants together: 257 documents at most (2 + 255 variants since ED1). */
export const MAX_BASE = 257;
/** Text nodes of G admitted at most (ED-13, spec §4.10.1): the first ones in node-id order. */
export const MAX_TEXT_NODES = 256;
/**
 * Text nodes a device may hold past the first 256 (ED-13): admission is sticky, so a node admitted
 * before a smaller id arrived stays (integrator's decision, 2026-12-03).
 */
export const MAX_TEXT_OVERFLOW = 16;
/** The admitted set's cap: root, G, 255 variants and 256 text nodes plus the overflow (spec §4.10.1). */
export const MAX_ADMITTED = MAX_BASE + MAX_TEXT_NODES + MAX_TEXT_OVERFLOW;
/** Four messages for each document the admitted set may hold (513 since ED1, spec §9.4 « Bornes »). */
export const HOLD_COUNT = 4 * MAX_ADMITTED;
export const HOLD_BYTES = 8 * 1024 * 1024;
/** What a held message costs at least, so an empty one still counts against HOLD_BYTES. */
export const HOLD_FLOOR = 1024;
/** The largest frame (a lone held message may exceed HOLD_BYTES). */
const MAX_FRAME = 64 * 1024 * 1024;
/** What the hold charges for a message. */
function holdCost(m: Message): number {
  return Math.max(m.data?.byteLength ?? 0, HOLD_FLOOR);
}
/** What becomes of a held message for a document: delivered, refused, or kept for later. */
export type Verdict = "deliver" | "refuse" | "keep";
/** Per authenticated peer budgets and cooldowns outlive link resets. */
export class Admission {
  #peers = new Map<string, Peer>();
  #cooldowns = new Map<string, { until: number; delay: number }>();

  #members = new Set<string>();
  /** Replace the signed member device set; departure also erases cooldowns. */
  setMembers(members: Iterable<string>): void {
    this.#members = new Set(members);
    for (const id of this.#peers.keys()) {
      if (!this.#members.has(id)) {
        this.#peers.delete(id);
        this.#cooldowns.delete(id);
      }
    }
  }

  #count = 0;
  constructor(
    private now: () => number = () => performance.now(),
    private sessionId = "admission",
  ) {}
  #peer(id: string): Peer | undefined {
    if (!this.#members.has(id)) return;
    let p = this.#peers.get(id);
    if (!p) {
      p = {
        ephemeral: { tokens: 128, at: this.now() },
        arrive: { tokens: 3, at: this.now() },
        want: { tokens: WANTS_PER_PERIOD, at: this.now() },
        waits: new Map(),
        waitDocs: new Map(),
        count: 0,
        queue: [],
        bytes: 0,
        perDoc: new Map(),
      };
      this.#peers.set(id, p);
    }
    return p;
  }
  #take(b: Bucket, max: number, rate: number): boolean {
    const n = this.now();
    b.tokens = Math.min(max, b.tokens + (n - b.at) * rate);
    b.at = n;
    if (b.tokens < 1) return false;
    b.tokens--;
    return true;
  }
  retryAfter(id: string): number {
    return Math.max(0, (this.#cooldowns.get(id)?.until ?? 0) - this.now());
  }
  blocked(id: string): boolean {
    return (this.#cooldowns.get(id)?.until ?? 0) > this.now();
  }
  forget(id: string): void {
    const p = this.#peers.get(id);
    if (!p) return;
    p.pending = undefined;
    this.reset(id);
  }
  #empty(p: Peer): void {
    p.queue = [];
    p.bytes = 0;
    p.perDoc.clear();
    p.waits.clear();
    p.waitDocs.clear();
  }
  /** Makes a held message wait until `deadline`, unless it already does (the first deadline stands). */
  #startWait(p: Peer, msg: Message, deadline: number): void {
    if (p.waits.has(msg)) return;
    p.waits.set(msg, deadline);
    const doc = msg.documentId ?? "";
    p.waitDocs.set(doc, (p.waitDocs.get(doc) ?? 0) + 1);
  }
  /** A held message waits no more (it left the queue). */
  #endWait(p: Peer, msg: Message): void {
    if (!p.waits.delete(msg)) return;
    const doc = msg.documentId ?? "";
    const left = (p.waitDocs.get(doc) ?? 1) - 1;
    if (left > 0) p.waitDocs.set(doc, left);
    else p.waitDocs.delete(doc);
  }
  clearQueues(): void {
    for (const p of this.#peers.values()) this.#empty(p);
  }
  ephemeral(id: string, msg: Message): Message | undefined {
    const p = this.#peer(id);
    if (!p) return;
    const m = msg as Message & { sessionId: string; count: number };
    if (p.session === m.sessionId && m.count <= p.count) return;
    if (!this.#take(p.ephemeral, 128, 0.064)) return;
    p.session = m.sessionId;
    p.count = m.count;
    return { ...msg, sessionId: this.sessionId, count: ++this.#count } as unknown as Message;
  }
  arrive(id: string, hs: unknown): boolean {
    if (this.blocked(id)) return false;
    const p = this.#peer(id);
    if (!p) return false;
    if (!this.#take(p.arrive, 3, 1 / 20000)) {
      p.pending = hs;
      return false;
    }
    p.pending = undefined;
    return true;
  }
  /** Whether an `arrive` the budget refused is still kept for a retry. */
  kept(id: string): boolean {
    return this.#peers.get(id)?.pending !== undefined;
  }
  pending(id: string): unknown {
    const p = this.#peers.get(id);
    if (!p?.pending || this.blocked(id) || !this.#take(p.arrive, 3, 1 / 20000)) return;
    const hs = p.pending;
    p.pending = undefined;
    return hs;
  }
  /** Forgets the peer's session and drops what it holds; whether it dropped any held message (§9.3). */
  reset(id: string): boolean {
    const p = this.#peers.get(id);
    if (!p) return false;
    const dropped = p.queue.length > 0;
    delete p.session;
    p.count = 0;
    this.#empty(p);
    return dropped;
  }
  /**
   * Holds a message for a document (AH-3): at most HOLD_PER_DOC per document, HOLD_COUNT and
   * HOLD_BYTES per peer, each message charged at least HOLD_FLOOR. Past a bound the queue is
   * emptied and the peer enters the doubling cooldown (30 s to 600 s); the answer is then false.
   * With `deadline`, the message waits for its coverage until then (see {@link wait}).
   */
  hold(id: string, msg: Message, deadline?: number): boolean {
    if (this.blocked(id)) return false;
    const p = this.#peer(id);
    if (!p) return false;
    const doc = msg.documentId ?? "";
    const cost = holdCost(msg);
    const perDoc = p.perDoc.get(doc) ?? 0;
    if (
      perDoc >= HOLD_PER_DOC ||
      p.queue.length >= HOLD_COUNT ||
      (p.queue.length > 0 && p.bytes + cost > HOLD_BYTES) ||
      // A lone message above the frame limit resets at once; smaller ones count against the byte bound.
      (msg.data?.byteLength ?? 0) > MAX_FRAME
    ) {
      this.#empty(p);
      const delay = Math.min(600000, (this.#cooldowns.get(id)?.delay ?? 15000) * 2);
      // Every cooldown belongs to a member and is pruned on departure.
      this.#cooldowns.set(id, { until: this.now() + delay, delay });
      return false;
    }
    p.queue.push(msg);
    p.bytes += cost;
    p.perDoc.set(doc, perDoc + 1);
    if (deadline !== undefined) this.#startWait(p, msg, deadline);
    return true;
  }
  /**
   * Makes a held message wait for its coverage until `deadline`, unless it already does: the first
   * deadline stands, so a message re-judged at each attestation never lives longer than 30 s.
   */
  wait(id: string, msg: Message, deadline: number): void {
    const p = this.#peers.get(id);
    if (p) this.#startWait(p, msg, deadline);
  }
  /** The deadline of a held message that waits for its coverage. */
  waitOf(id: string, msg: Message): number | undefined {
    return this.#peers.get(id)?.waits.get(msg);
  }
  /** Whether a message of the peer for the document waits for its coverage. */
  waits(id: string, doc: string): boolean {
    return (this.#peers.get(id)?.waitDocs.get(doc) ?? 0) > 0;
  }
  /** Whether any message of the peer waits for its coverage. */
  hasWaits(id: string): boolean {
    return (this.#peers.get(id)?.waitDocs.size ?? 0) > 0;
  }
  /** The peers that have a message waiting for its coverage past `now`. */
  expired(now: number): string[] {
    const out: string[] = [];
    for (const [id, p] of this.#peers) {
      for (const d of p.waits.values()) {
        if (d <= now) {
          out.push(id);
          break;
        }
      }
    }
    return out;
  }
  /** The earliest deadline of a message waiting for its coverage, or Infinity. */
  firstDeadline(): number {
    let first = Number.POSITIVE_INFINITY;
    for (const p of this.#peers.values())
      for (const d of p.waits.values()) first = Math.min(first, d);
    return first;
  }
  /** The peers that have a message waiting for its coverage for the document. */
  waitingFor(doc: string): string[] {
    const out: string[] = [];
    for (const [id, p] of this.#peers) if (p.waitDocs.has(doc)) out.push(id);
    return out;
  }
  /** Pays one of the peer's ATTEST_WANT tokens: at most 64 per 15 s (spec §16.1). */
  takeWant(id: string): boolean {
    const p = this.#peer(id);
    return (
      p !== undefined && this.#take(p.want, WANTS_PER_PERIOD, WANTS_PER_PERIOD / WANT_PERIOD_MS)
    );
  }
  held(id: string): number {
    return this.#peers.get(id)?.queue.length ?? 0;
  }
  /** Whether a message of the peer for the document is held (AH-4). */
  holds(id: string, doc: string): boolean {
    return (this.#peers.get(id)?.perDoc.get(doc) ?? 0) > 0;
  }
  /**
   * Judges the peer's held messages in queue order (AH-2, AH-4): `judge` gives each message its
   * verdict, and the first message of a document that is kept keeps every later one of that
   * document, so the order of each document's messages is kept. What leaves the queue releases its
   * bytes; the messages to deliver and the refused ones come back in queue order.
   */
  drain(
    id: string,
    judge: (doc: string, msg: Message) => Verdict,
  ): { deliver: Message[]; refused: Message[] } {
    const out = { deliver: [] as Message[], refused: [] as Message[] };
    const p = this.#peers.get(id);
    if (!p) return out;
    const kept = new Set<string>();
    p.queue = p.queue.filter((m) => {
      const doc = m.documentId ?? "";
      const verdict = kept.has(doc) ? "keep" : judge(doc, m);
      if (verdict === "keep") {
        kept.add(doc);
        return true;
      }
      this.#endWait(p, m);
      (verdict === "deliver" ? out.deliver : out.refused).push(m);
      p.bytes -= holdCost(m);
      const left = (p.perDoc.get(doc) ?? 1) - 1;
      if (left > 0) p.perDoc.set(doc, left);
      else p.perDoc.delete(doc);
      return false;
    });
    return out;
  }
}

/** What the anchor check (ED-5) knows of a file document: its genesis actor and its genesis test. */
export interface FileAnchor {
  /** aF, hex: no change but the genesis may carry it. */
  actor: string;
  /** Whether a change with deps [] is this document's genesis (see store/genesis isFileGenesis). */
  isGenesis(
    change: Pick<A.ChangeMetadata, "actor" | "seq" | "startOp" | "time" | "deps" | "hash">,
  ): boolean;
}

/**
 * ED-5 (spec §9.4): whether the sync message `data` for a file document carries a rival genesis: a
 * change with deps [] that is not the document's genesis, or a change of the genesis actor (or of
 * an actor Automerge derives from it, see history/log authorActor) other than it. Such a message is refused whole (#rival-genesis), before coverage. It fails closed: a
 * change chunk that does not decode cannot be shown not to be a rival, so its message is refused
 * too. A message whose envelope does not decode carries no change; coverage drops it.
 */
export function rivalGenesis(data: Uint8Array, anchor: FileAnchor): boolean {
  let changes: Uint8Array[];
  try {
    changes = A.decodeSyncMessage(data).changes.flatMap(splitChunks);
  } catch {
    return false;
  }
  for (const chunk of changes) {
    let metas: A.ChangeMetadata[];
    try {
      metas = chunkChanges(chunk);
    } catch {
      return true;
    }
    for (const m of metas) {
      // One actor identity (round 3, B3): a change under an actor derived from aF is aF's, so
      // it is no less a rival than one under aF itself; the genesis alone is found by its hash.
      const c = { ...m, actor: authorActor(m.actor) };
      if ((c.deps.length === 0 || c.actor === anchor.actor) && !anchor.isGenesis(c)) return true;
    }
  }
  return false;
}
