/** Page-side participants in the desktop close barrier. The Go coordinator owns the attempt. */

const buffers = new Set<() => void | Promise<void>>();
const publishers = new Set<{ pause(): void; resume(): void }>();
let paused = false;

export function closeBuffer(flush: () => void | Promise<void>): () => void {
  buffers.add(flush);
  return () => buffers.delete(flush);
}

export async function flushCloseBuffers(): Promise<void> {
  for (const flush of buffers) await flush();
}

export function closePublisher(pause: () => void, resume: () => void): () => void {
  const publisher = { pause, resume };
  publishers.add(publisher);
  if (paused) pause();
  return () => publishers.delete(publisher);
}

export function pauseClosePresence(): void {
  paused = true;
  for (const publisher of publishers) publisher.pause();
}

export function resumeClosePresence(): void {
  if (!paused) return;
  paused = false;
  for (const publisher of publishers) publisher.resume();
}

// The page lifecycle reaches the publishers here, once: `pagehide` pauses them; a page restored from the bfcache
// (`pageshow` with `persisted`) resumes them (web.dev, Page Lifecycle API / bfcache).
if (typeof window !== "undefined") {
  window.addEventListener("pagehide", pauseClosePresence);
  window.addEventListener("pageshow", (event) => {
    if (event.persisted) resumeClosePresence();
  });
}

export interface CloseControl {
  close: "ready" | "prepare" | "abort" | "project-approved" | "project-denied";
  attempt: number;
}

export interface CloseReply {
  close: "empty" | "saved" | "complete" | "failed" | "project";
  attempt: number;
  reason?: string;
  files?: string[];
  /** A failed reply's error name (WC1h): a JavaScript error's `name`, never its message. */
  error?: string;
  /** A failed reply's close wait that rejected (WC1h), as {@link awaitCloseWaits} tags it. */
  wait?: CloseWait;
}

/** The waits of a close hold (`saveForClose`): the repo's flush, the store's writes, the projection. */
export type CloseWait = "flush" | "writes" | "projection";
const closeWaits: readonly string[] = ["flush", "writes", "projection"] satisfies CloseWait[];

/**
 * Starts a close hold's waits (`saveForClose`). `writes` is taken first, before the flush starts the hold's own saves:
 * it holds only the writes already in flight, so that a failure of the hold's own save is named `flush`, and one named
 * `writes` is a stale write's (WC1h, H2). The superseded-save rule reads the live writes, so it still sees the flush.
 */
export function holdWaits(
  inFlight: () => Promise<void>,
  flush: () => Promise<void>,
  projection: () => Promise<void> | undefined,
): Record<CloseWait, Promise<unknown> | undefined> {
  const writes = inFlight();
  return { flush: flush(), writes, projection: projection() };
}

/**
 * Awaits a close hold's waits. A rejection is passed on as it is, tagged with its wait's name (`closeWait`) when it
 * is an object, so that the failed reply names the wait. `pending`, when given, holds the names of the waits not
 * settled yet (the native walk's probe reads it, block DW1).
 */
export async function awaitCloseWaits(
  waits: Record<CloseWait, Promise<unknown> | undefined>,
  pending?: Set<string>,
): Promise<void> {
  await Promise.all(
    Object.entries(waits).map(async ([name, wait]) => {
      if (!wait) return;
      pending?.add(name);
      try {
        await wait;
      } catch (error) {
        if (
          typeof error === "object" &&
          error !== null &&
          !("closeWait" in error) &&
          Object.isExtensible(error)
        )
          Object.assign(error, { closeWait: name });
        throw error;
      } finally {
        pending?.delete(name);
      }
    }),
  );
}

/** What a failure may say of itself across the bridge: its error name and its wait, each only when it is one. */
function failureNames(error: unknown): Pick<CloseReply, "error" | "wait"> {
  if (!(error instanceof Error)) return {};
  const names: Pick<CloseReply, "error" | "wait"> = {};
  if (/^[A-Za-z]{1,64}$/.test(error.name)) names.error = error.name;
  const wait = (error as { closeWait?: unknown }).closeWait;
  if (typeof wait === "string" && closeWaits.includes(wait)) names.wait = wait as CloseWait;
  return names;
}

export function readCloseControl(data: Uint8Array | string): CloseControl | undefined {
  try {
    const frame = JSON.parse(typeof data === "string" ? data : new TextDecoder().decode(data));
    if (frame?.close === "ready") return { close: "ready", attempt: 0 };
    if (
      ["prepare", "abort", "project-approved", "project-denied"].includes(frame?.close) &&
      Number.isInteger(frame.attempt) &&
      frame.attempt > 0 &&
      frame.attempt <= 0xffffffff
    )
      return frame as CloseControl;
  } catch {
    // Malformed frames are ignored as for any other open-stream message.
  }
  return undefined;
}

export interface ClosePageTarget {
  save(signal: AbortSignal): Promise<boolean>;
  goodbye(attempt: number, signal: AbortSignal): Promise<void>;
  restore(): void;
  describe(error: unknown): Pick<CloseReply, "reason" | "files">;
}

export class ClosePage {
  #hold: { attempt: number; abort: AbortController } | undefined;
  #send: ((reply: CloseReply) => void) | undefined;
  #project: ((approved: boolean) => void) | undefined;
  #leaving = false;
  #receivedReady: () => void = () => {};
  readonly ready = new Promise<void>((resolve) => {
    this.#receivedReady = resolve;
  });

  constructor(private readonly target: ClosePageTarget) {}

  restore(): void {
    if (!this.#hold) return;
    this.#hold.abort.abort();
    this.#hold = undefined;
    this.#leaving = false;
    this.target.restore();
  }

  disconnect(): void {
    this.#send = undefined;
    this.#project?.(false);
    this.#project = undefined;
    if (!this.#leaving) this.restore();
  }

  requestProject(): Promise<boolean> | undefined {
    const send = this.#send;
    if (!send) return;
    if (this.#project) return Promise.resolve(false);
    return new Promise<boolean>((resolve) => {
      this.#project = resolve;
      try {
        send({ close: "project", attempt: 0 });
      } catch {
        this.#project = undefined;
        resolve(false);
      }
    });
  }

  receive(frame: CloseControl, send: (reply: CloseReply) => void): void {
    const { attempt } = frame;
    if (frame.close === "ready") {
      this.#send = send;
      this.#receivedReady();
      return;
    }
    if (frame.close === "project-approved" || frame.close === "project-denied") {
      if (!this.#project) return;
      this.#leaving = frame.close === "project-approved" && this.#hold?.attempt === attempt;
      this.#project(this.#leaving);
      this.#project = undefined;
      return;
    }
    if (frame.close === "abort") {
      if (this.#hold?.attempt === attempt) this.restore();
      return;
    }
    if (this.#hold?.attempt === attempt) return;
    this.restore();
    const abort = new AbortController();
    this.#hold = { attempt, abort };
    const signal = abort.signal;
    void (async () => {
      try {
        const saved = await this.target.save(signal);
        signal.throwIfAborted();
        if (!saved) {
          send({ close: "empty", attempt });
          return;
        }
        send({ close: "saved", attempt });
        await this.target.goodbye(attempt, signal);
        signal.throwIfAborted();
        send({ close: "complete", attempt });
      } catch (error) {
        if (!signal.aborted) {
          send({
            close: "failed",
            attempt,
            ...this.target.describe(error),
            ...failureNames(error),
          });
        } else if (error !== signal.reason) {
          // An aborted hold's own failure (H2, WC1h): no barrier waits for it any more, so it is logged under its
          // attempt, by error name only.
          console.warn(
            `close: attempt ${attempt}'s save failed after its abort:`,
            failureNames(error).error ?? "unnamed error",
          );
        }
      }
    })();
  }
}
