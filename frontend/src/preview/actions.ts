import { EditorSelection } from "@codemirror/state";
import { EditorView } from "@codemirror/view";
import { PreviewService } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import { t } from "../i18n";
import { session } from "../ui/editorSession.svelte";
import { notice } from "../ui/notice.svelte";
import { workspace } from "../workspace/workspace.svelte";
import { preview } from "./preview.svelte";
import type { Diagnostic } from "./protocol";
import { lineAt, pairUp, placeOf } from "./sync";

/** Puts the caret at `line` (and `column`, in characters) of the editor and shows it. */
export function placeCaret(line: number, column = 1): boolean {
  const view = session.view;
  if (!view) return false;
  const doc = view.state.doc;
  const l = doc.line(Math.min(Math.max(1, line), doc.lines));
  const before = Array.from(l.text).slice(0, Math.max(0, column - 1));
  const pos = l.from + before.join("").length;
  view.dispatch({
    selection: EditorSelection.cursor(pos),
    effects: EditorView.scrollIntoView(pos, { y: "center" }),
  });
  view.focus();
  return true;
}

/** Jumps from a problem of the list to its place in the source: its file opens first (K6). */
export async function jumpToProblem(d: Diagnostic): Promise<void> {
  if (d.line === undefined) return;
  const { file, line } = d;
  if (file !== undefined && file !== workspace.file.path) {
    await workspace.openFile(file);
    if (workspace.file.path !== file || !(await editorOf(file))) return;
  }
  placeCaret(line, d.column ?? 1);
}

/**
 * Resolves once the editor shows the document of `path`, the file just opened (its view is mounted
 * after the open, in a later frame); false if it does not within a few frames (not a text).
 */
async function editorOf(path: string, frames = 30): Promise<boolean> {
  for (let i = 0; i < frames; i++) {
    const text = workspace.file.handle?.doc()?.text;
    if (workspace.file.path !== path) return false;
    if (session.view && text !== undefined && session.view.state.doc.toString() === text)
      return true;
    await new Promise((resolve) => requestAnimationFrame(resolve));
  }
  return false;
}

/** Jumps from the caret to the page that shows the paragraph or heading it is in. */
export async function jumpFromCursor(): Promise<void> {
  const state = session.state;
  if (!state) return;
  try {
    const anchors = await preview.anchors();
    const line = state.doc.lineAt(state.selection.main.head).number;
    const place = placeOf(pairUp(state.doc.toString(), anchors), line);
    if (!place) {
      notice.showLive(() => t("preview.jump.unknown"));
      return;
    }
    preview.mark(place.page, place.y);
  } catch {
    notice.showLive(() => t("preview.jump.unknown"));
  }
}

/** Jumps from a click on a page to the line of the paragraph or heading that was clicked. */
export async function jumpFromPage(page: number, _x: number, y: number): Promise<void> {
  const state = session.state;
  if (!state) return;
  const acts = session.acts;
  try {
    const anchors = await preview.anchors();
    // The person moved or typed in the editor while the preview answered: where they are wins
    // (a jump landing after Ctrl+A turned their Delete into the loss of one character, R-E2E1-4).
    if (session.acts !== acts) return;
    const line = lineAt(pairUp(state.doc.toString(), anchors), page, y);
    if (line === undefined || !placeCaret(line)) notice.showLive(() => t("preview.jump.unknown"));
  } catch {
    notice.showLive(() => t("preview.jump.unknown"));
  }
}

/** "Exporter en PDF": asks where to save, writes the PDF, and says what happened. */
export async function exportPdf(): Promise<void> {
  try {
    // The PDF is made from the project folder: what was typed a moment ago must be there first.
    await workspace.writeAll();
    const r = await PreviewService.ExportPDF();
    if (r.Cancelled) return;
    if (r.Reason === "errors") notice.showLive(() => t("export.errors"), "alert");
    else if (r.Reason === "unavailable") notice.showLive(() => t("export.unavailable"), "alert");
    else if (r.Reason) notice.showLive(() => t("export.failed"), "alert");
    else notice.showLive(() => t("export.done", { path: r.Path }));
  } catch {
    notice.showLive(() => t("export.failed"), "alert");
  }
}
