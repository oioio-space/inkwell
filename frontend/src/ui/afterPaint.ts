/**
 * Runs non-urgent work just after the next paint (see {@link afterNextPaint}), in arrival
 * order. A message landing at any moment then starts at the beginning of a frame and has the whole
 * frame to finish, instead of straddling the next refresh: in a fresh window the first preview,
 * language-server and history results each cost a missed refresh this way
 * (docs/perf/2026-11-07-mutter-instrumentation.md, "Cold missed refreshes"). A drain stops after
 * `SLICE_MS` and continues after the following paint.
 */
const SLICE_MS = 8;
/** The longest work waits for a paint that does not come. */
export const PAINT_DEADLINE_MS = 100;
const queue: (() => void)[] = [];
let scheduled = false;

function drain(): void {
  scheduled = false;
  const until = performance.now() + SLICE_MS;
  while (queue.length > 0) {
    const work = queue.shift() as () => void;
    try {
      work();
    } catch (error) {
      // One failing callback must not hold back the others; the error still surfaces.
      reportError(error);
    }
    if (queue.length > 0 && performance.now() >= until) break;
  }
  if (queue.length > 0) schedule();
}

function schedule(): void {
  if (scheduled) return;
  scheduled = true;
  afterNextPaint(drain);
}

/**
 * Runs `run` once (TY1-1): in a task after the next paint (requestAnimationFrame, then a task), or
 * `PAINT_DEADLINE_MS` after this call if that comes first, since a visible window may stop painting
 * with no bound. `by` tells which came first. It is a deadline, not a debounce: the caller calls
 * once for a batch, so later arrivals never push it back (TY1-2). A hidden page paints nothing:
 * `run` then takes a plain task, told as "paint". The returned function voids the call, frame and
 * deadline alike (TY1-3).
 */
export function afterNextPaint(run: (by: "paint" | "deadline") => void): () => void {
  let done = false;
  let deadline: ReturnType<typeof setTimeout> | undefined;
  const cancel = () => {
    done = true;
    clearTimeout(deadline);
  };
  const go: typeof run = (by) => {
    if (done) return;
    cancel();
    run(by);
  };
  if (document.hidden || typeof requestAnimationFrame !== "function") {
    setTimeout(() => go("paint"), 0);
  } else {
    deadline = setTimeout(() => go("deadline"), PAINT_DEADLINE_MS);
    requestAnimationFrame(() => setTimeout(() => go("paint"), 0));
  }
  return cancel;
}

/** Runs everything queued now, in order (tests play the paint with it). */
export function drainAfterPaint(): void {
  while (queue.length > 0) drain();
}

/** Queues `work` to run after the next paint, after everything queued before it. */
export function afterPaint(work: () => void): void {
  queue.push(work);
  schedule();
}
