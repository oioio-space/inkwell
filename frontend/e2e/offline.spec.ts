import type { ChildProcess } from "node:child_process";
import { mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import type { Browser, Page } from "@playwright/test";
import { mainTypIn, readDisk } from "./disk";
import { expect, test } from "./fixtures";
import { clear, docText, editor, open, pair, typeAtEnd } from "./helpers";
import { signalOwned, spawnOwned } from "./own";
import { OFFLINE_ALICE_PORT, OFFLINE_BOB_PORT, RELAY_PORT } from "./ports";

// A relay is killed and restarted (same key, same port) while two people, both in
// relay-only mode, type. No root and no NAT: everything is on the loopback, so this
// covers "offline, then back" and leaves the NAT part to `mise run e2e:netsim`.
// The test starts its own relay and instances (the relay's address, which holds its
// identity, is only known once it runs).

const bin = (name: string) => resolve(import.meta.dirname, "../../bin", name);
const ports = { alice: OFFLINE_ALICE_PORT, bob: OFFLINE_BOB_PORT };

const children: ChildProcess[] = [];
let dir = "";

function start(path: string, args: string[], env: Record<string, string> = {}): ChildProcess {
  const child = spawnOwned(path, args, {
    env: { ...process.env, ...env },
    stdio: ["ignore", "pipe", "pipe"],
  });
  children.push(child);
  return child;
}

/** Starts the relay and resolves with its UDP address once it listens. */
async function startRelay(): Promise<{ proc: ChildProcess; addr: string }> {
  const proc = start(bin("inkwell-relay"), [
    "--key",
    join(dir, "relay.key"),
    "--listen",
    `/ip4/127.0.0.1/udp/${RELAY_PORT}/quic-v1`,
    "--listen",
    `/ip4/127.0.0.1/tcp/${RELAY_PORT}`,
    "--print-addr",
  ]);
  let out = "";
  const addr = await new Promise<string>((resolveAddr, reject) => {
    const timer = setTimeout(() => reject(new Error(`relay did not start: ${out}`)), 15_000);
    proc.once("exit", (code) => reject(new Error(`relay exited with ${code}: ${out}`)));
    proc.stdout?.on("data", (chunk: Buffer) => {
      out += chunk.toString();
      const m = out.match(/^\/ip4\/127\.0\.0\.1\/udp\/\d+\/quic-v1\/p2p\/\S+$/m);
      if (m) {
        clearTimeout(timer);
        resolveAddr(m[0]);
      }
    });
  });
  return { proc, addr };
}

async function waitHealthy(port: number) {
  await expect(async () => {
    const res = await fetch(`http://127.0.0.1:${port}/health`);
    expect(res.ok).toBe(true);
  }).toPass({ timeout: 30_000 });
}

/** Stops a process the polite way and waits for it, so its port is free again. */
async function stop(proc: ChildProcess) {
  if (proc.exitCode !== null || proc.signalCode !== null) return;
  const exited = new Promise((r) => proc.once("exit", r));
  signalOwned(proc, "SIGTERM");
  await exited;
}

// Children and folder per test: the next test reuses the relay's and the instances' ports.
test.beforeEach(() => {
  dir = mkdtempSync(join(tmpdir(), "inkwell-offline-"));
});

test.afterEach(async () => {
  await Promise.all(
    children.splice(0).map(async (c) => {
      if (c.exitCode !== null || c.signalCode !== null) return;
      const exited = new Promise((r) => c.once("exit", r));
      signalOwned(c, "SIGKILL");
      await exited;
    }),
  );
  rmSync(dir, { recursive: true, force: true });
});

/** Starts the relay and both instances in relay-only mode, opens both pages and pairs them. */
async function up(browser: Browser) {
  const relay = await startRelay();
  for (const [who, port] of Object.entries(ports)) {
    start(bin("inkwell-server"), [], {
      INKWELL_SERVER_PORT: String(port),
      INKWELL_HOME: join(dir, who),
      INKWELL_DOCS: join(dir, `${who}-docs`),
      INKWELL_RELAYS: relay.addr,
      INKWELL_NET: "relay-only",
    });
  }
  await waitHealthy(ports.alice);
  await waitHealthy(ports.bob);

  const alice = await open(browser, `http://127.0.0.1:${ports.alice}/`);
  const bob = await open(browser, `http://127.0.0.1:${ports.bob}/`, true);
  await pair(alice, bob);
  return { relay, alice, bob };
}

/** The relay goes away: the link between the two cannot survive without it. */
async function cut(relay: ChildProcess, alice: Page, bob: Page) {
  await stop(relay);
  for (const p of [alice, bob])
    await expect(p.getByRole("banner").getByRole("status")).toHaveText(/Seul/, { timeout: 30_000 });
}

test("a relay killed and restarted: both sides keep typing offline and converge", async ({
  browser,
}) => {
  test.setTimeout(180_000);
  let { relay, alice, bob } = await up(browser);

  await typeAtEnd(alice, "avant ");
  // Bob's page opens Alice's document once it has arrived through the relay (`repo.find`): the
  // "Synchronisé" status only says the link is up. That first transfer is a network round trip,
  // like the 30 s waits below, not an editor refresh.
  await expect(bob.locator(".cm-content")).toContainText("avant", { timeout: 30_000 });

  await cut(relay.proc, alice, bob);
  await typeAtEnd(alice, "alice-hors-ligne ");
  await typeAtEnd(bob, "bob-hors-ligne ");
  // Nothing crossed while the relay was down.
  expect(await docText(alice)).not.toContain("bob-hors-ligne");
  expect(await docText(bob)).not.toContain("alice-hors-ligne");

  // EXT-05: during the outage another program rewrites Alice's file, once it holds her words.
  const aliceFile = () => mainTypIn(join(dir, "alice-docs"));
  const bobFile = () => mainTypIn(join(dir, "bob-docs"));
  await expect.poll(() => readDisk(aliceFile())).toContain("alice-hors-ligne ");
  writeFileSync(aliceFile(), `${readDisk(aliceFile())}dehors-alice `);
  await expect(alice.locator(".cm-content")).toContainText("dehors-alice", { timeout: 10_000 });

  // Same key, same port: the relay keeps its identity, so the people find it again.
  const restarted = Date.now();
  relay = await startRelay();
  for (const p of [alice, bob]) {
    await expect(p.locator(".cm-content")).toContainText("alice-hors-ligne", { timeout: 30_000 });
    await expect(p.locator(".cm-content")).toContainText("bob-hors-ligne", { timeout: 30_000 });
  }
  expect(Date.now() - restarted).toBeLessThan(30_000);
  // Both people, and the program, are in the text of the three: and on both disks.
  for (const p of [alice, bob]) {
    await expect(p.locator(".cm-content")).toContainText("dehors-alice", { timeout: 30_000 });
  }
  for (const file of [aliceFile, bobFile]) {
    await expect
      .poll(() => readDisk(file()) ?? "", { timeout: 15_000 })
      .toMatch(/alice-hors-ligne[\s\S]*bob-hors-ligne|bob-hors-ligne[\s\S]*alice-hors-ligne/);
    expect(readDisk(file())).toContain("dehors-alice");
  }
  await expect.poll(() => docText(alice)).toBe(await docText(bob));
  await expect(alice.getByRole("banner").getByRole("status")).toHaveText(/Synchronisé/);
});

test("X04b-E1 two people change one heading's level offline: after the restart one level everywhere, the smaller actor's, and quiet", async ({
  browser,
}) => {
  test.setTimeout(120_000);
  let { relay, alice, bob } = await up(browser);
  await clear(alice);
  await typeAtEnd(alice, "= Titre");
  await expect.poll(() => docText(bob), { timeout: 30_000 }).toBe("= Titre");

  await cut(relay.proc, alice, bob);
  /** Raises the heading of the first line by typing `marks` at its start. */
  const raise = async (p: Page, marks: string) => {
    await editor(p).click();
    await p.keyboard.press("ControlOrMeta+Home");
    await p.keyboard.type(marks);
  };
  await raise(alice, "=");
  await raise(bob, "==");
  // Not vacuous: before the restart each side has its own level and not the other's.
  await expect.poll(() => docText(alice)).toBe("== Titre");
  await expect.poll(() => docText(bob)).toBe("=== Titre");
  // Each page's actor, from its own claim (written a pause after its first edit).
  type Claim = { actor: string; mine: boolean };
  const actor = async (p: Page) => {
    let mine: string | undefined;
    await expect
      .poll(
        async () => {
          const claims = await p.evaluate(
            () => (globalThis as { __inkwellClaims?: () => Claim[] }).__inkwellClaims?.() ?? [],
          );
          mine = claims.filter((c) => c.mine).at(-1)?.actor;
          return mine;
        },
        { timeout: 30_000 },
      )
      .toBeDefined();
    return mine as string;
  };
  const [a, b] = [await actor(alice), await actor(bob)];
  expect(a).not.toBe(b);
  const want = `${a < b ? "==" : "==="} Titre`;

  relay = await startRelay();
  for (const p of [alice, bob]) await expect.poll(() => docText(p), { timeout: 30_000 }).toBe(want);
  const heads = (p: Page) =>
    p.evaluate(() => (globalThis as { __inkwellHeads?: () => string[] }).__inkwellHeads?.() ?? []);
  await expect
    .poll(async () => (await heads(alice)).join() === (await heads(bob)).join())
    .toBe(true);
  const settled = await heads(alice);
  expect(settled.length).toBeGreaterThan(0);
  await alice.waitForTimeout(3_000);
  expect([await heads(alice), await heads(bob)]).toEqual([settled, settled]);
  expect([await docText(alice), await docText(bob)]).toEqual([want, want]);
});
