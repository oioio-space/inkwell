// @vitest-environment node
/**
 * NI2bw (spec §9.3, one epoch per connection; bound of §8.7.3; model docs/protocol/tla/NoSilentLoss.tla): a `welcome`
 * ends no epoch, a retried `arrive` that dropped held messages makes the dropper restart its own session instead of
 * answering, and no `arrive` leaves a live epoch. SimNet with the real adapters and automerge-repo shows the effect on a
 * `find`; the adapter's rules run on a socket driven by hand. Every test takes the adapter module, so that the
 * `withMutant` cases (NW1-NW6, gates/NI2bw.toml) run the same check on a copy of the adapter with one rule undone: the
 * test passing is the kill. The titles are the keys of the gate. No real-time wait; fake timers.
 */
import { encodeCBOR } from "@inkwell/protocol";
import { afterEach, describe, expect, it, vi } from "vitest";
import { withMutant } from "../mutant";
import { SimNet } from "./simnet";
import { advance, heads, Kit, type Mod, peerMessage, real, scripted, untilFake } from "./testkit";

interface Doc {
  n: number[];
}
const kit = new Kit();
afterEach(async () => {
  vi.restoreAllMocks();
  vi.useRealTimers();
  await kit.shutdown();
});

const device = (...args: Parameters<Kit["device"]>) => kit.device(...args);

// --- the checks: each throws with the rule's name when the adapter breaks it -------------------------------------

async function checkCrossing(mod: Mod) {
  vi.useFakeTimers();
  const net = new SimNet(1);
  const x = device(mod, net, "X");
  const y = device(mod, net, "Y");
  net.link("X", "Y"); // both PeerUp in one step: the arrives cross
  await advance(500);
  expect(x.events, "§9.3: X ends no epoch and announces Y once").toEqual(["up:Y"]);
  expect(y.events, "§9.3: Y ends no epoch and announces X once").toEqual(["up:X"]);
}

async function checkFindAtCrossing(mod: Mod) {
  vi.useFakeTimers();
  const net = new SimNet(2);
  const x = device(mod, net, "X");
  const hx = x.repo.create<Doc>({ n: [0] });
  const y = device(mod, net, "Y");
  let outcome: Promise<string> | undefined;
  y.adapter.on("peer-candidate", () => {
    outcome ??= y.repo.find<Doc>(hx.url).then(
      (h) => (heads(h) === heads(hx) ? "ok" : "stale"),
      (e: unknown) => String(e),
    );
  });
  net.link("X", "Y");
  await advance(2000);
  expect(outcome, "§9.3: Y announced X").toBeDefined();
  expect(await outcome, "§9.3: the find started at the crossing resolves").toBe("ok");
}

function checkWelcomeEndsNothing(mod: Mod) {
  const x = scripted(mod);
  x.handshake("arrive");
  expect(x.handshakes(), "§9.3: an arrive is answered by a welcome").toEqual(["welcome"]);
  expect(x.events, "§9.3: the arrive announces the peer").toEqual(["up:peer"]);
  x.handshake("welcome");
  expect(x.events, "§9.3: a welcome from an announced peer ends no epoch").toEqual(["up:peer"]);
  expect(x.handshakes(), "§9.3: a welcome is never answered").toEqual(["welcome"]);
  x.adapter.disconnect();
}

function checkNoAnnounceOnSend(mod: Mod) {
  const x = scripted(mod);
  x.peerUp();
  expect(x.handshakes(), "§9.3: PeerUp sends our own arrive").toEqual(["arrive"]);
  expect(x.events, "§9.3: the peer is not announced when our own arrive is sent").toEqual([]);
  x.handshake("welcome");
  expect(x.events, "§9.3: the peer's welcome announces it").toEqual(["up:peer"]);
  x.adapter.disconnect();
}

/** X's third restart is kept at Y; X sends, Y holds; the retry accepts the kept arrive: Y restarts its session. */
async function lateScenario(mod: Mod) {
  vi.useFakeTimers();
  const net = new SimNet(3);
  let yReady = true;
  const x = device(mod, net, "X");
  const y = device(mod, net, "Y", { ready: () => yReady });
  net.link("X", "Y");
  await advance(500);
  const hx = x.repo.create<Doc>({ n: [0] });
  const found = y.repo.find<Doc>(hx.url);
  await advance(500);
  const hy = await found;
  await untilFake(() => heads(hy) === heads(hx), 5000, "§9.3: Y never got the document");
  for (let i = 0; i < 2; i++) {
    net.restartSession("X", "Y");
    await advance(200);
  }
  net.restartSession("X", "Y");
  await advance(200);
  expect(y.adapter.admissionDrops.get("re-arrive rate"), "§9.3: the third restart is kept").toBe(1);
  net.inject("X", "Y", encodeCBOR(peerMessage("welcome", "Y", "X"))); // older than the restart: X announces Y
  await advance(200);
  hx.change((d) => d.n.push(7));
  await untilFake(() => heads(hy) === heads(hx), 3000, "§9.3: Y never got the first change");
  yReady = false; // Y holds what X sends
  hx.change((d) => d.n.push(1));
  await advance(1000);
  expect(heads(hy), "§9.3: Y holds the change").not.toBe(heads(hx));
  yReady = true;
  for (const d of [x, y]) {
    d.hs.length = 0; // what is checked is what the retry makes them send
    d.events.length = 0;
  }
  await vi.advanceTimersByTimeAsync(20000); // the retry accepts the kept arrive and drops what Y held
  return { x, y, hx, hy };
}

async function checkLateRestart(mod: Mod) {
  const { y, hy } = await lateScenario(mod);
  expect(hy.doc().n, "P-18: the dropped change is resent").toEqual([0, 7, 1]);
  expect(y.hs, "P-18: the dropper answers with its own arrive, not a welcome").toEqual(["arrive"]);
  expect(y.events, "P-18: the dropper's session restarted").toEqual(["down:X", "up:X"]);
}

async function checkLateAnswered(mod: Mod) {
  const { x, y, hy, hx } = await lateScenario(mod);
  expect(heads(hy), "§9.3: converged").toBe(heads(hx));
  expect(x.hs, "§9.3: one welcome answers the late restart").toEqual(["welcome"]);
  expect(x.events, "§9.3: X ends its epoch once").toEqual(["down:Y", "up:Y"]);
  const sent = [x.hs.length, y.hs.length];
  const seen = [x.events.length, y.events.length];
  await advance(60000, 100);
  expect([x.hs.length, y.hs.length], "§9.3: nothing answers that welcome").toEqual(sent);
  expect([x.events.length, y.events.length], "§9.3: no further epoch").toEqual(seen);
}

function checkRetryDroppedNothing(mod: Mod) {
  vi.useFakeTimers();
  const x = scripted(mod);
  for (let i = 0; i < 3; i++) x.handshake("arrive");
  x.handshake("arrive"); // the fourth is kept
  expect(x.events, "§9.3: three epochs").toEqual([
    "up:peer",
    "down:peer",
    "up:peer",
    "down:peer",
    "up:peer",
  ]);
  vi.advanceTimersByTime(20000);
  expect(x.handshakes(), "§9.3: the retry that dropped nothing is answered by a welcome").toEqual([
    "welcome",
    "welcome",
    "welcome",
    "welcome",
  ]);
  expect(x.events.slice(5), "§9.3: the retried arrive ends its own epoch, no more").toEqual([
    "down:peer",
    "up:peer",
  ]);
  x.adapter.disconnect();
}

function checkInOrderAnswered(mod: Mod) {
  const x = scripted(mod, { ready: () => false });
  x.handshake("arrive");
  x.held();
  x.handshake("arrive"); // within the budget: in order, drops what was held
  expect(x.handshakes(), "§9.3: an arrive read in order is answered by a welcome").toEqual([
    "welcome",
    "welcome",
  ]);
  expect(x.events, "§9.3: one end of epoch").toEqual(["up:peer", "down:peer", "up:peer"]);
  x.adapter.disconnect();
}

function checkAnnouncedOnPeerArrive(mod: Mod) {
  const x = scripted(mod);
  x.peerUp(); // our arrive is unanswered
  x.handshake("arrive"); // the peer restarted: our arrive was lost
  expect(x.events, "§9.3: the peer's arrive announces it although ours is unanswered").toEqual([
    "up:peer",
  ]);
  expect(x.handshakes(), "§9.3: and is answered").toEqual(["arrive", "welcome"]);
  x.adapter.disconnect();
}

function checkNewArriveWhileUnanswered(mod: Mod) {
  const x = scripted(mod);
  x.peerUp();
  x.peerDown();
  x.peerUp();
  expect(
    x.handshakes(),
    "§9.3: an own restart sends a new arrive although the last is unanswered",
  ).toEqual(["arrive", "arrive"]);
  x.adapter.disconnect();
}

/** The hold overflows (AH-3): the peer is reset with a cooldown, its timer armed; the clock passes the cooldown. */
function overflowed(mod: Mod) {
  vi.useFakeTimers();
  const now = performance.now.bind(performance);
  let skew = 0;
  vi.spyOn(performance, "now").mockImplementation(() => now() + skew);
  const x = scripted(mod, { ready: () => false });
  x.handshake("arrive");
  for (let i = 0; i < 5; i++) x.held();
  expect(x.events, "§9.3: the overflow ends the epoch").toEqual(["up:peer", "down:peer"]);
  skew = 31000; // the cooldown (30 s) is over for the admission, the timer has not fired
  return x;
}

function checkResetSendsNoArriveWhenAnnounced(mod: Mod) {
  const x = overflowed(mod);
  x.handshake("arrive"); // accepted after the cooldown: a new epoch, announced
  expect(x.events, "§9.3: the peer is announced again").toEqual([
    "up:peer",
    "down:peer",
    "up:peer",
  ]);
  vi.advanceTimersByTime(30000);
  expect(x.handshakes(), "§9.3: the end of the cooldown sends no arrive from a live epoch").toEqual(
    ["welcome", "welcome"],
  );
  x.adapter.disconnect();
  const y = overflowed(mod);
  vi.advanceTimersByTime(30000);
  expect(
    y.handshakes(),
    "§9.3: without the peer, the end of the cooldown sends its arrive",
  ).toEqual(["welcome", "arrive"]);
  y.adapter.disconnect();
}

function checkResetWaitsForCooldown(mod: Mod) {
  vi.useFakeTimers();
  const now = performance.now.bind(performance);
  let lag = 0;
  vi.spyOn(performance, "now").mockImplementation(() => now() - lag);
  const x = scripted(mod, { ready: () => false });
  x.handshake("arrive");
  for (let i = 0; i < 5; i++) x.held();
  lag = 1; // the monotonic clock reads a hair behind the timer (it is coarsened): the cooldown is not over
  vi.advanceTimersByTime(30000);
  expect(x.handshakes(), "§9.3: no arrive while the cooldown runs (AH-3)").toEqual(["welcome"]);
  vi.advanceTimersByTime(5);
  expect(x.handshakes(), "§9.3: the arrive once the cooldown is over").toEqual([
    "welcome",
    "arrive",
  ]);
  x.adapter.disconnect();
}

function checkScopeRestartSupersedesKept(mod: Mod) {
  vi.useFakeTimers();
  const x = scripted(mod);
  for (let i = 0; i < 3; i++) x.handshake("arrive");
  x.handshake("arrive"); // the fourth is kept
  const before = x.events.length;
  x.adapter.scopeChanged(); // an own restart after the kept arrive: our arrive ends the peer's epoch after it
  x.handshake("welcome");
  vi.advanceTimersByTime(20000);
  expect(x.events.slice(before), "§9.3: the own restart's epoch is the only one").toEqual([
    "down:peer",
    "up:peer",
  ]);
  expect(x.handshakes().slice(3), "§9.3: the superseded kept arrive is not answered").toEqual([
    "arrive",
  ]);
  x.adapter.disconnect();
}

// --- the tests ------------------------------------------------------------------------------------------------

describe("NI2bw: one epoch per connection (§9.3)", () => {
  it("NI2bw: two devices that connect at once each announce the other once and end no epoch (§9.3)", async () => {
    await checkCrossing(real);
  });

  it("NI2bw: a find started at the crossing resolves (§9.3)", async () => {
    await checkFindAtCrossing(real);
  });

  it("NI2bw: a welcome from an announced peer ends no epoch and is never answered (§9.3)", async () => {
    checkWelcomeEndsNothing(real);
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW1",
      'const ends = hs.type === "arrive";',
      "const ends = true;",
      async (m) => checkWelcomeEndsNothing(m),
    );
    await expect(killed).rejects.toThrow(/§9.3/);
  });

  it("NI2bw: a peer is not announced when our own arrive is sent (§9.3)", async () => {
    checkNoAnnounceOnSend(real);
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW2",
      'else this.#sendHandshake(peer, "arrive");',
      'else { this.#sendHandshake(peer, "arrive"); this.#announce(peer, {}); }',
      async (m) => checkNoAnnounceOnSend(m),
    );
    await expect(killed).rejects.toThrow(/§9.3/);
  });

  it("NI2bw: a retried arrive whose acceptance dropped held messages restarts the dropper's session, and the dropped change is resent (§9.3, P-18)", async () => {
    await checkLateRestart(real);
    vi.useRealTimers();
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW3",
      "if (ends && late && dropped) {",
      "if (false) {",
      (m) => checkLateRestart(m),
    );
    await expect(killed).rejects.toThrow(/§9.3|P-18/);
  }, 30000);

  it("NI2bw: a retried arrive that dropped nothing is answered by a welcome (no extra epoch, §9.3)", () => {
    checkRetryDroppedNothing(real);
  });

  it("NI2bw: an arrive read in order is answered by a welcome even when it drops held messages (§9.3)", () => {
    checkInOrderAnswered(real);
  });

  it("NI2bw: a device whose own arrive is unanswered announces the peer on the peer's arrive (§9.3)", async () => {
    checkAnnouncedOnPeerArrive(real);
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW5",
      "this.#announce(from, hs);",
      "if (!ends) this.#announce(from, hs);",
      async (m) => checkAnnouncedOnPeerArrive(m),
    );
    await expect(killed).rejects.toThrow(/§9.3/);
  });

  it("NI2bw: an own restart sends a new arrive while the previous one is unanswered (a lost welcome, §9.3)", async () => {
    checkNewArriveWhileUnanswered(real);
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW4",
      'else this.#sendHandshake(peer, "arrive");',
      'else if (!(this.__sent ??= new Set()).has(peer)) { this.__sent.add(peer); this.#sendHandshake(peer, "arrive"); }',
      async (m) => checkNewArriveWhileUnanswered(m),
    );
    await expect(killed).rejects.toThrow(/§9.3/);
  });

  it("NI2bw: the late restart's arrive is answered by one welcome, and nothing answers that welcome (no ping-pong, §9.3)", async () => {
    await checkLateAnswered(real);
  }, 30000);

  it("NI2bw: the end of a cooldown sends no arrive when the peer is announced again (§9.3)", async () => {
    checkResetSendsNoArriveWhenAnnounced(real);
    // The dynamic import of the mutant needs the real clock and a restored `performance.now`.
    vi.useRealTimers();
    vi.restoreAllMocks();
    const killed = withMutant<Mod, void>(
      "net/WailsNetworkAdapter.ts",
      "NW6",
      'if (!this.#announced.has(from)) this.#sendHandshake(from, "arrive");',
      'this.#sendHandshake(from, "arrive");',
      async (m) => checkResetSendsNoArriveWhenAnnounced(m),
    );
    await expect(killed).rejects.toThrow(/§9.3/);
  });

  it("NI2bw: the end of a cooldown sends its arrive only once the cooldown is over on the monotonic clock (§9.3, AH-3)", () => {
    checkResetWaitsForCooldown(real);
  });

  it("NI2bw: an own restart on a scope change supersedes a kept arrive, whose retry ends no second epoch (§9.3, AH-6)", () => {
    checkScopeRestartSupersedesKept(real);
  });
});
