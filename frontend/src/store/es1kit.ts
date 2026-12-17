/**
 * Test-only documents and arbitraries of ES1 (plan docs/plans/2026-12-17-es1-changeat-replay.md). It only builds
 * documents: every write as of past heads stays in the tests themselves (the Biome plugin no-direct-change-at
 * exempts *.test.ts, not this file).
 */
import { next as A } from "@automerge/automerge";
import fc from "fast-check";

type Doc = { text: string };

/** The device's actor at the restart: sorts before the typist's. */
export const LOW = "11".repeat(16);
/** The actor that typed « X » in the previous session. */
export const HIGH = "ee".repeat(16);

/**
 * The restart of FM1b4f3-D2 (automerge#1270 with fixed actors): HIGH wrote « base\nmore\n » (the `point`), then typed
 * « X »; `doc` is that history loaded by LOW, which sorts first. `bytes` are the saved history, `pointBytes` the
 * history saved at the point (before « X »).
 */
export function restartedDoc(): {
  doc: A.Doc<Doc>;
  point: A.Heads;
  bytes: Uint8Array;
  pointBytes: Uint8Array;
} {
  let d = A.from<Doc>({ text: "base\nmore\n" }, { actor: HIGH });
  const point = A.getHeads(d);
  const pointBytes = A.save(d);
  d = A.change(d, (x) => A.splice(x, ["text"], 0, 0, "X"));
  const bytes = A.save(d);
  return { doc: A.load<Doc>(bytes, { actor: LOW }), point, bytes, pointBytes };
}

export const hex = (bytes: Uint8Array) =>
  Array.from(bytes, (b) => b.toString(16).padStart(2, "0")).join("");

/** An actor id; a third of them one byte repeated, the extremes 00… and ff… often. */
export const actorArb = fc.oneof(
  { weight: 2, arbitrary: fc.uint8Array({ minLength: 16, maxLength: 16 }).map(hex) },
  {
    weight: 1,
    arbitrary: fc
      .oneof(fc.constantFrom(0, 255), fc.integer({ min: 0, max: 255 }))
      .map((b) => b.toString(16).padStart(2, "0").repeat(16)),
  },
);
