import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { afterNextPaint, afterPaint, PAINT_DEADLINE_MS } from "./afterPaint";

const paintThenTask = () =>
  new Promise<void>((done) =>
    requestAnimationFrame(() => setTimeout(() => setTimeout(done, 0), 0)),
  );

describe("afterPaint", () => {
  afterEach(() => vi.restoreAllMocks());

  it("runs nothing synchronously, then everything in arrival order after the next paint", async () => {
    const seen: number[] = [];
    afterPaint(() => seen.push(1));
    afterPaint(() => seen.push(2));
    expect(seen).toEqual([]);
    await paintThenTask();
    expect(seen).toEqual([1, 2]);
  });

  it("keeps going after a callback throws", async () => {
    vi.spyOn(performance, "now").mockReturnValue(0);
    const report = vi.fn();
    vi.stubGlobal("reportError", report);
    const seen: string[] = [];
    afterPaint(() => {
      throw new Error("boom");
    });
    afterPaint(() => seen.push("next"));
    await paintThenTask();
    vi.unstubAllGlobals();
    expect(seen).toEqual(["next"]);
    expect(report).toHaveBeenCalledWith(new Error("boom"));
  });

  it("yields to the next paint when a drain exceeds its slice", async () => {
    let now = 0;
    vi.spyOn(performance, "now").mockImplementation(() => now);
    const seen: number[] = [];
    afterPaint(() => {
      seen.push(1);
      now += 20; // longer than one slice
    });
    afterPaint(() => seen.push(2));
    await new Promise<void>((done) => requestAnimationFrame(() => setTimeout(done, 0)));
    expect(seen).toEqual([1]);
    await paintThenTask();
    expect(seen).toEqual([1, 2]);
  });

  it("runs in a plain task while the page is hidden", async () => {
    vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    const raf = vi.spyOn(window, "requestAnimationFrame");
    const seen: number[] = [];
    afterPaint(() => seen.push(1));
    await new Promise<void>((done) => setTimeout(done, 0));
    expect(seen).toEqual([1]);
    expect(raf).not.toHaveBeenCalled();
  });
});

describe("afterNextPaint", () => {
  /** The paint, held until the test releases it. */
  const frames: FrameRequestCallback[] = [];
  const releaseFrame = () => {
    for (const cb of frames.splice(0)) cb(0);
  };
  const wait = (ms: number) => vi.advanceTimersByTimeAsync(ms);

  beforeEach(() => {
    vi.useFakeTimers();
    frames.length = 0;
    vi.stubGlobal("requestAnimationFrame", (cb: FrameRequestCallback) => frames.push(cb));
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
    vi.useRealTimers();
  });

  it("TY1-AP1 TY1-1 TY1-3 runs once, at the paint or at the deadline, and cancel voids both", async () => {
    const painted = vi.fn();
    afterNextPaint(painted);
    expect(frames).toHaveLength(1);
    releaseFrame();
    expect(painted, "a task after the frame, not the frame").not.toHaveBeenCalled();
    await wait(0);
    expect(painted.mock.calls).toEqual([["paint"]]);
    expect(vi.getTimerCount(), "no timer left").toBe(0);

    const late = vi.fn();
    afterNextPaint(late);
    await wait(PAINT_DEADLINE_MS - 1);
    expect(late).not.toHaveBeenCalled();
    await wait(1);
    expect(late.mock.calls).toEqual([["deadline"]]);
    releaseFrame();
    await wait(0);
    expect(late, "the late paint runs nothing").toHaveBeenCalledOnce();

    const cancelled = vi.fn();
    const cancel = afterNextPaint(cancelled);
    cancel();
    releaseFrame();
    await wait(PAINT_DEADLINE_MS);
    expect(cancelled).not.toHaveBeenCalled();

    vi.spyOn(document, "hidden", "get").mockReturnValue(true);
    const hidden = vi.fn();
    afterNextPaint(hidden);
    expect(frames, "a hidden page: no frame asked").toHaveLength(0);
    await wait(0);
    expect(hidden.mock.calls).toEqual([["paint"]]);
  });

  it("TY1-AP2 TY1-1 the after-paint queue drains at the deadline when no paint comes", async () => {
    const seen: number[] = [];
    afterPaint(() => seen.push(1));
    afterPaint(() => seen.push(2));
    await wait(PAINT_DEADLINE_MS - 1);
    expect(frames, "precondition: the frame is held").toHaveLength(1);
    expect(seen).toEqual([]);
    await wait(1);
    expect(seen).toEqual([1, 2]);
  });
});
