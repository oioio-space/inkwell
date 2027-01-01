// What accepting a proposal of the writing help does to the text. It never changes a character the person did not type
// for it, except the rest of one name on their line: the item's range, moved by what changed since the request, is
// obeyed only as far as it is one name.
import {
  type Completion,
  type CompletionContext,
  completionStatus,
  insertCompletionText,
  pickedCompletion,
  snippet,
} from "@codemirror/autocomplete";
import { type ChangeDesc, ChangeSet, type Text } from "@codemirror/state";
import { type EditorView, ViewPlugin, type ViewUpdate } from "@codemirror/view";
import type { Position } from "./positions";

/** An item of the language service's answer. */
export interface Item {
  label: string;
  detail?: string;
  documentation?: unknown;
  insertText?: string;
  textEdit?: { newText: string; range?: { start: Position; end: Position } };
  insertTextFormat?: number;
}

/** The changes made to the document since a list was asked for: an answer's positions are of that document. */
type Since = { changes: ChangeDesc };

/** Records them for the last request, and stops once no list is open: nothing can be accepted then. */
export const changesRecorder = ViewPlugin.fromClass(
  class {
    since: Since | undefined;
    update(u: ViewUpdate) {
      if (!this.since) return;
      if (u.docChanged) this.since.changes = this.since.changes.composeDesc(u.changes.desc);
      if (completionStatus(u.state) === null) this.since = undefined;
    }
  },
);

/** Starts the record of the changes made after the document of this request. */
export function recordChanges({ state, view }: CompletionContext): Since {
  const since: Since = { changes: ChangeSet.empty(state.doc.length) };
  const recorder = view?.plugin(changesRecorder);
  if (recorder) recorder.since = since;
  return since;
}

/** Whether CodeMirror reads the template as the language service means it: numbered fields with plain text, no more. */
const readableSnippet = (text: string) =>
  !/[$\\]|#\{/.test(text.replace(/\$\{\d+(?::[^{}$\\]*)?\}/g, ""));

/** What an item inserts: a snippet when CodeMirror can read it, else plain text, the bare name for another template. */
function insertion(item: Item): { text: string; fields: boolean } {
  const text = item.textEdit?.newText ?? item.insertText ?? item.label;
  if (item.insertTextFormat !== 2) return { text, fields: false };
  if (readableSnippet(text)) return { text, fields: true };
  return { text: /^[\p{L}\p{N}_.-]+/u.exec(item.label)?.[0] ?? item.label, fields: false };
}

/** The offset of an LSP position, kept inside its line. */
function offsetAt(doc: Text, p: Position): number {
  const line = doc.line(Math.min(p.line + 1, doc.lines));
  return Math.min(line.from + p.character, line.to);
}

/**
 * Where a string the person opened before `at` starts, if it is still open and is an argument or a path: tinymist then
 * answers as if outside the string and quotes the name itself. A quote of the prose is not one.
 */
function openQuote(doc: Text, at: number): number | undefined {
  const line = doc.lineAt(at);
  const text = line.text.slice(0, at - line.from);
  if ((text.match(/(?<!\\)"/g)?.length ?? 0) % 2 === 0) return undefined;
  const quote = text.lastIndexOf('"');
  let before = text.slice(0, quote);
  // The quote may be alone on its line: what opens the argument is then on a line above.
  for (let n = line.number - 1; n > 0 && !before.trim(); n--) before = doc.line(n).text;
  const code = /(?:[(,:]|\b(?:include|import))\s*$/.test(before);
  return code && !text.slice(quote).includes("#") ? line.from + quote : undefined;
}

/** The parentheses that `text` leaves unmatched, those in its strings apart. */
function unmatched(text: string): { open: number; close: number } {
  let open = 0;
  let close = 0;
  for (const c of text.replace(/"(?:\\.|[^"\\\n])*"/g, "")) {
    if (c === "(") open++;
    else if (c !== ")") continue;
    else if (open) open--;
    else close++;
  }
  return { open, close };
}

/**
 * Whether the `)` of the line after `to` already close every `(` that the paragraph leaves open before `quote`: the one
 * tinymist adds after a name is then one too many.
 */
function alreadyClosed(doc: Text, quote: number, to: number): boolean {
  let line = doc.lineAt(quote);
  while (line.number > 1 && doc.line(line.number - 1).text.trim()) line = doc.line(line.number - 1);
  const { open } = unmatched(doc.sliceString(line.from, quote));
  let end = doc.lineAt(to);
  while (end.number < doc.lines && doc.line(end.number + 1).text.trim())
    end = doc.line(end.number + 1);
  const after = doc.sliceString(to, end.to);
  // One `)` at least: a paragraph that opens nothing may stand below the `(` of the call.
  return /^\s*[,)]/.test(after) && unmatched(after).close >= Math.max(open, 1);
}

/** Whether `text`, left of the caret, is one name: a word, or in a string a path, with spaces and « (2) ». */
const nameBefore = (text: string, quoted: boolean) =>
  quoted
    ? !/[",)\n]/.test(text.replace(/^"/, "").replace(/\([^()\n]*\)/g, ""))
    : !/[\s"(),]/.test(text);

/** Whether `text`, right of the caret, is the rest of one name. */
const nameAfter = (text: string) => /^[^\s"(),]*$/.test(text);

/** The `apply` of an item answered for `doc`, whose word before the caret started at `wordFrom`. */
export function acceptItem(doc: Text, item: Item, wordFrom: number, since: Since) {
  const { text: answered, fields } = insertion(item);
  const range = item.textEdit?.range;
  const start = range ? offsetAt(doc, range.start) : wordFrom;
  const end = range ? offsetAt(doc, range.end) : wordFrom;
  const quote = answered.startsWith('"') ? openQuote(doc, start) : undefined;
  return (view: EditorView, completion: Completion, from: number) => {
    const now = view.state.doc;
    const caret = view.state.selection.main.head;
    // What someone else adds at an end of the range is part of the name after its start, and not after its end.
    const first =
      quote === undefined ? since.changes.mapPos(start) : since.changes.mapPos(quote, 1);
    const last = since.changes.mapPos(end);
    const quoted = quote !== undefined || now.sliceString(first - 1, first) === '"';
    // The item's start if it is one name, else the word being typed, else nothing.
    const left =
      [first, from].find((at) => at <= caret && nameBefore(now.sliceString(at, caret), quoted)) ??
      caret;
    let right = nameAfter(now.sliceString(caret, last)) ? Math.max(caret, last) : caret;
    let text = answered;
    // For a string left open, tinymist also closes the call. Where the line does already, one `)` stays.
    if (quote !== undefined && text.endsWith(")") && alreadyClosed(now, first, right)) {
      if (now.sliceString(right, right + 1) === ")") right++;
      else text = text.slice(0, -1);
    }
    if (fields) snippet(text)(view, completion, left, right);
    else
      view.dispatch({
        ...insertCompletionText(view.state, text, left, right),
        annotations: pickedCompletion.of(completion),
      });
  };
}
