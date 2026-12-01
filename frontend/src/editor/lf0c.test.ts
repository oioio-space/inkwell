// @vitest-environment node
// Block LF0c (gates/LF0c.toml, criterion "vitest"; docs/plans/2026-12-01-lf0c-blank-first-item.md): a list
// item that starts with a blank line keeps its content whatever the parse. @lezer/markdown 1.8.1 decided that
// such an item was still empty by counting its children, which counts a reused paragraph but not a pending one,
// so a fresh parse closed the item at a blank line where an incremental parse continued it. CommonMark 0.31.2
// (list items, rule 3, example 278) lets an item start with one blank line: the incremental tree is right.
import { readFileSync } from "node:fs";
import { markdown, markdownLanguage } from "@codemirror/lang-markdown";
import { type Tree, TreeFragment } from "@lezer/common";
import { describe, expect, it } from "vitest";
import { firstDiff, structure } from "./highlight.testkit";

const parser = markdown({ base: markdownLanguage, addKeymap: false }).language.parser;

interface Change {
  from: number;
  to: number;
  insert: string;
}

/** The text after a change, its fresh parse, and its incremental parse reusing `tree` (the text's). */
function edit(text: string, tree: Tree, c: Change): { text: string; fresh: Tree; inc: Tree } {
  const after = text.slice(0, c.from) + c.insert + text.slice(c.to);
  const fragments = TreeFragment.applyChanges(TreeFragment.addTree(tree), [
    { fromA: c.from, toA: c.to, fromB: c.from, toB: c.from + c.insert.length },
  ]);
  return { text: after, fresh: parser.parse(after), inc: parser.parse(after, fragments) };
}

/** The first difference between two trees (named nodes and their ranges), or null. */
function treeDiff(a: Tree, b: Tree): string | null {
  const d = firstDiff(structure(a), structure(b));
  return d && `#${d.i}: ${d.a} | ${d.b}`;
}

interface CommonMarkExample {
  example: number;
  section: string;
  markdown: string;
}

describe("LF0c blank-first list items", () => {
  it("LF0c-1 a blank-first list item keeps its content after an edit: both trees equal the expected one", () => {
    // The fences only push the list past the start of the reused fragment. Inserting "1. " at the start of
    // the blank line after "6. e" makes a blank-first item whose content ("   |", a blank line, "   e") is
    // indented by the marker's width, then "8." starts a new item.
    const text = "```\n```\n```\n```\n```\n```\n1.\n6. e\n\n   |\n\n   e\n8.";
    const r = edit(text, parser.parse(text), { from: 32, to: 32, insert: "1. " });
    expect(r.text.slice(27)).toBe("6. e\n1. \n   |\n\n   e\n8.");
    const fence = "FencedCode(CodeMark,CodeMark)";
    const expected = `Document(${fence},${fence},${fence},OrderedList(ListItem(ListMark),ListItem(ListMark,Paragraph),ListItem(ListMark,Paragraph,Paragraph),ListItem(ListMark)))`;
    expect(r.inc.toString()).toBe(expected);
    expect(r.fresh.toString()).toBe(expected);
    expect(treeDiff(r.fresh, r.inc)).toBeNull();
  });

  it("LF0c-2 every list example of CommonMark 0.31.2 §5.2–§5.3 parses the same fresh and incrementally", () => {
    const { examples } = JSON.parse(
      readFileSync(new URL("./testdata/commonmark-lists.json", import.meta.url), "utf8"),
    ) as { examples: CommonMarkExample[] };
    expect(examples.length).toBeGreaterThan(70);
    const failures: string[] = [];
    let edits = 0;
    for (const ex of examples) {
      const text = ex.markdown;
      const tree = parser.parse(text);
      // An edit at each line start: insert a character, then delete it again, each step reparsed
      // incrementally from the previous tree and compared with a fresh parse of the same text. Whitespace
      // is left out: deleting it at a line start reuses a block across a changed indentation
      // (FragmentCursor.moveTo accepts a fragment that starts at the line start), a separate defect → LF0d.
      for (let at = 0; at <= text.length; at = text.indexOf("\n", at) + 1 || text.length + 1) {
        for (const ch of ["x", "\n"]) {
          const ins = edit(text, tree, { from: at, to: at, insert: ch });
          const del = edit(ins.text, ins.inc, { from: at, to: at + 1, insert: "" });
          edits += 2;
          const d = treeDiff(ins.fresh, ins.inc) ?? treeDiff(del.fresh, del.inc);
          if (d) failures.push(`example ${ex.example} insert ${JSON.stringify(ch)} at ${at}: ${d}`);
        }
      }
    }
    expect(edits).toBeGreaterThan(400);
    expect(failures).toEqual([]);
  });
});
