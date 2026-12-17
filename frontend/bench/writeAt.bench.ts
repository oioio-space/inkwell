/**
 * ES1-B (plan docs/plans/2026-12-17-es1-changeat-replay.md §3, W5): indicative benchmark, not a gate criterion (a
 * real-time ratio fails under load, rule 16). A 512 Ki text, a later change after the target heads, 8 pieces
 * written there: writeAt against the library's own chain of changeAt (expected ratio ≈ 1.08). Outside src/ so that
 * the no-direct-change-at plugin, which covers src/**, leaves its baseline alone.
 *
 *   cd frontend && ../scripts/heavy.sh timeout -k 10 600 pnpm --config.verifyDepsBeforeRun=false exec vitest bench --run --configLoader runner bench/writeAt.bench.ts
 */
import { next as A } from "@automerge/automerge";
import { test } from "vitest";
import { writeAt } from "../src/store/writeAt";

type Doc = { text: string };

const SIZE = 512 * 1024;
const PIECES = 8;

function text(): string {
  let seed = 1;
  let out = "";
  while (out.length < SIZE) {
    seed = (seed * 1_103_515_245 + 12_345) % 2 ** 31;
    out += seed % 61 === 0 ? "\n" : String.fromCharCode(97 + (seed % 26));
  }
  return out;
}

/** The device's document after a restart: loaded, holding a peer's change made after `target`. */
function restarted(): { doc: A.Doc<Doc>; target: A.Heads } {
  let d = A.from<Doc>({ text: text() }, { actor: "ee".repeat(16) });
  const target = A.getHeads(d);
  d = A.change(d, (x) => A.splice(x, ["text"], 0, 0, "X"));
  return { doc: A.load<Doc>(A.save(d), { actor: "11".repeat(16) }), target };
}

const pieces: A.ChangeFn<Doc>[] = Array.from(
  { length: PIECES },
  (_, i) => (d) =>
    A.splice(d, ["text"], Math.floor(((i + 1) * SIZE) / (PIECES + 2)), 0, "y".repeat(64)),
);

test("ES1-B writeAt against the chain of changeAt, 512 Ki, 8 pieces", async ({ bench }) => {
  let ours = restarted();
  let lib = restarted();
  const results = await bench.compare(
    bench("writeAt", () => {
      ours = { doc: writeAt(ours.doc, ours.target, pieces).doc, target: ours.target };
    }),
    bench("library chain", () => {
      let doc = lib.doc;
      let at = lib.target;
      for (const piece of pieces) {
        const made = A.changeAt(doc, at, piece);
        doc = made.newDoc;
        at = made.newHeads ?? at;
      }
      lib = { doc, target: lib.target };
    }),
    { iterations: 10, warmupIterations: 2 },
  );
  const ms = (name: "writeAt" | "library chain") => results.get(name).latency.p50 ?? Number.NaN;
  process.stderr.write(
    `ES1-B: writeAt ${ms("writeAt").toFixed(1)} ms, library chain ${ms("library chain").toFixed(1)} ms, ratio ${(ms("writeAt") / ms("library chain")).toFixed(2)} (medians)\n`,
  );
});
