import { next as A } from "@automerge/automerge";
import { Repo } from "@automerge/automerge-repo";
import { afterEach, expect, it, vi } from "vitest";
import { LOW, restartedDoc } from "./es1kit";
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

it("ES1-F keys typed before the document existed land right on a loaded document holding a later change", async () => {
  // automerge#1270 with fixed actors: HIGH typed « X » after the text was read; the device, LOW, sorts first.
  const { doc, point: base, bytes } = restartedDoc();
  const handle = new Repo().import<{ text: string }>(bytes);
  handle.update(() => doc);
  const p = new PendingText<{ text: string }>(
    "base\nmore\n",
    async (wait) => ((await wait()) ? { handle, base } : undefined),
    now,
    0,
  );
  p.edit([{ at: 5, remove: 5, put: "" }]);
  const landed = await p.ready();
  expect(landed?.doc().text).toBe("Xbase\n");
  expect(A.load<{ text: string }>(A.save(handle.doc())).text).toBe("Xbase\n");
  expect(p.text()).toBe("Xbase\n");
  expect(A.getActorId(handle.doc())).toBe(LOW);
});
