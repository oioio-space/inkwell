import { afterEach, expect, it, vi } from "vitest";
import { type Idle, PendingText } from "./pendingText";

afterEach(() => vi.useRealTimers());

/** A build that counts its steps: each `wait()` is one step (genesis, then the document). */
function counted() {
  const steps: string[] = [];
  const make = async (wait: () => Promise<boolean>) => {
    if (!(await wait())) return undefined;
    steps.push("genesis");
    return undefined;
  };
  return { steps, make };
}
const now: Idle = (run) => {
  run();
  return () => {};
};

it("OP1 dwell: a file left before it stayed shown its dwell is never built; one kept past it is", async () => {
  vi.useFakeTimers();
  const glanced = counted();
  const a = new PendingText("x", glanced.make, now, 1000);
  a.shown();
  await vi.advanceTimersByTimeAsync(500);
  a.leave();
  await vi.advanceTimersByTimeAsync(2000);
  expect(glanced.steps).toEqual([]);

  const kept = counted();
  const b = new PendingText("x", kept.make, now, 1000);
  b.shown();
  await vi.advanceTimersByTimeAsync(999);
  expect(kept.steps).toEqual([]);
  await vi.advanceTimersByTimeAsync(1);
  expect(kept.steps).toEqual(["genesis"]);
});

it("OP1 dwell: a keystroke within the dwell builds at once (K9b), without waiting for it", async () => {
  vi.useFakeTimers();
  const typed = counted();
  const p = new PendingText("x", typed.make, now, 1000);
  p.shown();
  p.edit([{ at: 0, remove: 0, put: "y" }]);
  await vi.advanceTimersByTimeAsync(0);
  expect(typed.steps).toEqual(["genesis"]);
  expect(p.text()).toBe("yx");
});
