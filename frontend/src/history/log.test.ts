import { next as A } from "@automerge/automerge";
import fc from "fast-check";
import { describe, expect, it } from "vitest";
import { mineFrom } from "../store/visit";
import { changeMarks } from "./gutter";
import {
  authorActor,
  claimsOf,
  history,
  oneEntryPerFix,
  pastOf,
  SESSION_GAP_MS,
  type Session,
  type Step,
  sessionsBefore,
  sessionsOf,
  stepsOf,
} from "./log";
import { authorBook } from "./people";
import trace from "./testdata/e2e3j-trace.json";
import { Device } from "./testkit";
import { blameOf } from "./track";
import { actionMessage, parseAction } from "./types";

const MIN = 60;

describe("sessions (B2)", () => {
  it("groups one author's edits with no gap over 10 minutes", () => {
    const a = new Device("aa01");
    a.type("un ", 0, 1)
      .type("deux ", 3, 5 * MIN)
      .type("trois", 8, 9 * MIN);
    a.type(" quatre", 13, 11 * MIN);
    const sessions = history(a.doc, a.clock * 1000);
    expect(sessions.map((s) => s.count)).toEqual([4, 1]);
  });

  it("splits at each change of author, whatever the clocks say", () => {
    const a = new Device("aa01").type("A");
    const b = new Device("bb02", a.doc).type("B");
    a.sync(b);
    a.type("C");
    const sessions = history(a.doc, a.clock * 1000);
    expect(sessions).toHaveLength(3);
    expect(new Set(sessions.map((s) => s.actor))).toEqual(new Set(["aa01", "bb02"]));
  });

  it("X-20 an actor's clock two hours ahead does not reorder the history", () => {
    const a = new Device("aa01").type("one ");
    const b = new Device("bb02", a.doc, a.clock + 2 * 3600).type("two ");
    a.sync(b);
    a.type("three");
    const steps = stepsOf(a.doc);
    // Causal order: every step comes after the ones it depends on, whatever its time.
    const seen = new Set<string>();
    for (const s of steps) {
      for (const d of s.deps) expect(seen.has(d)).toBe(true);
      seen.add(s.hash);
    }
    const sessions = history(a.doc, (a.clock + 3600) * 1000);
    // The step written after reading b's text, on a clock two hours earlier, is out of order.
    const skewed = sessions.filter((s) => s.skewed).map((s) => s.actor);
    expect(skewed).toContain("aa01");
  });

  it("a person who reloads the page (a new actor) stays in the same session", () => {
    const a = new Device("aa01").type("un ", 0).claim("Marie", "peer-m");
    const b = new Device("aa02", a.doc).type("deux", 3).claim("Marie", "peer-m");
    a.sync(b);
    const sessions = history(a.doc, b.clock * 1000, mineFrom(["aa01", "aa02"]));
    expect(sessions.filter((s) => !s.action)).toHaveLength(1);
    // Another device that says it is the same person is not put in the session.
    expect(
      history(a.doc, b.clock * 1000, mineFrom(["aa01"])).filter((s) => !s.action),
    ).toHaveLength(2);
  });

  it("an action of Inkwell's own is an entry of its own", () => {
    const a = new Device("aa01").type("texte");
    a.edit((d) => A.updateText(d, ["text"], "autre"), 1, "inkwell:revert:Premier jet");
    a.type("!", 5);
    const sessions = history(a.doc, a.clock * 1000);
    expect(sessions).toHaveLength(3);
    expect(sessions[1]?.action).toEqual({ kind: "revert", label: "Premier jet" });
  });

  it("HIS-15 10 000 changes: grouping into sessions is under 100 ms; the panel never waits for it", () => {
    const a = new Device("aa01");
    for (let i = 0; i < 10_000; i++) a.type("x", a.doc.text.length, 1);
    // Reading the changes' metadata (wasm) is done in the worker, off the page; what the page
    // would pay is the grouping. The best of a few runs says what the code costs, not the machine.
    const steps = stepsOf(a.doc);
    const personOf = (actor: string) => actor;
    let ms = Number.POSITIVE_INFINITY;
    let sessions = sessionsOf(steps, a.clock * 1000, personOf);
    for (let i = 0; i < 5; i++) {
      const t0 = performance.now();
      sessions = sessionsOf(steps, a.clock * 1000, personOf);
      ms = Math.min(ms, performance.now() - t0);
    }
    expect(sessions.length).toBeGreaterThan(0);
    expect(ms).toBeLessThan(100);
    // The whole thing, metadata included, stays well under a second.
    const t0 = performance.now();
    history(a.doc, a.clock * 1000);
    expect(performance.now() - t0).toBeLessThan(2_000);
  }, 60_000);

  it("finds how many sessions lie in the past of some heads", () => {
    const a = new Device("aa01").type("a");
    const seen = a.heads;
    const b = new Device("bb02", a.doc).type("b");
    a.sync(b);
    const steps = stepsOf(a.doc);
    const sessions = history(a.doc);
    expect(sessionsBefore(sessions, steps, seen)).toBe(1);
    expect(sessionsBefore(sessions, steps, [])).toBe(0);
  });
});

// E2E3j (docs/plans/2026-12-03-e2e3j-claim-keeps-session.md): another person's claim does not split a session.
const BASE = 1_700_000_000_000;
const MIN_MS = 60_000;
const claimMsg = (name: string) =>
  actionMessage("claim", JSON.stringify({ name, peer: `peer-${name}` }));
const revertMsg = actionMessage("revert", "Premier jet");

interface Spec {
  who: string;
  at: number; // minutes
  message?: string;
}
/** A linear history: each step depends on the one before it. */
function chain(specs: readonly Spec[]): Step[] {
  return specs.map((x, i) => ({
    hash: `h${i}`,
    actor: x.who,
    time: BASE + x.at * MIN_MS,
    deps: i === 0 ? [] : [`h${i - 1}`],
    message: x.message ?? null,
    maxOp: i,
  }));
}
const visible = (sessions: readonly Session[]) => sessions.filter((s) => !s.claimOnly);
const NOW = BASE + 1000 * MIN_MS;

describe("E2E3j another person's claim does not split a session", () => {
  it("E2E3j-R1 the trace of EX0b1-E1: Alice's claim between Bob's edits leaves Bob's edits one visible session", () => {
    const steps = trace.steps as Step[];
    expect(
      steps.filter((s) => s.message?.startsWith("inkwell:claim:")).map((s) => s.actor),
    ).toEqual(["d6183073", "d8e1e2fc"]);
    const sessions = sessionsOf(steps, Math.max(...steps.map((x) => x.time)));
    const bob = visible(sessions).filter((s) => s.actor === "d8e1e2fc");
    expect(bob).toHaveLength(1);
    expect(bob[0]?.count).toBe(7);
    expect(visible(sessions)).toHaveLength(2);
    expect(sessions).toHaveLength(2);
  });

  it("E2E3j-T1 CS-1 another person's claim at any position leaves Bob's edits one visible session", () => {
    const totals = [2, 1, 1, 1];
    for (const pos of [0, 1, 2, 3]) {
      const specs: Spec[] = [
        { who: "bob", at: 0 },
        { who: "bob", at: 1 },
        { who: "bob", at: 2 },
      ];
      specs.splice(pos, 0, { who: "alice", at: pos, message: claimMsg("Alice") });
      const sessions = sessionsOf(chain(specs), NOW);
      expect(visible(sessions), `position ${pos}`).toHaveLength(1);
      expect(visible(sessions)[0]).toMatchObject({ actor: "bob", count: 3 });
      expect(sessions, `position ${pos}`).toHaveLength(totals[pos] as number);
    }
  });

  it("E2E3j-T2 CS-6 another person's real edit still closes the session", () => {
    const sessions = sessionsOf(
      chain([
        { who: "bob", at: 0 },
        { who: "alice", at: 1 },
        { who: "bob", at: 2 },
      ]),
      NOW,
    );
    expect(sessions.map((s) => s.actor)).toEqual(["bob", "alice", "bob"]);
  });

  it("E2E3j-T3 CS-6 the gap is the person's own: a carried claim does not move the session's end", () => {
    const sessions = sessionsOf(
      chain([
        { who: "bob", at: 0 },
        { who: "alice", at: 9, message: claimMsg("Alice") },
        { who: "bob", at: 11 },
      ]),
      NOW,
    );
    expect(visible(sessions).map((s) => [s.actor, s.count, s.end])).toEqual([
      ["bob", 1, BASE],
      ["bob", 1, BASE + 11 * MIN_MS],
    ]);
    expect(SESSION_GAP_MS).toBe(10 * MIN_MS);
  });

  it("E2E3j-T4 CS-4 a claim not in the last visit between two visited steps is carried; sessionsBefore is unchanged", () => {
    const b1: Step = { hash: "b1", actor: "bob", time: BASE, deps: [], message: null, maxOp: 1 };
    const c: Step = {
      hash: "c",
      actor: "alice",
      time: BASE + MIN_MS,
      deps: ["b1"],
      message: claimMsg("Alice"),
      maxOp: 2,
    };
    const b2: Step = {
      hash: "b2",
      actor: "bob",
      time: BASE + 2 * MIN_MS,
      deps: ["b1"],
      message: null,
      maxOp: 3,
    };
    const steps = [b1, c, b2];
    const past = pastOf(steps, ["b2"]);
    expect(past.has("c")).toBe(false);
    const sessions = sessionsOf(steps, NOW, undefined, past);
    expect(sessions).toHaveLength(1);
    expect(sessions[0]).toMatchObject({ from: 0, to: 2, last: 2, carried: [1], count: 2 });
    expect(sessionsBefore(sessions, steps, ["b2"])).toBe(1);
    const without = [b1, { ...b2 }];
    expect(
      sessionsBefore(sessionsOf(without, NOW, undefined, pastOf(without, ["b2"])), without, ["b2"]),
    ).toBe(1);
  });

  it("E2E3j-T4b CS-4 the person's own steps on both sides of the last visit still split", () => {
    const b1: Step = { hash: "b1", actor: "bob", time: BASE, deps: [], message: null, maxOp: 1 };
    const c: Step = {
      hash: "c",
      actor: "alice",
      time: BASE + MIN_MS,
      deps: ["b1"],
      message: claimMsg("Alice"),
      maxOp: 2,
    };
    const b2: Step = {
      hash: "b2",
      actor: "bob",
      time: BASE + 2 * MIN_MS,
      deps: ["c"],
      message: null,
      maxOp: 3,
    };
    for (const steps of [
      [b1, c, b2],
      [b1, { ...b2, deps: ["b1"] }],
    ]) {
      const past = pastOf(steps, ["b1"]);
      const sessions = sessionsOf(steps, NOW, undefined, past);
      expect(visible(sessions).map((s) => s.count)).toEqual([1, 1]);
      expect(sessionsBefore(sessions, steps, ["b1"])).toBe(1);
    }
  });

  it("E2E3j-T5 CS-6 the person's own claim joins and counts as before", () => {
    const sessions = sessionsOf(
      chain([
        { who: "bob", at: 0 },
        { who: "bob", at: 1, message: claimMsg("Bob") },
        { who: "bob", at: 2 },
        { who: "bob", at: 3 },
      ]),
      NOW,
    );
    expect(sessions).toHaveLength(1);
    expect(sessions[0]).toMatchObject({ count: 4, carried: [] });
  });

  it("E2E3j-T6 CS-2 a claim after an action is not carried: the action stays an entry of its own", () => {
    const sessions = sessionsOf(
      chain([
        { who: "bob", at: 0 },
        { who: "bob", at: 1, message: revertMsg },
        { who: "alice", at: 2, message: claimMsg("Alice") },
      ]),
      NOW,
    );
    expect(sessions).toHaveLength(3);
    expect(sessions[1]).toMatchObject({ from: 1, to: 1, count: 1, carried: [] });
    expect(sessions[2]).toMatchObject({ from: 2, claimOnly: true });
  });

  it("E2E3j-T7 CS-6 with carried claims, the newest claim of each actor names it", () => {
    const steps = chain([
      { who: "bob", at: 0 },
      { who: "alice", at: 1, message: claimMsg("Al") },
      { who: "bob", at: 2, message: claimMsg("Robert") },
      { who: "alice", at: 3, message: claimMsg("Alice") },
      { who: "bob", at: 4 },
    ]);
    const sessions = sessionsOf(steps, NOW);
    expect(sessions).toHaveLength(1);
    expect(sessions[0]?.carried).toEqual([1, 3]);
    expect(claimsOf(steps)).toEqual({
      alice: { name: "Alice", peer: "peer-Alice" },
      bob: { name: "Robert", peer: "peer-Robert" },
    });
  });

  it("E2E3j-T8 CS-3 a carried claim never seeds its claimant's later session", () => {
    const steps = chain([
      { who: "alice", at: 0 },
      { who: "bob", at: 1 },
      { who: "alice", at: 2, message: claimMsg("Alice") },
      { who: "alice", at: 3 },
    ]);
    const sessions = sessionsOf(steps, NOW);
    expect(sessions.map((s) => [s.actor, s.from, s.to, s.count])).toEqual([
      ["alice", 0, 0, 1],
      ["bob", 1, 2, 1],
      ["alice", 3, 3, 1],
    ]);
    expect(sessions[2]).toMatchObject({
      id: "h3",
      start: BASE + 3 * MIN_MS,
      before: ["h2"],
      skewed: false,
    });
    expect(sessions[1]?.after).toEqual(sessions[2]?.before);
  });

  it("E2E3j-T9 CS-5 a carried claim with a fast clock leaves the carrying session not skewed", () => {
    const now = BASE + 10 * MIN_MS;
    const steps = chain([
      { who: "bob", at: 0 },
      { who: "alice", at: 16, message: claimMsg("Alice") }, // 6 min ahead of now: a fast clock
      { who: "bob", at: 1 },
      { who: "bob", at: 2 },
    ]);
    const sessions = sessionsOf(steps, now);
    expect(sessions).toHaveLength(1);
    expect(sessions[0]).toMatchObject({ count: 3, skewed: false, carried: [1] });
  });

  it("E2E3j-D1 Automerge 3.5.0 lists the committing actor's previous change even when it is an ancestor of the heads", () => {
    const a = new Device("aa01").type("a");
    const b = new Device("bb02", a.doc).type("b");
    a.pull(b);
    expect(a.heads).toHaveLength(1);
    a.claim("Alice");
    const steps = stepsOf(a.doc);
    const mine = steps.filter((s) => s.actor === "aa01");
    const claim = steps.at(-1) as Step;
    const previous = mine.at(-2) as Step;
    expect(pastOf(steps, b.heads).has(previous.hash)).toBe(true);
    expect(claim.deps).toContain(previous.hash);
    expect(claim.deps).toContain(b.heads[0]);
    expect(claim.deps).toHaveLength(2);
  });

  describe("properties", () => {
    const who = fc.constantFrom("bob", "carol", "alice");
    const spec = fc.record({
      who,
      kind: fc.constantFrom("edit", "edit", "edit", "action", "claim"),
      gap: fc.constantFrom(0, 1, 9, 11, 25),
      back: fc.constantFrom(0, 0, 0, 2),
      fast: fc.boolean(),
      picks: fc.array(fc.nat(), { maxLength: 3 }),
    });
    const heads = fc.array(fc.nat(), { maxLength: 3 });
    const depsOf = (i: number, picks: readonly number[]): string[] =>
      i === 0 ? [] : picks.length ? [...new Set(picks.map((p) => `h${p % i}`))] : [`h${i - 1}`];

    it("E2E3j-P1 the visible sessions do not change when someone who never edits claims anywhere; sessions cover every step and chain their heads", () => {
      fc.assert(
        fc.property(fc.array(spec, { minLength: 1, maxLength: 14 }), heads, (specs, headPicks) => {
          // Alice never edits: she only claims. The state says what the current session is, to know
          // where her claim is carried (and so where a fast clock must change nothing).
          let cur: "none" | "plain" | "action" | "hidden" = "none";
          let cum = 0;
          const steps: Step[] = [];
          const honestTimes: number[] = [];
          specs.forEach((x, i) => {
            cum += x.gap * MIN_MS;
            let time = BASE + cum - (x.who === "alice" ? 0 : x.back * MIN_MS);
            let honest = time; // the time without a fast clock: what a dependent may take as its own
            let message: string | null = null;
            if (x.who === "alice") {
              message = claimMsg("Alice");
              if (cur === "plain") {
                time += x.fast ? 30 * MIN_MS : 0;
                // Carried: its own clock is not believed (CS-5), so a dependent may take only the time
                // of its dependencies, as `sessionsOf` does; its own time here would let a later
                // uncarried claim bring a time the stripped history does not have (seed 709375637).
                honest = Math.max(
                  0,
                  ...depsOf(i, x.picks).map((d) => honestTimes[Number(d.slice(1))] as number),
                );
              } else {
                // Not carried: its clock is believed as before, so it must not look backward: it takes
                // the time of its latest dependency (0 if none, as `sessionsOf` reads a missing one: a
                // later BASE would make its dependents look backward, which the stripped history cannot).
                time = Math.max(
                  0,
                  ...depsOf(i, x.picks).map((d) => honestTimes[Number(d.slice(1))] as number),
                );
                honest = time;
                cur = "hidden";
              }
            } else if (x.kind === "action") {
              message = revertMsg;
              cur = "action";
            } else {
              cur = "plain";
            }
            honestTimes.push(honest);
            steps.push({
              hash: `h${i}`,
              actor: x.who,
              time,
              deps: depsOf(i, x.picks),
              message,
              maxOp: i,
            });
          });
          const now = BASE + cum;
          const alice = new Set(steps.filter((s) => s.actor === "alice").map((s) => s.hash));
          const others = steps.filter((s) => !alice.has(s.hash));
          const head =
            headPicks.length && others.length
              ? [...new Set(headPicks.map((p) => (others[p % others.length] as Step).hash))]
              : [];
          // The same steps without Alice's claims: each removed claim replaced, in the steps that
          // depend on it, by its own dependencies.
          const expanded = new Map<string, string[]>();
          const stripped: Step[] = [];
          for (const s of steps) {
            const deps = [...new Set(s.deps.flatMap((d) => expanded.get(d) ?? [d]))];
            if (alice.has(s.hash)) expanded.set(s.hash, deps);
            else stripped.push({ ...s, deps });
          }
          const past = pastOf(steps, head);
          const sessions = sessionsOf(steps, now, undefined, past);
          const want = sessionsOf(stripped, now, undefined, pastOf(stripped, head));
          const shape = (s: Session) => ({
            id: s.id,
            actor: s.actor,
            count: s.count,
            start: s.start,
            end: s.end,
            skewed: s.skewed,
            claimOnly: s.claimOnly,
            action: s.action,
          });
          expect(visible(sessions).map(shape)).toEqual(visible(want).map(shape));
          // Every step is in exactly one session; the sessions are contiguous and chain their heads.
          expect(sessions[0]?.from).toBe(0);
          expect(sessions.at(-1)?.to).toBe(steps.length - 1);
          for (const [i, s] of sessions.entries()) {
            if (i > 0) {
              expect(s.from).toBe((sessions[i - 1] as Session).to + 1);
              expect(s.before).toEqual((sessions[i - 1] as Session).after);
            }
            expect(s.count + s.carried.length).toBe(s.to - s.from + 1);
            for (const c of s.carried) {
              expect(c > s.from && c <= s.to && alice.has((steps[c] as Step).hash)).toBe(true);
            }
            expect(alice.has((steps[s.last] as Step).hash) && !s.claimOnly).toBe(false);
          }
          if (!sessions.some((s) => s.claimOnly)) {
            expect(sessionsBefore(sessions, steps, head)).toBe(
              sessionsBefore(want, stripped, head),
            );
          }
        }),
        {
          numRuns: 300,
          examples: [
            // A claim that is not carried, then a dependent with a skewed clock: its skew must not
            // depend on the claim's time.
            [
              [
                { who: "bob", kind: "action", gap: 0, back: 0, fast: false, picks: [] },
                { who: "alice", kind: "claim", gap: 0, back: 0, fast: false, picks: [] },
                { who: "bob", kind: "edit", gap: 0, back: 2, fast: false, picks: [1] },
              ],
              [],
            ],
          ],
        },
      );
    });

    it("E2E3j-P2 with claimants who edit, the visible sessions equal the reference grouping", () => {
      fc.assert(
        fc.property(fc.array(spec, { minLength: 1, maxLength: 14 }), heads, (specs, headPicks) => {
          let cum = 0;
          const steps: Step[] = specs.map((x, i) => {
            cum += x.gap * MIN_MS;
            const message =
              x.kind === "action" ? revertMsg : x.kind === "claim" ? claimMsg(x.who) : null;
            return {
              hash: `h${i}`,
              actor: x.who,
              time: BASE + cum - x.back * MIN_MS,
              deps: depsOf(i, x.picks),
              message,
              maxOp: i,
            };
          });
          const head = headPicks.length
            ? [...new Set(headPicks.map((p) => `h${p % steps.length}`))]
            : [];
          const past = pastOf(steps, head);
          const isAction = (s: Step) => s.message === revertMsg;
          const isClaim = (s: Step) => s.message?.startsWith("inkwell:claim:") === true;
          // Reference: first drop the claims that are carried, then group what is left.
          type G = {
            id: string;
            actor: string;
            count: number;
            start: number;
            end: number;
            claimOnly: boolean;
            action: boolean;
            lastOwn: Step;
          };
          const groups: G[] = [];
          for (const s of steps) {
            const g = groups.at(-1);
            if (g && !g.action && isClaim(s) && g.actor !== s.actor) continue; // carried
            if (
              g &&
              !g.action &&
              !isAction(s) &&
              g.actor === s.actor &&
              past.has(g.lastOwn.hash) === past.has(s.hash) &&
              Math.max(0, s.time - g.end) <= SESSION_GAP_MS
            ) {
              g.count++;
              g.end = Math.max(g.end, s.time);
              g.claimOnly &&= isClaim(s);
              g.lastOwn = s;
            } else {
              groups.push({
                id: s.hash,
                actor: s.actor,
                count: 1,
                start: s.time,
                end: s.time,
                claimOnly: isClaim(s),
                action: isAction(s),
                lastOwn: s,
              });
            }
          }
          const sessions = sessionsOf(steps, BASE + cum + 1000 * MIN_MS, undefined, past);
          const shape = (s: Session) => ({
            id: s.id,
            actor: s.actor,
            count: s.count,
            start: s.start,
            end: s.end,
            claimOnly: s.claimOnly,
            action: !!s.action,
          });
          expect(visible(sessions).map(shape)).toEqual(
            groups
              .filter((g) => !g.claimOnly)
              .map(({ id, actor, count, start, end, claimOnly, action }) => ({
                id,
                actor,
                count,
                start,
                end,
                claimOnly,
                action,
              })),
          );
        }),
        { numRuns: 300 },
      );
    });
  });
});

// E2E3d (docs/plans/2026-12-03-e2e3d-own-actor.md): the author of a change is the actor it was written
// for, not the one Automerge derived when a change is written at heads without that actor's latest change.
describe("E2E3d the author of a change (OA-1)", () => {
  const PREFIX = "13b22309";
  /** LEB128 of `n`, as the hex of its bytes. */
  const leb = (n: number): string => {
    let out = "";
    let rest = n;
    do {
      const byte = rest & 0x7f;
      rest = Math.floor(rest / 128);
      out += (rest > 0 ? byte | 0x80 : byte).toString(16).padStart(2, "0");
    } while (rest > 0);
    return out;
  };
  const derive = (level: number, base: string): string => PREFIX + leb(level) + base;
  const X = "aa01bb02cc03dd04";
  const hexBytes = (bytes: number[]): string =>
    bytes.map((b) => b.toString(16).padStart(2, "0")).join("");

  /** The change written under `A.changeAt` for the new heads, as its metadata says. */
  const written = (doc: A.Doc<unknown>, before: A.Heads): A.ChangeMetadata => {
    const metas = A.getChangesMetaSince(doc, before).filter((m) => !before.includes(m.hash));
    return metas.at(-1) as A.ChangeMetadata;
  };

  it("E2E3d-D1 Automerge 3.5.0 commits a change at heads without the actor's latest change under 13b22309 01 and the actor, with exactly those heads as deps, and a second such change under 13b22309 02", () => {
    let doc = A.from({ text: "" }, { actor: X });
    doc = A.change(doc, (d) => A.splice(d, ["text"], 0, 0, "a"));
    const h1 = A.getHeads(doc);
    doc = A.change(doc, (d) => A.splice(d, ["text"], 1, 0, "b"));
    const h2 = A.getHeads(doc);
    // The actor's latest change is not in the heads: isolated.
    const first = A.changeAt(doc, h1, (d) => A.splice(d, ["text"], 0, 0, "1"));
    const m1 = written(first.newDoc, h2);
    expect(m1.actor).toBe(`${PREFIX}01${X}`);
    expect(m1.deps).toEqual(h1);
    // The level-1 actor's latest change is outside the heads too: the next level.
    const second = A.changeAt(first.newDoc, h1, (d) => A.splice(d, ["text"], 0, 0, "2"));
    const m2 = written(second.newDoc, A.getHeads(first.newDoc));
    expect(m2.actor).toBe(`${PREFIX}02${X}`);
    expect(m2.deps).toEqual(h1);
    // The actor's latest change is among the heads: written under the actor itself.
    const third = A.changeAt(second.newDoc, A.getHeads(second.newDoc), (d) =>
      A.splice(d, ["text"], 0, 0, "3"),
    );
    expect(written(third.newDoc, A.getHeads(second.newDoc)).actor).toBe(X);
  });

  it("E2E3d-T4 OA-1 authorActor maps an isolated actor to its base and leaves every other actor unchanged; an own actor starting with the prefix stays one person with its changes", () => {
    for (const level of [1, 127, 128, 300]) expect(authorActor(derive(level, X))).toBe(X);
    for (const plain of [
      X,
      "",
      "aa01",
      PREFIX,
      `${PREFIX}01`,
      `${PREFIX}80`,
      `${PREFIX}8080`,
      `13b22308${leb(1)}${X}`,
    ])
      expect(authorActor(plain), plain).toBe(plain);
    // A level of zero is not an isolated actor (OA-1: n >= 1), nor one of eleven bytes.
    expect(authorActor(derive(0, X))).toBe(derive(0, X));
    // An overlong level (eleven bytes), a zero level in two bytes, and a huge base in linear time.
    const overlong = `${PREFIX}${"80".repeat(10)}01${X}`;
    expect(authorActor(overlong)).toBe(overlong);
    expect(authorActor(`${PREFIX}8000${X}`)).toBe(`${PREFIX}8000${X}`);
    const big = "ab".repeat(50_000);
    const started = performance.now();
    expect(authorActor(derive(300, big))).toBe(big);
    expect(performance.now() - started).toBeLessThan(200);
    // A device whose own random actor happens to start with the prefix: it is still one person.
    const odd = `${PREFIX}0abeef01`;
    expect(authorActor(odd)).toBe("beef01");
    const d = new Device(odd).type("a ", 0, 1);
    const later = new Device("aa01", d.doc).type("b", 2, 1);
    const mine = mineFrom([odd, "aa01"]);
    const sessions = history(later.doc, later.clock * 1000, mine);
    expect(sessions).toHaveLength(1);
    expect(authorBook(claimsOf(stepsOf(later.doc)), { mine })(sessions[0]?.actor ?? "").mine).toBe(
      true,
    );
  });

  it("E2E3d-P1 OA-1 for any base and any level, multi-byte included, the derived actor's author is the base; actors without the prefix are unchanged", () => {
    const base = fc
      .array(fc.integer({ min: 0, max: 255 }), { minLength: 1, maxLength: 16 })
      .map(hexBytes);
    const level = fc.oneof(
      fc.integer({ min: 1, max: 127 }),
      fc.integer({ min: 128, max: 2 ** 20 }),
    );
    fc.assert(
      fc.property(level, base, (n, b) => {
        expect(authorActor(derive(n, b))).toBe(b);
      }),
      { numRuns: 300 },
    );
    fc.assert(
      fc.property(fc.string(), (actor) => {
        fc.pre(!actor.startsWith(PREFIX));
        expect(authorActor(actor)).toBe(actor);
      }),
      { numRuns: 300 },
    );
  });

  /** X types, says who it is, and writes once more at heads without its claim: one isolated change. */
  function isolated() {
    const dev = new Device(X).type("a ", 0, 1);
    const h1 = dev.heads;
    dev.claim("Alice", "peer-alice").type("b ", 2, 1);
    const at = A.changeAt(dev.doc, h1, { time: dev.clock + 1 }, (d) =>
      A.splice(d, ["text"], 0, 0, "i"),
    );
    dev.doc = at.newDoc;
    dev.type("c", 3, 1);
    return dev;
  }

  it("E2E3d-T5 OA-1 this device's isolated change is in its session, mine, named by its claim, unmarked", async () => {
    const dev = isolated();
    const steps = stepsOf(dev.doc);
    expect(new Set(steps.map((s) => s.actor)), "every step is the device's").toEqual(new Set([X]));
    expect(A.getChangesMetaSince(dev.doc, []).some((m) => m.actor === derive(1, X))).toBe(true);
    const mine = mineFrom([X]);
    const sessions = history(dev.doc, dev.clock * 1000 + 1000, mine);
    expect(sessions.filter((s) => !s.claimOnly)).toHaveLength(1);
    const book = authorBook(claimsOf(steps), { mine });
    for (const s of sessions)
      expect(book(s.actor)).toMatchObject({ name: "Alice", mine: true, known: true });
    const blame = await blameOf(dev.doc, sessions);
    expect(changeMarks(dev.doc, blame, 0, book)).toEqual([]);
  });

  it("E2E3d-T6 OA-1 a peer names this device's isolated change with its claim, in its session", async () => {
    const dev = isolated();
    const peer = new Device("bb09", dev.doc);
    const steps = stepsOf(peer.doc);
    const sessions = history(peer.doc, dev.clock * 1000 + 1000, mineFrom(["bb09"]));
    const visible = sessions.filter((s) => !s.claimOnly);
    expect(visible).toHaveLength(1);
    expect(visible[0]?.actor).toBe(X);
    expect(visible[0]?.count).toBe(
      history(dev.doc, dev.clock * 1000 + 1000, mineFrom([X])).find((s) => !s.claimOnly)?.count,
    );
    const who = authorBook(claimsOf(steps), { mine: mineFrom(["bb09"]) })(X);
    expect(who).toMatchObject({ name: "Alice", mine: false, known: true });
  });
});

describe("X04b one correction, one entry (UX-X04b-2)", () => {
  it("X04b-T16 UX-X04b-2 fix steps with the same cause written by several devices are one entry; another cause is another", () => {
    const base = new Device("0a01").set("= Titre\n");
    const a = new Device("11aa", base.doc);
    const b = new Device("33aa", base.doc);
    const same = actionMessage("fix", '[{"kept":{"change":"k1","actor":"11aa"},"lost":["l1"]}]');
    const other = actionMessage("fix", '[{"kept":{"change":"k2","actor":"11aa"},"lost":["l2"]}]');
    a.edit((d) => A.splice(d, ["text"], 0, 1, ""), 1, same);
    b.edit((d) => A.splice(d, ["text"], 0, 1, ""), 1, same);
    b.type("x", 0, 1);
    a.sync(b);
    a.edit((d) => A.splice(d, ["text"], 0, 1, ""), 1, other);
    const fixes = (ss: Session[]) => ss.filter((s) => s.action?.kind === "fix");
    const all = sessionsOf(stepsOf(a.doc));
    expect(fixes(all), "precondition: three fix steps, each its own session").toHaveLength(3);
    const shown = oneEntryPerFix(all);
    expect(fixes(shown).map((s) => s.action?.label)).toEqual([
      parseAction(same)?.label,
      parseAction(other)?.label,
    ]);
    expect(shown.filter((s) => !s.action)).toEqual(all.filter((s) => !s.action));
  });
});
