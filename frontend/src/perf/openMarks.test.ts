import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { markDocBuilt, OPEN_STEPS } from "./openMarks";

// FM1a2 (docs/plans/2026-12-13-fm1a2-main-red-after-fm1a.md §2): OP1-E3 reads `ex0:doc` to measure
// the first keystroke's wait; a file whose document exists before the open must mark it too.

beforeEach(() => {
  vi.stubEnv("VITE_E2E_OBSERVE", "1");
  performance.clearMarks(OPEN_STEPS.doc);
});
afterEach(() => {
  vi.unstubAllEnvs();
  performance.clearMarks(OPEN_STEPS.doc);
});

const marks = () => performance.getEntriesByName(OPEN_STEPS.doc).length;

it("FM1a2-T2 a file opened with its document already built marks ex0:doc at once; a pending one when it is built", () => {
  markDocBuilt({ handle: {} });
  expect(marks()).toBe(1);
  let ready: (() => void) | undefined;
  markDocBuilt({ pending: { onReady: (fn) => (ready = fn) } });
  expect(marks()).toBe(1); // not built yet
  ready?.();
  expect(marks()).toBe(2);
});
