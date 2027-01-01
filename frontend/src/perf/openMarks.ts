/**
 * PERF-EXT-VIEWER-CSV (spec §15.4, plan EX0), end-to-end builds only: `ex0:open` when the file
 * panel's handler starts, `ex0:first-render` after the frame in which the opened file's first
 * content (a table's cells, a text's first line) is in the page, and the measure `ex0:open-render`
 * between them, read by frontend/e2e/ex0.spec.ts through `performance.getEntriesByName`.
 *
 * The steps between (OP1, plan §3 D4), so that a regression names its step: `ex0:read` once the
 * file is read, `ex0:doc` once its document is built (after the paint since OP1), `ex0:parsed`
 * once a table's model is parsed.
 */
export const OPEN_STEPS = { read: "ex0:read", doc: "ex0:doc", parsed: "ex0:parsed" } as const;

const observed = () => import.meta.env.VITE_E2E_OBSERVE === "1";

/** Marks one step of the opening, in end-to-end builds. */
export function markStep(name: (typeof OPEN_STEPS)[keyof typeof OPEN_STEPS]): void {
  if (observed()) performance.mark(name);
}

/**
 * The first content of the view of `path`: a table's cell (only a file opened from the panel shows
 * a grid), or the first line of its text editor (named by its file, as main.typ's is too).
 */
const shown = (path: string) =>
  document.querySelector(
    `[role="grid"] [role="gridcell"], [data-file="${CSS.escape(path)}"] .cm-content .cm-line`,
  );

/**
 * `ex0:doc` for an opened file: at once when its document is already built (a file already shared,
 * FM1a2), else once its pending document is. Returns what stops waiting for it.
 */
export function markDocBuilt(opened: {
  handle?: unknown;
  pending?: { onReady(fn: () => void): () => void } | undefined;
}): (() => void) | undefined {
  let stop: (() => void) | undefined;
  if (opened.handle) markStep(OPEN_STEPS.doc);
  else stop = opened.pending?.onReady(() => markStep(OPEN_STEPS.doc));
  return stop;
}

export function markOpen(path: string): void {
  if (!observed()) return;
  for (const name of ["ex0:open", "ex0:first-render", ...Object.values(OPEN_STEPS)])
    performance.clearMarks(name);
  performance.clearMeasures("ex0:open-render");
  performance.mark("ex0:open", { detail: path });
  const deadline = performance.now() + 10_000;
  const poll = () => {
    if (shown(path)) {
      // The content is in the page for this frame: the mark goes after it is painted.
      requestAnimationFrame(() => {
        performance.mark("ex0:first-render");
        performance.measure("ex0:open-render", "ex0:open", "ex0:first-render");
      });
    } else if (performance.now() < deadline) requestAnimationFrame(poll);
  };
  requestAnimationFrame(poll);
}
