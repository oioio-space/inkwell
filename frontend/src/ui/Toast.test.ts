import { createRawSnippet, flushSync, mount, tick, unmount } from "svelte";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import Toast from "./Toast.svelte";
import { box, cleanup, enter, focusIn, focusOut, leave, render } from "./testkit.svelte";
import { type ToastLife, toastLife } from "./toastLife";

// FM1b-6a (plan docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md §2, §3): a toast holds its life while the
// pointer is on it or the focus is inside it, as AdwToast does (hover and focus-within inhibit its hiding).

const MS = 5000;

beforeEach(() => vi.useFakeTimers());
afterEach(() => {
  vi.useRealTimers();
  cleanup();
});

const children = createRawSnippet(() => ({ render: () => "<span>Saved</span>" }));
const actions = createRawSnippet(() => ({
  render: () => '<span><button id="a">A</button><button id="b">B</button></span>',
}));

/** A life of MS whose calls are counted. */
function counted(onExpire: () => void) {
  const life = toastLife(MS, onExpire);
  return { life, hold: vi.spyOn(life, "hold"), release: vi.spyOn(life, "release") };
}

const props = (life: () => ToastLife | undefined) => ({
  children,
  actions,
  get life() {
    return life();
  },
});

function mountToast(life: () => ToastLife | undefined) {
  const target = render(Toast, props(life));
  const root = target.querySelector(".toast") as HTMLElement;
  const a = target.querySelector("#a") as HTMLElement;
  const b = target.querySelector("#b") as HTMLElement;
  return { root, a, b };
}

describe("Toast holds its life", () => {
  it("FM1b6a-3 pointerenter holds it past ms; pointerleave lets it expire after ms", () => {
    const expire = vi.fn();
    const { life } = counted(expire);
    const { root } = mountToast(() => life);
    enter(root);
    vi.advanceTimersByTime(3 * MS);
    expect(expire).not.toHaveBeenCalled();
    leave(root);
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 focus on its button holds it; focus moving out lets it expire", () => {
    const expire = vi.fn();
    const { life } = counted(expire);
    const { a } = mountToast(() => life);
    focusIn(a);
    vi.advanceTimersByTime(3 * MS);
    expect(expire).not.toHaveBeenCalled();
    focusOut(a);
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 focus moving from one button to the other keeps it past ms (held once, across the move), then leaving lets it expire after ms", () => {
    const expire = vi.fn();
    const { life, hold, release } = counted(expire);
    const { a, b } = mountToast(() => life);
    focusIn(a);
    focusOut(a, b);
    focusIn(b, a);
    expect([hold.mock.calls.length, release.mock.calls.length]).toEqual([1, 0]);
    vi.advanceTimersByTime(3 * MS);
    expect(expire).not.toHaveBeenCalled();
    focusOut(b);
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 the pointer and the focus together are one hold: it lets go when both have", () => {
    const expire = vi.fn();
    const { life, hold } = counted(expire);
    const { root, a } = mountToast(() => life);
    enter(root);
    focusIn(a);
    expect(hold).toHaveBeenCalledTimes(1);
    leave(root);
    vi.advanceTimersByTime(2 * MS);
    expect(expire).not.toHaveBeenCalled();
    focusOut(a);
    vi.advanceTimersByTime(MS);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 its life swapped while hovered: the old one is released, the new one held, and it expires after ms once the pointer leaves", () => {
    const expireOld = vi.fn();
    const expireNew = vi.fn();
    const old = counted(expireOld);
    const next = counted(expireNew);
    const current = box<ToastLife | undefined>(old.life);
    const { root } = mountToast(() => current.value);
    enter(root);
    expect(old.hold).toHaveBeenCalledTimes(1);
    current.value = next.life;
    flushSync();
    expect(old.release).toHaveBeenCalledTimes(1);
    expect(next.hold).toHaveBeenCalledTimes(1);
    // The old life, released, runs on its own clock; the new one is held.
    vi.advanceTimersByTime(2 * MS);
    expect(expireOld).toHaveBeenCalledTimes(1);
    expect(expireNew).not.toHaveBeenCalled();
    leave(root);
    vi.advanceTimersByTime(MS - 1);
    expect(expireNew).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expireNew).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 unmounted while hovered, it releases the hold", () => {
    const { life, hold, release } = counted(vi.fn());
    const target = document.createElement("div");
    document.body.append(target);
    const app = mount(Toast, { target, props: props(() => life) });
    flushSync();
    enter(target.querySelector(".toast") as Element);
    expect(hold).toHaveBeenCalledTimes(1);
    expect(release).not.toHaveBeenCalled();
    unmount(app);
    expect(release).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 the focused button removed from the toast: the hold ends and it expires after ms", async () => {
    const expire = vi.fn();
    const { life } = counted(expire);
    const target = render(
      Toast,
      props(() => life),
    );
    const a = target.querySelector("#a") as HTMLElement;
    a.focus();
    focusIn(a);
    vi.advanceTimersByTime(3 * MS);
    expect(expire).not.toHaveBeenCalled();
    // WebKit fires no focusout for a focused element that is removed.
    a.remove();
    await tick();
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-3 a toast without a life is the plain toast", () => {
    const { root } = mountToast(() => undefined);
    enter(root);
    leave(root);
    expect(root.textContent).toContain("Saved");
  });
});
