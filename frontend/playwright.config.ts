import { mkdirSync, mkdtempSync, readdirSync, rmSync } from "node:fs";
import { join, resolve } from "node:path";
import { defineConfig, devices } from "@playwright/test";
import { ALICE_PORT, BOB_PORT } from "./e2e/ports";

// Each run gets fresh project folders (one per instance), shared with the workers through the
// environment: the specs read what the instances write there.
const e2eDir = resolve(import.meta.dirname, "../.task/e2e");
if (!process.env.INKWELL_E2E_DOCS) {
  mkdirSync(e2eDir, { recursive: true });
  for (const old of readdirSync(e2eDir)) {
    if (old.startsWith("docs-")) rmSync(join(e2eDir, old), { recursive: true, force: true });
  }
  process.env.INKWELL_E2E_DOCS = mkdtempSync(join(e2eDir, "docs-"));
}
const docsRoot = process.env.INKWELL_E2E_DOCS;

// Two real inkwell instances in Wails server mode (`-tags server`): same Go code, same
// frontend, the Stream bridge becomes a WebSocket. Built by `mise run e2e`.
const browser = process.env.INKWELL_E2E_BROWSER ?? (process.env.CI ? "webkit" : "chromium");
const profileRoot = process.env.INKWELL_E2E_PROFILE;
const profile = (port: number) => resolve(profileRoot ?? e2eDir, String(port));

if (profileRoot) {
  for (const port of [ALICE_PORT, BOB_PORT]) {
    for (const dir of [join(docsRoot, String(port)), profile(port)]) {
      if (readdirSync(dir).length === 0) throw new Error(`empty test application directory ${dir}`);
    }
  }
}

// CI plays the suite in shards, one runner each (CI3f, docs/plans/2026-11-30-ci3f-e2e-shards.md):
// INKWELL_E2E_SHARD=<current>/<total>; unset means the whole suite. A malformed value stops the run, so that a typo
// never plays the whole suite or none of it.
const shardSpec = process.env.INKWELL_E2E_SHARD;
const shardMatch = shardSpec === undefined ? null : /^([1-9]\d*)\/([1-9]\d*)$/.exec(shardSpec);
if (shardSpec !== undefined && (!shardMatch || Number(shardMatch[1]) > Number(shardMatch[2]))) {
  throw new Error(
    `INKWELL_E2E_SHARD must be <current>/<total> with 1 <= current <= total, not « ${shardSpec} »`,
  );
}
const shard = shardMatch ? { current: Number(shardMatch[1]), total: Number(shardMatch[2]) } : null;

const instance = (port: number) => ({
  command: `../bin/inkwell-server`,
  // Each instance has its own identity directory, or both would be the same peer.
  env: {
    INKWELL_SERVER_PORT: String(port),
    // No short codes: the tests never reach the public code server.
    INKWELL_RENDEZVOUS: "off",
    INKWELL_HOME: profile(port),
    INKWELL_DOCS: join(docsRoot, String(port)),
    // "Exporter en PDF" cannot open a dialog in a headless run: it saves here, unasked.
    INKWELL_EXPORT_DIR: join(docsRoot, `export-${port}`),
  },
  url: `http://127.0.0.1:${port}/health`,
  reuseExistingServer: false,
  timeout: 30_000,
});

export default defineConfig({
  testDir: "e2e",
  // netsim needs network namespaces (`mise run e2e:netsim`); e2e/stress/ runs under a load the gate makes (E2E4d).
  testIgnore:
    process.env.INKWELL_STRESS === "1" ? "netsim.spec.ts" : ["netsim.spec.ts", "stress/**"],
  fullyParallel: false,
  workers: 1,
  shard,
  retries: process.env.CI ? 1 : 0,
  // CI also writes a JSON report (to PLAYWRIGHT_JSON_OUTPUT_NAME), kept to refresh the shard durations (E2E4a).
  reporter: process.env.CI ? [["github"], ["json"]] : "list",
  use: { trace: "retain-on-failure" },
  // WebKit is the engine behind WebKitGTK, which the Linux desktop app uses; CI (Ubuntu)
  // runs it. Playwright's WebKit build does not run on Fedora, so local runs default to
  // Chromium — override with INKWELL_E2E_BROWSER=webkit.
  projects: [
    browser === "webkit"
      ? {
          name: "webkit",
          use: {
            ...devices["Desktop Safari"],
            // `mise run e2e:webkit`: WebKit runs in the Playwright container, the tests here.
            ...(process.env.INKWELL_E2E_WS
              ? { connectOptions: { wsEndpoint: process.env.INKWELL_E2E_WS } }
              : {}),
          },
        }
      : { name: "chromium", use: { ...devices["Desktop Chrome"] } },
  ],
  webServer: [instance(ALICE_PORT), instance(BOB_PORT)],
});
