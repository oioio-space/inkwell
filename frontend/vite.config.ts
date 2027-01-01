import { realpathSync } from "node:fs";
import { availableParallelism } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { svelte } from "@sveltejs/vite-plugin-svelte";
import wails from "@wailsio/runtime/plugins/vite";
import type { Plugin } from "vite";
import { defineConfig } from "vitest/config";
import { compactManifests } from "./src/build/compactManifests";
import { distPlaceholder } from "./src/build/distPlaceholder";
import { mf2Catalogs } from "./src/build/mf2Catalogs";
import { noTestModules } from "./src/build/noTestModules";

// Production keeps the strict CSP from index.html; only the dev server relaxes it for
// Vite's HMR socket and injected <style> tags.
const devCsp = (): Plugin => ({
  name: "inkwell-dev-csp",
  apply: "serve",
  transformIndexHtml: (html) =>
    html
      .replace("connect-src 'self'", "connect-src 'self' ws://127.0.0.1:* http://127.0.0.1:*")
      .replace("style-src 'self' 'nonce-__CSP_NONCE__'", "style-src 'self' 'unsafe-inline'"),
});

// The workspace package where pnpm linked it, which is also where its own dependencies are installed.
const protocolDir = realpathSync(
  fileURLToPath(new URL("./node_modules/@inkwell/protocol", import.meta.url)),
);

export default defineConfig({
  server: {
    host: "127.0.0.1",
    port: Number(process.env.WAILS_VITE_PORT) || 9245,
    strictPort: true,
  },
  build: {
    target: "es2023",
    // Two pages: the application, and what is left of it while Inkwell restarts (PC1, rule N-15).
    rollupOptions: {
      input: {
        main: fileURLToPath(new URL("./index.html", import.meta.url)),
        restart: fileURLToPath(new URL("./restart.html", import.meta.url)),
      },
    },
  },
  // Workers are ES modules too: the Automerge wasm loads with a top-level await.
  worker: { format: "es", plugins: () => [noTestModules()] },
  plugins: [
    mf2Catalogs(),
    compactManifests(),
    svelte(),
    wails("./bindings"),
    devCsp(),
    distPlaceholder(),
    noTestModules(),
  ],
  // Component tests mount Svelte components in happy-dom: they need the browser build. Outside
  // tests, leave Vite's default conditions alone (an empty list would drop "browser").
  resolve: {
    alias: {
      // The workspace package where pnpm linked it, which is also where its own dependencies
      // (@noble/hashes) are installed: through the link, even from a copy of frontend/ that has
      // no nested node_modules (the gate's mutant copies link only frontend/node_modules).
      "@inkwell/protocol": join(protocolDir, "src/index.ts"),
    },
    ...(process.env.VITEST ? { conditions: ["browser"] } : {}),
  },
  cacheDir: "./test-results/.vite",
  test: {
    // Tests only (Vitest merges it into resolve.alias; a build, even one a test runs, never sees it):
    // the protocol package's hashes, for the package's own files too when a copy of the package is
    // tested (FM1b-1's mutants of packages/protocol/src: the copy has no node_modules of its own).
    // Never in a build: other dependencies (bs58check) import @noble/hashes subpaths this copy lacks.
    alias: { "@noble/hashes": join(protocolDir, "node_modules/@noble/hashes") },
    execArgv: ["--expose-gc"],
    // At most 8 workers: each loads happy-dom and its own module graph, so memory grows with them. The default
    // (one per core but one, 19 here) peaked at 8 GB and was killed by heavy.sh's 8 GB cap (2026-12-15, the FM1b
    // push); measured on the full suite: 12 workers 5.8 GB, 8 workers 4.1 GB in 359 s against 383 s by default.
    maxWorkers: Math.max(1, Math.min(availableParallelism() - 1, 8)),
    // Worktrees may share node_modules, but cached transforms contain absolute binding paths.
    // Keep them local so mocks and imports resolve to the same worktree's modules.
    fsModuleCachePath: fileURLToPath(new URL("./test-results/.vitest-cache", import.meta.url)),
    environment: "happy-dom",
    include: ["src/**/*.test.ts", "packages/protocol/**/*.test.ts"],
    setupFiles: ["src/test-setup.ts"],
    // tokens.test.ts reads the stylesheet as text.
    css: { include: [/tokens\.css/] },
  },
});
