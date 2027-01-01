import { next as A } from "@automerge/automerge";
import {
  type AutomergeUrl,
  type Message,
  NetworkAdapter,
  type PeerId,
  type PeerMetadata,
} from "@automerge/automerge-repo";
import { type CBORValue, encodeCBOR } from "@inkwell/protocol";
import {
  Admission,
  COVERAGE_WAIT_MS,
  type Context,
  type FileAnchor,
  type Handshake,
  parsePeerMessage,
  rivalGenesis,
  type Verdict,
  WANT_PERIOD_MS,
} from "./admission";
import { Coverage } from "./coverage";
import {
  decodeEnvelope,
  decodeHeads,
  decodeLinks,
  decodeRoles,
  encodeEnvelope,
  encodeHeads,
  encodeWant,
  hexToBytes,
  Kind,
  MalformedEnvelope,
  type MemberRole,
  type PeerLink,
} from "./envelope";

/**
 * The part of the WebSocket API the adapter uses. The Wails `Stream("net")` object
 * implements it, and so do the test doubles.
 */
export interface SocketLike {
  binaryType: string;
  send(data: Uint8Array): void;
  close(): void;
  onopen: ((ev: Event) => unknown) | null;
  onclose: ((ev: Event) => unknown) | null;
  onmessage: ((ev: MessageEvent) => unknown) | null;
}

export interface AdapterOptions {
  admitted?: ReadonlySet<string> | ((id: string) => boolean);
  /**
   * Whether the admitted set is known (AH-5); until it is, a message for a document outside it is
   * held, then judged (AH-1, AH-2). Absent: always known.
   */
  known?: () => boolean;
  ready?: (id: string) => boolean;
  load?: (id: string) => void;
  /** Project document announced to peers (the host sets it; a joiner learns it). */
  projectUrl?: AutomergeUrl;
  /** Delay before reopening a socket that closed while connected. */
  reconnectDelayMs?: number;
  /** Diagnostics for dropped frames; never receives payload bytes. */
  onDrop?: (reason: string) => void;
  /** The anchor of a file document (ED-5); undefined for any other document. */
  fileAnchor?: (documentId: string) => FileAnchor | undefined;
  /**
   * How long a message that no attestation covers waits before it is refused (spec §9.4 step 3);
   * 30 s. Simulated networks shorten it, the rule is the refusal, not the delay.
   */
  coverageWaitMs?: number;
}

/** A history-request goes to the delivering peer at the refusal, then every 60 s until it answers (rule H). */
const HISTORY_EVERY_MS = 60_000;
/** The page size a history-request names: fixed in this version (spec §9.6). */
const HISTORY_MAX = 4194304;
/** A want blocked by the sending cap, or a deadline that cannot be met, is tried again after this. */
const RETRY_MS = 250;
/** What a refusal noted by rule H remembers: the pair, and when its next history-request is due. */
type Refusal = { peer: PeerId; doc: string; next: number };
/** A pair that waits for its coverage: when its next ATTEST_WANT is due. */
type Want = { peer: PeerId; doc: string; due: number };
/** §5.5: a writer or an admin the signed list names, not suspended. */
export const mayWrite = (m: MemberRole | undefined): boolean =>
  m !== undefined && m.role !== "reader" && !m.suspended;
const pairKey = (peer: string, doc: string) => `${peer}\u0000${doc}`;

/**
 * An automerge-repo NetworkAdapter over the Wails bridge (ADR 0009). Go routes
 * opaque frames between machines; the repo handshake (arrive/welcome) travels
 * inside the payloads, so a peer becomes a candidate only once its repo answers.
 *
 * It also enforces who may write (ADR 0018). Before a sync message whose heads
 * changed it asks Go to sign them (`Attest`, on the same stream, so the order is
 * kept all the way to the other peers); and it lets a received sync message through
 * only for the changes that the heads attested by current writers cover (see
 * {@link Coverage}). What a reader forges therefore never reaches the Repo.
 */
export class WailsNetworkAdapter extends NetworkAdapter {
  #open: () => SocketLike;
  #socket: SocketLike | undefined;
  #opts: AdapterOptions;
  #projectUrl: AutomergeUrl | undefined;
  #announced = new Set<PeerId>();
  #projects = new Map<PeerId, AutomergeUrl>();
  #projectListeners: ((url: AutomergeUrl, peer: PeerId) => void)[] = [];
  #ready = false;
  #resolveReady: () => void = () => {};
  #readyPromise = new Promise<void>((resolve) => {
    this.#resolveReady = resolve;
  });
  #closed = false;
  #presenceBarriers = new Map<number, (sent: boolean) => void>();
  #dropCounts = new Map<string, number>();
  get admissionDrops(): ReadonlyMap<string, number> {
    return this.#dropCounts;
  }
  #drop(reason: string): void {
    this.#dropCounts.set(reason, (this.#dropCounts.get(reason) ?? 0) + 1);
    this.#opts.onDrop?.(reason);
  }
  #coverage = new Coverage();
  // The arrive budget and the cooldowns count on the monotonic clock (§9.3): a wall clock stepped back would
  // leave their tokens negative, and every `arrive` of the peer waiting.
  #admission = new Admission(() => performance.now(), Math.random().toString(36).slice(2, 15));
  /** Per (peer, document) that waits for its coverage: when the next ATTEST_WANT is due (spec §6.2). */
  #wants = new Map<string, Want>();
  /** Rule H's noted refusals, until the peer answers: the history-request is repeated every 60 s. */
  #refusals = new Map<string, Refusal>();
  #timer: ReturnType<typeof setTimeout> | undefined;
  /** When `#timer` fires, so that `#pump` re-arms it only when the next due time changes. */
  #timerAt = Number.NaN;
  #pendingTimers = new Map<PeerId, ReturnType<typeof setTimeout>>();

  /**
   * A new epoch (a new root): what is held and what was heard concerned the old one (SI1-A), and
   * the sync session with each announced peer starts over as a re-arrival (AH-6), so a document
   * both already hold with equal heads is offered again. The project is set before.
   */
  scopeChanged(): void {
    this.#admission.clearQueues();
    this.#settle();
    // Each restart forgets what was heard from its peer (#gone); heads are only ever heard from an
    // announced peer, so nothing heard survives the new epoch.
    for (const peer of [...this.#announced]) this.#restart(peer);
    this.#notifySync();
  }
  /** The repo forgets its sync state with the peer, which is asked to arrive again. */
  #restart(peer: PeerId): void {
    // An own restart supersedes a kept arrive (§9.3; model NoSilentLoss, OwnRestart): our arrive ends the peer's
    // epoch after it, so its retry would only end a second one. Announced, the peer runs no cooldown: the timer is
    // the retry's.
    this.#admission.forget(peer);
    clearTimeout(this.#pendingTimers.get(peer));
    this.#pendingTimers.delete(peer);
    this.#announced.delete(peer);
    this.#gone(peer);
    this.#sendHandshake(peer, "arrive");
  }
  /** Judges every held message that is decidable now (AH-2). */
  drain(): void {
    for (const peer of [...this.#announced]) this.#judge(peer);
  }
  /**
   * Delivers or refuses, in order, the peer's held messages that are decidable — only those of
   * `doc` when given — and keeps the others (AH-2, AH-4). A message that no attestation covers yet
   * is kept, for 30 s from its first judgement (§9.4 step 3); its deadline passed, or the peer
   * revoked (`force`), the uncovered changes are refused and the others go through.
   */
  #judge(peer: PeerId, doc?: string, force?: "revoked"): void {
    const now = Date.now();
    const checked = new Map<Message, Message | undefined>();
    const { deliver, refused } = this.#admission.drain(peer, (d, m) => {
      if (doc !== undefined && d !== doc) return "keep";
      const verdict = this.#verdict(d);
      if (verdict !== "deliver" || !coverable(m)) return verdict;
      const deadline = this.#admission.waitOf(peer, m);
      const final =
        deadline === undefined ? undefined : (force ?? (deadline <= now ? "expired" : undefined));
      const out = this.#enforce(m, final);
      if (out === "uncovered") {
        this.#admission.wait(peer, m, now + this.#coverageWait());
        this.#waiting(peer, d);
        return "keep";
      }
      checked.set(m, out);
      return "deliver";
    });
    for (const _ of refused) this.#drop("not admitted");
    for (const msg of deliver) this.#deliver(msg, checked);
    this.#settle();
  }
  #verdict(doc: string): Verdict {
    if (!this.#admits(doc)) return this.#known() ? "refuse" : "keep";
    return this.#isReady(doc) ? "deliver" : "keep";
  }
  #admits(doc: string): boolean {
    const admitted = this.#opts.admitted;
    if (typeof admitted === "function") return admitted(doc);
    return admitted?.has(doc) ?? false;
  }
  #known(): boolean {
    return this.#opts.known?.() ?? true;
  }
  #isReady(doc: string): boolean {
    return this.#opts.ready?.(doc) ?? true;
  }

  /** Waits for Go's outbound handoff of the earlier frames on this net stream. */
  async flushPresence(attempt: number, signal: AbortSignal): Promise<void> {
    const socket = this.#socket;
    if (!socket || !this.#ready) throw new Error("presence stream unavailable");
    const token = new Uint8Array(5);
    new DataView(token.buffer).setUint32(1, attempt);
    let aborted = () => {};
    const sent = await new Promise<boolean>((resolve, reject) => {
      aborted = () => resolve(false);
      this.#presenceBarriers.set(attempt, resolve);
      try {
        signal.throwIfAborted();
        signal.addEventListener("abort", aborted, { once: true });
        socket.send(token);
      } catch (error) {
        reject(error);
      }
    }).finally(() => {
      this.#presenceBarriers.delete(attempt);
      signal.removeEventListener("abort", aborted);
    });
    signal.throwIfAborted();
    if (!sent) throw new Error("presence handoff unconfirmed");
  }
  /** Heads of the last sync message sent for each document. */
  #lastHeads = new Map<string, string[]>();
  /** Heads of the last attestation asked for each document. */
  #attested = new Map<string, string[]>();
  #sealed = false;
  #sealedListeners: (() => void)[] = [];
  #roles = new Map<string, MemberRole>();
  #roleListeners: (() => void)[] = [];
  #linkListeners: ((links: PeerLink[]) => void)[] = [];
  /** Sync messages written to / accepted from each peer, over the life of this adapter. */
  #syncSent = new Map<string, number>();
  #syncRecv = new Map<string, number>();
  /**
   * Per announced peer and document shared with it: the heads of the last sync message heard from
   * the peer, null while none came (the sync indicator, SI1). Cleared when the peer goes.
   */
  #heard = new Map<string, Map<string, string[] | null>>();
  /** The announced peers a change of whom was refused in this session, for want of a current writer's attestation. */
  #cut = new Set<PeerId>();
  /** This device attested new heads while it might not write: what it sent then was refused, now or from memory. */
  #unheard = false;
  #syncListeners: (() => void)[] = [];

  constructor(open: () => SocketLike, opts: AdapterOptions = {}) {
    super();
    this.#open = open;
    this.#opts = opts;
    this.#projectUrl = opts.projectUrl;
  }

  isReady(): boolean {
    return this.#ready;
  }

  whenReady(): Promise<void> {
    return this.#readyPromise;
  }

  /** The signers whose attestations this page holds, for diagnostics. */
  get attestedSigners(): string[] {
    return this.#coverage.signers;
  }

  /** What write enforcement did so far: changes removed, messages dropped. */
  get coverageStats(): Readonly<Coverage["stats"]> {
    return this.#coverage.stats;
  }

  /**
   * True once Go reported that the member list is full ("liste de membres saturée —
   * créez un nouveau projet"): this device signs no more, so edits stop reaching
   * the others.
   */
  get sealed(): boolean {
    return this.#sealed;
  }

  /** Calls cb when the member list is reported full (at once if it already was). */
  onSealed(cb: () => void): void {
    this.#sealedListeners.push(cb);
    if (this.#sealed) cb();
  }

  /**
   * The role of a device in the member list that Go signed, undefined for a device it does not
   * list (or before Go has said anything). Anything that depends on rights asks here.
   */
  roleOf(peer: string): MemberRole | undefined {
    return this.#roles.get(peer);
  }

  /** Calls cb whenever Go reports the roles of the members (when they change). */
  onRoles(cb: () => void): void {
    this.#roleListeners.push(cb);
  }

  /**
   * How many automerge-repo sync messages ("sync" and "request", the two that carry sync data)
   * were written to and accepted from a peer. Cumulative since the adapter was built, not reset
   * at PeerUp: the e2e clauses (NI-4 C4, C5) take differences of two readings, which a reset
   * would turn negative; a peer never met reads 0.
   */
  syncCounts(peer: string): { sent: number; recv: number } {
    return { sent: this.#syncSent.get(peer) ?? 0, recv: this.#syncRecv.get(peer) ?? 0 };
  }

  /** The peers announced to the repo, in announcement order. */
  announcedPeers(): readonly string[] {
    return [...this.#announced];
  }

  /**
   * Per document shared with the peer: the heads of the last sync message heard from it, decoded
   * before write enforcement (so changes the coverage filter strips still count as known), or null
   * while none came since it was announced. Empty for a peer that is not announced.
   */
  heardHeads(peer: string): ReadonlyMap<string, readonly string[] | null> {
    return this.#heard.get(peer) ?? new Map();
  }

  /** Calls cb whenever the heads heard from, or the documents shared with, a peer change. */
  onSync(cb: () => void): void {
    this.#syncListeners.push(cb);
  }

  /** Calls cb with the state of the links whenever Go reports it (Links, kind 20). */
  onLinks(cb: (links: PeerLink[]) => void): void {
    this.#linkListeners.push(cb);
  }

  /** Calls cb whenever a peer announces its project. */
  onProject(cb: (url: AutomergeUrl, peer: PeerId) => void): () => void {
    this.#projectListeners.push(cb);
    return () => {
      this.#projectListeners = this.#projectListeners.filter((listener) => listener !== cb);
    };
  }

  /** The project a connected peer announced, if any. */
  projectOf(peer: PeerId): AutomergeUrl | undefined {
    return this.#projects.get(peer);
  }

  /** Sets the project announced to peers met from now on. */
  setProject(url: AutomergeUrl): void {
    this.#projectUrl = url;
  }

  connect(peerId: PeerId, peerMetadata?: PeerMetadata): void {
    this.peerId = peerId;
    this.peerMetadata = peerMetadata ?? {};
    this.#closed = false;
    this.#dial();
  }

  send(message: Message): void {
    if (message.type === "ephemeral" && message.senderId !== this.peerId) return;
    this.#attest(message);
    this.#sendTo(message.targetId, message);
  }

  disconnect(): void {
    this.#closed = true;
    clearTimeout(this.#timer);
    this.#timer = undefined;
    this.#socket?.close();
    this.#socket = undefined;
    this.#disconnectAll();
    this.emit("close");
  }

  /** Every announced peer is gone with the link: the repo forgets its sync state with them. */
  #disconnectAll(): void {
    for (const finish of this.#presenceBarriers.values()) finish(false);
    for (const peerId of this.#announced) this.#gone(peerId);
    for (const peer of this.#announced) this.#admission.forget(peer);
    for (const timer of this.#pendingTimers.values()) clearTimeout(timer);
    this.#pendingTimers.clear();
    this.#announced.clear();
    this.#refusals.clear();
    this.#settle();
  }

  #dial(): void {
    const socket = this.#open();
    socket.binaryType = "arraybuffer";
    socket.onopen = () => {
      this.#ready = true;
      this.#resolveReady();
    };
    socket.onmessage = (ev) => this.#receive(new Uint8Array(ev.data as ArrayBuffer));
    socket.onclose = () => {
      if (this.#socket !== socket) return;
      this.#ready = false;
      this.#disconnectAll();
      if (!this.#closed) setTimeout(() => this.#dial(), this.#opts.reconnectDelayMs ?? 500);
    };
    this.#socket = socket;
  }

  #receive(frame: Uint8Array): void {
    if ((frame.length === 5 || frame.length === 6) && frame[0] === 0) {
      const attempt = new DataView(frame.buffer, frame.byteOffset, frame.byteLength).getUint32(1);
      this.#presenceBarriers.get(attempt)?.(frame.length === 5);
      return;
    }
    let env: ReturnType<typeof decodeEnvelope>;
    try {
      env = decodeEnvelope(frame);
    } catch (err) {
      this.#drop(err instanceof MalformedEnvelope ? err.message : "undecodable frame");
      return;
    }
    const peer = env.peer as PeerId;
    switch (env.kind) {
      case Kind.PeerUp:
        if (!this.#member(peer)) return;
        if (this.#admission.blocked(peer)) this.#scheduleReset(peer);
        else this.#sendHandshake(peer, "arrive");
        return;
      case Kind.PeerDown:
        this.#disconnectPeer(peer);
        return;
      case Kind.Message:
        if (!this.#member(peer)) return;
        this.#receiveMessage(peer, env.payload);
        return;
      case Kind.Attested:
        this.#receiveAttested(peer, env.payload);
        return;
      case Kind.Revoked:
        this.#coverage.revoked(peer);
        // Review point 1 of NI2a: what the revoked device delivered and still waits is refused at once.
        if (this.#admission.hasWaits(peer)) this.#judge(peer, undefined, "revoked");
        this.#reattest();
        return;
      case Kind.Roles:
        this.#receiveRoles(env.payload);
        return;
      case Kind.Links:
        this.#receiveLinks(env.payload);
        return;
      case Kind.Sealed:
        this.#sealed = true;
        for (const cb of this.#sealedListeners) cb();
        return;
    }
  }

  #receiveLinks(payload: Uint8Array): void {
    let links: PeerLink[];
    try {
      links = decodeLinks(payload);
    } catch {
      this.#drop("undecodable links");
      return;
    }
    for (const cb of this.#linkListeners) cb(links);
  }

  #receiveRoles(payload: Uint8Array): void {
    const before = this.#roles;
    try {
      this.#roles = new Map(decodeRoles(payload).map((m) => [m.peer, m]));
    } catch {
      this.#drop("undecodable roles");
      return;
    }
    const members = [...this.#roles.values()]
      .filter((m) => !m.suspended && !this.#roles.get(this.peerId ?? "")?.suspended)
      .map((m) => m.peer);
    const memberSet = new Set(members);
    for (const peer of new Set([...this.#announced, ...this.#pendingTimers.keys()])) {
      if (!memberSet.has(peer)) this.#disconnectPeer(peer);
    }
    this.#admission.setMembers(members);
    this.#regained(before);
    for (const cb of this.#roleListeners) cb();
  }

  /**
   * §5.5, §9.4: a device may write again. What was refused for want of its right is never sent again in the same
   * session (`sentHashes`): the refusals are forgotten, and the session starts over with each peer a message of whom
   * was cut. This device's own heads are attested again: Go refused them meanwhile; if it changed something without the
   * right, it starts every session over, for the others may have given up waiting before it heard.
   */
  #regained(before: ReadonlyMap<string, MemberRole>): void {
    const back = [...this.#roles.values()].filter(
      (m) => mayWrite(m) && !mayWrite(before.get(m.peer)),
    );
    if (back.length === 0) return;
    const mine = back.some((m) => m.peer === this.peerId);
    if (mine) this.#reattest();
    this.#coverage.regained();
    // `#cut` holds announced peers only (one that leaves is forgotten, `#gone`) and a restart takes its peer off it.
    for (const peer of [...(mine && this.#unheard ? this.#announced : this.#cut)])
      this.#restart(peer);
    if (mine) this.#unheard = false;
  }

  #member(peer: string): boolean {
    const role = this.#roles.get(peer);
    return role !== undefined && !role.suspended && !this.#roles.get(this.peerId ?? "")?.suspended;
  }

  #disconnectPeer(peer: PeerId): void {
    this.#admission.forget(peer);
    for (const [key, r] of this.#refusals) if (r.peer === peer) this.#refusals.delete(key);
    this.#settle();
    clearTimeout(this.#pendingTimers.get(peer));
    this.#pendingTimers.delete(peer);
    this.#coverage.forgetPeer(peer);
    this.#projects.delete(peer);
    if (this.#announced.delete(peer)) this.#gone(peer);
  }

  /** The repo forgets its sync state with the peer, and so do we (heads heard, SI1). */
  #gone(peerId: PeerId): void {
    this.#heard.delete(peerId);
    this.#cut.delete(peerId);
    this.emit("peer-disconnected", { peerId });
    this.#notifySync();
  }

  #notifySync(): void {
    for (const cb of this.#syncListeners) cb();
  }

  #receiveAttested(signer: string, payload: Uint8Array): void {
    try {
      const { doc, heads } = decodeHeads(payload);
      this.#coverage.attested(signer, doc, heads);
      // §6.2 « Réconciliation »: each attestation received judges again what waits for the document.
      for (const peer of this.#admission.waitingFor(doc)) this.#judge(peer as PeerId, doc);
    } catch {
      this.#drop("undecodable attestation");
    }
  }

  /**
   * Asks Go to sign the heads of the sync message about to go out, unless they are
   * the ones last attested. Go gossips the attestation before relaying the message.
   */
  #attest(message: Message): void {
    const { type, documentId, data } = message;
    if ((type !== "sync" && type !== "request") || !documentId || !data) return;
    let heads: string[];
    try {
      heads = [...A.decodeSyncMessage(data).heads].sort();
    } catch {
      return; // the other side will not make sense of it either
    }
    if (heads.length === 0) return;
    this.#lastHeads.set(documentId, heads);
    if (sameHeads(this.#attested.get(documentId), heads)) return;
    if (!mayWrite(this.#roles.get(this.peerId ?? ""))) this.#unheard = true;
    this.#sendAttest(documentId, heads);
  }

  /** After a revocation every writer vouches again for what it holds. */
  #reattest(): void {
    for (const [doc, heads] of this.#lastHeads) this.#sendAttest(doc, heads);
  }

  #sendAttest(doc: string, heads: string[]): void {
    const socket = this.#socket;
    if (!socket || !this.peerId) return;
    let frame: Uint8Array;
    try {
      frame = encodeEnvelope({
        kind: Kind.Attest,
        peer: this.peerId,
        payload: encodeHeads({ doc, heads }),
      });
    } catch {
      this.#drop("heads cannot be attested"); // e.g. more than 64 heads
      return;
    }
    socket.send(frame);
    this.#attested.set(doc, heads);
  }

  #receiveMessage(from: PeerId, payload: Uint8Array): void {
    const admitted = this.#opts.admitted;
    const admittedSet = admitted instanceof Set ? admitted : new Set();
    const admittedFn = typeof admitted === "function" ? admitted : undefined;
    const ctx: Context = {
      from,
      me: this.peerId ?? "",
      announced: this.#announced.has(from),
      admitted: admittedSet,
      known: this.#known(),
    };
    if (admittedFn) ctx.admittedFn = admittedFn;
    const parsed = parsePeerMessage(payload, ctx);
    if (!parsed) {
      this.#drop("invalid peer message");
      return;
    }
    if (this.#admission.blocked(from)) {
      this.#drop("reset cooldown");
      return;
    }
    const msg = parsed.message;
    if (msg.type === "arrive" || msg.type === "welcome") {
      const hs = msg as Handshake;
      if (hs.type === "arrive" && !this.#admission.arrive(from, hs)) {
        this.#drop("re-arrive rate");
        this.#schedulePending(from);
        return;
      }
      this.#acceptHandshake(from, hs);
      return;
    }
    const message = msg as Message;
    if (message.type === "history-page") {
      // Rule H: a page, terminal or not, ends the noted refusal. Applying a page is §9.6's.
      if (message.documentId) this.#answered(from, message.documentId);
      return;
    }
    if (message.type === "ephemeral") {
      const rewritten = this.#admission.ephemeral(from, message);
      if (!rewritten) {
        this.#drop("ephemeral rate or count");
        return;
      }
      // Never held: a cursor for a document still loading is dropped (its rate budget is already spent).
      if (!message.documentId || this.#isReady(message.documentId)) this.#deliver(rewritten);
      return;
    }
    const doc = message.documentId;
    if (!doc) {
      this.#deliver(message);
      return;
    }
    // AH-4: the pair's decidable held messages go first, in order; the frame then waits behind
    // any still held, as an undecided one or one for a document not ready does.
    if (this.#admission.holds(from, doc)) this.#judge(from, doc);
    if (parsed.undecided || this.#admission.holds(from, doc) || !this.#isReady(doc)) {
      this.#hold(from, message, !parsed.undecided);
      return;
    }
    this.#deliver(message);
  }

  /** Holds a message; past the hold's bounds the peer is reset with a cooldown (AH-3). */
  #hold(from: PeerId, message: Message, admitted: boolean, deadline?: number): void {
    if (!this.#admission.hold(from, message, deadline)) {
      this.#drop("hold queue overflow");
      clearTimeout(this.#pendingTimers.get(from));
      this.#pendingTimers.delete(from);
      this.#scheduleReset(from);
      if (this.#announced.delete(from)) this.#gone(from);
      this.#settle();
      return;
    }
    if (admitted && message.documentId) this.#opts.load?.(message.documentId);
    if (deadline !== undefined && message.documentId) this.#waiting(from, message.documentId);
  }

  #scheduleReset(from: PeerId): void {
    if (this.#pendingTimers.has(from)) return;
    this.#pendingTimers.set(
      from,
      setTimeout(() => {
        this.#pendingTimers.delete(from);
        // The timer is no proof the cooldown is over: the monotonic clock is coarsened and may read a hair behind
        // it (as in #schedulePending). Re-armed until it is, or the welcome would be dropped by the cooldown.
        if (this.#admission.blocked(from)) {
          this.#scheduleReset(from);
          return;
        }
        // §9.3: an `arrive` leaves only a side whose epoch has ended; a handshake accepted since the cooldown's
        // end opened one after all that was dropped, and an `arrive` from it would make the peer drop ours.
        if (!this.#announced.has(from)) this.#sendHandshake(from, "arrive");
      }, this.#admission.retryAfter(from)),
    );
  }

  /**
   * Retries the `arrive` the budget refused, once its token is back (§9.3). The retry is re-armed
   * while the `arrive` is kept: a timer that fires a hair before its token is back (the clock is
   * coarsened) must not forget it.
   */
  #schedulePending(from: PeerId): void {
    if (this.#pendingTimers.has(from)) return;
    this.#pendingTimers.set(
      from,
      setTimeout(() => {
        this.#pendingTimers.delete(from);
        const hs = this.#admission.pending(from) as Handshake | undefined;
        if (hs) this.#acceptHandshake(from, hs, true);
        else if (this.#admission.kept(from)) this.#schedulePending(from);
      }, 20000),
    );
  }

  /**
   * A handshake accepted from `from` (§9.3, P-18). Only an `arrive` ends the epoch of an announced peer (the
   * repo forgets its sync state) and is answered by a `welcome`; a `welcome` ends no epoch, is never answered,
   * and announces the peer if it is not yet. `late` is the retry of a kept `arrive`: if acceptance dropped held
   * messages of the peer, they were sent in an epoch the peer has already ended, so this side restarts its own
   * session instead of answering (the peer ends its epoch on that `arrive` and sends again).
   */
  #acceptHandshake(from: PeerId, hs: Handshake, late = false): void {
    const dropped = this.#admission.reset(from);
    const ends = hs.type === "arrive";
    if (ends && this.#announced.delete(from)) {
      this.#gone(from);
      this.#coverage.forgetPeer(from);
      this.#reattest();
    }
    if (ends && late && dropped) {
      this.#sendHandshake(from, "arrive");
      return;
    }
    if (ends) this.#sendHandshake(from, "welcome");
    this.#announce(from, hs);
  }

  /**
   * Hands a message to the repo: only then is it counted as received (AH-2). A message that no
   * attestation covers yet is held instead, with its 30 s deadline (§9.4 step 3). `checked` holds
   * what the judgement of the hold already made of a message.
   */
  #deliver(msg: Message, checked?: Map<Message, Message | undefined>): void {
    const out = checked?.has(msg) ? checked.get(msg) : this.#enforce(msg);
    if (out === "uncovered") {
      this.#hold(msg.senderId, msg, false, Date.now() + this.#coverageWait());
      return;
    }
    if (isSyncData(msg.type)) bump(this.#syncRecv, msg.senderId);
    this.#hear(msg);
    if (out) this.emit("message", out);
  }

  /** Records the heads of a sync message, before enforcement strips anything from it. */
  #hear(msg: Message): void {
    if (!msg.documentId || !this.#announced.has(msg.senderId)) return;
    const docs = this.#heard.get(msg.senderId) ?? new Map<string, string[] | null>();
    this.#heard.set(msg.senderId, docs);
    if (msg.type === "doc-unavailable") {
      if (docs.delete(msg.documentId)) this.#notifySync();
      return;
    }
    if (!isSyncData(msg.type) || !msg.data) return;
    try {
      docs.set(msg.documentId, [...A.decodeSyncMessage(msg.data).heads].sort());
    } catch {
      return; // undecodable: enforcement drops it
    }
    this.#notifySync();
  }

  /**
   * Keeps from a sync message only the changes that current writers' attestations
   * cover. Other messages (cursors, presence, ...) are not changes: readers may
   * send them. A change no attestation covers yet is not refused: the message is
   * "uncovered" and waits (§9.4 step 3). `final` ends the wait: the uncovered changes are
   * refused for good, counted under that reason, and a history-request goes to the peer
   * that delivered the message when the wait expired (rule H).
   */
  #enforce(msg: Message, final?: "expired" | "revoked"): Message | undefined | "uncovered" {
    if (msg.type !== "sync" && msg.type !== "request") return msg;
    // ED-5: a rival genesis of a file document is refused whole, before coverage.
    const anchor = msg.documentId && this.#opts.fileAnchor?.(msg.documentId);
    if (anchor && msg.data && rivalGenesis(msg.data, anchor)) {
      this.#drop("rival-genesis");
      return undefined;
    }
    const data =
      msg.documentId && msg.data
        ? this.#coverage.filter(msg.documentId, msg.senderId, msg.data, final !== undefined)
        : undefined;
    if (data === "uncovered") return "uncovered";
    if (data !== msg.data) this.#cut.add(msg.senderId); // at the end of a wait, or at once, from memory
    if (final === "expired" && msg.documentId) this.#refuse(msg.senderId, msg.documentId);
    if (!data) {
      this.#drop(final ? `coverage ${final}` : "sync message dropped");
      return undefined;
    }
    if (final && data !== msg.data) this.#drop(`coverage ${final}`);
    return data === msg.data ? msg : { ...msg, data };
  }

  // — The wait for a coverage: wants, refusals, history-requests (spec §6.2, §9.4 step 3, rule H) —

  #coverageWait(): number {
    return this.#opts.coverageWaitMs ?? COVERAGE_WAIT_MS;
  }

  /** A message of the pair waits for its coverage: the first one of the pair makes a want due at once. */
  #waiting(peer: PeerId, doc: string): void {
    const key = pairKey(peer, doc);
    if (!this.#wants.has(key)) this.#wants.set(key, { peer, doc, due: Date.now() });
    this.#pump();
  }

  /** Forgets the pairs that wait no more, then does what is due. */
  #settle(): void {
    for (const [key, w] of this.#wants) {
      if (!this.#admission.waits(w.peer, w.doc)) this.#wants.delete(key);
    }
    this.#pump();
  }

  /** The earliest deadline reached, or a want or a history-request due: the judge of the expired. */
  #onTimer(): void {
    this.#timer = undefined;
    for (const peer of this.#admission.expired(Date.now())) this.#judge(peer as PeerId);
    this.#pump();
  }

  /**
   * Sends the wants that are due, at most 64 per peer per 15 s, and the history-requests of the noted
   * refusals, then sets the timer for the next thing due.
   */
  #pump(): void {
    const now = Date.now();
    const capped = new Set<PeerId>(); // a peer that failed once has no token left in this pump
    for (const w of this.#wants.values()) {
      if (w.due > now || capped.has(w.peer)) continue;
      if (!this.#admission.takeWant(w.peer)) {
        capped.add(w.peer); // the cap: due still, tried again soon
        continue;
      }
      this.#sendWant(w.peer, w.doc);
      w.due = now + WANT_PERIOD_MS;
    }
    for (const r of this.#refusals.values()) {
      if (r.next > now) continue;
      r.next = now + HISTORY_EVERY_MS;
      this.#sendHistoryRequest(r.peer, r.doc);
    }
    // What is due and was not done (the cap, a deadline kept by another cause) waits a little.
    const later = (at: number) => (at <= now ? now + RETRY_MS : at);
    let at = Number.POSITIVE_INFINITY;
    for (const w of this.#wants.values()) at = Math.min(at, later(w.due));
    for (const r of this.#refusals.values()) at = Math.min(at, later(r.next));
    at = Math.min(at, later(this.#admission.firstDeadline()));
    if (this.#timer !== undefined && at === this.#timerAt) return;
    clearTimeout(this.#timer);
    this.#timerAt = at;
    this.#timer = Number.isFinite(at) ? setTimeout(() => this.#onTimer(), at - now) : undefined;
  }

  /** ATTEST_WANT(doc) to the peer that delivered the message that waits (Go caps and carries it). */
  #sendWant(peer: PeerId, doc: string): void {
    const socket = this.#socket;
    if (!socket) return;
    try {
      socket.send(encodeEnvelope({ kind: Kind.WantAttest, peer, payload: encodeWant(doc) }));
    } catch {
      this.#drop("want out of limits"); // a document of more than 64 bytes has no want
    }
  }

  /**
   * A message of the pair expired uncovered: the refusal is noted, and a history-request goes to the
   * peer at once, or as soon as 60 s have passed since the last one for the pair (rule H, §16.1).
   */
  #refuse(peer: PeerId, doc: string): void {
    const key = pairKey(peer, doc);
    const noted = this.#refusals.get(key);
    const now = Date.now();
    this.#refusals.set(key, { peer, doc, next: Math.max(now, noted?.next ?? now) });
  }

  /** The peer answered with a page: the refusal is no longer noted. */
  #answered(peer: PeerId, doc: string): void {
    if (this.#refusals.delete(pairKey(peer, doc))) this.#pump();
  }

  /** history-request {documentId, have, max}: `have` is the heads we sent last for the document (spec §9.6). */
  #sendHistoryRequest(peer: PeerId, doc: string): void {
    if (!this.peerId) return;
    const have = (this.#lastHeads.get(doc) ?? []).map(hexToBytes);
    this.#sendTo(peer, {
      type: "history-request",
      senderId: this.peerId,
      targetId: peer,
      documentId: doc,
      have,
      max: HISTORY_MAX,
    } as unknown as Message);
  }

  #sendHandshake(to: PeerId, type: Handshake["type"]): void {
    if (!this.peerId) return;
    const hs: Handshake = {
      type,
      senderId: this.peerId,
      targetId: to,
      peerMetadata: { isEphemeral: true },
      ...(this.#projectUrl ? { projectUrl: this.#projectUrl } : {}),
    };
    this.#sendTo(to, hs);
  }

  #announce(peer: PeerId, hs: Handshake): void {
    if (hs.projectUrl) {
      this.#projects.set(peer, hs.projectUrl);
      for (const cb of this.#projectListeners) cb(hs.projectUrl, peer);
    }
    if (this.#announced.has(peer)) return;
    this.#announced.add(peer);
    this.emit("peer-candidate", { peerId: peer, peerMetadata: { isEphemeral: true } });
  }

  /** A sync message went to the peer for this document: it is now one we sync with it. */
  #shared(peer: PeerId, doc: string | undefined): void {
    const docs = this.#heard.get(peer) ?? new Map<string, string[] | null>();
    if (!doc || !this.#announced.has(peer) || docs.has(doc)) return;
    // A document outside the scope is never answered (the peer drops it): it would keep the
    // indicator on « checking » for good (the old root is still synced right after a join).
    const scope = this.#opts.admitted;
    if (scope && !(typeof scope === "function" ? scope(doc) : scope.has(doc))) return;
    docs.set(doc, null);
    this.#heard.set(peer, docs);
    this.#notifySync();
  }

  #sendTo(to: PeerId, value: Handshake | Message): void {
    const socket = this.#socket;
    if (!socket || !this.#member(to)) return;
    // OB-2: Go tells the two classes apart by the kind, never by looking inside the payload.
    const kind = value.type === "ephemeral" ? Kind.Presence : Kind.Message;
    socket.send(encodeEnvelope({ kind, peer: to, payload: encodeCBOR(value as CBORValue) }));
    if (isSyncData(value.type)) {
      bump(this.#syncSent, to);
      this.#shared(to, (value as Message).documentId);
    }
  }
}

const isSyncData = (type: string | undefined) => type === "sync" || type === "request";
const bump = (counts: Map<string, number>, peer: string) =>
  counts.set(peer, (counts.get(peer) ?? 0) + 1);

function sameHeads(a: string[] | undefined, b: string[]): boolean {
  return a !== undefined && a.length === b.length && a.every((h, i) => h === b[i]);
}

/** Whether a message brings changes that coverage judges. */
const coverable = (m: Message) =>
  (m.type === "sync" || m.type === "request") && !!m.documentId && !!m.data;
