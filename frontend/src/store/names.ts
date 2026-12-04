/**
 * Go's rules for a project's paths, in the webview (ADR 0023; internal/project/names.go and
 * tree.go checkTree): which names are portable, which names collide, and which entries of a tree Go
 * refuses. One rule on both sides, checked against the same vectors (internal/project/testdata:
 * names.json, collision.json, tree.json): a path Go would refuse is never materialized nor sent
 * (ED1 round 3, B1), and the tests' fake disk refuses what Go refuses (B5).
 */

/** The longest name of one path component, in UTF-8 bytes (Go MaxNameLen). */
const MAX_NAME_LEN = 255;
/** The longest whole path, in UTF-8 bytes (Go MaxPathLen). */
const MAX_PATH_LEN = 1024;
/** The deepest folder nesting of a project tree (Go MaxDepth). */
export const MAX_DEPTH = 32;

/** Why Go refuses a name or a path: the stable codes of Go's `Reason`. */
export type Reason =
  | "empty"
  | "too_long"
  | "bad_utf8"
  | "bad_char"
  | "dot"
  | "trailing"
  | "device"
  | "reserved"
  | "short_name"
  | "ignorable"
  | "root_reserved"
  | "empty_component"
  | "path_too_long";

const utf8 = new TextEncoder();
const bytes = (s: string): number => utf8.encode(s).length;

/**
 * What Go's case folding (golang.org/x/text/cases) leaves as it is although its upper case is
 * another letter's: the dotless ı (whose upper case is I) and Cherokee.
 */
const UNFOLDED = /[ıᎠ-ᏽꭰ-ꮿ]/u;

/**
 * A name compared for homonyms (ADR 0023): the same equivalence as Go's CollisionKey, NFC of the
 * full Unicode case folding (« Straße » and « STRASSE », « ﬁ » and « FI »). Each code point is
 * lowered, raised and lowered again, which expands what full folding expands (ß, ẞ, the
 * ligatures) and ends where folding ends; {@link UNFOLDED} stays as Go leaves it. Checked against Go on
 * internal/project/testdata/collision.json and names.json. Both sides follow a Unicode version
 * (golang.org/x/text's tables, the JS engine's case mappings): on any upgrade of x/text, Node,
 * WebKitGTK or WebView2, re-run the parity check (Go `TestCollisionKeyPairs`, vitest
 * `store/names.test.ts`).
 */
export function fold(name: string): string {
  let out = "";
  for (const c of name.normalize("NFC"))
    out += UNFOLDED.test(c) ? c : c.toLowerCase().toUpperCase().toLowerCase();
  return out.normalize("NFC");
}

/** A lone surrogate: what a JS string holds that no UTF-8 can carry. */
const LONE = /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/;
/** A separator, a C0 control, DEL or one of <>:"|?* (Go forbiddenRune). */
const forbidden = (name: string): boolean =>
  [...name].some((c) => c < " " || c === "\u007f" || '/\\<>:"|?*'.includes(c));
/** The 8.3 short names of the reserved names, in Unicode case (Go's `(?i)`). */
const SHORT_NAME = /^(inkwel|typstd|git)~[0-9]+$/iu;
/** Default-ignorable code points, which some file systems skip when comparing names. */
const IGNORABLE = /\p{Default_Ignorable_Code_Point}/u;
const DEVICES = new Set(["CON", "PRN", "AUX", "NUL", "CLOCK$", "CONIN$", "CONOUT$"]);
const PORTS = new Set(["0", "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³"]);
const RESERVED_AT_ROOT = [".inkwell", ".typstdeps"];

/** Whether `name` designates a Windows device, as Go's isDevice tells it (ASCII case only). */
function isDevice(name: string): boolean {
  const stem = (name.split(".")[0] as string)
    .replace(/ +$/, "")
    .replace(/[a-z]/g, (c) => c.toUpperCase());
  if (DEVICES.has(stem)) return true;
  const port = stem.startsWith("COM") || stem.startsWith("LPT") ? stem.slice(3) : undefined;
  return port !== undefined && PORTS.has(port);
}

/** Why Go's ValidateName refuses one path component, or undefined: the same rules, in its order. */
export function nameRefusal(name: string): Reason | undefined {
  if (name === "") return "empty";
  if (bytes(name) > MAX_NAME_LEN) return "too_long";
  if (LONE.test(name)) return "bad_utf8";
  if (forbidden(name)) return "bad_char";
  if (name === "." || name === "..") return "dot";
  if (name.endsWith(".") || name.endsWith(" ")) return "trailing";
  if (isDevice(name)) return "device";
  if (SHORT_NAME.test(name)) return "short_name";
  if (IGNORABLE.test(name)) return "ignorable";
  if (fold(name) === ".git") return "reserved";
  return undefined;
}

/** Why Go's ValidatePath refuses a project-relative path, or undefined. */
export function pathRefusal(path: string): Reason | undefined {
  if (path === "") return "empty";
  if (bytes(path) > MAX_PATH_LEN) return "path_too_long";
  const parts = path.split("/");
  for (let i = 0; i < parts.length; i++) {
    const c = parts[i] as string;
    if (c === "") return "empty_component";
    const why = nameRefusal(c);
    if (why) return why;
    if (i === 0 && RESERVED_AT_ROOT.includes(fold(c))) return "root_reserved";
  }
  return undefined;
}

/** Go's string order: UTF-8 bytes, which is code point order (not UTF-16's). */
function byBytes(a: string, b: string): number {
  const x = [...a];
  const y = [...b];
  for (let i = 0; i < Math.min(x.length, y.length); i++) {
    const d = ((x[i] as string).codePointAt(0) ?? 0) - ((y[i] as string).codePointAt(0) ?? 0);
    if (d !== 0) return d;
  }
  return x.length - y.length;
}

/** An entry of a tree as checkTree sees it: a path, and whether it is a folder. */
export interface TreePath {
  path: string;
  dir?: boolean;
}

/**
 * The paths of `entries` Go's checkTree refuses (internal/project/tree.go), in its order: by
 * path, a path that is not portable ({@link pathRefusal}) or deeper than {@link MAX_DEPTH}, one
 * that collides with an earlier path once case and normalization are ignored (the path that sorts
 * first wins), or a file where a folder is needed. A refused entry holds no seat.
 */
export function checkTree(entries: readonly TreePath[]): string[] {
  const sorted = [...entries].sort((a, b) => byBytes(a.path, b.path));
  const seats = new Map<string, { spelled: string; dir: boolean }>();
  const refused: string[] = [];
  for (const e of sorted) {
    if (pathRefusal(e.path) || e.path.split("/").length > MAX_DEPTH || !claim(seats, e))
      refused.push(e.path);
  }
  return refused;
}

/** Go's claim: records `e` in `seats` (folded path → what is there), or says it collides. */
function claim(seats: Map<string, { spelled: string; dir: boolean }>, e: TreePath): boolean {
  const parts = e.path.split("/");
  const folded = parts.map(fold);
  for (let i = 0; i < parts.length; i++) {
    const held = seats.get(folded.slice(0, i + 1).join("/"));
    if (!held) continue;
    const last = i === parts.length - 1;
    if (held.spelled !== parts.slice(0, i + 1).join("/")) return false;
    if (!last && !held.dir) return false;
    if (last && !(held.dir && e.dir)) return false;
  }
  for (let i = 0; i < parts.length - 1; i++) {
    const key = folded.slice(0, i + 1).join("/");
    if (!seats.has(key)) seats.set(key, { spelled: parts.slice(0, i + 1).join("/"), dir: true });
  }
  seats.set(folded.join("/"), { spelled: e.path, dir: !!e.dir });
  return true;
}
