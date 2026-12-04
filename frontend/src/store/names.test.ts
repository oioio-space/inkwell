import { expect, it } from "vitest";
import collision from "../../../internal/project/testdata/collision.json";
import names from "../../../internal/project/testdata/names.json";
import tree from "../../../internal/project/testdata/tree.json";
import { checkTree, fold, nameRefusal, pathRefusal } from "./names";

type Vector = { name: string; input?: string; inputHex?: string; valid: boolean; reason?: string };

const fatal = new TextDecoder("utf-8", { fatal: true });
/** The vector's input as a JS string; undefined for bytes no string holds (invalid UTF-8). */
function input(v: Vector): string | undefined {
  if (v.inputHex === undefined) return v.input;
  const raw = Uint8Array.from(v.inputHex.match(/../g) ?? [], (h) => Number.parseInt(h, 16));
  try {
    return fatal.decode(raw);
  } catch {
    return undefined;
  }
}

it("ED1 round 3 B1: names and paths are refused where Go's ValidateName and ValidatePath refuse them, for the same reason", () => {
  for (const [list, check] of [
    [names.names, nameRefusal],
    [names.paths, pathRefusal],
  ] as const) {
    for (const v of list as Vector[]) {
      const s = input(v);
      // Bytes that are not UTF-8 never reach the webview as a string: Go refuses them on its own.
      if (s === undefined) {
        expect(v.reason).toBe("bad_utf8");
        continue;
      }
      expect([v.name, check(s) ?? "valid"]).toEqual([v.name, v.valid ? "valid" : v.reason]);
    }
  }
  for (const k of names.keys) expect([k.input, fold(k.input)]).toEqual([k.input, k.key]);
});

it("ED1 review 3: fold puts two names together exactly where Go's CollisionKey does", () => {
  for (const [a, b, same] of collision.pairs as [string, string, boolean][])
    expect([a, b, fold(a) === fold(b)]).toEqual([a, b, same]);
});

it("ED1 round 3 B1: checkTree refuses exactly the paths Go's checkTree refuses, in its order", () => {
  for (const c of tree.trees)
    expect([
      c.name,
      checkTree(
        c.entries.map((e) => ({ path: e.path, dir: (e as { type?: string }).type === "dir" })),
      ),
    ]).toEqual([c.name, c.rejected]);
});
