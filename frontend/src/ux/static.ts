/**
 * The static list of interface elements (UX1-0a, docs/plans/2026-11-29-ux10-harness.md, rules H-1 and H-2): every
 * interactive or announcing site of a Svelte source, and every call of a forwarding component, with its `data-el`.
 * Pure: it takes sources and returns sites and problems; `scripts/ux_elements.mjs` reads and writes the files. Never
 * imported by the application.
 */
import { parse } from "svelte/compiler";

/** One site of the static list (docs/ux/elements/static.json). */
export interface Site {
  file: string;
  line: number;
  tag: string;
  role: string;
  /** The literal `data-el`, or its expression's source (`{…}`); empty when absent. */
  el: string;
  /** Inside an `{#each}`: a literal `data-el` may repeat at run time. */
  each: boolean;
  /** Spreads its component's rest props: its `data-el` comes from each call. */
  forwards: boolean;
  /**
   * Its identity in its file: tag, role, its other attributes as written, and its rank among identical ones; a pending
   * site swapped for another one is a new identity (H-2).
   */
  id: string;
}

/** A `data-el` literal: `surface.name`, lower case (H-1). */
/**
 * Whether a file name is a component the walk reads: a `.svelte` file, but never an in-test mutant copy
 * (`src/mutant.ts` writes `<name>.mutant-<tag>-<hash>.svelte` beside the original while a test runs, and its
 * `data-el` names would then be seen twice).
 */
export function isElementSource(name: string): boolean {
  return name.endsWith(".svelte") && !name.includes(".mutant-");
}

export const LITERAL = /^[a-z][a-z0-9-]*(\.[a-z0-9-]+)+$/;

/**
 * The `data-el` expressions the sources may use (H-1, UX1-0a review): a template of literal segments and plain
 * references (`` {`${location}.${c.id}`} ``, `` {`${rest["data-el"]}.panel`} ``), or a forwarding site's own spread
 * (`{...rest}`). Anything else (a call, a condition) could compute an identity the lists cannot follow.
 */
export const EXPRESSION =
  /^\{(?:`(?:[a-z0-9./-]|\$\{[A-Za-z_$][\w$]*(?:\.[\w$]+|\["[\w-]+"\])*\})+`|\.\.\.[A-Za-z_$][\w$]*)\}$/;

const TAGS = new Set(["button", "input", "select", "textarea", "dialog", "details", "summary"]);
const LANDMARKS = new Set(["header", "footer", "nav", "main", "aside", "form", "section"]);
/** The APG widget roles, landmarks, live regions and tooltips (UX1 plan §4.1). */
export const ROLES = new Set([
  "button",
  "link",
  "menuitem",
  "menuitemcheckbox",
  "menuitemradio",
  "tab",
  "switch",
  "checkbox",
  "radio",
  "option",
  "treeitem",
  "slider",
  "combobox",
  "gridcell",
  "dialog",
  "alertdialog",
  "status",
  "alert",
  "log",
  "tooltip",
  "toolbar",
  "menu",
  "menubar",
  "tablist",
  "tree",
  "grid",
  "listbox",
  "region",
  "banner",
  "contentinfo",
  "navigation",
]);
const HANDLERS = /^on(click|keydown|keyup|pointerdown|mousedown|dblclick|contextmenu)$/;

interface Node {
  type: string;
  name?: string;
  start: number;
  end: number;
  attributes?: Attr[];
  [key: string]: unknown;
}
interface Attr {
  type: string;
  name?: string;
  start: number;
  end: number;
  value?: unknown;
  expression?: { type: string; name?: string };
}

const attr = (n: Node, name: string) =>
  n.attributes?.find((a) => a.type === "Attribute" && a.name === name);

function literal(a: Attr | undefined): string | undefined {
  if (!a || !Array.isArray(a.value)) return undefined;
  const parts = a.value as { type: string; data?: string }[];
  return parts.every((p) => p.type === "Text")
    ? parts.map((p) => p.data ?? "").join("")
    : undefined;
}

function interesting(n: Node): boolean {
  if (n.type !== "RegularElement" && n.type !== "SvelteElement") return false;
  const name = n.name ?? "";
  if (TAGS.has(name) || LANDMARKS.has(name)) return true;
  if (name === "a" && attr(n, "href")) return true;
  const role = literal(attr(n, "role"));
  if (role && ROLES.has(role)) return true;
  if (["tabindex", "contenteditable", "popover", "aria-live"].some((x) => attr(n, x))) return true;
  return (
    n.attributes?.some(
      (a) =>
        (a.type === "Attribute" && HANDLERS.test(a.name ?? "")) ||
        (a.type === "OnDirective" && HANDLERS.test(`on${a.name ?? ""}`)),
    ) ?? false
  );
}

/** The name of the rest element of a component's `$props()` destructuring, if any. */
export function restName(source: string): string | undefined {
  const m = /let\s*\{([\s\S]*?)\}\s*(?::[\s\S]*?)?=\s*\$props\(\)/.exec(source);
  return m?.[1] ? /\.\.\.\s*(\w+)/.exec(m[1])?.[1] : undefined;
}

const component = (file: string) => file.replace(/^.*\//, "").replace(/\.svelte$/, "");

/** The components that forward their rest props to a listed element (CommandButton, MenuButton…). */
export function forwarding(files: Readonly<Record<string, string>>): Set<string> {
  const out = new Set<string>();
  for (const [file, source] of Object.entries(files)) {
    if (sitesOf(file, source, new Set()).some((s) => s.forwards)) out.add(component(file));
  }
  return out;
}

/** The sites of one Svelte source; `forwards` names the components whose calls are sites. */
export function sitesOf(file: string, source: string, forwards: ReadonlySet<string>): Site[] {
  const ast = parse(source, { modern: true }) as unknown as { fragment: Node };
  const rest = restName(source);
  const lineOf = (offset: number) => source.slice(0, offset).split("\n").length;
  const out: Site[] = [];
  const walk = (node: unknown, each: boolean) => {
    if (!node || typeof node !== "object") return;
    if (Array.isArray(node)) {
      for (const x of node) walk(x, each);
      return;
    }
    const n = node as Node;
    const call = n.type === "Component" && forwards.has(n.name ?? "");
    if (call || interesting(n)) {
      const a = attr(n, "data-el");
      const lit = literal(a);
      const forwardsHere =
        !call &&
        rest !== undefined &&
        (n.attributes ?? []).some(
          (x) => x.type === "SpreadAttribute" && x.expression?.name === rest,
        );
      const sig = (n.attributes ?? [])
        .filter((x) => !(x.type === "Attribute" && x.name === "data-el"))
        .map((x) => source.slice(x.start, x.end))
        .sort()
        .join(" ");
      out.push({
        id: `${n.name ?? ""}|${literal(attr(n, "role")) ?? ""}|${sig}`,
        file,
        line: lineOf(n.start),
        tag: n.name ?? "",
        role: literal(attr(n, "role")) ?? "",
        // A forwarding site's data-el is its caller's, through the spread: recorded as that expression.
        el:
          lit ??
          (a
            ? source.slice(a.start, a.end).replace(/^data-el=/, "")
            : forwardsHere
              ? `{...${rest}}`
              : ""),
        each,
        forwards: forwardsHere,
      });
    }
    const inner = n.type === "EachBlock";
    for (const [k, v] of Object.entries(n)) {
      if (k === "parent" || k === "metadata" || k === "attributes") continue;
      if (v && typeof v === "object") walk(v, each || (inner && k === "body"));
    }
  };
  walk(ast.fragment, false);
  const rank = new Map<string, number>();
  for (const s of out) {
    const k = (rank.get(s.id) ?? 0) + 1;
    rank.set(s.id, k);
    s.id = `${s.id}#${k}`;
  }
  return out;
}

/** Every site of a set of sources, sorted by file then line. */
export function listSites(files: Readonly<Record<string, string>>): Site[] {
  const fw = forwarding(files);
  return Object.entries(files)
    .flatMap(([f, s]) => sitesOf(f, s, fw))
    .sort((a, b) => a.file.localeCompare(b.file) || a.line - b.line);
}

/** A site without `data-el` (a forwarding site holds its spread's expression). */
export const unmarked = (s: Site) => !s.el;

/** H-1: a site without `data-el` (outside the pending list), a malformed literal, a literal used twice. */
export function lint(
  sites: readonly Site[],
  pending: Readonly<Record<string, { count: number }>>,
): string[] {
  const bad: string[] = [];
  const seen = new Map<string, Site>();
  const counts = new Map<string, number>();
  for (const s of sites) {
    if (unmarked(s)) {
      counts.set(s.file, (counts.get(s.file) ?? 0) + 1);
      continue;
    }
    if (s.el.startsWith("{")) {
      if (!EXPRESSION.test(s.el))
        bad.push(
          `${s.file}:${s.line}: data-el ${s.el} is not a literal template nor a spread (H-1)`,
        );
      continue;
    }
    if (!LITERAL.test(s.el))
      bad.push(`${s.file}:${s.line}: data-el « ${s.el} » is not surface.name (H-1)`);
    const first = seen.get(s.el);
    if (first)
      bad.push(
        `${s.file}:${s.line}: data-el « ${s.el} » already at ${first.file}:${first.line} (H-1)`,
      );
    else seen.set(s.el, s);
  }
  for (const [file, n] of counts) {
    const allowed = pending[file]?.count ?? 0;
    if (n > allowed)
      bad.push(
        `${file}: ${n} site(s) without data-el, the pending list allows ${allowed} (H-1, H-2)`,
      );
  }
  return bad;
}

/** The pending list the sites ask for: per file, the identities of its unmarked sites (H-2). */
export function pendingOf(sites: readonly Site[]): Record<string, string[]> {
  const out: Record<string, string[]> = {};
  for (const s of sites) {
    if (!unmarked(s)) continue;
    const ids = out[s.file] ?? [];
    ids.push(s.id);
    out[s.file] = ids;
  }
  for (const ids of Object.values(out)) ids.sort();
  return out;
}

/** One entry of pending.json. */
export interface Pending {
  count: number;
  block: string;
  sites?: readonly string[];
}

/**
 * H-2: the pending list holds exactly the unmarked sites (count and identities) and only shrinks against each base
 * (the merge-base, and on main the parent): a new file, or a site no base lists, fails; so does an entry left with
 * nothing to wait for. A site swapped for another of the same file is a new identity.
 */
export function shrinkProblems(
  pending: Readonly<Record<string, Pending>>,
  sites: readonly Site[],
  bases: readonly Readonly<Record<string, Pending>>[],
): string[] {
  const bad: string[] = [];
  const want = pendingOf(sites);
  for (const [file, ids] of Object.entries(want)) {
    const e = pending[file];
    if (
      e?.count !== ids.length ||
      JSON.stringify([...(e.sites ?? [])].sort()) !== JSON.stringify(ids)
    )
      bad.push(
        `pending.json ${file}: not the sources' ${ids.length} unmarked site(s), run --pending (H-2)`,
      );
  }
  for (const file of Object.keys(pending)) {
    if (!(file in want))
      bad.push(`pending.json ${file}: no unmarked site left, remove the entry (H-2)`);
  }
  for (const base of bases) {
    for (const [file, e] of Object.entries(pending)) {
      const was = base[file];
      if (was === undefined) {
        bad.push(`pending.json ${file}: new since the base (H-2: the list only shrinks)`);
        continue;
      }
      const old = new Set(was.sites ?? []);
      const added = (e.sites ?? []).filter((id) => !old.has(id));
      if (e.count > was.count || (was.sites && added.length > 0))
        bad.push(
          `pending.json ${file}: site(s) not at the base: ${added.join(", ") || `${e.count} > ${was.count}`} (H-2)`,
        );
    }
  }
  return bad;
}
