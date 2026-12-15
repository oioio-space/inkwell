#!/usr/bin/env node
// The static list of interface elements (UX1-0a, docs/plans/2026-11-29-ux10-harness.md, H-1, H-2, H-6).
//   node scripts/ux_elements.mjs --check    static.json = the sources, the lint, the pending list (fe:check)
//   node scripts/ux_elements.mjs --write    rewrite docs/ux/elements/static.json from the sources
//   node scripts/ux_elements.mjs --records  rewrite the machine fields of docs/ux/inventory/shell.toml
// The walk itself is frontend/src/ux/static.ts (pure, tested by Vitest), loaded through Node's type stripping.
import { execFileSync, spawnSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, statSync, writeFileSync } from "node:fs";
import { dirname, join, relative, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const { isElementSource, listSites, lint, pendingOf, shrinkProblems } = await import(pathToFileURL(join(root, "frontend/src/ux/static.ts")).href);
const ELEMENTS = join(root, "docs/ux/elements");
const STATIC = join(ELEMENTS, "static.json");
const PENDING = join(ELEMENTS, "pending.json");
const RUNTIME = join(ELEMENTS, "runtime.json");
const RECORDS = join(root, "docs/ux/inventory/shell.toml");
/** The shell's files, from surfaces.toml (`files` of [surface.shell], one JSON array on one line). */
const SHELL = JSON.parse(
  /^files = (\[.*\])$/m.exec(readFileSync(join(ELEMENTS, "surfaces.toml"), "utf8").split("[surface.shell]")[1] ?? "")?.[1] ?? "[]",
);

function sources() {
  const out = {};
  const walk = (dir) => {
    for (const name of readdirSync(dir).sort()) {
      const p = join(dir, name);
      if (statSync(p).isDirectory()) walk(p);
      else if (isElementSource(name)) out[relative(root, p)] = readFileSync(p, "utf8");
    }
  };
  walk(join(root, "frontend/src"));
  return out;
}

const json = (v) => `${JSON.stringify(v, null, 2)}\n`;
const generated = () => json({ sites: listSites(sources()) });

const git = (...args) => execFileSync("git", args, { cwd: root, encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();

/**
 * The commits a shrink-only list is judged against, by the one rule of scripts/guard-bases.sh: the merge-base of HEAD
 * with main, else with origin/main, and on main itself its parent too. Fails closed: when the helper gives no base,
 * the check stops with its reason, it never skips the comparison.
 */
function bases() {
  const r = spawnSync("bash", [join(root, "scripts/guard-bases.sh")], { cwd: root, encoding: "utf8" });
  if (r.status !== 0) {
    console.error(`ux_elements: no base to compare docs/ux/elements/pending.json with: ${(r.stderr || r.error?.message || "").trim()}`);
    process.exit(1);
  }
  return r.stdout.split("\n").filter(Boolean);
}

/** A file at a commit; undefined only when the commit has no such file. */
function atCommit(commit, path) {
  const rel = relative(root, path);
  try {
    git("cat-file", "-e", `${commit}:${rel}`);
  } catch {
    return undefined;
  }
  return git("show", `${commit}:${rel}`);
}

function check() {
  const bad = [];
  const text = generated();
  if (!existsSync(STATIC) || readFileSync(STATIC, "utf8") !== text)
    bad.push("docs/ux/elements/static.json differs from the sources: run node scripts/ux_elements.mjs --write");
  const { sites } = JSON.parse(text);
  const pending = existsSync(PENDING) ? JSON.parse(readFileSync(PENDING, "utf8")) : {};
  const older = bases().flatMap((c) => {
    const text = atCommit(c, PENDING);
    return text === undefined ? [] : [JSON.parse(text)];
  });
  bad.push(...lint(sites, pending), ...shrinkProblems(pending, sites, older));
  if (bad.length) {
    console.error(bad.join("\n"));
    process.exit(1);
  }
  console.log(`ux_elements: ${sites.length} sites, ${Object.keys(pending).length} pending files, ok`);
}

// TOML of the inspection records: one table per data-el; the generator owns the machine fields, a person the rest.
const MACHINE = ["surface", "element", "role", "states", "themes", "keyboard", "name"];
const tomlValue = (v) => (Array.isArray(v) ? `[${v.map((x) => JSON.stringify(x)).join(", ")}]` : JSON.stringify(v));

/** The human fields already written, read back from our own format (one `key = value` per line). */
function humanFields(text) {
  const out = {};
  let table;
  for (const line of text.split("\n")) {
    const t = /^\["(.+)"\]$/.exec(line);
    if (t) {
      table = t[1];
      out[table] = {};
    } else if (table) {
      const kv = /^(\w+) = (.+)$/.exec(line);
      if (kv && !MACHINE.includes(kv[1])) out[table][kv[1]] = JSON.parse(kv[2]);
    }
  }
  return out;
}

function records() {
  const { sites } = JSON.parse(readFileSync(STATIC, "utf8"));
  const runtime = JSON.parse(readFileSync(RUNTIME, "utf8"));
  const kept = existsSync(RECORDS) ? humanFields(readFileSync(RECORDS, "utf8")) : {};
  const shell = sites.filter((s) => SHELL.some((p) => s.file.startsWith(p)) && s.el && !s.el.startsWith("{"));
  // The runtime elements of this surface only: seen in a run of one of its states (`shell.<state>/…`).
  const seen = Object.fromEntries(
    Object.entries(runtime).filter(([, e]) => e.runs.some((r) => r.split("/")[0].split(".")[0] === "shell")),
  );
  const els = [...new Set([...shell.map((s) => s.el), ...Object.keys(seen)])].sort();
  const out = ["# Inspection records of the shell (UX1 plan §4.2). Machine fields: scripts/ux_elements.mjs --records.", ""];
  for (const el of els) {
    const r = seen[el];
    const site = shell.find((s) => s.el === el);
    const runs = r?.runs ?? [];
    const machine = {
      surface: "shell",
      element: el,
      role: r?.role || site?.role || site?.tag || "",
      states: runs,
      themes: [...new Set(runs.map((x) => x.split("/")[1]))].sort(),
      keyboard: r?.keyboard ?? "not seen",
      name: r?.names ?? [],
    };
    out.push(`["${el}"]`);
    // The machine fields only, and what a person wrote: a new element's human fields stay empty until written
    // (check 8 lists them), never filled in by the generator.
    for (const [k, v] of Object.entries({ ...machine, ...(kept[el] ?? {}) })) out.push(`${k} = ${tomlValue(v)}`);
    out.push("");
  }
  writeFileSync(RECORDS, out.join("\n"));
  console.log(`ux_elements: ${els.length} records`);
}

/** pending.json from the sources: per file its count and site identities; its block and step are a person's. */
function pendingList() {
  const { sites } = JSON.parse(readFileSync(STATIC, "utf8"));
  const kept = existsSync(PENDING) ? JSON.parse(readFileSync(PENDING, "utf8")) : {};
  const out = {};
  for (const [file, ids] of Object.entries(pendingOf(sites)).sort()) {
    const e = kept[file] ?? {};
    out[file] = { count: ids.length, block: e.block ?? "", ...(e.step ? { step: e.step } : {}), sites: ids };
  }
  writeFileSync(PENDING, json(out));
}

const mode = process.argv[2];
if (mode === "--check") check();
else if (mode === "--write") writeFileSync(STATIC, generated());
else if (mode === "--records") records();
else if (mode === "--pending") pendingList();
else {
  console.error("usage: ux_elements.mjs --check | --write | --records | --pending");
  process.exit(2);
}
