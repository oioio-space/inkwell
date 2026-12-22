import { toHex } from "@inkwell/protocol";
import type { SocketLike } from "../net/WailsNetworkAdapter";
import { Eol, encodeFileInfo, encodeFileList, type FileInfo, type ProjectFile } from "./files";
import {
  decodeRequest,
  decodeWriteAt,
  type Entry,
  encodeKeys,
  encodeRange,
  encodeResponse,
  Op,
  REASON_LEAVING,
  Status,
  validComponent,
} from "./protocol";
import { decodeReferenced } from "./tree";

const textEncoder = new TextEncoder();

/**
 * An in-memory stand-in for the Go side of the `store` stream, for tests: it speaks the wire
 * protocol (answering one request at a time, in order) over a plain map, the way
 * internal/store and internal/project do.
 */
export class FakeGoStore {
  readonly values = new Map<string, Uint8Array>();
  readonly files = new Map<string, Uint8Array>();
  readonly acknowledged: string[] = [];
  /** The sync point recorded with each file's hash, by name. */
  readonly points = new Map<string, Uint8Array>();
  /** Names refused by writeProjection, as Go does for a file edited outside Inkwell. */
  readonly locked = new Set<string>();
  /** Keys (joined by "/") that load as damaged and unrecoverable. */
  readonly corrupt = new Set<string>();
  /** How each file is stored on disk, when not UTF-8 with LF (see FileInfo). */
  readonly info = new Map<string, FileInfo>();
  /** Files that are binary: reading them answers Binary. */
  readonly binary = new Set<string>();
  /** Files with invalid UTF-8, by 1-based line of the first bad byte. */
  readonly invalidText = new Map<string, number>();
  /** What PutBlob answers for a file, by path (FM1b BN-3): a status and its payload. Absent: NotFound. */
  readonly blobAnswers = new Map<string, [Status, Uint8Array]>();
  /** The hashes of the last Referenced request (FM1b BN-3). */
  referenced: Uint8Array[] = [];
  /** True once the session is leaving: every request is refused with that reason (rule N-16). */
  leaving = false;
  /** True while requests are read but not answered, as when Go's drain ends the stream first. */
  held = false;
  /**
   * True while requests are read and kept, unanswered, until {@link answerParked} answers them one by one (WC1h): unlike
   * {@link held}, a parked request can still succeed or fail on its own, while the others wait.
   */
  parking = false;
  readonly #parked: ((answer?: [Status, Uint8Array]) => void)[] = [];
  /** Every request received, in order: [op, key joined by "/"]. */
  readonly log: [number, string][] = [];
  /** The data of every request received, in the order of {@link log}. */
  readonly data: Uint8Array[] = [];
  /** What BlobState answers, by path (FM1b BN-5): the payload, state byte then SHA-256. Absent: NotFound. */
  readonly blobStates = new Map<string, Uint8Array>();
  /** What UndoAside answers, by path (FM1b-2d BN-11): a status and its payload. Absent: an error, Go's refusal. */
  readonly undoAnswers = new Map<string, [Status, Uint8Array]>();
  /** What ReviveBlob answers, by hash (hex; FM1b-5 BN-13): the stored size. Absent: NotFound. */
  readonly revived = new Map<string, number>();
  /** The hashes (hex) BlobsHeld says the store holds (FM1b-5 BN-12). */
  readonly heldBlobs = new Set<string>();
  #seq = 0;
  #sockets = new Set<FakeSocket>();

  /** Opens a connection, like `Stream("store")`. */
  socket(): SocketLike {
    const s = new FakeSocket(this);
    this.#sockets.add(s);
    return s;
  }

  /** Pushes the "edited outside Inkwell" notice to every open connection. */
  pushExternal(name: string): void {
    for (const s of this.#sockets) s.deliver(0, Status.External, textEncoder.encode(name));
  }

  /** Pushes Go's `Listed` notice (FD-12): the list of files changed, a pass is due. No name, no content. */
  pushListed(): void {
    for (const s of this.#sockets) s.deliver(0, Status.Listed, new Uint8Array());
  }

  /** Pushes Go's `Stored` notice (FM1b-6b): the store gained a blob. No name, no content. */
  pushStored(): void {
    for (const s of this.#sockets) s.deliver(0, Status.Stored, new Uint8Array());
  }

  /** Pushes a frame with id 0 of any status and payload to every open connection, as Go's pushes are. */
  push(status: Status, payload: Uint8Array): void {
    for (const s of this.#sockets) s.deliver(0, status, payload);
  }

  /**
   * Pushes Go's `Displaced` notice (§14.8): her file at `path` was kept as `kept`, under the number `seq` (the
   * next one by default). Returns the number.
   */
  pushDisplaced(path: string, kept: string, seq = ++this.#seq): number {
    const text = textEncoder.encode(`${path}\0${kept}`);
    const payload = new Uint8Array(4 + text.length);
    new DataView(payload.buffer).setUint32(0, seq);
    payload.set(text, 4);
    this.push(Status.Displaced, payload);
    return seq;
  }

  /** Tells every open connection a newer page replaced it, then closes it, as Go's Serve does (RT1 rule C-1). */
  supersede(): void {
    for (const s of this.#sockets) s.deliver(0, Status.Superseded, new Uint8Array());
    this.dropConnections();
  }

  /** Closes every connection from the Go side. */
  dropConnections(): void {
    for (const s of this.#sockets) s.close();
    this.#sockets.clear();
  }

  forget(s: FakeSocket): void {
    this.#sockets.delete(s);
  }

  /** How many parked requests are still unanswered. */
  get parked(): number {
    return this.#parked.length;
  }

  park(reply: (answer?: [Status, Uint8Array]) => void): void {
    this.#parked.push(reply);
  }

  /** Answers the oldest parked request: with `answer` when given, else as the store answers it. */
  answerParked(answer?: [Status, Uint8Array]): void {
    const reply = this.#parked.shift();
    if (reply === undefined) throw new Error("no parked request");
    reply(answer);
  }

  /** Answers one request frame with a status and a payload. */
  handle(frame: Uint8Array): [Status, Uint8Array] {
    const [status, payload = new Uint8Array()] = this.#answer(frame);
    return [status, payload];
  }

  #answer(frame: Uint8Array): [Status, Uint8Array?] {
    const req = decodeRequest(frame);
    const path = req.key.join("/");
    this.log.push([req.op, path]);
    this.data.push(req.data.slice());
    if (this.leaving) return [Status.Error, textEncoder.encode(REASON_LEAVING)];
    const keyless =
      req.op === Op.LoadRange ||
      req.op === Op.LoadKeys ||
      req.op === Op.ListFiles ||
      req.op === Op.Referenced ||
      req.op === Op.ReviveBlob ||
      req.op === Op.BlobsHeld;
    if (!req.key.every(validComponent) || (req.key.length === 0 && !keyless)) {
      return [Status.Error, textEncoder.encode("invalid key")];
    }
    switch (req.op) {
      case Op.Load: {
        if (this.corrupt.has(path)) return [Status.Corrupt];
        const v = this.values.get(path);
        return v ? [Status.OK, v] : [Status.NotFound];
      }
      case Op.Save:
        this.values.set(path, req.data.slice());
        return [Status.OK];
      case Op.Remove:
        this.values.delete(path);
        return [Status.OK];
      case Op.LoadRange:
        return [Status.OK, encodeRange(this.#range(req.key))];
      case Op.LoadKeys:
        return [Status.OK, encodeKeys(this.#range(req.key).map((e) => e.key))];
      case Op.RemoveRange:
        for (const e of this.#range(req.key)) this.values.delete(e.key.join("/"));
        return [Status.OK];
      case Op.WriteProjection:
        if (this.locked.has(path)) {
          return [Status.EditedOutside];
        }
        this.files.set(path, req.data.slice());
        this.points.delete(path);
        return [Status.OK];
      case Op.WriteProjectionAt: {
        if (this.locked.has(path)) return [Status.EditedOutside];
        const { point, text } = decodeWriteAt(req.data);
        this.files.set(path, text.slice());
        this.points.set(path, point.slice());
        return [Status.OK];
      }
      case Op.SetSyncPoint:
        if (this.locked.has(path)) return [Status.EditedOutside];
        this.points.set(path, req.data.slice());
        return [Status.OK];
      case Op.ReadSyncPoint: {
        const point = this.points.get(path);
        return point?.length ? [Status.OK, point] : [Status.NotFound];
      }
      case Op.ReadProjection: {
        const f = this.files.get(path);
        return this.#notText(path) ?? (f ? [Status.OK, f] : [Status.NotFound]);
      }
      case Op.FileInfo:
        if (!this.files.has(path)) return [Status.NotFound];
        return (
          this.#notText(path) ?? [
            Status.OK,
            encodeFileInfo(
              this.info.get(path) ?? { encoding: "utf-8", eol: Eol.LF, bom: false, mixed: false },
            ),
          ]
        );
      case Op.ListFiles:
        return [Status.OK, encodeFileList(this.#list())];
      case Op.PutBlob:
        return this.blobAnswers.get(path) ?? [Status.NotFound];
      case Op.Referenced:
        this.referenced = decodeReferenced(req.data);
        return [Status.OK];
      case Op.AckDisplaced:
        return [Status.OK];
      case Op.UndoAside:
        return this.undoAnswers.get(path) ?? [Status.Error, textEncoder.encode("refused")];
      case Op.ReviveBlob: {
        const size = this.revived.get(toHex(req.data));
        if (size === undefined) return [Status.NotFound];
        const out = new Uint8Array(8);
        new DataView(out.buffer).setBigUint64(0, BigInt(size));
        return [Status.OK, out];
      }
      case Op.BlobsHeld: {
        const n = new DataView(req.data.buffer, req.data.byteOffset).getUint16(0);
        const out = new Uint8Array(Math.ceil(n / 8));
        for (let i = 0; i < n; i++)
          if (this.heldBlobs.has(toHex(req.data.subarray(2 + 32 * i, 34 + 32 * i))))
            out[i >> 3] = (out[i >> 3] ?? 0) | (1 << (i & 7));
        return [Status.OK, out];
      }
      case Op.BlobState: {
        const state = this.blobStates.get(path);
        return state ? [Status.OK, state] : [Status.NotFound];
      }
      case Op.Acknowledge:
        this.acknowledged.push(path);
        if (req.data.length > 0) this.points.set(path, req.data.slice());
        else this.points.delete(path);
        this.locked.delete(path);
        return [Status.OK];
      default:
        return [Status.Error, textEncoder.encode("unknown op")];
    }
  }

  #notText(name: string): [Status, Uint8Array?] | undefined {
    if (this.binary.has(name)) return [Status.Binary];
    const line = this.invalidText.get(name);
    if (line === undefined) return undefined;
    return [Status.InvalidText, Uint8Array.from([0, 0, (line >> 8) & 0xff, line & 0xff])];
  }

  #list(): ProjectFile[] {
    return [...this.files]
      .sort(([a], [b]) => (a < b ? -1 : 1))
      .map(([path, data]) => ({
        path,
        size: data.length,
        main: path === "main.typ",
      }));
  }

  #range(prefix: string[]): Entry[] {
    const out: Entry[] = [];
    for (const [path, data] of [...this.values].sort(([a], [b]) => (a < b ? -1 : 1))) {
      const key = path.split("/");
      if (prefix.every((c, i) => key[i] === c)) out.push({ key, data });
    }
    return out;
  }
}

class FakeSocket implements SocketLike {
  binaryType = "arraybuffer";
  onopen: ((ev: Event) => unknown) | null = null;
  onclose: ((ev: Event) => unknown) | null = null;
  onmessage: ((ev: MessageEvent) => unknown) | null = null;
  #closed = false;

  constructor(private readonly store: FakeGoStore) {
    queueMicrotask(() => this.onopen?.(new Event("open")));
  }

  send(data: Uint8Array): void {
    if (this.#closed) throw new Error("socket closed");
    const frame = data.slice();
    queueMicrotask(() => {
      if (this.#closed) return;
      if (this.store.held) {
        this.store.log.push([frame[4] ?? 0, "held"]);
        return;
      }
      const id = new DataView(frame.buffer).getUint32(0);
      if (this.store.parking) {
        this.store.park((answer) => this.deliver(id, ...(answer ?? this.store.handle(frame))));
        return;
      }
      const [status, payload] = this.store.handle(frame);
      this.deliver(id, status, payload);
    });
  }

  close(): void {
    if (this.#closed) return;
    this.#closed = true;
    this.store.forget(this);
    queueMicrotask(() => this.onclose?.(new Event("close")));
  }

  deliver(id: number, status: Status, payload: Uint8Array): void {
    if (this.#closed) return;
    const frame = encodeResponse({ id, status, payload });
    this.onmessage?.(new MessageEvent("message", { data: frame.buffer }));
  }
}
