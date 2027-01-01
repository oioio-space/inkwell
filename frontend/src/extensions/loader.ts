/**
 * The one loader of built-in extensions. Manifests are read as raw text at build time and go
 * through the same parser a plugin's will (never through Vite's JSON-to-module transform); the
 * loader, not the manifest, stamps their origin. Entries are a lazy glob: each is a chunk of its
 * own, imported only when the registry asks for it.
 */
import type { ManifestSource } from "./manifest";
import type { EntryLoader } from "./registry";

type Importers = Record<string, () => Promise<unknown>>;

const MANIFESTS = import.meta.glob<string>("../ext/*/inkwell-plugin.json", {
  query: "?raw",
  import: "default",
  eager: true,
});
// `native/` holds the code that reaches the editor (FE-3), `debug/` the debug providers' reads.
// The status bar's entries, the left side's panels and the formatting languages are imported with
// the first screen (extensions/statusEntries.ts, panelEntries.ts, formatEntries.ts), never here: a
// dynamic import would make each its own chunk, split from the application's.
const ENTRIES: Importers = import.meta.glob([
  "../ext/*/native/*.ts",
  "../ext/*/debug/*.ts",
  "!../ext/*/native/status.ts",
  "!../ext/*/native/panels.ts",
  "!../ext/*/native/format.ts",
  "!../ext/*/{native,debug}/*.{test,spec}.ts",
]);

/**
 * The status entries' names, so a manifest can only name a file of its folder: read as text (two
 * index files of a few hundred bytes), which imports no code and makes no chunk.
 */
import { FORMAT_FILES } from "./formatEntries";

const STATUS_FILES = import.meta.glob(["../ext/*/native/status.ts", "../ext/*/native/panels.ts"], {
  query: "?raw",
  import: "default",
  eager: true,
});
const NO_IMPORT = () =>
  Promise.reject(
    new Error("a status, start-side panel or format entry is imported with the first screen"),
  );

/** `<root>/<folder>/<rest>` → [folder, rest]. */
function split(key: string, root: string): [string, string] | undefined {
  if (!key.startsWith(root)) return undefined;
  const rest = key.slice(root.length);
  const slash = rest.indexOf("/");
  return slash > 0 ? [rest.slice(0, slash), rest.slice(slash + 1)] : undefined;
}

/**
 * The manifests found under `root` (`../ext/` for the built-ins), sorted by folder so a conflict
 * is refused the same way on every start, each with the code files of its own folder.
 */
export function builtinSources(
  manifests: Record<string, string> = MANIFESTS,
  entries: Importers = {
    ...ENTRIES,
    ...Object.fromEntries(
      [...Object.keys(STATUS_FILES), ...FORMAT_FILES].map((k) => [k, NO_IMPORT]),
    ),
  },
  root = "../ext/",
): ManifestSource[] {
  const files = new Map<string, Set<string>>();
  for (const key of Object.keys(entries)) {
    const at = split(key, root);
    if (!at) continue;
    const [folder, file] = at;
    files.set(folder, (files.get(folder) ?? new Set()).add(file));
  }
  return Object.entries(manifests)
    .flatMap(([key, text]) => {
      const at = split(key, root);
      return at
        ? [
            {
              origin: "builtin" as const,
              folder: at[0],
              text,
              files: files.get(at[0]) ?? new Set<string>(),
            },
          ]
        : [];
    })
    .sort((a, b) => (a.folder < b.folder ? -1 : a.folder > b.folder ? 1 : 0));
}

/** Runs one import of the application graph after the previous one has settled. */
export type ImportChain = <T>(load: () => Promise<T>) => Promise<T>;

/**
 * A chain of imports, one at a time (block WK1b, rule W-1). WebKitGTK 2.52, the engine of Ubuntu 24.04, runs a module
 * before a dependency that is still evaluating when two import() graphs evaluate at once (WebKit bug 242740, fixed in
 * 2.54). The chain holds only the import itself, never what is done with the module, so a load never waits on one
 * queued after it; a failed load reaches its caller and the next one still runs.
 */
export function importChain(): ImportChain {
  let tail: Promise<unknown> = Promise.resolve();
  return (load) => {
    const next = tail.then(() => load());
    tail = next.catch(() => undefined);
    return next;
  };
}

/** The application's one chain: every import() of its graph goes through it (main.ts, the registry, the dialogs). */
export const oneAtATime: ImportChain = importChain();

/** Imports a built-in's entry from the glob; an entry outside it is refused, never guessed. */
export function globLoader(
  entries: Importers = ENTRIES,
  root = "../ext/",
  chain: ImportChain = oneAtATime,
): EntryLoader {
  return (folder, entry) => {
    const importer = entries[`${root}${folder}/${entry}`];
    return importer ? chain(importer) : Promise.reject(new Error(`no entry ${folder}/${entry}`));
  };
}

/**
 * Starts loading the entries of the built-ins activated at `startup` (the text editor, Typst's
 * grammar) once the application's own chunk has loaded (main.ts), one at a time through the chain
 * (block WK1b). Only a hint: the manifest is read loosely here and checked by the registry, which
 * gets the same module when it loads the entry; an entry outside the glob is never imported.
 */
export function preloadStartup(
  entries: Importers = ENTRIES,
  sources: readonly ManifestSource[] = builtinSources(),
  chain: ImportChain = oneAtATime,
): void {
  for (const source of sources) {
    let raw: { activation?: unknown; contributes?: Record<string, unknown> };
    try {
      raw = JSON.parse(source.text);
    } catch {
      continue; // the registry refuses it, and says so
    }
    if (!Array.isArray(raw.activation) || !raw.activation.includes("startup")) continue;
    const wanted = new Set<unknown>();
    // Command entries wait for an idle page (`warmCommands`): the first paint does not need them.
    for (const point of ["viewers", "grammars"]) {
      const list = raw.contributes?.[point];
      if (Array.isArray(list)) for (const c of list) wanted.add((c as { entry?: unknown })?.entry);
    }
    for (const entry of wanted) {
      if (typeof entry !== "string") continue;
      const importer = entries[`../ext/${source.folder}/${entry}`];
      if (importer) void chain(importer).catch(() => undefined);
    }
  }
}
