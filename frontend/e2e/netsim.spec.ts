import { execFile, execFileSync, spawnSync } from "node:child_process";
import {
  cpSync,
  existsSync,
  mkdtempSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { dirname, join } from "node:path";
import { isDeepStrictEqual, promisify } from "node:util";
import type { Browser, Page } from "@playwright/test";
import { digestsOf, holdsBytes, readBytes, seededBytes } from "./disk";
import { expect, test } from "./fixtures";
import { docText, joinAs, open, pair, pasteAtEnd, typeAtEnd } from "./helpers";
import { projectDir } from "./sheetHelpers";

// Driven by scripts/netsim/run.sh, which builds the network (two homes behind NATs and a
// public relay, in network namespaces), starts the instances inside it and runs the
// scenario named by NETSIM_SCENARIO. The browser reaches the instances only through unix
// sockets bridged to the loopback; the instances reach each other only through the NATs.

const scenario = process.env.NETSIM_SCENARIO ?? "0";
const topology = process.env.NETSIM_TOPOLOGY ?? "";
const out = process.env.NETSIM_OUT ?? ".";

const topo = (...args: string[]) => execFileSync(topology, args, { encoding: "utf8" }).trim();
const packets = (nat: string, counter: "direct" | "egress") =>
  Number(topo("counter", nat, counter));
/** Packets that crossed a hole punched between two NATs, all NATs together. */
const directPackets = () =>
  ["nat-a", "nat-b", "nat-c"].reduce((n, nat) => n + packets(nat, "direct"), 0);
// The impaired scenarios (5-9) run once per seed (and scenarios 8 and 9 once per variant): `run` names the
// run's files, `seed` drives netem, the typing schedule and the payloads.
const run = process.env.NETSIM_RUN ?? scenario;
const seed = Number(process.env.NETSIM_SEED ?? "0") || 0;
const variant = process.env.NETSIM_VARIANT ?? "";
const strict = process.env.NETSIM_EXPECT === "strict";
const note = (text: string) => writeFileSync(join(out, `${run}.txt`), text);

async function twoPeople(browser: Browser) {
  const alice = await open(browser, "http://127.0.0.1:18081/");
  const bob = await open(browser, "http://127.0.0.1:18082/", true);
  await pair(alice, bob);
  return { alice, bob };
}

/** Both documents contain every given text and are identical. */
async function converge(a: Page, b: Page, texts: string[], timeout: number) {
  for (const p of [a, b]) {
    for (const text of texts) {
      await expect(p.locator(".cm-content")).toContainText(text, { timeout });
    }
  }
  await expect.poll(() => docText(a), { timeout }).toBe(await docText(b));
}

test("scenario 1: cone NAT, direct link after hole punching", async ({ browser }) => {
  const { alice, bob } = await twoPeople(browser);
  const t0 = Date.now();
  await expect
    .poll(
      async () => {
        await typeAtEnd(alice, "a");
        return directPackets();
      },
      { timeout: 90_000, intervals: [1_000], message: "no direct traffic between the two NATs" },
    )
    .toBeGreaterThan(0);
  const secs = Math.round((Date.now() - t0) / 1000);
  await typeAtEnd(bob, " bob");
  await converge(alice, bob, ["bob"], 30_000);
  await linkScope({ alice, bob });
  note(`direct ${secs} s after both synced, ${directPackets()} packets across the NATs`);
});

test("scenario 2: symmetric NAT, the link stays relayed", async ({ browser }) => {
  const { alice, bob } = await twoPeople(browser);
  // Long enough for hole punching to try, fail and retry.
  await alice.waitForTimeout(45_000);
  await typeAtEnd(alice, "via le relais ");
  // Bob types once Alice's sentence has reached him: typing while her letters still arrive interleaves the two
  // texts (a correct merge), which the contiguous checks below would read as a failure (main, run 45022971739).
  await expect(bob.locator(".cm-content")).toContainText("via le relais", { timeout: 30_000 });
  await typeAtEnd(bob, "bob aussi");
  await converge(alice, bob, ["via le relais", "bob aussi"], 30_000);
  expect(directPackets(), "packets crossed between the NATs").toBe(0);
  await linkScope({ alice, bob });
  note("relayed only, 0 packets across the NATs, text converged");
});

test("scenario 3: alice offline for 60 s while both type", async ({ browser }) => {
  const { alice, bob } = await twoPeople(browser);
  await typeAtEnd(alice, "avant ");
  await expect(bob.locator(".cm-content")).toContainText("avant");

  topo("alice-detach");
  await typeAtEnd(alice, "alice-seule ");
  await typeAtEnd(bob, "bob-ici ");
  await alice.waitForTimeout(60_000);
  expect(await docText(alice)).not.toContain("bob-ici");
  topo("alice-attach", "nat-a");

  const t0 = Date.now();
  await converge(alice, bob, ["alice-seule", "bob-ici"], 60_000);
  note(`converged ${Math.round((Date.now() - t0) / 1000)} s after alice came back`);
});

test("scenario 4: alice moves from nat-a to nat-c", async ({ browser }) => {
  const { alice, bob } = await twoPeople(browser);
  await typeAtEnd(alice, "avant ");
  await expect(bob.locator(".cm-content")).toContainText("avant");
  const viaC = packets("nat-c", "egress");

  topo("alice-detach");
  await typeAtEnd(alice, "alice-en-route ");
  await typeAtEnd(bob, "bob-ici ");
  await alice.waitForTimeout(5_000);
  topo("alice-attach", "nat-c");

  const t0 = Date.now();
  await converge(alice, bob, ["alice-en-route", "bob-ici"], 90_000);
  expect(packets("nat-c", "egress"), "alice's traffic through nat-c").toBeGreaterThan(viaC);
  note(
    `new public address 11.0.0.4, converged ${Math.round((Date.now() - t0) / 1000)} s after the move`,
  );
});

// ─── Impaired network (docs/plans/2026-11-08-netsim-impaired-plan.md, tests NI-1..NI-4) ───

const sleep = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));

/** Mulberry32: a small seeded generator, so the typing schedule and the payloads replay. */
function rng(salt: number) {
  let a = (seed * 7919 + salt * 104729 + 1) >>> 0;
  return () => {
    a = (a + 0x6d2b79f5) >>> 0;
    let t = a;
    t = Math.imul(t ^ (t >>> 15), t | 1);
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61);
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296;
  };
}

/** `n` seeded characters from U+4E00..U+5DFF: 12 bits each, so the text does not compress away. */
function cjk(n: number, random: () => number) {
  let text = "";
  for (let i = 0; i < n; i += 4096) {
    const chunk = Math.min(4096, n - i);
    text += String.fromCharCode(
      ...Array.from({ length: chunk }, () => 0x4e00 + Math.floor(random() * 4096)),
    );
  }
  return text;
}

// Clauses. A scenario records one verdict per clause of the plan (C1, C2, ...), keeps going when
// one is red, and writes them all to results/<run>.json before failing the test: a red clause
// never hides the others. Scenario 7 carries declared known failures (decisions Q2 and
// 2026-11-09, until ADR 0034 step 6): they are executed and reported on every run, but do not
// block, unless NETSIM_EXPECT=strict. Only a measured miss is downgraded: a harness error stays
// red. A known failure that passes is reported as XPASS, the signal to flip it to strict.
// Scenario 6 C2 was flipped to strict on 2026-11-09: rule L (block RL1) closed the silent loss and
// it passed on every run since (seeds 1-3 and a random seed). Scenario 7 C1 was flipped to strict the
// same day: block SP1 delivers the paste at the first attempt (94-95 s on seeds 1-3, E3).
const KNOWN_FAILURES: Record<string, Record<string, string>> = {
  "7": {
    C2: "typed frames wait behind a paste in the relay path on a link under ~10 KiB/s: worst 44.8-53.3 s with block SP1 (E3, 2026-11-09; no resend, no outage, every token arrives); closed by ADR 0034 steps 4-6 (a priority lane for typing)",
  },
};

type Verdict = "pass" | "fail" | "known-failure" | "blocked";
interface ClauseResult {
  id: string;
  title: string;
  bound: string;
  status: Verdict;
  measured: string;
  known?: string;
  xpass?: boolean;
}
const clauses: ClauseResult[] = [];

/**
 * The reasons for which a page's webview dropped a frame: its `bridge: dropped frame: <reason>` console warnings
 * (workspace.svelte.ts), in order. Block NI2a reads Bob's.
 */
function watchDrops(p: Page): string[] {
  const seen: string[] = [];
  p.on("console", (m) => {
    const text = m.text();
    const i = text.indexOf("dropped frame: ");
    if (i >= 0) seen.push(text.slice(i + "dropped frame: ".length));
  });
  return seen;
}

/** The link metrics (plan section 7, `window.__inkwellLinks`) are not exposed by this build. */
class MetricsMissing extends Error {}

async function clause(
  id: string,
  title: string,
  bound: string,
  check: () => Promise<{ ok: boolean; measured: string }>,
) {
  let status: Verdict;
  let measured: string;
  let missed = false; // a measured miss, as opposed to a harness error or a blocked clause
  try {
    const verdict = await check();
    status = verdict.ok ? "pass" : "fail";
    missed = !verdict.ok;
    measured = verdict.measured;
  } catch (e) {
    status = e instanceof MetricsMissing ? "blocked" : "fail";
    measured = e instanceof MetricsMissing ? e.message : `error: ${String(e).slice(0, 300)}`;
  }
  const known = KNOWN_FAILURES[scenario]?.[id];
  if (known && !strict && missed) status = "known-failure";
  const xpass = Boolean(known) && status === "pass";
  clauses.push({
    id,
    title,
    bound,
    status,
    measured,
    ...(known ? { known } : {}),
    ...(xpass ? { xpass } : {}),
  });
  console.log(`netsim ${run} ${id} ${status}: ${title} [${bound}] measured ${measured}`);
  if (xpass) console.log(`netsim ${run} ${id} XPASS: known failure passes, flip it to strict`);
}

/** Writes results/<run>.json and fails the test when a clause is red (a known failure is not). */
function finish(extra: Record<string, unknown> = {}) {
  writeFileSync(
    join(out, `${run}.json`),
    JSON.stringify(
      {
        scenario,
        run,
        variant,
        seed,
        expect: strict ? "strict" : "characterize",
        ...extra,
        clauses,
      },
      null,
      2,
    ),
  );
  note(clauses.map((c) => `${c.id} ${c.status}${c.xpass ? " (XPASS)" : ""}`).join(", "));
  const red = clauses.filter((c) => c.status === "fail" || c.status === "blocked");
  expect(
    red.map((c) => `${c.id} ${c.status}: ${c.title} (${c.measured})`),
    "red clauses",
  ).toEqual([]);
}

interface Link {
  peer?: string;
  path?: string;
  rttMs?: number | null;
  lossPct?: number | null;
  downsTotal?: number;
  syncSent?: number;
  [key: string]: unknown;
}

/** The link list the people popover reads: every person this instance is connected to. */
async function links(p: Page): Promise<Link[]> {
  const value = await p.evaluate(() => {
    const f = (globalThis as { __inkwellLinks?: () => unknown }).__inkwellLinks;
    return typeof f === "function" ? { value: f() } : undefined;
  });
  if (value === undefined)
    throw new MetricsMissing(
      "window.__inkwellLinks is not exposed (link metrics contract, plan section 7)",
    );
  const v = value.value as unknown;
  if (Array.isArray(v)) return v as Link[];
  const inner = (v as { links?: unknown } | null)?.links ?? v;
  if (Array.isArray(inner)) return inner as Link[];
  return Object.values((inner ?? {}) as Record<string, Link>);
}

/** The link-scope figures of one link entry (spec §8.8.10, block PQ1d2c5), as the Links notification carries them. */
const SCOPE_COUNTERS = [
  "keyRefused",
  "rejudgeClosed",
  "scopedConns",
  "scopedUnbound",
  "dialsAfterPin",
] as const;

/**
 * Writes results/<run>-linkscope.json, the link-scope readout of a run (block PQ1d2c5): for each page the raw link
 * entries it read with their link-scope figures, and the figures summed over them (connectedBeforePin: any). The
 * gate recomputes the sums from the raw entries, so the summary cannot be written apart from the counters. A page
 * is read once a link of it carried a scoped stream, or after 20 s: what it then holds is what the run measured.
 */
async function linkScope(pages: Record<string, Page>) {
  const report: Record<string, unknown>[] = [];
  for (const [name, page] of Object.entries(pages)) {
    let entries: Link[] = [];
    try {
      await expect
        .poll(
          async () => {
            entries = await links(page);
            return entries.some((l) => Number(l.scopedConns) >= 1);
          },
          { timeout: 20_000, intervals: [500] },
        )
        .toBe(true);
    } catch {
      // The readout is written as read: a run that carried no scoped stream shows it.
    }
    const raw = entries.map((l) => ({
      peer: l.peer,
      ...Object.fromEntries(SCOPE_COUNTERS.map((k) => [k, l[k]])),
      connectedBeforePin: l.connectedBeforePin,
    }));
    const sum = (k: (typeof SCOPE_COUNTERS)[number]) =>
      raw.reduce((n, l) => n + Number(l[k] ?? 0), 0);
    report.push({
      name,
      ...Object.fromEntries(SCOPE_COUNTERS.map((k) => [k, sum(k)])),
      connectedBeforePin: raw.some((l) => l.connectedBeforePin === true),
      links: raw,
    });
  }
  writeFileSync(join(out, `${run}-linkscope.json`), JSON.stringify({ pages: report }, null, 2));
}

/**
 * CL1 (docs/plans/2026-11-15-cl1-claim-on-local-edits.md, « Observed, not inferred »): the claim changes
 * this page has seen, with the time it saw each (`window.__inkwellClaims`, instrumented builds). Undefined
 * when the build does not expose them; a report, never a clause.
 */
async function claimsSeen(p: Page) {
  return p.evaluate(() => {
    const f = (globalThis as { __inkwellClaims?: () => unknown }).__inkwellClaims;
    return typeof f === "function"
      ? (f() as { actor: string; mine: boolean; at: number; atAttach: boolean }[])
      : undefined;
  });
}

const only = async (p: Page): Promise<Link> => {
  const ls = await links(p);
  if (ls.length !== 1) throw new Error(`expected 1 link, got ${ls.length}: ${JSON.stringify(ls)}`);
  return ls[0];
};
/**
 * Polls the link list until `ok` holds for exactly one link, for at most `timeoutMs` (the bound of
 * the clause that waits, never longer). A miss comes back as data (`count`, `link` of the last
 * read, `at` the wall-clock time that read returned); a harness error (metrics missing, page gone)
 * propagates.
 */
async function awaitOnly(
  p: Page,
  timeoutMs: number,
  ok: (l: Link) => boolean = () => true,
  everyMs = 1000,
): Promise<{ ms?: number; link?: Link; count: number; at?: number }> {
  const t0 = Date.now();
  let last: { link?: Link; count: number; at?: number } = { count: -1 };
  for (;;) {
    const ls = await links(p);
    last = { link: ls.length === 1 ? ls[0] : undefined, count: ls.length, at: Date.now() };
    if (last.link && ok(last.link)) return { ...last, ms: Date.now() - t0 };
    if (Date.now() - t0 + everyMs > timeoutMs) return last;
    await sleep(everyMs);
  }
}
const field = (l: Link, key: string): number | undefined =>
  typeof l[key] === "number" ? (l[key] as number) : undefined;
const isDirect = (l: Link) => l.path === "direct" || l.path === "lan";

/** Qdisc statistics of one profile, as {ns, dev, bytes, sent, dropped, overlimits} rows. */
function qstats(profile: string) {
  return topo("qstats", profile)
    .split("\n")
    .filter(Boolean)
    .map((line) => {
      const [ns, dev, ...kv] = line.split(" ");
      const stat = Object.fromEntries(kv.map((x) => x.split("=")).map(([k, v]) => [k, Number(v)]));
      return {
        ns,
        dev,
        bytes: stat.bytes ?? 0,
        sent: stat.sent ?? 0,
        dropped: stat.dropped ?? 0,
        overlimits: stat.overlimits ?? 0,
      };
    });
}

/**
 * Types seeded unique tokens (`a001x `) at the end of a document, one per `periodMs` (+-20 %),
 * until `count` are written or `stop()`. The history (tokens and when each was written) is what
 * the checker reads afterwards, as in Jepsen: nothing is judged from what the screen happens to
 * show. A token is one atomic edit: two people typing keystrokes at the same place interleave
 * their characters (that is how a text CRDT merges), which would split the tokens.
 */
function typist(
  page: Page,
  prefix: string,
  periodMs: number,
  salt: number,
  opts: { count?: number } = {},
) {
  const random = rng(salt); // one generator per typist: the seed replays each schedule
  const tokens: string[] = [];
  const times: number[] = [];
  let stopped = false;
  const done = (async () => {
    while (!stopped && tokens.length < (opts.count ?? Number.POSITIVE_INFINITY)) {
      const token = `${prefix}${String(tokens.length + 1).padStart(3, "0")}x `;
      await pasteAtEnd(page, token);
      tokens.push(token);
      times.push(Date.now());
      await sleep(periodMs * (0.8 + 0.4 * random()));
    }
  })();
  return {
    tokens,
    times,
    done,
    stop: async () => {
      stopped = true;
      await done;
    },
  };
}

/** Every token of `all` is in `text` exactly once; returns the missing and the duplicated. */
function check(text: string, all: string[]) {
  const missing: string[] = [];
  const duplicated: string[] = [];
  for (const token of all) {
    const n = text.split(token).length - 1;
    if (n === 0) missing.push(token);
    else if (n > 1) duplicated.push(token);
  }
  return { missing, duplicated };
}

/** Polls `step` every `everyMs` until it returns true; the time it took, or undefined at the deadline. */
async function until(step: () => Promise<boolean>, timeoutMs: number, everyMs = 1000) {
  const t0 = Date.now();
  while (Date.now() - t0 < timeoutMs) {
    if (
      await step().catch((e) => {
        if (e instanceof MetricsMissing) throw e;
        return false;
      })
    )
      return Date.now() - t0;
    await sleep(everyMs);
  }
  return undefined;
}

/**
 * Page-side checks. A poll that shipped a 100-300 KB document over CDP every second would be slow
 * and would load the machine under test: the needles are stored in the page once (`stash`) and
 * `probe` returns the length, a hash and, per needle, whether the document contains it.
 */
const stash = (p: Page, key: string, needles: string[]) =>
  p.evaluate(
    ([k, n]) => {
      (globalThis as Record<string, unknown>)[`__ns_${k}`] = n;
    },
    [key, needles] as const,
  );
const probe = (p: Page, key: string) =>
  p.evaluate((k) => {
    const g = globalThis as { __inkwellDocText?: () => string | undefined } & Record<
      string,
      unknown
    >;
    const raw = g.__inkwellDocText?.();
    if (raw === undefined)
      throw new Error("probe: no __inkwellDocText (build with VITE_E2E_OBSERVE=1)");
    const text = raw.replace(/[\u200b\u2060\n]/g, "");
    let hash = 2166136261; // FNV-1a
    for (let i = 0; i < text.length; i++)
      hash = Math.imul(hash ^ text.charCodeAt(i), 16777619) >>> 0;
    const needles = (g[`__ns_${k}`] as string[] | undefined) ?? [];
    return { len: text.length, hash, has: needles.map((n) => text.includes(n)) };
  }, key);

/**
 * Clause SI1 (block SI1, W33): the header never says « Synchronisé » while a token of the other
 * side is missing. `shown` is what the header displays now, read beside the links from the page's
 * `__inkwellLinks` debug store. Two kinds of lie are looked for, each sound (a text read after the
 * header cannot hide a token that was missing when the header was read):
 *  - in: the viewer shows « Synchronisé » while a token the other side typed more than
 *    SI_GRACE_MS ago is missing from the viewer's text (a change the other side has not even sent
 *    yet cannot be known: that limit holds by construction, hence the grace);
 *  - out: the viewer shows « Synchronisé » while a token it typed itself is missing from the
 *    other side's text.
 */
const SI_GRACE_MS = 3000;
type Owned = { text: string; at: number };
const shownState = (p: Page) =>
  p.evaluate(() => {
    const store = (globalThis as { __inkwellLinks?: { shown?: () => string } }).__inkwellLinks;
    return typeof store?.shown === "function" ? store.shown() : undefined;
  });
function syncWatch(pages: [Page, Page], owned: () => [Owned[], Owned[]], everyMs = 750) {
  const lies: string[] = [];
  const t0w = Date.now();
  const count = { samples: 0, synced: 0 };
  let stopped = false;
  const sampleOne = async (v: 0 | 1) => {
    const [viewer, other] = [pages[v], pages[1 - v]];
    const t1 = Date.now();
    const shown = await shownState(viewer);
    if (shown === undefined)
      throw new MetricsMissing("window.__inkwellLinks.shown is not exposed (block SI1)");
    count.samples++;
    if (shown !== "synced") return;
    count.synced++;
    const [mine, theirs] = [owned()[v], owned()[1 - v]];
    const old = (items: Owned[], grace: number) =>
      items.filter((i) => i.at < t1 - grace).map((i) => i.text);
    const [inNeedles, outNeedles] = [old(theirs, SI_GRACE_MS), old(mine, 200)];
    await Promise.all([stash(viewer, "si_in", inNeedles), stash(other, "si_out", outNeedles)]);
    const [inHas, outHas] = await Promise.all([probe(viewer, "si_in"), probe(other, "si_out")]);
    const missIn = inNeedles.filter((_, i) => !inHas.has[i]);
    const missOut = outNeedles.filter((_, i) => !outHas.has[i]);
    if (missIn.length)
      lies.push(
        `t+${((t1 - t0w) / 1000).toFixed(1)}s viewer ${v} synced, ${missIn.length} of the other's tokens missing (${missIn[0].slice(0, 12)})`,
      );
    if (missOut.length)
      lies.push(
        `t+${((t1 - t0w) / 1000).toFixed(1)}s viewer ${v} synced, ${missOut.length} of its own tokens missing at the other (${missOut[0].slice(0, 12)})`,
      );
  };
  let failure: unknown;
  const done = (async () => {
    while (!stopped) {
      try {
        await Promise.all([sampleOne(0), sampleOne(1)]);
      } catch (e) {
        failure = e;
        return;
      }
      await sleep(everyMs);
    }
  })();
  return {
    stop: async () => {
      stopped = true;
      await done;
    },
    verdict: () => {
      if (failure) throw failure;
      return {
        ok: lies.length === 0 && count.samples > 0,
        measured: `${count.samples} header samples, ${count.synced} said Synchronisé, ${lies.length} lies${lies.length ? `: ${lies.slice(0, 3).join("; ")}` : ""}`,
      };
    },
  };
}
const SI_CLAUSE = "never Synchronisé while a token of the other side is missing";
const typed = (t: { tokens: string[]; times: number[] }): Owned[] =>
  t.tokens.map((text, i) => ({ text, at: t.times[i] }));

/**
 * What the outage clauses compare: the counters of every page's link before and after, and what
 * places the last outage of each (`upMs`, `lastDownMs`, read at `at`; see `placeOutages`).
 */
type Snapshot = {
  rows?: { downs?: number; resyncs?: number; upMs?: number; lastDownMs?: number; at?: number }[];
  /** A measured miss: the peer is not an active member (one link) within the wait. */
  missing?: string;
  /** A harness error. */
  error?: unknown;
};
/** Reads each page's link counters, waiting up to `waitMs` (the clause's own bound) for the link to exist. */
async function snapshot(pages: Page[], waitMs = 0): Promise<Snapshot> {
  try {
    const reads = await Promise.all(pages.map((p) => awaitOnly(p, waitMs)));
    const gone = reads.find((r) => !r.link);
    if (gone) return { missing: `expected 1 link, got ${gone.count} (waited ${secs(waitMs)})` };
    return {
      rows: reads.map(({ link: l, at }) => ({
        downs: field(l as Link, "downsTotal"),
        resyncs: field(l as Link, "resyncs"),
        upMs: field(l as Link, "upMs"),
        lastDownMs: field(l as Link, "lastDownMs"),
        at,
      })),
    };
  } catch (error) {
    return { error };
  }
}
/**
 * Rule L: the transport connection is not torn down. `downsTotal` counts real connection losses
 * only, so it must not rise; `resyncs` (a failed send re-synchronised on a surviving connection)
 * is expected to rise and is only reported.
 */
function notTornDown(before: Snapshot, after: Snapshot) {
  for (const s of [before, after]) if (s.error) throw s.error;
  const gone = [before, after].find((s) => s.missing);
  if (gone) return { ok: false, measured: gone.missing as string };
  const b = before.rows ?? [];
  const a = after.rows ?? [];
  const newDowns = a.map((r, i) => (r.downs ?? Number.NaN) - (b[i]?.downs ?? Number.NaN));
  const resyncs = a.map((r, i) =>
    r.resyncs === undefined || b[i]?.resyncs === undefined
      ? "n/a"
      : String(r.resyncs - (b[i].resyncs ?? 0)),
  );
  return {
    ok: newDowns.every((d) => d === 0),
    measured: `new real outages (downsTotal) ${newDowns.join(", ")}; resyncs ${resyncs.join(", ")} (expected to rise)`,
  };
}

/**
 * C3a (HP1, plan section 7): the outages counted at the baseline. The inviter (first row) may have lost
 * the link once if the joiner restarted (`excused`, 0 or 1); the joiner's counter is its new process's
 * own and must be 0. Every other link-down before the baseline fails, restart or not.
 */
function beforeBaseline(base: Snapshot, excused: number) {
  if (base.error) throw base.error;
  if (base.missing) return { ok: false, measured: base.missing };
  const [inviter, joiner] = (base.rows ?? []).map((r) => r.downs ?? Number.NaN);
  return {
    ok: inviter <= excused && joiner === 0,
    measured: `downsTotal at the baseline: inviter ${inviter}, joiner ${joiner}; restart window ${excused ? "identified" : "none"} (excused ${excused})`,
  };
}

type Who = "alice" | "bob" | "carol";
const logOf = (who: Who) => readFileSync(join(out, "..", run, `${who}.log`), "utf8");

/** The restarts of `who` its log records: the harness's (`netsim: restart`, scenario 9) or its own (PC1b). */
function restarts(who: Who): number {
  return [...logOf(who).matchAll(/^netsim: restart \S+ \d+$|msg=restarting/gm)].length;
}

/**
 * Rule J-7 (docs/plans/2026-11-15-pc1b-join.md): the restart lines of a project change in `who`'s log,
 * `time=… level=INFO msg=restarting change=… folder=…`, each with its kind and its slog time (ms).
 */
function changeRestarts(who: Who): { change: string; t: number }[] {
  return [...logOf(who).matchAll(/^time=(\S+) level=INFO msg=restarting change=(\S+) /gm)].map(
    (m) => ({ change: m[2], t: Date.parse(m[1]) }),
  );
}
const joinRestarts = (who: Who) => changeRestarts(who).filter((r) => r.change === "join");

/** The harness's restarts of `who` (run.sh's `netsim: restart <who> <ms>`), each with its time (ms). */
function harnessRestarts(who: Who): number[] {
  return [...logOf(who).matchAll(/^netsim: restart (\S+) (\d+)$/gm)]
    .filter((m) => m[1] === who)
    .map((m) => Number(m[2]));
}

/** CJ: each joiner's log has exactly one J-7 join line, the restart of its join. */
function oneJoinLine(joiners: Who[]) {
  const n = joiners.map((who) => [who, joinRestarts(who).length] as const);
  return {
    ok: n.every(([, k]) => k === 1),
    measured: n.map(([who, k]) => `${who} ${k}`).join(", "),
  };
}

/**
 * CJd: `who`'s new process logs its link direct (`linkstep … kind=LinkDirect`) within 30 s of its J-7
 * join line; the clock starts at the restart, never at page readiness (HP1n5's lesson).
 */
function directAfterJoin(who: Who) {
  const lines = joinRestarts(who);
  if (lines.length !== 1) return { ok: false, measured: `${lines.length} join restart lines` };
  const tj = lines[0].t;
  const first = linkSteps(who).find((s) => s.kind === "LinkDirect" && s.t >= tj);
  return {
    ok: first !== undefined && first.t - tj <= 30_000,
    measured: first
      ? `direct ${secs(first.t - tj)} after the join restart`
      : "no direct step after the join restart",
  };
}

/** One outage of a link, placed in wall-clock ms. */
type Outage = { begin: number; end: number };
/**
 * The outages of row `row`'s link, read by `reads` in order: each read places the last outage it
 * counts, beginning at the read time - `upMs` - `lastDownMs` and ending at the read time - `upMs`
 * (internal/transport/link.go UpSince, LastDown). Two outages between consecutive reads, or one a read
 * cannot place (the link down at the read, a figure missing), cannot all be placed: `unplaced` says
 * why. A harness error propagates.
 */
function placeOutages(reads: Snapshot[], row = 0): { outages: Outage[]; unplaced?: string } {
  const outages: Outage[] = [];
  let counted = 0;
  for (const [i, x] of reads.entries()) {
    if (x.error) throw x.error;
    if (x.missing) return { outages, unplaced: x.missing };
    const r = x.rows?.[row];
    const downs = r?.downs ?? Number.NaN;
    if (downs === counted) continue;
    const { at, upMs, lastDownMs } = r ?? {};
    if (downs !== counted + 1 || at === undefined || !upMs || upMs <= 0 || lastDownMs === undefined)
      return {
        outages,
        unplaced: `read ${i}: downsTotal ${counted} -> ${downs}, upMs ${upMs}, lastDownMs ${lastDownMs}: a read places one outage, on a link that is up`,
      };
    outages.push({ begin: at - upMs - lastDownMs, end: at - upMs });
    counted = downs;
  }
  return { outages };
}
/** The restart window of the instant `t` (ms): [t - 1 s, t + 15 s]; an outage is inside when it begins there. */
const inWindow = (o: Outage, t: number | undefined) =>
  t !== undefined && o.begin >= t - 1_000 && o.begin <= t + 15_000;
const placed = (o: Outage, t: number | undefined) =>
  `begins ${t === undefined ? `at ${o.begin}` : `${secs(o.begin - t)} from the join restart`}, lasts ${secs(o.end - o.begin)}`;

/**
 * C3w (scenario 5): read at the baseline, the inviter's link to the joiner has at most one outage, and
 * it begins inside the join restart's window (t_j the time of the joiner's J-7 line).
 */
function insideJoinWindow(baseline: Snapshot, joiner: Who) {
  const tj = joinRestarts(joiner)[0]?.t;
  const { outages, unplaced } = placeOutages([baseline]);
  if (unplaced) return { ok: false, measured: unplaced };
  return {
    ok: outages.length <= 1 && outages.every((o) => inWindow(o, tj)),
    measured: `${outages.length} outage(s) at the inviter${outages.length ? `: ${outages.map((o) => placed(o, tj)).join("; ")}` : ""}${tj === undefined ? "; no join restart line" : ""}`,
  };
}

/**
 * The restart each outage follows: of the restarts at `starts` (ms) whose window holds the outage's begin, the
 * latest one, by its index in `starts`; -1 when no window holds it. The windows of two restarts close together
 * overlap (scenario 9: the harness restarts bob about 3 s after its join's restart), and an outage inside both
 * began after the later restart's window opened, so it is that restart's: an earlier one never takes it, which
 * would hide an outage the later restart caused (C3k: the crash must cost none).
 */
function followedRestart(o: Outage, starts: (number | undefined)[]) {
  let at = -1;
  for (const [w, t] of starts.entries())
    if (t !== undefined && inWindow(o, t) && (at < 0 || t > (starts[at] as number))) at = w;
  return at;
}

/**
 * C3j (scenario 9, graceful) and C3k (crash, `harnessAllowed` 0): alice's outages over the run, placed by
 * `reads`: at most one inside bob's join window, at most `harnessAllowed` inside the harness window (t_h from
 * run.sh's `netsim: restart bob <ms>`), none elsewhere; bob's own count 0 (`end`'s second row); exactly one
 * J-7 join line and one harness restart line. Each outage counts for the restart it follows (`followedRestart`):
 * the windows overlap when the harness restarts bob within 16 s of its join's restart.
 */
function outagesInRestartWindows(reads: Snapshot[], end: Snapshot, harnessAllowed: number) {
  const joins = joinRestarts("bob");
  const harness = harnessRestarts("bob");
  const [tj, th] = [joins[0]?.t, harness[0]];
  const { outages, unplaced } = placeOutages(reads);
  if (unplaced) return { ok: false, measured: unplaced };
  const of = outages.map((o) => followedRestart(o, [tj, th]));
  const [atJoin, atHarness, elsewhere] = [0, 1, -1].map((w) => of.filter((x) => x === w).length);
  const joiner = end.rows?.[1]?.downs ?? Number.NaN;
  const where = ["the join's", "the harness's", "no restart's"];
  const each = outages.map((o, i) => `${placed(o, tj)}, ${where.at(of[i]) ?? ""}`);
  return {
    ok:
      atJoin <= 1 &&
      atHarness <= harnessAllowed &&
      elsewhere === 0 &&
      joiner === 0 &&
      joins.length === 1 &&
      harness.length === 1,
    measured: `alice: ${atJoin} in the join window, ${atHarness} in the harness window, ${elsewhere} elsewhere${each.length ? ` (${each.join("; ")})` : ""}${tj !== undefined && th !== undefined ? `; harness restart ${secs(th - tj)} after the join's` : ""}; bob ${joiner}; join lines ${joins.length}, harness restarts ${harness.length}`,
  };
}

/** Both pages hold the same text, and every token exactly once. */
async function consistent(pages: Page[], all: string[]) {
  const texts = await Promise.all(pages.map(docText));
  if (texts.some((t) => t !== texts[0])) return false;
  const { missing, duplicated } = check(texts[0], all);
  return missing.length === 0 && duplicated.length === 0;
}

const secs = (ms: number | undefined) =>
  ms === undefined ? "never" : `${(ms / 1000).toFixed(1)} s`;
const range = (v: number | null | undefined, lo: number, hi: number) =>
  typeof v === "number" && v >= lo && v <= hi;

/** What the product's sampler logged for one link at one step (`-tags server`, internal/app/linklog_server.go). */
interface LinkStepLog {
  peer: string;
  t: number;
  kind: string;
  quality: string;
  lossPermille: number;
  /** The connection whose probe the sampler looked at ("" when none), and how many figures it had. */
  conn: string;
  figures: number;
}

/** A new figure of one connection's probe (`linkfigure`, block NC1): the level moves at each one (spec 8.5.5 step 6). */
interface LinkFigureLog {
  peer: string;
  conn: string;
  t: number;
  seq: number;
  lossPermille: number;
  /** When spec 8.5.5 step 3.6 accepted the ECHO that made the figure (Unix ms, block NC2c); absent in older logs. */
  check?: number;
  /** The PTO that check compared (whole ms, block NC2c), logged with `check`. */
  pto?: number;
}
const QUALITY = { unknown: 0, good: 1, fair: 2, poor: 3 } as const;

/** How many steps the instance `who` dropped before logging them (a gap in the replay, not a quiet second). */
function droppedSteps(who: Who): number {
  let n = 0;
  for (const m of logOf(who).matchAll(/msg=linkstepdropped count=(\d+)/g)) n += Number(m[1]);
  return n;
}

/** Every step the instance `who` logged for its link, in order (the netsim build logs each one). */
function linkSteps(who: Who): LinkStepLog[] {
  const steps: LinkStepLog[] = [];
  for (const m of logOf(who).matchAll(
    /msg=linkstep peer=(\S+) t=(\d+) kind=(\S+) quality=(\S+) lossPermille=(\d+) conn=(\S+) figures=(\d+)/g,
  ))
    steps.push({
      peer: m[1],
      t: Number(m[2]),
      kind: m[3],
      quality: m[4],
      lossPermille: Number(m[5]),
      conn: m[6] === '""' ? "" : m[6],
      figures: Number(m[7]),
    });
  return steps;
}

/** Every new figure the instance `who` logged, of any of its connections, in order. */
function linkFigures(who: Who): LinkFigureLog[] {
  const figures: LinkFigureLog[] = [];
  for (const m of logOf(who).matchAll(
    /msg=linkfigure peer=(\S+) conn=(\S+) t=(\d+) seq=(\d+) quality=\S+ lossPermille=(\d+)(?: check=(\d+) pto=(\d+))?/g,
  ))
    figures.push({
      peer: m[1],
      conn: m[2],
      t: Number(m[3]),
      seq: Number(m[4]),
      lossPermille: Number(m[5]),
      check: m[6] === undefined ? undefined : Number(m[6]),
      pto: m[7] === undefined ? undefined : Number(m[7]),
    });
  return figures;
}

/**
 * The qdisc counters of the four hops of a profile, cumulative over the phases: a qdisc is replaced
 * at every phase change and its counters restart at zero, so the totals of the replaced ones are
 * carried over. Read in path order: hops[0] of a direction is the first hop its packets cross.
 */
function qdiscTotals() {
  const carried = new Map<string, { sent: number; dropped: number }>();
  const read = (profile: string) =>
    qstats(profile).map((q) => {
      const c = carried.get(`${q.ns}/${q.dev}`) ?? { sent: 0, dropped: 0 };
      return { ns: q.ns, dev: q.dev, sent: c.sent + q.sent, dropped: c.dropped + q.dropped };
    });
  return {
    read,
    /** Called just before the profile is replaced: the qdiscs of `profile` are about to restart. */
    carry(profile: string) {
      for (const q of read(profile)) carried.set(`${q.ns}/${q.dev}`, q);
    },
  };
}

// Block NC2 (docs/plans/2026-12-21-nc2-c5-host-drops.md): C5's truth is the loss of the probed packets, end to end,
// read per packet from quic-go's qlog traces (run.sh mounts NETSIM_QLOG, one QLOGDIR per app below it).
const qlogRoot = process.env.NETSIM_QLOG ?? "";
/** The NAT each person sits behind in scenario 5; its wan address (`topology.sh wan-ip`) is the remote of the other's
 * direct connection. */
const NAT = { alice: "nat-a", bob: "nat-b" } as const;
const HORIZON_S = 5; // c5model.HORIZON_S: a packet not logged 5 s before the receiver's last record is lost
type Side = keyof typeof NAT;
const ends = (dir: "AB" | "BA"): [Side, Side] =>
  dir === "AB" ? ["alice", "bob"] : ["bob", "alice"];

/** What `c5model.py e2e` prints for one direction. */
interface E2E {
  sent: number[];
  lost: number[];
  conn: string;
  others: Record<string, number[]>;
  unmatched: number;
  min_owd_ms: number | null;
  settled: number | null;
  horizon_s: number;
}

const execFileAsync = promisify(execFile);

/**
 * The end-to-end series of one direction, cumulative at tZero + i s for i = 0..seconds (`c5model.py e2e`). The traces are
 * read while the apps run: until `deadline` the reducer is asked again each second while it refuses an observation that
 * has not settled past the last step yet (« incomplete »); any other refusal is final. Each call runs asynchronously
 * and is killed at the deadline, which therefore bounds the wait. Returns its output or its reason.
 */
async function e2eSeries(
  dir: "AB" | "BA",
  tZero: number,
  from: number,
  seconds: number,
  deadline: number,
) {
  const [sender, receiver] = ends(dir);
  const peer = topo("wan-ip", NAT[receiver]);
  for (;;) {
    const budget = deadline - Date.now();
    if (budget <= 0)
      return { why: "incomplete: the deadline passed before the observation settled" };
    try {
      const { stdout } = await execFileAsync(
        "python3",
        [
          "-I",
          join(dirname(topology), "c5model.py"),
          "e2e",
          "--sender",
          join(qlogRoot, sender),
          "--receiver",
          join(qlogRoot, receiver),
          "--peer",
          peer,
          "--zero",
          String(tZero),
          "--from",
          String(from),
          "--seconds",
          String(seconds),
          "--horizon",
          String(HORIZON_S),
        ],
        { encoding: "utf8", maxBuffer: 64 * 1024 * 1024, timeout: budget },
      );
      return { e2e: JSON.parse(stdout) as E2E };
    } catch (e) {
      const err = e as Error & { code?: number | string | null; killed?: boolean; stderr?: string };
      if (err.killed)
        return { why: `the reducer was killed at the deadline, ${budget} ms after its start` };
      if (typeof err.code !== "number") throw e; // it could not run at all: a harness error
      const why = (err.stderr ?? "").trim().slice(-400);
      if (!why.includes("incomplete") || Date.now() + 1000 >= deadline) return { why };
    }
    await sleep(1000);
  }
}

/**
 * The qlog traces of a failed C5, compressed into `dest`. The apps still write them, and tar exits 1 on a file that
 * grows while it reads it (« file changed as we read it »), so it archives a copy: each copied file is a prefix of its
 * trace, which `c5model.py e2e` reads (a last record cut short is a write in progress). Returns "" or the archive's
 * error, which C5 reports beside the verdict.
 */
function archiveQlog(dest: string): string {
  const snapshot = mkdtempSync(join(dirname(dest), "qlog-snapshot-"));
  try {
    cpSync(qlogRoot, snapshot, { recursive: true });
    execFileSync("tar", ["-C", snapshot, "-czf", dest, "."]);
    return "";
  } catch (e) {
    return `the qlog archive failed: ${String(e).slice(0, 300)}`;
  } finally {
    rmSync(snapshot, { recursive: true, force: true });
  }
}

/** Bytes of the qlog traces one app wrote (the qlog cost, printed in C5's measured text). */
function qlogBytes(who: Side) {
  const dir = join(qlogRoot, who);
  if (!existsSync(dir)) return 0;
  return readdirSync(dir).reduce((n, f) => n + statSync(join(dir, f)).size, 0);
}

interface Injected {
  dir: "AB" | "BA";
  on_ms: number;
  off_ms: number;
  dropped: number;
}

/**
 * NETSIM_C5_INJECT='DIR T S' (block NC2): T seconds after tZero, `topology.sh inject-drop` drops the DIR direct flow on
 * the wan switch for S seconds, a loss outside netem; `inject-clear` removes the rule and prints its counter, exact for
 * the interval. The instants are taken once the rule is in place and once it is gone.
 */
async function injectC5(spec: string, tZero: number): Promise<Injected | undefined> {
  const words = spec.trim().split(/\s+/);
  if (!spec.trim()) return undefined;
  const [dir, at, secs] = [words[0], Number(words[1]), Number(words[2])];
  if (words.length !== 3 || (dir !== "AB" && dir !== "BA") || !(at >= 0) || !(secs > 0))
    throw new Error(`NETSIM_C5_INJECT is '${spec}', want 'DIR T S' (e.g. 'BA 270 0.5')`);
  const [from, to] = ends(dir);
  await sleep(Math.max(0, tZero + at * 1000 - Date.now()));
  topo("inject-drop", NAT[from], NAT[to]);
  const on_ms = Date.now();
  await sleep(secs * 1000);
  const count = topo("inject-clear");
  const off_ms = Date.now();
  if (!/^\d+$/.test(count)) throw new Error(`the injection counter cannot be read: '${count}'`);
  return { dir, on_ms, off_ms, dropped: Number(count) };
}

test("scenario 5: NI-1 bad Wi-Fi that changes (converge, stay up, the level follows the loss)", async ({
  browser,
}) => {
  test.setTimeout(900_000);
  // C5S (plan docs/plans/2026-11-09-c5-sound.md section 5): six phases, the first judged from
  // "unknown", P5 on a boundary. 40 s each, P5 120 s.
  const PHASES = [
    ["P0", "wifi-entry", 40_000],
    ["P1", "wifi", 40_000],
    ["P2", "wifi-far", 40_000],
    ["P3", "wifi-clean", 40_000],
    ["P4", "wifi-reorder", 40_000],
    ["P5", "wifi-edge", 120_000],
  ] as const;
  // The profile is on before the pair meets, so hole punching itself runs under impairment (R6).
  topo("profile", PHASES[0][1], "0");
  const { alice, bob } = await twoPeople(browser);
  const tPair = Date.now();

  // Typing is what the person does; the packets R2 needs (3000 per 30 s window) come from the
  // netsim build's filler (/inkwell/netsim-fill/1.0.0, 120 a second, three times that in P0), which
  // goes around the bridge. P4 is judged good: its reordering stays within quic-go's tolerance.
  const a = typist(alice, "a", 500, 51);
  const b = typist(bob, "b", 500, 52);
  const si = syncWatch([alice, bob], () => [typed(a), typed(b)]);

  // C1: direct within 90 s of pairing, seen by the NAT counter and, when exposed, by the metrics.
  const c1Run = (async () => {
    const t = await until(async () => directPackets() > 0, 90_000);
    let path = "metrics not read";
    if (t !== undefined) {
      try {
        // The link may not exist yet (the peer is not an active member): poll within what is
        // left of the 90 s bound, a miss is reported as measured.
        const r = await awaitOnly(alice, Math.max(0, 90_000 - t), isDirect);
        path = r.link ? `path ${r.link.path}` : `${r.count} links`;
        if (!r.link || !isDirect(r.link))
          return { ok: false, measured: `${secs(t)}, but ${path} within 90 s` };
      } catch (e) {
        if (!(e instanceof MetricsMissing)) throw e;
        return { ok: true, measured: `${secs(t)} (counter only: ${e.message})` };
      }
    }
    return {
      ok: t !== undefined,
      measured: `${secs(t)} after pairing (${secs(Date.now() - tPair)} elapsed), ${path}`,
    };
  })();
  const c1 = c1Run.catch((e) => ({ ok: false, measured: `error: ${String(e).slice(0, 300)}` }));
  // The phases start once C1 has seen the direct path (or given up at 90 s): a relayed link reports
  // a relayed RTT and no level, which is not what C4 and C5 judge.
  await c1;
  // HP1 (plan docs/plans/2026-11-16-hp1-direct-upgrade.md section 7): C3 counts the outages from here, the
  // pairing done (a joiner that restarts, PC1b, has its first process gone by now); C3a judges what came
  // before: a link-down only inside an identified restart of the joiner, one at most.
  const baseline = await snapshot([alice, bob], 30_000);

  // Every second, the cumulative counters of each direction's two hops; at 20 s and 40 s into P1,
  // P2 and P3 the RTT the people popover reads (C4 judges the end of each phase).
  const totals = qdiscTotals();
  type Hops = { sent: number; dropped: number }[];
  const counters: Record<
    "AB" | "BA",
    { t: number; hops: Hops; e2e?: { sent: number; lost: number } }[]
  > = {
    AB: [],
    BA: [],
  };
  const truth = { P1: 60, P2: 300, P3: 60 };
  const samples: Record<string, { rtt: (number | null | undefined)[] }> = {
    P1: { rtt: [] },
    P2: { rtt: [] },
    P3: { rtt: [] },
  };
  let metricsMissing: MetricsMissing | undefined;
  let p1Stats: ReturnType<typeof qstats> = [];
  const tZero = Date.now();
  let profileNow: string = PHASES[0][1];
  const record = (sec: number) => {
    const q = totals.read(profileNow); // nat-a/eth0, nat-a/eth1, nat-b/eth0, nat-b/eth1
    counters.AB.push({ t: sec, hops: [q[0], q[3]] }); // alice -> bob: nat-a/eth0, then nat-b/eth1
    counters.BA.push({ t: sec, hops: [q[2], q[1]] }); // bob -> alice: nat-b/eth0, then nat-a/eth1
  };
  record(0); // the window of the first judged step starts at t = 0
  // NC2: the loss injected outside netem, when asked; its outcome is read after the phases, a failure failing C5.
  const injection = injectC5(process.env.NETSIM_C5_INJECT ?? "", tZero).catch((e: unknown) =>
    e instanceof Error ? e : new Error(String(e)),
  );
  let phaseStart = 0;
  for (const [k, [phase, profile, duration]] of PHASES.entries()) {
    if (k > 0) {
      totals.carry(profileNow);
      topo("profile", profile, String(k));
      profileNow = profile;
    }
    for (let sec = Math.floor(phaseStart / 1000) + 1; sec * 1000 <= phaseStart + duration; sec++) {
      await sleep(Math.max(0, tZero + sec * 1000 - Date.now()));
      record(sec);
      const into = sec * 1000 - phaseStart;
      if (phase in samples && (into === 20_000 || into === 40_000)) {
        try {
          for (const page of [alice, bob])
            samples[phase].rtt.push(field(await only(page), "rttMs"));
        } catch (e) {
          if (!(e instanceof MetricsMissing)) throw e;
          metricsMissing = e;
        }
      }
    }
    phaseStart += duration;
    if (phase === "P1") p1Stats = qstats("wifi");
  }
  await Promise.all([a.stop(), b.stop()]);
  const all = [...a.tokens, ...b.tokens];
  const injected = await injection;

  // The level, replayed: every step the prober logged, with the phase its window lies in.
  const edges = PHASES.map(([name], k) => ({
    name,
    from: PHASES.slice(0, k).reduce((n, p) => n + p[2], 0) / 1000,
    to:
      (PHASES.slice(0, k + 1).reduce((n, p) => n + p[2], 0) +
        (k === PHASES.length - 1 ? 1000 : 0)) /
      1000,
  }));
  const phaseAt = (t: number) =>
    (edges.find((e) => e.from <= t && t < e.to) ?? edges[edges.length - 1]).name;
  const WINDOW = 30;
  const READ_BACK = 3;
  const label = (t: number) => {
    if (t < WINDOW + READ_BACK) return phaseAt(t);
    const names = new Set([phaseAt(t - WINDOW - READ_BACK), phaseAt(t - 1e-9)]);
    return edges
      .filter((e) => names.has(e.name))
      .map((e) => e.name)
      .join(">");
  };
  const stepsFor = (who: "alice" | "bob", dir: "AB" | "BA") =>
    linkSteps(who)
      .filter((s) => s.kind === "LinkDirect" || s.kind === "LinkLAN")
      .map((s) => ({ ...s, t: (s.t - tZero) / 1000 }))
      .filter((s) => s.t >= 0 && s.t <= 320)
      .map((s) => ({
        t: s.t,
        phase: label(s.t),
        dir,
        quality: QUALITY[s.quality as keyof typeof QUALITY] ?? 0,
        lossPermille: s.lossPermille,
        conn: s.conn,
        figures: s.figures,
      }));
  const steps = [...stepsFor("alice", "AB"), ...stepsFor("bob", "BA")].sort((x, y) => x.t - y.t);
  // R1 (block NC1): the level moves at every new figure, not at the sampler's reads, so the judge
  // replays it on the figure steps of the other side's peer, from the first one (before t = 0 too).
  const figuresFor = (who: "alice" | "bob", dir: "AB" | "BA") => {
    const peers = new Set(linkSteps(who).map((s) => s.peer));
    return (
      linkFigures(who)
        .filter((f) => peers.has(f.peer))
        .map((f) => ({ ...f, t: (f.t - tZero) / 1000 }))
        .filter((f) => f.t <= 321)
        // e and pto: the check instant on the steps' clock and the PTO it compared, in s (block NC2c): the judge
        // brackets the sample's hand-over by [e − pto, e + 1 ms].
        .map((f) => ({
          t: f.t,
          dir,
          lossPermille: f.lossPermille,
          conn: f.conn,
          seq: f.seq,
          ...(f.check === undefined || f.pto === undefined
            ? {}
            : { e: (f.check - tZero) / 1000, pto: f.pto / 1000 }),
        }))
    );
  };
  const figures = [...figuresFor("alice", "AB"), ...figuresFor("bob", "BA")];

  await clause("C1", "path direct within 90 s of pairing", "direct <= 90 s", () => c1);
  await clause(
    "C2",
    "texts equal, every token exactly once, within 15 s of the last keystroke",
    "<= 15 s",
    async () => {
      const t = await until(() => consistent([alice, bob], all), 15_000, 500);
      return { ok: t !== undefined, measured: `${secs(t)} for ${all.length} tokens` };
    },
  );
  await clause(
    "C3",
    "zero PeerDown on either side during the phases",
    "downsTotal - baseline = 0",
    async () => notTornDown(baseline, await snapshot([alice, bob])),
  );
  await clause(
    "C3a",
    "before the baseline, a link-down only inside an identified restart of the joiner, at most one",
    "inviter downsTotal <= restarts of bob (<= 1), bob 0",
    async () => beforeBaseline(baseline, restarts("bob") > 0 ? 1 : 0),
  );
  await joinClauses();
  await clause(
    "C3w",
    "read at the baseline, alice's link to bob has at most one outage, beginning inside bob's join restart window",
    "<= 1 outage, begin in [t_j - 1 s, t_j + 15 s]",
    async () => insideJoinWindow(baseline, "bob"),
  );
  await clause(
    "C4",
    "reported RTT at the end of each phase (40 s after its change) follows the injected delay",
    "[0.8 R, 1.5 R + 20 ms], R = 60 / 300 / 60",
    async () => {
      if (metricsMissing) throw metricsMissing;
      const bad: string[] = [];
      for (const [phase, r] of Object.entries(truth))
        for (const v of samples[phase].rtt.slice(-2))
          if (!range(v, 0.8 * r, 1.5 * r + 20)) bad.push(`${phase} ${v} (R=${r})`);
      return {
        ok: bad.length === 0,
        measured:
          Object.entries(samples)
            .map(([k, v]) => `${k}: ${v.rtt.join("/")}`)
            .join("; ") + (bad.length ? ` OUT ${bad.join(", ")}` : ""),
      };
    },
  );
  await clause(
    "C5",
    "the level shown follows the injected loss: replayed exactly at every figure step, each sampler step showing the level of the last figure before it (level rule R1), the figure within tolerance of the end-to-end truth read from quic-go's qlog (R2), that truth not below netem's (R2q), the impairment happened (R3)",
    "c5model.py verdict: level = spec 8.5.5 step 6 applied to the figures; |figure - T*| <= k(class) (1.5 sqrt(qdisc T*/n) + c/n), T* end to end, k at 1e-7 false failures per run (c5model RULE.ks), n >= 3000; e2e T* >= qdisc T* - the same tolerance",
    async () => {
      // NC2: the end-to-end series of each direction over the judged span, the observation settled past the last step
      // (at most 15 s of waiting for both). Nothing settles before the receiver logs HORIZON_S past the last step, so
      // the reducer, which parses every trace, is first asked then.
      const judged = steps.filter((s) => s.t >= WINDOW + READ_BACK);
      const from = Math.max(0, Math.floor(judged[0]?.t ?? WINDOW + READ_BACK) - READ_BACK - WINDOW);
      const seconds = counters.AB[counters.AB.length - 1].t;
      const deadline = Date.now() + 15_000;
      await sleep(Math.max(0, tZero + (seconds + HORIZON_S) * 1000 + 250 - Date.now()));
      const e2e_conn: Record<string, Omit<E2E, "sent" | "lost">> = {};
      const refused: string[] = [];
      // Both directions at once, each with its own retries until the deadline: neither spends the other's wait.
      const dirs = ["AB", "BA"] as const;
      const series = await Promise.all(
        dirs.map((dir) => e2eSeries(dir, tZero, from, seconds, deadline)),
      );
      for (const [k, dir] of dirs.entries()) {
        const { e2e, why } = series[k];
        if (!e2e) {
          refused.push(`${dir}: ${why}`);
          continue;
        }
        for (const c of counters[dir]) c.e2e = { sent: e2e.sent[c.t], lost: e2e.lost[c.t] };
        const { sent: _s, lost: _l, ...record } = e2e;
        e2e_conn[dir] = record; // horizon_s: the horizon the reducer ran with
      }
      const qlog_bytes = { alice: qlogBytes("alice"), bob: qlogBytes("bob") };
      const input = JSON.stringify({
        counters,
        steps,
        figures,
        e2e_conn,
        zero_ms: tZero,
        qlog_bytes,
        injected: injected instanceof Error ? undefined : injected,
      });
      writeFileSync(join(out, `${run}-c5.json`), input);
      const r = spawnSync("python3", ["-I", join(dirname(topology), "c5model.py"), "verdict"], {
        input,
        encoding: "utf8",
      });
      if (r.error) throw r.error;
      let why: unknown = r.stderr.slice(0, 300);
      let host: unknown = "-";
      try {
        const v = JSON.parse(r.stdout) as { why: string[]; host_share?: Record<string, number> };
        why = v.why;
        host = v.host_share ?? "-";
      } catch {
        // the verdict could not be read: the exit status and stderr say why
      }
      const dropped = droppedSteps("alice") + droppedSteps("bob");
      // NETSIM_C5_INJECT asked for a loss that was not injected: the run does not test what it was asked to.
      const injectFailed =
        injected instanceof Error ? `the injection failed: ${injected.message.slice(0, 300)}` : "";
      const ok = r.status === 0 && dropped === 0 && !injectFailed;
      const e2eText = refused.length
        ? `refused: ${refused.join("; ")}`
        : JSON.stringify(
            Object.fromEntries(
              Object.entries(e2e_conn).map(([d, c]) => [
                d,
                { conn: c.conn, min_owd_ms: c.min_owd_ms, others: Object.keys(c.others).length },
              ]),
            ),
          );
      // The traces are kept, compressed, only when C5 fails (they weigh tens of megabytes).
      const archived =
        !ok && existsSync(qlogRoot) ? archiveQlog(join(out, `${run}-qlog.tar.gz`)) : "";
      return {
        ok,
        measured: `${dropped} steps dropped by the logger; ${steps.length} sampler steps (${steps.filter((x) => x.quality > 0).length} with a level), ${figures.length} figure steps; qlog bytes alice ${qlog_bytes.alice}, bob ${qlog_bytes.bob}; e2e ${e2eText}; host share (T* - qdisc T*) ${JSON.stringify(host)}${injectFailed ? `; ${injectFailed}` : injected ? `; injected ${JSON.stringify(injected)}` : ""}${archived ? `; ${archived}` : ""}; ${JSON.stringify(why).slice(0, 600)}`,
      };
    },
  );
  await clause(
    "C6",
    "anti-vacuity: every netem qdisc dropped packets in P1",
    "dropped > 0 on 4 qdiscs",
    async () => {
      const quiet = p1Stats.filter((q) => q.dropped === 0);
      return {
        ok: p1Stats.length === 4 && quiet.length === 0,
        measured: p1Stats
          .map((q) => `${q.ns}/${q.dev} sent ${q.sent} dropped ${q.dropped}`)
          .join("; "),
      };
    },
  );
  await si.stop();
  await clause("SI1", `the header is ${SI_CLAUSE}`, "0 lies", async () => si.verdict());
  await linkScope({ alice, bob });
  finish({ tokens: all.length });
});

test("scenario 6: NI-2 25 s blackout during a large paste (characterization)", async ({
  browser,
}) => {
  test.setTimeout(420_000);
  const { alice, bob } = await twoPeople(browser);
  const bobDrops = watchDrops(bob);
  // Block NI2a: NETSIM_FAULT=drop-first-attest arms the file of bob's instance (run.sh gives it the path, a server
  // built with -tags netsimfault reads it): the next attestation bob receives, the one that covers the paste, is lost.
  const faultFile =
    process.env.NETSIM_FAULT === "drop-first-attest" ||
    process.env.NETSIM_FAULT === "resync-on-frame"
      ? join(out, "..", run, "fault-bob")
      : undefined;
  const paste = cjk(100_000, rng(6));
  const b = typist(bob, "b", 1000, 61);
  const pasted: Owned[] = [];
  const si = syncWatch([alice, bob], () => [pasted, typed(b)]);
  await sleep(5000);
  const before = await snapshot([alice, bob]);

  topo("profile", "blackout");
  const t0 = Date.now();
  await sleep(1000);
  if (faultFile) writeFileSync(faultFile, process.env.NETSIM_FAULT ?? "");
  await pasteAtEnd(alice, paste);
  pasted.push({ text: paste, at: Date.now() });
  await sleep(Math.max(0, 25_000 - (Date.now() - t0)));
  const dropped = qstats("blackout"); // read before the qdiscs are removed
  topo("unprofile", "blackout");
  const restored = Date.now();
  await b.stop();
  const during = b.times.filter((t) => t > t0 && t < restored).length;
  const after = await snapshot([alice, bob]);

  // One loop finds when each condition first holds: the bound is 35 s, but it watches 60 s so a
  // failure says "late" or "never". The checks run in the pages (length, hash, needles): a probe
  // returns a few bytes, not the 100 KB document.
  const first: Record<string, number | undefined> = {};
  const all = b.tokens;
  await Promise.all([alice, bob].map((p) => stash(p, "s6", [paste, ...all])));
  const deadline = restored + 60_000;
  while (Date.now() < deadline && Object.keys(first).length < 2) {
    const [ta, tb] = await Promise.all([probe(alice, "s6"), probe(bob, "s6")]);
    const now = Date.now() - restored;
    if (first.C2 === undefined && ta.len === tb.len && ta.hash === tb.hash && tb.has[0])
      first.C2 = now;
    if (first.C3 === undefined && ta.has.slice(1).every(Boolean)) first.C3 = now;
    await sleep(1000);
  }

  await clause(
    "C1",
    "the transport connection is not torn down (no new real outage on either side)",
    "downsTotal unchanged; resyncs may rise",
    async () => notTornDown(before, after),
  );
  await clause(
    "C2",
    "Bob has the whole paste and both texts are equal",
    "<= 35 s after restore",
    async () => ({
      ok: first.C2 !== undefined && first.C2 <= 35_000,
      measured: `${secs(first.C2)} after restore (watched 60 s)`,
    }),
  );
  await clause(
    "C3",
    `every token Bob typed during the blackout reaches Alice (${during} typed during it)`,
    "<= 35 s after restore",
    async () => ({
      ok: first.C3 !== undefined && first.C3 <= 35_000 && during > 0,
      measured: `${secs(first.C3)} after restore (watched 60 s), ${all.length} tokens`,
    }),
  );
  await si.stop();
  await clause("SI1", `the header is ${SI_CLAUSE}`, "0 lies", async () => si.verdict());
  await clause(
    "C4",
    "anti-vacuity: the blackout qdiscs dropped packets",
    "dropped > 0 on both",
    async () => ({
      ok: dropped.length === 2 && dropped.every((q) => q.dropped > 0),
      measured: dropped
        .map((q) => `${q.ns}/${q.dev} sent ${q.sent} dropped ${q.dropped}`)
        .join("; "),
    }),
  );
  // Block NI2a (§9.4 step 3): Bob's webview strips nothing as uncovered (Coverage.stats.removed, which no console line
  // reports, read through window.__inkwellCoverageStats of the instrumented build), drops no sync message and lets no
  // hold expire.
  await clause(
    "C5",
    "Bob's webview strips no uncovered change, drops no sync message and expires no hold",
    "0 removed, 0 `sync message dropped`, 0 `coverage expired`",
    async () => {
      const stripped = bobDrops.filter((r) => r === "sync message dropped").length;
      const expired = bobDrops.filter((r) => r === "coverage expired").length;
      const stats = await bob.evaluate(() =>
        (
          globalThis as { __inkwellCoverageStats?: () => { removed: number } }
        ).__inkwellCoverageStats?.(),
      );
      if (stats === undefined)
        throw new Error(
          "window.__inkwellCoverageStats is not exposed (build with VITE_E2E_OBSERVE=1)",
        );
      return {
        ok: stats.removed === 0 && stripped === 0 && expired === 0,
        measured: `${stats.removed} removed, ${stripped} sync message dropped, ${expired} coverage expired`,
      };
    },
  );
  if (faultFile) {
    // Anti-vacuity of the hook: bob's instance consumed the file, so it did discard an attestation.
    await clause(
      "C6",
      "the fault hook fired: bob discarded an attestation (drop-first-attest) or restarted the session (resync-on-frame)",
      "fault file consumed",
      async () => ({
        ok: !existsSync(faultFile),
        measured: existsSync(faultFile) ? "armed, never consumed" : "consumed",
      }),
    );
  }
  finish();
});

test("scenario 7: NI-3 8 KiB/s relay (the transfer finishes, typing is not held back, the link stays up)", async ({
  browser,
}) => {
  test.setTimeout(480_000);
  const { alice, bob } = await twoPeople(browser);
  // Plan: Alice types in a second file. Files other than main.typ are read-only in this build, so
  // Bob types in the same document instead: his tokens do not depend on Alice's paste (changes of
  // different actors), so they can overtake it, which is what the clause measures.
  const paste = cjk(300_000, rng(7));
  await stash(bob, "paste", [paste]);
  // The profile starts at once; the baseline is read as soon as both links exist, within the
  // scenario's 175 s window (a person who is not an active member yet has no link).
  const beforeRead = snapshot([alice, bob], 175_000);
  topo("profile", "slowrelay");
  const t0 = Date.now();
  await pasteAtEnd(alice, paste);
  const b = typist(bob, "b", 2000, 71);

  // C2: latency of each of Bob's tokens at Alice. C1: time for Bob to hold Alice's whole paste.
  const seen = new Map<string, number>();
  let c1: number | undefined;
  const deadline = t0 + 175_000;
  while (Date.now() < deadline && (c1 === undefined || seen.size < b.tokens.length)) {
    // In the pages, on the editor state: only a few booleans cross CDP.
    const tokens = [...b.tokens];
    const times = [...b.times];
    await stash(alice, "tokens", tokens);
    const mine = await probe(alice, "tokens");
    const now = Date.now();
    for (const [i, token] of tokens.entries())
      if (!seen.has(token) && mine.has[i]) seen.set(token, now - times[i]);
    if (c1 === undefined && (await probe(bob, "paste")).has[0]) {
      c1 = Date.now() - t0;
      void b.stop();
    }
    await sleep(1000);
  }
  await b.stop();
  const transferMs = c1 ?? Date.now() - t0;
  const heldBack: string[] = [];
  for (const [i, token] of b.tokens.entries())
    if (!seen.has(token)) heldBack.push(`${token.trim()} (${secs(Date.now() - b.times[i])})`);
  const before = await beforeRead;
  const after = await snapshot([alice, bob], Math.max(0, deadline - Date.now()));
  const stats = qstats("slowrelay");
  const worst = Math.max(0, ...seen.values());

  await clause(
    "C1",
    "Bob's document holds Alice's whole 300 000-character paste",
    "<= 175 s",
    async () => ({
      ok: c1 !== undefined && c1 <= 175_000,
      measured: c1 === undefined ? "never within 175 s" : secs(c1),
    }),
  );
  await clause(
    "C2",
    "each token typed during the transfer is visible at the other side",
    "p100 <= 10 s",
    async () => ({
      ok: b.tokens.length > 0 && heldBack.length === 0 && worst <= 10_000,
      measured: `${seen.size}/${b.tokens.length} seen, worst ${secs(worst)}${heldBack.length ? `, held back ${heldBack.slice(0, 3).join(" ")}` : ""}`,
    }),
  );
  await clause(
    "C3",
    "the transport connection is not torn down (no new real outage), and the path stays relayed",
    "downsTotal unchanged, direct packets = 0; resyncs may rise",
    async () => {
      const direct = directPackets();
      const v = notTornDown(before, after);
      return {
        ok: direct === 0 && v.ok,
        measured: `${v.measured}, ${direct} packets across the NATs`,
      };
    },
  );
  await clause(
    "C4",
    "anti-vacuity: the relay's qdisc carried >= 0.6 x 8 KiB/s and queued to its limit",
    "bytes >= 0.6 x 8192 x T; dropped or overlimits > 0",
    async () => {
      const q = stats[0];
      const need = 0.6 * 8192 * (transferMs / 1000);
      return {
        ok: q !== undefined && q.bytes >= need && q.dropped + q.overlimits > 0,
        measured: `${q?.bytes} bytes over ${secs(transferMs)} (need ${Math.round(need)}), dropped ${q?.dropped}, overlimits ${q?.overlimits}`,
      };
    },
  );
  finish();
});

/** `admin` makes `name` a reader. Whoever hosts keeps the Admin role (it cannot be handed back to a guest as a reader), so the reader pass has Alice host and invite Carol. */
async function makeReader(admin: Page, host: Page, name: string) {
  const panel = admin.getByRole("dialog", { name: "Personnes" });
  await admin.getByRole("button", { name: "Voir les personnes" }).click();
  await admin.getByLabel(`Rôle de ${name}`).selectOption("reader");
  await expect(admin.getByLabel(`Rôle de ${name}`)).toHaveValue("reader");
  await panel.getByRole("button", { name: "Fermer" }).click();
  await expect(host.getByTestId("access-banner")).toContainText("sans pouvoir le modifier", {
    timeout: 30_000,
  });
}

/** Scenario 8, variant `blobs` (block FM1b-2c, plan 2026-12-14-fm1b-blobs-on-join section 8.4): the relay is down, then Alice publishes two binary files that only Carol can serve to Bob. */
async function blobsPass(bob: Page, phase1: string, expected: string) {
  const who = ["alice", "bob", "carol"] as const;
  const dirs = await Promise.all(who.map((w) => projectDir("", join(out, "..", run, `${w}-docs`))));
  const projects = { alice: dirs[0], bob: dirs[1], carol: dirs[2] };
  let metricsMissing: MetricsMissing | undefined;
  // Alice is the peer of Bob's relayed phase-1 link (symmetric NATs: Bob reaches her only through the relay);
  // from then on she is known by her peer id, so a link to her counts whatever its path.
  let alice: string | undefined;
  const aliceLinked = async () => {
    const now = await links(bob);
    if (alice === undefined) {
      const relayed = now.filter((l) => !isDirect(l));
      if (relayed.length !== 1 || typeof relayed[0].peer !== "string")
        throw new MetricsMissing(
          `Bob's phase-1 links do not name Alice's peer: ${JSON.stringify(relayed)}`,
        );
      alice = relayed[0].peer;
    }
    return now.some((l) => l.peer === alice);
  };

  // Deterministic bytes, written beside the project folder and moved in whole.
  const files = {
    "logo.png": seededBytes(Buffer.from("\x89PNG\r\n\x1a\n", "latin1"), 2_008, seed + 1),
    "report.pdf": seededBytes(Buffer.from("%PDF-1.7\n", "latin1"), 4 * 1024 * 1024 + 9, seed + 2),
  };
  const equal = (dir: string) =>
    Object.entries(files).every(([name, bytes]) => holdsBytes(join(dir, name), bytes));
  // The order of the cut, Alice's absence and the publication is read on the monotonic clock: the wall clock has a
  // 1 ms grain (the absence seen and the two files written can share a millisecond, so `aliceGoneMs < publishMs` was
  // false although the code orders them) and may step. Each bound is rounded outward: the absence at or after its
  // floor, the publication at or before its ceiling.
  let tDown = 0;
  let aliceGoneMs: number | undefined;
  let publishAt = 0;
  let publishWall = 0;
  let samples = 0;
  let aliceLinkSamples = 0;
  let readErrors = 0; // a reading of Bob's links that failed: never counted as « Alice absent »
  let arrivedMs: number | undefined;
  let carolArrivedMs: number | undefined;
  // Both arrivals on the monotonic clock from the publication, read in the same loop (FM1b-4c, clause B4).
  let bobMs: number | undefined;
  let carolMs: number | undefined;
  const sincePublishMs = () => Math.round(performance.now() - publishAt);
  try {
    try {
      await aliceLinked();
      topo("relay-down");
      tDown = performance.now();
      if ((await until(async () => !(await aliceLinked()), 60_000)) !== undefined)
        aliceGoneMs = Math.floor(performance.now() - tDown);
    } catch (e) {
      if (!(e instanceof MetricsMissing)) throw e;
      metricsMissing = e;
    }
    for (const [name, bytes] of Object.entries(files)) {
      const staged = join(dirname(projects.alice), `.fm1b-${name}`);
      writeFileSync(staged, bytes);
      renameSync(staged, join(projects.alice, name));
    }
    publishAt = performance.now(); // published: both files are in Alice's folder
    publishWall = Date.now();
    if (!metricsMissing) {
      arrivedMs = await until(async () => {
        samples++;
        try {
          if (await aliceLinked()) aliceLinkSamples++;
        } catch (e) {
          if (e instanceof MetricsMissing) throw e;
          readErrors++;
        }
        if (carolMs === undefined && equal(projects.carol)) carolMs = sincePublishMs();
        if (!equal(projects.bob)) return false;
        bobMs = sincePublishMs();
        return true;
      }, 120_000).catch((e) => {
        if (!(e instanceof MetricsMissing)) throw e;
        metricsMissing = e;
        return undefined;
      });
    }
    carolArrivedMs = await until(async () => {
      if (!equal(projects.carol)) return false;
      carolMs ??= sincePublishMs();
      return true;
    }, 60_000);
  } finally {
    topo("relay-up");
  }
  // The cut happened before the publication, or not at all (link metrics missing).
  const relayDownBeforePublish = tDown > 0;
  const publishMs = Math.ceil(publishAt - tDown);

  const securityEvents = who.flatMap((w) => [
    ...logOf(w).matchAll(/blob: peer (?:misbehaved|dropped)/g),
  ]).length;

  await clause(
    "C1",
    "phase 1 links: A-C and B-C direct, A-B relayed",
    "paths direct+relayed / direct+relayed / direct+direct",
    async () => ({ ok: phase1 === expected, measured: phase1 }),
  );
  await clause(
    "B1",
    "Bob's and Carol's copies of logo.png and report.pdf equal Alice's (SHA-256 and BLAKE3)",
    "identical digests",
    async () => {
      const digest = (f: string) => {
        const b = readBytes(f);
        return b && { size: b.length, ...digestsOf(b) };
      };
      const rows: { line: string; same: boolean }[] = [];
      for (const name of Object.keys(files)) {
        const want = digest(join(projects.alice, name));
        for (const w of ["bob", "carol"] as const) {
          const got = digest(join(projects[w], name));
          const same = want !== undefined && isDeepStrictEqual(got, want);
          rows.push({
            same,
            line: `${w}/${name} ${same ? "equal" : "differs"} (${got?.size ?? "absent"} bytes)`,
          });
        }
      }
      return { ok: rows.every((r) => r.same), measured: rows.map((r) => r.line).join(", ") };
    },
  );
  await clause(
    "B2",
    "Bob holds both files within 120 s of the publication, with no link to Alice from the publication on",
    "<= 120 s, 0 readings with a link to Alice",
    async () => {
      if (metricsMissing) throw metricsMissing;
      return {
        ok:
          aliceGoneMs !== undefined &&
          arrivedMs !== undefined &&
          aliceLinkSamples === 0 &&
          readErrors === 0 &&
          samples >= 1,
        measured: `Alice gone from Bob's links ${secs(aliceGoneMs)} after relay-down, published ${secs(publishMs)} after it, Bob holds both ${secs(arrivedMs)} after the publication (Carol ${secs(carolArrivedMs)}); ${aliceLinkSamples} of ${samples} readings with a link to Alice, ${readErrors} failed (published at ${new Date(publishWall).toISOString()})`,
      };
    },
  );
  await clause(
    "B4",
    "Bob holds both files within twice Carol's arrival plus 5 s of the publication (FM1b-4c: the wait for a holder never exceeds the time already waited)",
    "bobMs <= 2 x carolMs + 5000",
    async () => {
      if (metricsMissing) throw metricsMissing;
      return {
        ok: bobMs !== undefined && carolMs !== undefined && bobMs <= 2 * carolMs + 5_000,
        measured: `Carol holds both ${carolMs ?? "never"} ms, Bob ${bobMs ?? "never"} ms after the publication`,
      };
    },
  );
  await clause(
    "B3",
    "no security event on any device: no peer blamed or dropped",
    "0 `blob: peer misbehaved` or `blob: peer dropped`",
    async () => ({ ok: securityEvents === 0, measured: `${securityEvents} events` }),
  );
  finish({
    blobs: {
      relayDownBeforePublish,
      ...(aliceGoneMs === undefined ? {} : { aliceGoneMs }),
      publishMs,
      aliceLinkSamples,
      samples,
      securityEvents,
      bobMs,
      carolMs,
    },
  });
}

test("scenario 8: NI-4 three devices, alice-bob down (converge through carol, no amplification)", async ({
  browser,
}) => {
  test.setTimeout(900_000);
  const carolWrites = variant !== "reader";
  const alice = await open(browser, "http://127.0.0.1:18081/");
  const bob = await open(browser, "http://127.0.0.1:18082/", true);
  const carol = await open(browser, "http://127.0.0.1:18083/");
  // Editor pass: Carol hosts the project, so both tickets carry her public address (11.0.0.20, no
  // NAT). Reader pass: Alice hosts (her tickets go through the relay; Carol is reachable directly
  // all the same) and makes Carol a reader.
  const host = carolWrites ? carol : alice;
  await joinAs(
    host,
    carolWrites ? alice : carol,
    carolWrites ? "Alice" : "Carol",
    carolWrites ? "Carol" : "Alice",
  );
  await joinAs(host, bob, "Bob");
  for (const p of [alice, bob, carol])
    await expect(p.getByRole("contentinfo", { name: "Barre d'état" })).toContainText(
      "3 personnes",
      {
        timeout: 60_000,
      },
    );
  if (!carolWrites) await makeReader(alice, carol, "Carol");
  const pages = [alice, bob, carol];

  // Wait for the expected links: A-C and B-C direct, A-B relayed (metrics `path`).
  let metricsMissing: MetricsMissing | undefined;
  const paths = async (p: Page) =>
    (await links(p))
      .map((l) => (isDirect(l) ? "direct" : (l.path ?? "?")))
      .sort()
      .join("+");
  const expectedPhase1 = ["direct+relayed", "direct+relayed", "direct+direct"].join(" | ");
  let seen1 = "";
  try {
    await until(async () => {
      seen1 = (await Promise.all(pages.map(paths))).join(" | ");
      return seen1 === expectedPhase1;
    }, 120_000);
  } catch (e) {
    if (!(e instanceof MetricsMissing)) throw e;
    metricsMissing = e;
  }

  if (variant === "blobs") {
    await blobsPass(bob, seen1, expectedPhase1);
    return;
  }

  const sync = async () => {
    const m = new Map<string, number>();
    for (const [i, p] of pages.entries())
      for (const l of await links(p)) m.set(`${i}>${l.peer}`, field(l, "syncSent") ?? Number.NaN);
    return m;
  };
  const baseline = metricsMissing ? undefined : await sync().catch(() => undefined);

  // Phase 1: full mesh. Each device writes 30 tokens as single edits, interleaved, then 30 s idle.
  const writers = [
    typist(alice, "a", 1000, 81, { count: 30 }),
    typist(bob, "b", 1000, 82, { count: 30 }),
    ...(carolWrites ? [typist(carol, "c", 1000, 83, { count: 30 })] : []),
  ];
  await Promise.all(writers.map((w) => w.done));
  const tokens1 = writers.flatMap((w) => w.tokens);
  const t1 = await until(() => consistent(pages, tokens1), 15_000, 500);
  const afterPhase1 = metricsMissing ? undefined : await sync().catch(() => undefined);
  // The quiescence baseline is taken after a short settle: the tail of the last exchanges is not idle traffic.
  await sleep(3_000);
  const settled = metricsMissing ? undefined : await sync().catch(() => undefined);
  const baselineAt = Date.now();
  await sleep(30_000);
  const afterIdle = metricsMissing ? undefined : await sync().catch(() => undefined);
  // CL1: when each device wrote its claim and when the others saw it, against the quiescence baseline
  // (negative: before it). Read here, so the list is the one of phase 1 and of its window.
  const seen = await Promise.all(pages.map((p) => claimsSeen(p).catch(() => undefined)));
  const claims = seen.some((s) => s === undefined)
    ? null
    : seen.flatMap((s, device) =>
        (s ?? []).map((c) => ({
          device,
          actor: c.actor,
          mine: c.mine,
          atAttach: c.atAttach,
          fromBaselineMs: c.at - baselineAt,
        })),
      );
  // In the job's log too: the result files of a green run are not kept by the CI.
  console.log(
    `netsim ${run} claims written, ms from the quiescence baseline: ${
      claims
        ? claims
            .filter((c) => c.mine)
            .map((c) => `${c.device} ${c.fromBaselineMs}`)
            .join(", ")
        : "not exposed"
    }`,
  );

  // Phase 2: the relay's card goes down: the A-B circuit dies, A-C and B-C do not use it.
  topo("relay-down");
  const tDown = Date.now();
  let goneAt: number | undefined;
  let phase2Paths = "";
  if (metricsMissing) {
    await sleep(75_000);
  } else {
    goneAt = await until(async () => {
      phase2Paths = (await Promise.all(pages.map(paths))).join(" | ");
      return phase2Paths === ["direct", "direct", "direct+direct"].join(" | ");
    }, 90_000);
  }
  const w2 = [
    typist(alice, "x", 1000, 84, { count: 20 }),
    typist(bob, "y", 1000, 85, { count: 20 }),
  ];
  await Promise.all(w2.map((w) => w.done));
  const all = [...tokens1, ...w2.flatMap((w) => w.tokens)];
  const t2 = await until(() => consistent(pages, all), 15_000, 500);
  topo("relay-up");

  await clause(
    "C1",
    "phase 1 links: A-C and B-C direct, A-B relayed",
    "paths direct+relayed / direct+relayed / direct+direct",
    async () => {
      if (metricsMissing) throw metricsMissing;
      return { ok: seen1 === expectedPhase1, measured: seen1 };
    },
  );
  await clause(
    "C2",
    "anti-vacuity: in phase 2 A has no link to B and B none to A, both keep C",
    "<= 60 s after relay-down",
    async () => {
      if (metricsMissing) throw metricsMissing;
      return {
        ok: goneAt !== undefined && goneAt <= 60_000,
        measured: `${secs(goneAt)} after relay-down; ${phase2Paths}`,
      };
    },
  );
  await clause(
    "C3",
    "all three texts equal, every token exactly once, within 15 s of the last keystroke (both phases)",
    "<= 15 s",
    async () => ({
      ok: t1 !== undefined && t2 !== undefined,
      measured: `phase 1 ${secs(t1)} (${tokens1.length} tokens), phase 2 ${secs(t2)} (${all.length - tokens1.length} tokens, A-B down for ${secs(Date.now() - tDown)})`,
    }),
  );
  await clause(
    "C4",
    "no amplification: sync messages sent in phase 1",
    "<= 2 n (n - 1) = 12 per local change",
    async () => {
      if (metricsMissing) throw metricsMissing;
      if (!baseline || !afterPhase1 || [...afterPhase1.values()].some(Number.isNaN))
        throw new MetricsMissing("syncSent is not exposed per link (plan section 7)");
      let sent = 0;
      for (const [k, v] of afterPhase1) sent += v - (baseline.get(k) ?? 0);
      const bound = 12 * tokens1.length;
      return {
        ok: sent <= bound,
        measured: `${sent} sync messages for ${tokens1.length} changes (bound ${bound})`,
      };
    },
  );
  await clause(
    "C5",
    "quiescence: no sync traffic once converged",
    "<= 2 per ordered pair in 30 s",
    async () => {
      if (metricsMissing) throw metricsMissing;
      if (!settled || !afterIdle)
        throw new MetricsMissing("syncSent is not exposed per link (plan section 7)");
      const rows = [...afterIdle].map(([k, v]) => [k, v - (settled.get(k) ?? 0)] as const);
      return {
        ok: rows.every(([, d]) => d <= 2),
        measured: rows.map(([k, d]) => `${k} ${d}`).join(", "),
      };
    },
  );
  await clause(
    "CJ",
    "each joiner logs its join restart once (rule J-7)",
    "1 join line each",
    async () => oneJoinLine(carolWrites ? ["alice", "bob"] : ["carol", "bob"]),
  );
  finish({ carolWrites, claims });
});

/** Both documents contain every given text and are identical, now; a miss is false, never an exception. */
async function convergedNow(a: Page, b: Page, texts: string[]) {
  const [ta, tb] = await Promise.all([docText(a), docText(b)]);
  return ta === tb && texts.every((t) => ta.includes(t));
}

/**
 * Scenario 9, variant crash (gates/HP1n5.toml, which supersedes HP1n4): every clause is counted from bob's
 * restart (`tRestart`, when restart-bob.sh's kill and respawn return), and bob's page readiness (« Synchronisé »)
 * is part of what is measured: HP1n4 counted from readiness, a wait that absorbed MN3's ~30 s. C1d: bob's page
 * shows « Synchronisé » and the link bob sees is direct, within 15 s of the restart; without P-15 the dead
 * connection is kept until QUIC's idle timeout and bob's link stays relayed (direct 30.0 s after the restart in
 * HP1n4's MN3 run), so this is the clause MN3 turns red. C2d: texts typed on both sides once bob's page is ready
 * converge both ways within 15 s of the restart. C3k (gates/PC1n2.toml, which supersedes HP1n5's C3c): alice
 * shows bob away at most once, inside bob's join restart window, and never at the crash (the dead circuit is
 * closed only after the new connection's ACK); bob's join and the crash's restart are each logged once. Every
 * miss, readiness included, is returned as data, never thrown (mutants.py reads a thrown error as a harness
 * error, not a catch).
 */
async function crashClauses(alice: Page, bob: Page, tRestart: number, before: Snapshot) {
  const bound = 15_000;
  const left = () => Math.max(0, tRestart + bound - Date.now());
  const ready = await until(
    async () => /Synchronisé/.test((await bob.getByRole("status").textContent()) ?? ""),
    left(),
    200,
  );
  const readyAt = ready === undefined ? undefined : Date.now();
  const texts = ["avant", "alice-apres", "bob-apres"];
  let direct: { at?: number; link?: Link; count: number } = { count: -1 };
  let converged: number | undefined;
  if (readyAt !== undefined) {
    await typeAtEnd(alice, "alice-apres ");
    await typeAtEnd(bob, "bob-apres ");
    [direct, converged] = await Promise.all([
      awaitOnly(bob, left(), isDirect, 500).then((r) => ({
        ...r,
        at: r.ms === undefined ? undefined : Date.now(),
      })),
      until(() => convergedNow(alice, bob, texts), left(), 500).then((ms) =>
        ms === undefined ? undefined : Date.now(),
      ),
    ]);
  }
  const notReady = "« Synchronisé » not shown 15 s after bob's restart";
  await clause(
    "C1d",
    "« Synchronisé » and direct within 15 s of bob's restart after the crash",
    "ready and direct <= 15 s",
    async () => ({
      ok: direct.at !== undefined,
      measured:
        readyAt === undefined
          ? notReady
          : direct.at === undefined
            ? `${direct.link ? `path ${direct.link.path}` : `${direct.count} links`} 15 s after bob's restart (« Synchronisé » at ${secs(readyAt - tRestart)})`
            : `${secs(direct.at - tRestart)} after bob's restart (« Synchronisé » at ${secs(readyAt - tRestart)})`,
    }),
  );
  await clause(
    "C2d",
    "texts typed on both sides after the crash converge both ways within 15 s of bob's restart",
    "<= 15 s",
    async () => ({
      ok: converged !== undefined,
      measured:
        readyAt === undefined
          ? notReady
          : converged === undefined
            ? "not converged 15 s after bob's restart"
            : `${secs(converged - tRestart)} after bob's restart`,
    }),
  );
  const end = await snapshot([alice, bob]);
  await clause(
    "C3k",
    "alice shows bob away at most once, inside bob's join restart window, never at the crash; bob's join and the crash's restart logged once each",
    "alice: <= 1 in [t_j - 1 s, t_j + 15 s], 0 in [t_h - 1 s, t_h + 15 s], 0 elsewhere; bob 0",
    async () => outagesInRestartWindows([before, end], end, 0),
  );
  await joinClauses();
}

/** CJ and CJd (scenarios 5 and 9): bob, the joiner, logs its join restart once and is direct within 30 s of it. */
async function joinClauses() {
  await clause("CJ", "bob logs its join restart once (rule J-7)", "1 join line", async () =>
    oneJoinLine(["bob"]),
  );
  await clause(
    "CJd",
    "bob's new process sees its link to alice direct within 30 s of its join restart",
    "direct <= 30 s from the J-7 line",
    async () => directAfterJoin("bob"),
  );
}

test("scenario 9: HP1 a device restarts while linked (direct again within 30 s, converge, no outage outside the restart)", async ({
  browser,
}) => {
  test.setTimeout(600_000);
  // Plan docs/plans/2026-11-16-hp1-direct-upgrade.md Q4: two NATed devices and a relay; bob's process
  // ends and starts again on the same home, network and port, as after a crash or an update. Without
  // HP1, libp2p's single DCUtR attempt races the restart and the link stays relayed for good.
  const { alice, bob } = await twoPeople(browser);
  const first = await awaitOnly(alice, 120_000, isDirect);
  if (!first.link) throw new Error(`the first link never became direct (${first.count} links)`);
  await typeAtEnd(alice, "avant ");
  await converge(alice, bob, ["avant"], 30_000);
  const before = await snapshot([alice]);

  // Variant crash (block HP1n4, plan docs/plans/2026-11-23-hp1-reformalize.md §5): bob's process is killed
  // (SIGKILL, no close reaches the relay or alice) and comes back on another UDP port, so alice and the relay
  // see a new circuit while the old one stays open, dead, for the relay's idle timeout (rules H-20, P-15).
  const crash = variant === "crash";
  execFileSync("bash", [join(out, "..", run, "restart-bob.sh"), ...(crash ? ["crash"] : [])]);
  const tRestart = Date.now();
  const up = await until(
    async () => (await fetch("http://127.0.0.1:18082/health").catch(() => undefined))?.ok === true,
    60_000,
    200,
  );
  if (up === undefined) throw new Error("bob's new process does not answer");
  await bob.reload();
  if (crash) {
    await crashClauses(alice, bob, tRestart, before);
    finish();
    return;
  }
  await expect(bob.getByRole("status")).toHaveText(/Synchronisé/, { timeout: 60_000 });
  const tReady = Date.now();

  // C1: bob's new process sees the link to alice direct within 30 s (its links are its own, fresh).
  const c1 = await awaitOnly(bob, 30_000, isDirect);
  await clause("C1", "direct within 30 s of bob's new process", "direct <= 30 s", async () => ({
    ok: c1.ms !== undefined,
    measured:
      c1.ms === undefined
        ? `${c1.link ? `path ${c1.link.path}` : `${c1.count} links`} after 30 s`
        : `${secs(c1.ms)} after bob answered (${secs(tReady - tRestart)} restart)`,
  }));
  const baseline = await snapshot([alice, bob], 30_000);

  await typeAtEnd(alice, "alice-apres ");
  await typeAtEnd(bob, "bob-apres ");
  await clause("C2", "texts converge after the restart", "<= 30 s", async () => {
    const t0 = Date.now();
    await converge(alice, bob, ["avant", "alice-apres", "bob-apres"], 30_000);
    return { ok: true, measured: `${secs(Date.now() - t0)}` };
  });

  // C3j (gates/PC1n2.toml, which supersedes HP1n's C3a here): bob restarts twice, its join's (J-7) and the
  // harness's; alice may lose the link once inside each restart's window, never elsewhere.
  const end = await snapshot([alice, bob]);
  await clause(
    "C3j",
    "alice shows bob away at most once inside each restart window of bob (its join's, the harness's), never elsewhere; bob's join and the harness's restart logged once each",
    "alice: <= 1 in [t_j - 1 s, t_j + 15 s], <= 1 in [t_h - 1 s, t_h + 15 s], 0 elsewhere; bob 0",
    async () => outagesInRestartWindows([before, baseline, end], end, 1),
  );
  await joinClauses();
  finish();
});
