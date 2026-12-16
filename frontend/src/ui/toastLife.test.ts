import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { toastLife, toastMs } from "./toastLife";

// FM1b-6a (plan docs/plans/2026-12-16-fm1b6a-accent-text-and-toast-life.md §2, §3): a toast's life as AdwToast keeps it,
// an inhibit count whose release back to zero starts the whole timeout again.

beforeEach(() => vi.useFakeTimers());
afterEach(() => vi.useRealTimers());

const MS = 5000;

describe("toastLife", () => {
  it("FM1b6a-1 expires once, after ms and not before", () => {
    const expire = vi.fn();
    toastLife(MS, expire);
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
    vi.advanceTimersByTime(10 * MS);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-1 a hold keeps it past ms", () => {
    const expire = vi.fn();
    toastLife(MS, expire).hold();
    vi.advanceTimersByTime(10 * MS);
    expect(expire).not.toHaveBeenCalled();
  });

  it("FM1b6a-1 a hold after some time stops the clock: the time already spent does not count", () => {
    const expire = vi.fn();
    const life = toastLife(MS, expire);
    vi.advanceTimersByTime(MS - 1);
    life.hold();
    vi.advanceTimersByTime(MS);
    life.release();
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
  });

  it("FM1b6a-1 release restarts the full ms, not the time left", () => {
    const expire = vi.fn();
    const life = toastLife(MS, expire);
    vi.advanceTimersByTime(MS - 100);
    life.hold();
    vi.advanceTimersByTime(3 * MS);
    life.release();
    vi.advanceTimersByTime(MS - 1);
    expect(expire).not.toHaveBeenCalled();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-1 two holds need two releases", () => {
    const expire = vi.fn();
    const life = toastLife(MS, expire);
    life.hold();
    life.hold();
    life.release();
    vi.advanceTimersByTime(2 * MS);
    expect(expire).not.toHaveBeenCalled();
    life.release();
    vi.advanceTimersByTime(MS);
    expect(expire).toHaveBeenCalledTimes(1);
  });

  it("FM1b6a-1 a release with nothing held does nothing: it neither restarts the clock nor lets a later hold be undone", () => {
    const expire = vi.fn();
    const life = toastLife(MS, expire);
    vi.advanceTimersByTime(MS - 1);
    life.release();
    vi.advanceTimersByTime(1);
    expect(expire).toHaveBeenCalledTimes(1);
    const other = vi.fn();
    const held = toastLife(MS, other);
    held.release();
    held.hold();
    held.release();
    held.hold();
    vi.advanceTimersByTime(2 * MS);
    expect(other).not.toHaveBeenCalled();
  });

  it("FM1b6a-1 end stops it for good: a later hold or release does nothing", () => {
    const expire = vi.fn();
    const life = toastLife(MS, expire);
    life.end();
    life.hold();
    life.release();
    vi.advanceTimersByTime(3 * MS);
    expect(expire).not.toHaveBeenCalled();
    const held = vi.fn();
    const l2 = toastLife(MS, held);
    l2.hold();
    l2.end();
    l2.release();
    vi.advanceTimersByTime(3 * MS);
    expect(held).not.toHaveBeenCalled();
  });

  it("FM1b6a-1 the clock is the one given, with its cancel", () => {
    const calls: [number, boolean][] = [];
    const later = (run: () => void, ms: number) => {
      const slot: [number, boolean] = [ms, true];
      calls.push(slot);
      void run;
      return () => {
        slot[1] = false;
      };
    };
    const life = toastLife(MS, () => {}, later);
    life.hold();
    life.release();
    expect(calls).toEqual([
      [MS, false],
      [MS, true],
    ]);
  });
});

describe("toastMs", () => {
  it("FM1b6a-2 5 s, or 10 s for a toast with an action", () => {
    expect(toastMs(false)).toBe(5000);
    expect(toastMs(true)).toBe(10000);
  });
});

const SRC = join(process.cwd(), "src");
/** Every file of `src` by its path under it (`/ui/Toast.svelte`). */
const files = new Map<string, string>(
  (readdirSync(SRC, { recursive: true, encoding: "utf8" }) as string[])
    .filter((f) => /\.(?:svelte|css|ts)$/.test(f))
    .map((f) => [`/${f}`, readFileSync(join(SRC, f), "utf8")] as const),
);
const sources = [...files].filter(([p]) => /\.(?:svelte|css)$/.test(p));
const ownerText = (name: string): string => {
  const hit = [...files].find(([p]) => p.endsWith(`/${name}`));
  if (!hit) throw new Error(`owner ${name} not found`);
  return hit[1];
};

/** The text of each `<Toast …>` opening tag of `src`, braces balanced (an arrow's `>` is not its end). */
function toastTags(src: string): string[] {
  const tags: string[] = [];
  for (const m of src.matchAll(/<Toast(?![\w.])/g)) {
    let depth = 0;
    let i = m.index;
    for (; i < src.length; i++) {
      const c = src[i];
      if (c === "{") depth++;
      else if (c === "}") depth--;
      else if (c === ">" && depth === 0) break;
    }
    tags.push(src.slice(m.index, i + 1));
  }
  return tags;
}

describe("toast lifetime, the class rule", () => {
  it("FM1b6a-5 every <Toast passes a life", () => {
    const tags = sources
      .filter(([p]) => p.endsWith(".svelte") && !p.endsWith("/ui/Toast.svelte"))
      .flatMap(([p, s]) => toastTags(s).map((tag) => [p, tag] as const));
    expect(tags.length).toBeGreaterThanOrEqual(4);
    for (const [p, tag] of tags) expect(tag, p).toMatch(/\blife=|\{life\}/);
  });

  it("FM1b6a-5 the owners keep no duration of their own: one place, toastMs", () => {
    const names = [
      "notice.svelte.ts",
      "files.svelte.ts",
      "ExternalChangeToast.svelte",
      "Sheet.svelte",
      "sheet.svelte.ts",
    ];
    const literal = /\b(?:5|7|9|10|12)_?000\b/;
    for (const name of names) {
      const text = ownerText(name);
      expect(text, name).not.toMatch(/\b(?:TOAST_MS|UNDO_MS|SHOW_MS)\b/);
      if (name === "sheet.svelte.ts") {
        // MAX_WIDTH = 5000 is a width, not a duration.
        const lines = text.split("\n").filter((l) => /\bms\b|notice/i.test(l));
        for (const l of lines) expect(l, name).not.toMatch(literal);
      } else expect(text, name).not.toMatch(literal);
    }
    for (const name of [
      "notice.svelte.ts",
      "files.svelte.ts",
      "ExternalChangeToast.svelte",
      "sheet.svelte.ts",
    ])
      expect(ownerText(name), name).toContain("toastMs(");
    for (const name of ["notice.svelte.ts", "ExternalChangeToast.svelte"])
      expect(ownerText(name), name).not.toContain("setTimeout");
  });

  it("FM1b6a-5 text in the accent's foreground colour sits on the suggested fill", () => {
    let seen = 0;
    for (const [p, s] of sources) {
      for (const m of s.matchAll(/\{([^{}]*)\}/g)) {
        const body = m[1] ?? "";
        if (!/(?<![-\w])color:\s*var\(--accent-fg/.test(body)) continue;
        seen++;
        expect(body, p).toMatch(/background(?:-color)?:\s*var\(--suggested-bg/);
      }
    }
    expect(seen).toBeGreaterThanOrEqual(2);
  });

  it("FM1b6a-5 no rule fills a surface with the bare accent: it is text on a plain surface, a fill is --suggested-bg", () => {
    for (const [p, s] of sources)
      for (const m of s.matchAll(/(?<![-\w])background(?:-color)?:\s*var\(--accent\)\s*[;}\n]/g))
        expect(m[0], p).toBe("");
  });

  it("FM1b6a-5 a suggested button carries the shared sug alone: a component's own .btn would win over it and grey it", () => {
    let seen = 0;
    for (const [p, s] of sources) {
      if (!p.endsWith(".svelte")) continue;
      for (const m of s.matchAll(/class="([^"]*)"/g)) {
        const names = (m[1] ?? "").split(/\s+/);
        if (!names.includes("sug")) continue;
        seen++;
        expect(names, p).not.toContain("btn");
      }
    }
    expect(seen).toBeGreaterThanOrEqual(2);
  });
});
