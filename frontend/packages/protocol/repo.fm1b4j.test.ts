// SPDX-License-Identifier: MPL-2.0
// @vitest-environment node
// Block FM1b-4j1 (plan docs/plans/2026-12-20-fm1b4j-one-repo-decoder.md, ADR 0052): one decoder of peer repo messages
// per language. S1 the step source, R1 the decoder table and its ledger, N1 and N2 the presence names (spec §9.5 PF-4,
// H = protocol/testdata/presence-h.json), P1 `parseRepoMessage` never throws and agrees with `decodeRepoMessage`, D1
// the TypeScript half of the parser differential (the Go half is protocol/cmd/repo-verdict).
import { readdirSync, readFileSync, writeFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import fc from "fast-check";
import { describe, expect, test } from "vitest";
import { PENDING_TS, REFERENCE } from "./reference";
import { type CBORValue, decodeCBOR, encodeCBOR } from "./src/cbor";
import { CURRENT_STEP, stepFromEnv, type Vector } from "./src/conformance";
import { hasPresenceH, inPresenceH, presenceName, utf8Length } from "./src/presence";
import {
  decodeRepoMessage,
  InvalidRepoMessage,
  parseRepoMessage,
  type RepoContext,
  type RepoParse,
} from "./src/repo";

const root = fileURLToPath(new URL("../../../", import.meta.url));
const vectorDir = `${root}protocol/vectors/`;
const readJSON = (path: string) => JSON.parse(readFileSync(path, "utf8"));
const stepFile: { current_step: number } = readJSON(`${vectorDir}step.json`);
const hJSON: { ranges: [string, string][]; code_points: number } = readJSON(
  `${root}protocol/testdata/presence-h.json`,
);
const corpus: Vector[] = readdirSync(vectorDir)
  .filter((f) => f.endsWith(".json") && f !== "step.json")
  .sort()
  .flatMap((f) => readJSON(`${vectorDir}${f}`).vectors as Vector[])
  .filter((v) => v.scope !== "transport");
const repoVectors = corpus.filter((v) => v.decoder === "repo_message");

interface VectorContext {
  from: string;
  me: string;
  admitted: string[];
  known?: boolean;
}
const contextOf = (c: VectorContext): RepoContext => ({
  from: c.from,
  me: c.me,
  admitted: (id) => c.admitted.includes(id),
  ...(c.known === undefined ? {} : { known: c.known }),
});
const bytesOf = (h: string) => Uint8Array.from(Buffer.from(h, "hex"));
const hex = (b: Uint8Array) => Buffer.from(b).toString("hex");

describe("FM1b4j-S1 the one conformance step", () => {
  test("FM1b4j-S1 the step is step.json's, an empty or malformed environment included", () => {
    expect(CURRENT_STEP).toBe(stepFile.current_step);
    expect(stepFromEnv({})).toBe(stepFile.current_step);
    expect(stepFromEnv({ INKWELL_PROTOCOL_STEP: "" })).toBe(stepFile.current_step);
    expect(stepFromEnv({ INKWELL_PROTOCOL_STEP: "three" })).toBe(stepFile.current_step);
    expect(stepFromEnv({ INKWELL_PROTOCOL_STEP: "-1" })).toBe(stepFile.current_step);
    expect(stepFromEnv({ INKWELL_PROTOCOL_STEP: "2" })).toBe(2);
    expect(stepFromEnv({ INKWELL_PROTOCOL_STEP: "0" })).toBe(0);
  });
});

describe("FM1b4j-R1 the decoder table and its ledger", () => {
  test("FM1b4j-R1 every decoder enforced at the step has a check or sits in the ledger, and the ledger is never stale", () => {
    const required = (v: Vector) =>
      v.enforce ? Number(v.enforce.replace("step-", "")) <= CURRENT_STEP : v.status === "normative";
    const decoders = new Set(corpus.map((v) => v.decoder ?? ""));
    const pending = new Map(PENDING_TS.map((p) => [p.decoder, p.block]));
    const missing = [...new Set(corpus.filter(required).map((v) => v.decoder ?? ""))].filter(
      (d) => REFERENCE[d] === undefined && !pending.has(d),
    );
    expect(missing).toEqual([]);
    // Stale both ways: a pending decoder that is implemented, or gone from the corpus.
    expect([...pending.keys()].filter((d) => REFERENCE[d] !== undefined)).toEqual([]);
    expect([...pending.keys()].filter((d) => !decoders.has(d))).toEqual([]);
    // A table entry for a decoder the corpus no longer has.
    expect(Object.keys(REFERENCE).filter((d) => !decoders.has(d))).toEqual([]);
    expect(pending.size).toBe(PENDING_TS.length);
    for (const p of PENDING_TS) expect(p.block).toMatch(/^[A-Za-z0-9-]+$/);
  });
});

/** Membership in H, from the JSON alone (a bitmap), the oracle of N1 and N2. */
function hBitmap(): Uint8Array {
  const map = new Uint8Array(0x110000);
  for (const [lo, hi] of hJSON.ranges) {
    for (let cp = Number.parseInt(lo, 16); cp <= Number.parseInt(hi, 16); cp++) map[cp] = 1;
  }
  return map;
}
const H = hBitmap();

describe("FM1b4j-N presence names", () => {
  test("FM1b4j-N1 presenceName strips H only, cuts at a code point within 128 bytes, and its output is accepted", () => {
    expect(presenceName("Béa")).toBe("Béa");
    expect(presenceName("a\u202Eb\u200Bc")).toBe("abc");
    // ZWJ, ZWNJ and the emoji and text presentation selectors stay (PF-4).
    const kept = "\u{1F469}\u200D\u{1F4BB} \u200C \u2764\uFE0F \u2764\uFE0E";
    expect(presenceName(kept)).toBe(kept);
    // Other variation selectors are H.
    expect(presenceName("a\uFE00b\u{E0100}c")).toBe("abc");
    // The cut is at a code point boundary, in UTF-8 bytes.
    expect(presenceName("€".repeat(50))).toBe("€".repeat(42));
    expect(utf8Length(presenceName("😀".repeat(40)))).toBe(128);
    expect(presenceName("x".repeat(200))).toBe("x".repeat(128));
    fc.assert(
      fc.property(fc.string({ unit: "grapheme", maxLength: 60 }), (s) => {
        const out = presenceName(s);
        expect(hasPresenceH(out)).toBe(false);
        expect(utf8Length(out)).toBeLessThanOrEqual(128);
        expect(presenceName(out)).toBe(out);
        const stripped = [...s].filter((c) => H[c.codePointAt(0) ?? 0] === 0).join("");
        expect(stripped.startsWith(out)).toBe(true);
      }),
      { seed: 1, numRuns: 300 },
    );
  });

  test("FM1b4j-N2 every code point is in H exactly when presence-h.json says so", () => {
    let count = 0;
    for (let cp = 0; cp <= 0x10ffff; cp++) {
      if (cp >= 0xd800 && cp <= 0xdfff) continue;
      const want = H[cp] === 1;
      if (inPresenceH(cp) !== want) expect.fail(`U+${cp.toString(16).toUpperCase()}: want ${want}`);
      if (want) count++;
    }
    expect(count).toBe(hJSON.code_points);
    // The decoder's own verdict agrees at every edge of every range.
    const msg = (name: string) =>
      encodeCBOR({
        type: "ephemeral",
        senderId: "a",
        targetId: "b",
        documentId: "1",
        sessionId: "s1",
        count: 1,
        data: encodeCBOR({ __presence: { type: "update", channel: "name", value: name } }),
      });
    const ctx: RepoContext = { from: "a", me: "b", admitted: () => true };
    for (const [lo, hi] of hJSON.ranges) {
      for (const cp of [Number.parseInt(lo, 16), Number.parseInt(hi, 16)]) {
        const r = parseRepoMessage(msg(`a${String.fromCodePoint(cp)}b`), ctx);
        expect(r).toEqual({ kind: "invalid", reason: "presence.name.h" });
      }
    }
  });
});

// ---- generated messages (P1, D1) ----

const syncContext = (repoVectors.find((v) => v.id === "sync")?.context ?? {}) as VectorContext;
const FROM = syncContext.from;
const ME = syncContext.me;
const DOC = "4NMNnkMhL8jXrdJ9jamS58PAVdXu";
const OTHER = "2j9knpCseyhnK8izDmLpGP5WMdZQ";
const ROOT = "automerge:2j9knpCseyhnK8izDmLpGP5WMdZQ";
const NODE = "0123456789abcdef0123456789abcdef";

const codePoint = fc.oneof(
  fc.integer({ min: 0, max: 0x7f }),
  fc.integer({ min: 0, max: 0x10ffff }).filter((c) => c < 0xd800 || c > 0xdfff),
  fc.constantFrom(0x200b, 0x200c, 0x200d, 0x202e, 0xfe0e, 0xfe0f, 0xe0100, 0x1bca0, 0x1bca4),
);
const name = fc.oneof(
  fc.constantFrom(
    "",
    "Béa",
    "x".repeat(128),
    "x".repeat(129),
    "€".repeat(43),
    `${"€".repeat(42)}xx`,
    "a\u202Eb",
    "\u{1F469}\u200D\u{1F4BB}",
    "\u2764\uFE0F",
  ),
  fc.array(codePoint, { maxLength: 40 }).map((cps) => String.fromCodePoint(...cps)),
);
const pos = fc.oneof(
  fc.constantFrom("", "12", "a".repeat(64), "a".repeat(65)),
  fc.string({ maxLength: 70 }),
);
const fileId = fc.constantFrom(NODE, NODE.toUpperCase(), NODE.slice(1), `${NODE}0`, "main.typ", "");
const channelValue = fc.oneof(
  { arbitrary: name, weight: 3 },
  { arbitrary: fileId, weight: 2 },
  { arbitrary: pos, weight: 2 },
  { arbitrary: fc.constantFrom<CBORValue>(12, null, true, new Uint8Array(16)), weight: 1 },
);
const stateArb = fc.dictionary(
  fc.constantFrom("name", "name", "file", "file", "anchor", "head", "x", "!y"),
  channelValue,
  { maxKeys: 5 },
);
const presenceArb: fc.Arbitrary<Record<string, CBORValue>> = fc.oneof(
  fc.constantFrom({ type: "heartbeat" }, { type: "goodbye" }, { type: "heartbeat", x: 1 }, {}),
  fc.record({
    type: fc.constant("update"),
    channel: fc.constantFrom("name", "file", "anchor", "head", "cursor", ""),
    value: channelValue,
  }),
  fc.record({ type: fc.constant("snapshot"), state: stateArb }),
  fc.record({ type: fc.constant("snapshot"), state: fc.constantFrom<CBORValue>([], null, "x") }),
  fc.record({ type: fc.constantFrom("snapshot", "update"), x: fc.constant(1) }),
);
const presentArb = fc.constantFrom<Record<string, CBORValue>>(
  { t: "hello" },
  { t: "take", epoch: 1 },
  { t: "take", epoch: 1, z: 0 },
  { t: "laser", epoch: 3, x: 5000, y: null },
  { t: "laser", epoch: 3, x: null, y: null },
  { t: "state", epoch: 1, seq: 1, slide: 1, step: 0, screen: "show" },
  { t: "state", epoch: 1, seq: 1, slide: 1, step: 0, screen: "show", z: 0 },
);
const payloadArb = fc.oneof(
  { arbitrary: presenceArb.map((p) => ({ __presence: p })), weight: 6 },
  { arbitrary: presentArb.map((p) => ({ __present: p })), weight: 1 },
  { arbitrary: presenceArb.map((p) => ({ __presence: p, x: 1 })), weight: 1 },
  { arbitrary: fc.constant<Record<string, CBORValue>>({ __presence: [] }), weight: 1 },
);

const TYPES = [
  "sync",
  "request",
  "doc-unavailable",
  "ephemeral",
  "history-request",
  "history-page",
  "arrive",
  "welcome",
  "future-kind",
  "remote-heads-changed",
] as const;
const CHANGE = Uint8Array.from([0x85, 0x6f, 0x4a, 0x83, 0x01]);

interface Case {
  type: string;
  doc: number;
  sender: number;
  target: number;
  extra: number;
  bytes: number;
  session: number;
  last: number;
  payload: Record<string, CBORValue>;
  corrupt: number;
  at: number;
  known: boolean | undefined;
  admitted: number;
}
const caseArb: fc.Arbitrary<Case> = fc.record({
  type: fc.constantFrom(...TYPES),
  doc: fc.constantFrom(0, 0, 0, 0, 1, 2, 3),
  sender: fc.constantFrom(0, 0, 0, 1),
  target: fc.constantFrom(0, 0, 0, 1),
  extra: fc.constantFrom(0, 0, 0, 1, 2, 3),
  bytes: fc.constantFrom(0, 0, 1, 2, 3),
  session: fc.constantFrom(0, 0, 0, 1, 2),
  last: fc.constantFrom(0, 0, 1, 2),
  payload: payloadArb,
  corrupt: fc.constantFrom(0, 0, 0, 0, 0, 0, 1, 2, 3),
  at: fc.nat(),
  known: fc.constantFrom(undefined, undefined, true, false, false),
  admitted: fc.constantFrom(0, 0, 0, 1, 2),
});

/** The message and the context a generated case stands for. */
function realize(c: Case): { bytes: Uint8Array; context: RepoContext; wire: VectorContext } {
  const docId = [DOC, OTHER, "0OIl", ""][c.doc] ?? DOC;
  const m: Record<string, CBORValue> = {
    type: c.type,
    senderId: c.sender === 0 ? FROM : ME,
    targetId: c.target === 0 ? ME : FROM,
  };
  if (c.type === "arrive" || c.type === "welcome") {
    m.peerMetadata = {};
    if (c.extra === 1) m.projectUrl = ROOT;
    if (c.extra === 2) m.projectUrl = "automerge:0OIl";
  } else {
    m.documentId = docId;
    if (c.type === "history-request") {
      m.have = c.bytes === 0 ? [] : [new Uint8Array(c.bytes === 1 ? 32 : 31)];
      m.max = c.extra === 3 ? 65536 : 4194304;
    } else if (c.type === "history-page") {
      m.changes = c.bytes === 0 ? [] : c.bytes === 1 ? [CHANGE] : [new Uint8Array(0)];
      m.last = c.last === 2 ? 1 : c.last === 1;
    } else if (c.type === "ephemeral") {
      m.sessionId = ["s1", "S1", ""][c.session] ?? "s1";
      m.count = c.session === 2 ? 0 : 1;
      m.data = encodeCBOR(c.payload);
    } else if (c.type !== "doc-unavailable" && c.type !== "future-kind") {
      m.data = c.bytes === 3 ? "text" : CHANGE;
    }
  }
  if (c.extra === 2 && c.type !== "arrive") m["x-later"] = [1, { a: "b" }];
  if (c.extra === 3 && c.type !== "arrive") m["!critical"] = true;
  let bytes = encodeCBOR(m);
  if (c.corrupt === 1) bytes = bytes.subarray(0, c.at % bytes.length);
  if (c.corrupt === 2) bytes = Uint8Array.from([...bytes, 0]);
  if (c.corrupt === 3)
    bytes = Uint8Array.from(bytes, (b, i) => (i === c.at % bytes.length ? b ^ 0x40 : b));
  const admitted = c.admitted === 0 ? [DOC] : c.admitted === 1 ? [] : [OTHER];
  const wire: VectorContext = {
    from: FROM,
    me: ME,
    admitted,
    ...(c.known === undefined ? {} : { known: c.known }),
  };
  return { bytes, context: contextOf(wire), wire };
}

const verdictOf = (r: RepoParse): "admitted" | "undecided" | "refused" | "ignored" =>
  r.kind === "invalid"
    ? "refused"
    : r.kind === "ignored"
      ? "ignored"
      : r.undecided
        ? "undecided"
        : "admitted";

/** The outer `type` of a message when its bytes decode, else "". */
function typeOf(bytes: Uint8Array): string {
  try {
    const v = decodeCBOR(bytes);
    const t =
      v !== null && typeof v === "object" && !Array.isArray(v) && !(v instanceof Uint8Array)
        ? v.type
        : "";
    return typeof t === "string" ? t : "";
  } catch {
    return "";
  }
}

const SEEDS = [1, 2, 3, 4, 5, 6];

describe("FM1b4j-P1 parseRepoMessage never throws, its verdict is decodeRepoMessage's", () => {
  const vectorBytes = repoVectors.map((v) => bytesOf(String(v.input_hex)));
  const mutated = fc
    .tuple(fc.constantFrom(...vectorBytes), fc.nat(), fc.constantFrom(0, 1, 2, 3), fc.nat(255))
    .map(([b, at, how, byte]) => {
      if (how === 0) return b.subarray(0, at % (b.length + 1));
      if (how === 1) return Uint8Array.from(b, (x, i) => (i === at % b.length ? byte : x));
      if (how === 2)
        return Uint8Array.from([
          ...b.subarray(0, at % b.length),
          byte,
          ...b.subarray(at % b.length),
        ]);
      return Uint8Array.from([...b, byte]);
    });
  const input = fc.oneof(
    { arbitrary: caseArb.map((c) => realize(c)), weight: 4 },
    {
      arbitrary: mutated.map((bytes) => ({
        bytes,
        context: contextOf({ from: FROM, me: ME, admitted: [DOC] }),
      })),
      weight: 3,
    },
    {
      arbitrary: fc
        .uint8Array({ maxLength: 64 })
        .map((bytes) => ({ bytes, context: contextOf({ from: FROM, me: ME, admitted: [DOC] }) })),
      weight: 1,
    },
  );
  for (const seed of SEEDS) {
    test(`FM1b4j-P1 parseRepoMessage never throws and agrees with decodeRepoMessage, seed ${seed}`, () => {
      fc.assert(
        fc.property(input, ({ bytes, context }) => {
          const r = parseRepoMessage(bytes, context);
          let d: ReturnType<typeof decodeRepoMessage> | undefined;
          let threw = false;
          try {
            d = decodeRepoMessage(bytes, context);
          } catch (err) {
            threw = true;
            expect(err).toBeInstanceOf(InvalidRepoMessage);
            expect((err as InvalidRepoMessage).reason).toBe(r.kind === "invalid" ? r.reason : "");
          }
          expect(threw).toBe(r.kind === "invalid");
          if (d !== undefined) expect(d).toEqual(r);
        }),
        { seed, numRuns: 400 },
      );
    });
  }
});

describe("FM1b4j-D1 the TypeScript half of the parser differential", () => {
  test("FM1b4j-D1 every vector and a generated corpus of every type, with verdict and reason", () => {
    const lines: Record<string, unknown>[] = [];
    const line = (source: string, id: string, bytes: Uint8Array, wire: VectorContext) => {
      const r = parseRepoMessage(bytes, contextOf(wire));
      lines.push({
        source,
        id,
        type: typeOf(bytes),
        input_hex: hex(bytes),
        context: wire,
        verdict: verdictOf(r),
        ...(r.kind === "invalid" ? { reason: r.reason } : {}),
      });
    };
    for (const v of repoVectors)
      line("vector", v.id, bytesOf(String(v.input_hex)), v.context as VectorContext);
    for (const seed of SEEDS) {
      const cases = fc.sample(caseArb, { seed, numRuns: 1200 });
      cases.forEach((c, i) => {
        const { bytes, wire } = realize(c);
        line(`seed-${seed}`, `seed-${seed}-${i}`, bytes, wire);
      });
    }
    // The vectors' own verdicts and the draft's reasons.
    const byId = new Map(lines.filter((l) => l.source === "vector").map((l) => [l.id, l]));
    expect(byId.size).toBe(repoVectors.length);
    for (const v of repoVectors) {
      const l = byId.get(v.id);
      const want =
        v.verdict === "accept"
          ? v.expect?.undecided === true
            ? "undecided"
            : "admitted"
          : v.verdict === "ignore"
            ? "ignored"
            : "refused";
      expect(l?.verdict, v.id).toBe(want);
      if (want === "refused" && v.expect?.reason !== undefined)
        expect(l?.reason, v.id).toBe(v.expect.reason);
    }
    // The corpus covers every type admitted and refused, and some undecided and ignored messages.
    const seen = new Map<string, Set<string>>();
    for (const l of lines.filter((l) => String(l.source).startsWith("seed-"))) {
      const key = String(l.type);
      seen.set(key, (seen.get(key) ?? new Set()).add(String(l.verdict)));
    }
    for (const t of [
      "sync",
      "request",
      "doc-unavailable",
      "ephemeral",
      "history-request",
      "history-page",
    ]) {
      expect([...(seen.get(t) ?? [])].sort(), t).toEqual(
        expect.arrayContaining(["admitted", "refused"]),
      );
    }
    const all = new Set([...seen.values()].flatMap((s) => [...s]));
    expect(all.has("undecided") && all.has("ignored")).toBe(true);
    const out = process.env.INKWELL_FM1B4J_DIFF_OUT;
    if (out) writeFileSync(out, `${lines.map((l) => JSON.stringify(l)).join("\n")}\n`);
  });
});
