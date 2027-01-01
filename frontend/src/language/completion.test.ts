// biome-ignore-all lint/suspicious/noTemplateCurlyInString: these are the fields of LSP snippets.
// SES1 (b): what accepting a proposal of the writing help puts in the text. The table is the one the Go test checks
// against the pinned tinymist (internal/language/completion_edits_test.go).
import { readFileSync } from "node:fs";
import {
  acceptCompletion,
  currentCompletions,
  setSelectedCompletion,
  startCompletion,
} from "@codemirror/autocomplete";
import { history, undo } from "@codemirror/commands";
import { EditorState } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("./service", () => ({ language: { request: vi.fn() }, currentFile: () => "main.typ" }));

import { writingHelp } from "./extension";
import { language } from "./service";

interface Case {
  name: string;
  typed: string;
  label: string;
  newText: string;
  start: number;
  end: number;
  /** The lines from the start of the range to its end; 0 by default. */
  lines?: number;
  format: 1 | 2;
  accepted: string;
}
const table = `${process.cwd()}/../internal/language/testdata/completion-edits.json`;
const cases = JSON.parse(readFileSync(table, "utf8")).cases as Case[];

let view: EditorView;
beforeEach(() => void vi.useFakeTimers());
afterEach(() => {
  view.destroy();
  document.body.replaceChildren();
  vi.useRealTimers();
});

/** The editor's text with its caret as « | ». */
function shown(): string {
  const text = view.state.doc.toString();
  const at = view.state.selection.main.head;
  return `${text.slice(0, at)}|${text.slice(at)}`;
}

/** An editor that holds `typed`, its caret at « | ». */
function edit(typed: string): void {
  view = new EditorView({
    parent: document.body,
    state: EditorState.create({
      doc: typed.replace("|", ""),
      selection: { anchor: typed.indexOf("|") },
      extensions: [history(), writingHelp],
    }),
  });
}
/** Opens the list of one item in the editor as it is, as the language service answers it. */
async function ask(c: Omit<Case, "name" | "typed" | "accepted">, others: object[] = []) {
  const line = view.state.doc.lineAt(view.state.selection.main.head).number - 1;
  const range = {
    start: { line, character: c.start },
    end: { line: line + (c.lines ?? 0), character: c.end },
  };
  const item = {
    label: c.label,
    insertTextFormat: c.format,
    textEdit: { newText: c.newText, range },
  };
  vi.mocked(language.request).mockImplementation(async (method) =>
    method === "textDocument/completion" ? { items: [item, ...others] } : undefined,
  );
  startCompletion(view);
  // The query's debounce, the answer, then the delay that guards a fresh list against a stray Enter.
  await vi.advanceTimersByTimeAsync(300);
  expect(currentCompletions(view.state).map((o) => o.label)).toContain(c.label);
}
async function propose(c: Omit<Case, "name" | "accepted">, others: object[] = []): Promise<void> {
  edit(c.typed);
  await ask(c, others);
}
function accept(index: number | null = 0): void {
  if (index !== null) view.dispatch({ effects: setSelectedCompletion(index) });
  expect(acceptCompletion(view)).toBe(true);
}
const image = {
  label: "image",
  newText: "image(${1:})",
  typed: "#imag|",
  start: 1,
  end: 5,
  format: 2,
} as const;

describe("accepting a proposal (SES1-b)", () => {
  it.each(cases)("SES1-b $name gives $accepted", async (c) => {
    await propose(c);
    accept();
    expect(shown()).toBe(c.accepted);
  });

  it("SES1-b undo after accepting is one step", async () => {
    await propose(cases[0] as Case);
    accept();
    undo(view);
    expect(shown()).toBe('#image("logo|');
  });

  it("SES1-b a line someone else adds above while the list is open moves the range", async () => {
    await propose(image);
    view.dispatch({ changes: { from: 0, insert: "Bonjour\n" } });
    accept();
    expect(shown()).toBe("Bonjour\n#image(|)");
  });

  // The text someone else writes while the list is open. Each position of the answer is moved through it: a length
  // counted back from the caret would take a part of it, or leave a part of the name.
  it.each([
    ["removes the end of the name", 'lo|go.png") texte', 12, 16, "", 'logo.png|") texte'],
    ["adds to the start of the name", 'img/ph|")', 8, 8, "XY", 'img/photo.png|")'],
    ["ends the name before the caret", 'img/ph|")', 9, 9, '", "', 'i", "mg/img/photo.png|")'],
  ])("SES1-b someone else %s", async (_what, rest, from, to, insert, want) => {
    const name = rest.startsWith("lo") ? "logo.png" : "img/photo.png";
    const end = 8 + rest.replace("|", "").indexOf('"');
    const typed = `#image("${rest}`;
    await propose({ typed, label: name, newText: name, start: 8, end, format: 1 });
    view.dispatch({ changes: { from, to, insert } });
    accept();
    expect(shown()).toBe(`#image("${want}`);
  });

  it("SES1-b a second list in the same editor counts from its own request", async () => {
    const logo = { label: "logo.png", newText: "logo.png", format: 1 } as const;
    await propose({ ...logo, typed: 'texte #image("lo|")', start: 14, end: 16 });
    view.dispatch({ changes: { from: 0, insert: "Bonjour, " } });
    await ask({ ...logo, start: 23, end: 25 });
    accept();
    expect(shown()).toBe('Bonjour, texte #image("logo.png|")');
  });

  it("SES1-b the proposal she chose stays chosen while someone else types", async () => {
    await propose(image, [{ label: "imagine" }]);
    view.dispatch({ effects: setSelectedCompletion(1) });
    view.dispatch({ changes: { from: 0, insert: "Bonjour\n" } });
    accept(null);
    expect(shown()).toBe("Bonjour\n#imagine|");
  });

  it("SES1-b a letter typed since the answer is replaced too", async () => {
    await propose(image);
    const option = currentCompletions(view.state)[0];
    view.dispatch({ changes: { from: 5, insert: "e" }, selection: { anchor: 6 } });
    if (typeof option?.apply !== "function")
      throw new Error("SES1-b: the item has no apply of its own");
    option.apply(view, option, 1, 6);
    expect(shown()).toBe("#image(|)");
  });

  it.each([
    ["a field with no braces", "#imag|", "image", "image($1)$0", "#image|"],
    ["nested fields", "#imag|", "image", "image(${1:${2:a}})", "#image|"],
    ["an escaped dollar", "#imag|", "image", "image(\\$${1:})", "#image|"],
    ["a field CodeMirror alone knows", "#imag|", "image", "image(#{a})${1:}", "#image|"],
    ["a label of several words", "#incl|", "include (file)", 'include "$1"', "#include|"],
  ])("SES1-b a snippet with %s gives its bare name", async (_why, typed, label, newText, want) => {
    await propose({ ...image, typed, label, newText });
    accept();
    expect(shown()).toBe(want);
  });
});
