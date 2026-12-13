// @vitest-environment node
import { setFlagsFromString } from "node:v8";
import { runInNewContext } from "node:vm";
import { expect, it } from "vitest";
import { MAX_TEXT_NODES } from "../net/admission";
import { SimNet } from "../net/simnet";
import { devices, nodesOf, shutdown } from "./ed1kit";

/**
 * FM1a measured (plan §6, FD-8): a folder of 256 files of 8 KiB opened on one device, the pass that
 * claims and publishes them in one change of G, and the second device that receives and writes every
 * file. The time runs from the pass to the moment G is written and the second disk is complete; the
 * resident set (RSS) is the process's, not the heap (Automerge's wasm memory is outside it). The
 * limits are the gate's: median under 40 s (ED1-B1 took 50.5 s for four times the text), growth of the
 * first run and of the three at most 1 200 MB, the third run's at most a tenth of the first's (8 MB
 * at least: the allocator's noise).
 */
const RUNS = 3;
const FILES = MAX_TEXT_NODES;
const SIZE = 8 * 1024;
const LEAK_SHARE = 0.1;

setFlagsFromString("--expose-gc");
const gc = runInNewContext("gc") as () => void;

async function run(seed: number) {
  gc();
  const before = process.memoryUsage().rss;
  const start = performance.now();
  const net = new SimNet(seed);
  const { all } = await devices(net, ["a", "b"], { discover: true, start: false });
  const [a, b] = all;
  if (!a || !b) throw new Error("devices");
  try {
    net.link("a", "b");
    await net.settle();
    for (let i = 0; i < FILES; i++)
      a.disk.files.set(`t${String(i).padStart(3, "0")}.md`, `${i},`.padEnd(SIZE, "x"));
    for (const d of all) d.docs.start(d.index);
    for (;;) {
      await net.settle({ maxMessages: 1_000_000 });
      await Promise.all(all.map((d) => d.docs.settled()));
      if (nodesOf(a) === FILES && b.disk.files.size === FILES) break;
      await new Promise((r) => setTimeout(r, 50));
    }
    for (const [path, text] of a.disk.files) expect(b.disk.files.get(path)).toBe(text);
    const after = process.memoryUsage().rss;
    return { ms: performance.now() - start, mb: (after - before) / 1e6, before, after };
  } finally {
    await shutdown(all);
  }
}

const median = (xs: number[]) => [...xs].sort((x, y) => x - y)[Math.floor(xs.length / 2)] as number;

it.runIf(process.env.FM1A_BENCH === "1")(
  "FM1a-B1 FD-8 256 files of 8 KiB found in the folder: time to G and the peer's disk, and RSS growth over three runs, within the frozen limits",
  async () => {
    const runs: Awaited<ReturnType<typeof run>>[] = [];
    for (let i = 0; i < RUNS; i++) runs.push(await run(41 + i));
    const ms = median(runs.map((r) => r.ms));
    const first = runs[0] as (typeof runs)[number];
    const last = runs[RUNS - 1] as (typeof runs)[number];
    const total = (last.after - first.before) / 1e6;
    process.stderr.write(
      `FM1a-B1: median ${Math.round(ms)} ms, RSS first run +${Math.round(first.mb)} MB, three runs +${Math.round(total)} MB, third run +${Math.round(last.mb)} MB\n`,
    );
    expect(ms).toBeLessThan(40_000);
    expect(first.mb).toBeLessThanOrEqual(1200);
    expect(total).toBeLessThanOrEqual(1200);
    expect(last.mb).toBeLessThanOrEqual(Math.max(LEAK_SHARE * first.mb, 8));
  },
  300_000,
);
