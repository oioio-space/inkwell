// @vitest-environment node
import { setFlagsFromString } from "node:v8";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";
import { MAX_TEXT_NODES } from "../net/admission";
import { SimNet } from "../net/simnet";
import { devices, shutdown, type } from "./ed1kit";
import { MAX_FILE_CHARS } from "./files.svelte";

/**
 * ED-13 measured (PERF-MEM, plan §6): the bound's worst case, 256 published text nodes holding
 * 8 Mi characters in all, admitted, synced to a second device and projected there. What is measured
 * is the process's resident set (RSS), not the JS heap: Automerge's wasm memory is outside the heap.
 * The limits come from budgets, not from a measurement:
 * - memory: a webview holds at most 600 MB (docs/architecture/spec.md §2, « utilisation des
 *   ressources »); both devices run in this one process, so their RSS growth stays within
 *   2 × 600 MB. Automerge's wasm memory grows and is never given back, so the later runs reuse what
 *   the first one took. The first run's growth is the worst case of one session, and the growth over
 *   all three runs, from before the first to after the third, stays within the same cap (round 3):
 *   a leak across runs, which the first run alone cannot show, cannot hide below it. The third run
 *   itself grows by at most {@link LEAK_SHARE} of the first's (round 4): it reuses the memory the
 *   first took, so what it adds is what a run leaks; a tenth leaves room for the allocator's noise
 *   and catches a leak of a tenth of a session per reopening;
 * - time, the median of three runs: they fit the gate's perf-mem deadline (240 s) with room for
 *   vitest's start, so one run takes at most 70 s.
 */
const RUNS = 3;
const LIMIT_MS = 70_000;
/** The RSS growth cap, of the first run and of the three runs together (never relaxed). */
const LIMIT_RSS_MB = 2 * 600;
/** The third run's RSS growth, as a share of the first's: what one more run may add. */
const LEAK_SHARE = 0.1;

/**
 * A full collection before each measure. The gate runs vitest without --expose-gc, so the flag is
 * set here; a fresh context then exposes `gc` (V8 binds it when a context is made).
 */
setFlagsFromString("--expose-gc");
const gc = runInNewContext("gc") as () => void;

/** One run: Alice publishes the 256 files, Bob receives and projects them; RSS before and after. */
async function run(
  seed: number,
): Promise<{ ms: number; mb: number; before: number; after: number }> {
  gc();
  const before = process.memoryUsage().rss;
  const start = performance.now();
  const net = new SimNet(seed);
  const { all } = await devices(net, ["a", "b"]);
  const [a, b] = all;
  if (!a || !b) throw new Error("devices");
  try {
    net.link("a", "b");
    await net.settle();
    // One character typed into each: what the bound leaves room for.
    const size = Math.floor(MAX_FILE_CHARS / MAX_TEXT_NODES) - 1;
    for (let i = 0; i < MAX_TEXT_NODES; i++) {
      const path = `t${String(i).padStart(3, "0")}.csv`;
      a.disk.files.set(path, `${i},`.padEnd(size, "x"));
      const view = await a.docs.open(path);
      expect(view.readOnly).toBe(false);
      type(a, path, "!");
    }
    // Not `expect.poll`: vitest keeps each poll's assertion, with its closure over this run's
    // devices, in the test's `onFinished` until the test ends, so every run's repos and documents
    // stayed reachable into the next run's measure (heap snapshot, 2026-12-04). Same bound, same
    // interval, checked here.
    const projected = () => b.docs.paths.filter((p) => b.disk.files.get(p)?.startsWith("!")).length;
    const deadline = performance.now() + LIMIT_MS;
    for (;;) {
      await net.settle({ maxMessages: 1_000_000 });
      await Promise.all(all.map((d) => d.docs.settled()));
      if (projected() === MAX_TEXT_NODES || performance.now() > deadline) break;
      await new Promise((r) => setTimeout(r, 200));
    }
    expect(projected()).toBe(MAX_TEXT_NODES);
    const after = process.memoryUsage().rss;
    return { ms: performance.now() - start, mb: (after - before) / 1e6, before, after };
  } finally {
    await shutdown(all);
  }
}

const median = (xs: number[]) => [...xs].sort((x, y) => x - y)[Math.floor(xs.length / 2)] as number;

it.runIf(process.env.ED1_BENCH === "1")(
  "ED1-B1 ED-13 PERF-MEM 256 text nodes and 8 Mi characters: process RSS growth over three runs and time within the frozen limits",
  async () => {
    const runs: Awaited<ReturnType<typeof run>>[] = [];
    for (let i = 0; i < RUNS; i++) runs.push(await run(13 + i));
    const ms = median(runs.map((r) => r.ms));
    const first = runs[0] as (typeof runs)[number];
    const last = runs[RUNS - 1] as (typeof runs)[number];
    const mb = first.mb;
    // The third run's RSS over the first's start: what a leak across runs adds.
    const total = (last.after - first.before) / 1e6;
    process.stderr.write(
      `ED1-B1: median ${Math.round(ms)} ms, RSS first run +${Math.round(mb)} MB, three runs +${Math.round(total)} MB (${runs.map((r) => `${Math.round(r.ms)} ms/+${Math.round(r.mb)} MB`).join(", ")})\n`,
    );
    expect(ms).toBeLessThan(LIMIT_MS);
    expect(mb).toBeLessThanOrEqual(LIMIT_RSS_MB);
    expect(total).toBeLessThanOrEqual(LIMIT_RSS_MB);
    expect(last.mb).toBeLessThanOrEqual(LEAK_SHARE * mb);
  },
  235_000,
);
