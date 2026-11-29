import { readFileSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { type Model, parseMessage, validate } from "messageformat";
import type { Plugin } from "vite";
import type { Compiled } from "../i18n/format";

const textOnly = (m: Model.Message): string | undefined =>
  m.type === "message" &&
  m.declarations.length === 0 &&
  m.pattern.every((p) => typeof p === "string")
    ? m.pattern.join("")
    : undefined;

/**
 * Rule I-1: a catalog of MF2 strings, each parsed and validated (a `.match` without `*`, a duplicate declaration…);
 * the first error stops the build, naming the catalog and the key. A text-only message is kept as its text.
 */
export function compileCatalog(
  source: Readonly<Record<string, string>>,
  where: string,
): Record<string, Compiled> {
  const out: Record<string, Compiled> = {};
  for (const [key, text] of Object.entries(source)) {
    let message: Model.Message;
    try {
      message = parseMessage(text);
      validate(message);
    } catch (e) {
      throw new Error(
        `${where}: message « ${key} »: ${e instanceof Error ? e.message : String(e)}`,
      );
    }
    out[key] = textOnly(message) ?? message;
  }
  return out;
}

/** The module of a compiled catalog: a JSON literal, which parses faster than the same object in JavaScript. */
export const catalogModule = (catalog: Readonly<Record<string, Compiled>>): string =>
  `export default JSON.parse(${JSON.stringify(JSON.stringify(catalog))});`;

// A virtual id that does not end in `.json`, so Vite's JSON plugin leaves the compiled module alone.
const PREFIX = "\0mf2:";
const SUFFIX = ".catalog.js";

/**
 * `import("./fr.json?mf2")`: the catalog compiled at build (docs/plans/2026-11-29-i18n1a-core.md §1), its own chunk,
 * so the start loads only the active language (rule I-6).
 */
export const mf2Catalogs = (): Plugin => ({
  name: "inkwell-mf2-catalogs",
  enforce: "pre",
  resolveId(source, importer) {
    if (!source.endsWith(".json?mf2") || !importer) return undefined;
    return PREFIX + resolve(dirname(importer), source.slice(0, -"?mf2".length)) + SUFFIX;
  },
  load(id) {
    if (!id.startsWith(PREFIX) || !id.endsWith(SUFFIX)) return undefined;
    const file = id.slice(PREFIX.length, -SUFFIX.length);
    this.addWatchFile(file);
    return catalogModule(compileCatalog(JSON.parse(readFileSync(file, "utf8")), file));
  },
});
