import type { next as A } from "@automerge/automerge";
import type { DocHandle } from "@automerge/automerge-repo";
import { defaultKeymap, history, historyKeymap } from "@codemirror/commands";
import type { LanguageSupport } from "@codemirror/language";
import {
  Compartment,
  EditorState,
  type Extension,
  Prec,
  type Transaction,
} from "@codemirror/state";
import {
  drawSelection,
  EditorView,
  highlightActiveLine,
  keymap,
  lineNumbers,
  placeholder,
} from "@codemirror/view";
import { activity } from "../ext/activity";
import { t } from "../i18n";
import { LANGUAGE_TYPE } from "../language/client";
import { writingHelp } from "../language/extension";
import { diagnosticMarks } from "../language/marks";
import { dispatchNativeTransactions, profileNativeStage } from "../perf/nativeDispatch";
import type { Edit } from "../store/chunked";
import { textOf } from "../store/genesis";
import { PendingText } from "../store/pendingText";
import { amSync, collectEdits, sizeGate } from "./amSync";
import { blameMarks } from "./blameMarks";
import { changeGutter } from "./changeGutter";
import { externalMarks } from "./external";
import { withPalette } from "./highlight";
import { localHistoryOnly } from "./localHistory";
import { ownTyping } from "./ownTyping";
import { presenceSync } from "./presence";
import { prewarmTyping } from "./prewarm";
import { remoteCursors } from "./remoteCursors";
import type { Person } from "./sharedPresence";
import { editorTexts } from "./uiTexts";

type Doc = { text: string };

// The source as in the mockup: 14 px mono, airy lines, a 56 px gutter, a pale active line.
const theme = EditorView.theme({
  "&": {
    height: "100%",
    backgroundColor: "var(--view-bg)",
    color: "var(--fg)",
    // The zoom of the text (50 to 300 %) is a setting of this device: a variable on the page.
    fontSize: "calc(14px * var(--text-zoom, 1))",
  },
  ".cm-scroller": {
    fontFamily: "var(--font-mono)",
    lineHeight: "1.75",
    // The scroller's size comes from the page, never from the text: a typed key then lays out and
    // paints only inside it (warm handler -0.46 ms, fewer missed refreshes when a key straddles
    // a refresh; docs/perf/2026-11-07-mutter-instrumentation.md, "Warm frames").
    contain: "strict",
  },
  ".cm-content": { padding: "20px 28px 20px 0", caretColor: "var(--fg)" },
  "&.cm-editor .cm-line": { padding: "0 0 0 16px" },
  ".cm-gutters": {
    backgroundColor: "var(--view-bg)",
    color: "color-mix(in srgb, var(--fg) 45%, transparent)",
    border: "none",
  },
  "&.cm-editor .cm-lineNumbers .cm-gutterElement": { minWidth: "56px", padding: "0 0 0 0" },
  ".cm-activeLine": { backgroundColor: "color-mix(in srgb, var(--accent-bg) 7%, transparent)" },
  ".cm-activeLineGutter": { backgroundColor: "transparent", color: "var(--fg)" },
  ".cm-cursor, .cm-dropCursor": { borderLeftColor: "var(--fg)", borderLeftWidth: "2px" },
  "&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground":
    { backgroundColor: "color-mix(in srgb, var(--accent-bg) 22%, transparent)" },
  "&.cm-focused": { outline: "none" },
});

/**
 * What depends on the file's language: its grammar's parser and colours (from the registry, ADR
 * 0027) and the writing help of the language service, for the type it serves (K-7). The formatting
 * keys are the registry's (`format.*`, run by the one key listener of extensions/commands.ts
 * before the editor sees the key).
 */
export const languageOf = (support?: LanguageSupport, fileType?: string): Extension => [
  withPalette(support),
  ...(fileType === LANGUAGE_TYPE ? [writingHelp] : []),
];

/** A reader or a disconnected person: the text can be read, selected and copied, not typed in. */
export const readOnlyFacets = (on: boolean): Extension =>
  on
    ? [EditorState.readOnly.of(true), EditorView.contentAttributes.of({ "aria-readonly": "true" })]
    : [];

/** The per-launch CSP nonce from index.html, so CodeMirror's <style> elements are allowed. */
export function cspNonce() {
  const nonce = document.querySelector<HTMLMetaElement>('meta[name="csp-nonce"]')?.content;
  return nonce && nonce !== "__CSP_NONCE__" ? EditorView.cspNonce.of(nonce) : [];
}

/** What the shell needs from the editor: its language and a feed of its state. */
export interface EditorOptions {
  /**
   * The file's type id (`plain` text when absent): the writing help is the one of the type the
   * language service serves (K-7, `LANGUAGE_TYPE`).
   */
  lang?: string | undefined;
  /** The grammar of the file's type, once loaded. */
  support?: LanguageSupport | undefined;
  /**
   * Called with the new state at creation and after each change of text or selection, with the
   * transactions that made it (none at creation).
   */
  onState?: (state: EditorState, transactions: readonly Transaction[]) => void;
  /** Called once with the view, so the shell can run commands on it and give it back focus. */
  onView?: (view: EditorView) => void;
  /** Text offset of the caret at creation (opening the text view of a table at a cell). */
  at?: number;
  /**
   * Asked before the editor undoes with Ctrl+Z: return true to say the key was used (an outside
   * edit that was just taken in is taken back instead of the person's own last edit).
   */
  onUndoKey?: () => boolean;
  /** A local edit was refused by the size gate (ADR 0028): the text it would have made, in characters. */
  onRefused?: (chars: number) => void;
}

/** Creates the collaborative source editor for a project document. */
export function createEditor(
  parent: HTMLElement,
  source: DocHandle<Doc> | PendingText<Doc>,
  me: { id: string; name: string; node?: string | undefined },
  onPeople?: (people: Person[]) => void,
  { lang: fileType, support, onState, onView, onUndoKey, onRefused, at }: EditorOptions = {},
): {
  rename: (name: string) => void;
  /** The G node of the file shown, once it has one (PF-2): announced to the other people. */
  place: (node: string | undefined) => void;
  setLanguage: (support: LanguageSupport | undefined, fileType: string | undefined) => void;
  setReadOnly: (on: boolean) => void;
  destroy: () => void;
} {
  let view: EditorView | undefined;
  const language = new Compartment();
  const access = new Compartment();
  // What runs on the document: its sync, its activity count, its presence. A file shown on its
  // text before its document is built (OP1) edits the pending text until then: its edits wait
  // there, in order, and the document gets them when it is built, the sync taking over from there.
  const bound = new Compartment();
  const pending = source instanceof PendingText ? source : undefined;
  let handle: DocHandle<Doc> | undefined = pending ? pending.handle : (source as DocHandle<Doc>);
  let name = me.name;
  let node = me.node;
  let presence: ReturnType<typeof presenceSync> | undefined;
  const onDoc = (h: DocHandle<Doc>, from?: A.Heads): Extension => {
    presence = presenceSync(h, { ...me, name, node }, () => view, onPeople);
    return [
      amSync({
        handle: h,
        path: ["text"],
        ...(onRefused ? { onRefused } : {}),
        ...(from ? { from } : {}),
      }),
      // The person's own words and active time, for the local statistics (OBS1): no bridge call.
      activity(h.documentId),
      presence.extension,
    ];
  };
  const onText = (p: PendingText<Doc>): Extension => [
    sizeGate(onRefused),
    EditorView.updateListener.of((u) => {
      if (!u.docChanged) return;
      const edits: Edit[] = [];
      collectEdits(u.transactions, edits);
      p.edit(edits);
    }),
  ];
  // ED1 round 4 (B2): a document that is not `{text: string}` opens read-only, never edited as "".
  const malformed = () =>
    (handle !== undefined && textOf(handle.doc()) === undefined) || pending?.closed === true;
  const initial = pending ? pending.text() : (textOf(handle?.doc()) ?? "");
  // Once per window: the first key typed must not pay for code never run (PERF-TYPE-native cold).
  prewarmTyping([
    cspNonce(),
    diagnosticMarks,
    lineNumbers(),
    changeGutter,
    history(),
    localHistoryOnly,
    drawSelection(),
    highlightActiveLine(),
    EditorView.lineWrapping,
    languageOf(support, fileType),
    keymap.of([...defaultKeymap, ...historyKeymap]),
    externalMarks,
    blameMarks(),
    theme,
  ]);
  view = new EditorView({
    parent,
    ...(import.meta.env.VITE_PERF_NATIVE === "1"
      ? { dispatchTransactions: dispatchNativeTransactions }
      : {}),
    doc: initial,
    ...(at !== undefined
      ? { selection: { anchor: Math.max(0, Math.min(at, initial.length)) } }
      : {}),
    extensions: [
      cspNonce(),
      // Prototype measured in perf builds only; off unless the build sets the flag (user decision).
      import.meta.env.VITE_PERF_NATIVE === "1" && import.meta.env.VITE_PERF_CM_TYPING === "1"
        ? ownTyping()
        : [],
      diagnosticMarks,
      lineNumbers(),
      changeGutter,
      history(),
      localHistoryOnly,
      drawSelection(),
      highlightActiveLine(),
      EditorView.lineWrapping,
      language.of(languageOf(support, fileType)),
      access.of(readOnlyFacets(malformed())),
      // The delegated `app.undo` (ext/app): the editor's own key, asked first about outside edits.
      Prec.highest(keymap.of([{ key: "Mod-z", run: () => onUndoKey?.() ?? false }])),
      keymap.of([...defaultKeymap, ...historyKeymap]),
      externalMarks,
      blameMarks(),
      editorTexts(),
      EditorView.updateListener.of((u) => {
        if (!(u.docChanged || u.selectionSet)) return;
        if (import.meta.env.VITE_PERF_NATIVE === "1")
          profileNativeStage("app-onState", () => onState?.(u.state, u.transactions));
        else onState?.(u.state, u.transactions);
      }),
      bound.of(handle ? onDoc(handle) : onText(pending as PendingText<Doc>)),
      remoteCursors(),
      theme,
    ],
  });
  // A new editor takes the keyboard only when no control holds it: since ED1 a file opened from the
  // tree mounts an editor, and a file opened with Space keeps the focus on its row (UX-L2-3); the
  // one who opened it (`app.files`) gives the focus to the content otherwise.
  const held = parent.ownerDocument.activeElement;
  if (!held || held === parent.ownerDocument.body) view.focus();
  onView?.(view);
  onState?.(view.state, []);
  // A pending text's document is built once this editor is painted, in idle time (OP1).
  if (pending) requestAnimationFrame(() => pending.shown());
  // A writer may turn the document into something else while it is open: it becomes read-only.
  let wanted = false;
  const guard = () => {
    if (malformed()) view?.dispatch({ effects: access.reconfigure(readOnlyFacets(true)) });
  };
  handle?.on("change", guard);
  // FD-6: the file turned out opted out here: the view is read-only the moment it is closed.
  const stopClosing = pending?.onClosed(() =>
    view?.dispatch({ effects: access.reconfigure(readOnlyFacets(true)) }),
  );
  // FD-4: its document will not be the file's: the editor edits the pending text again, in this call.
  const stopLeaving = pending?.onTakenBack(() => {
    if (!handle || !view) return;
    handle.off("change", guard);
    handle = undefined;
    presence?.stop();
    presence = undefined;
    // The sync ends here: the keys it still held reach the document before its text is read.
    view.dispatch({ effects: bound.reconfigure(onText(pending)) });
  });
  const stopWaiting = pending?.onReady((h) => {
    if (handle || !view) return;
    handle = h;
    h.on("change", guard);
    view.dispatch({
      effects: [
        bound.reconfigure(onDoc(h, pending.heads)),
        access.reconfigure(readOnlyFacets(wanted || malformed())),
      ],
    });
  });
  return {
    rename: (next) => {
      name = next;
      presence?.rename(next);
    },
    place: (next) => {
      node = next;
      presence?.place(next);
    },
    setLanguage: (nextSupport, nextType) =>
      view?.dispatch({ effects: language.reconfigure(languageOf(nextSupport, nextType)) }),
    setReadOnly: (on) => {
      wanted = on;
      view?.dispatch({ effects: access.reconfigure(readOnlyFacets(wanted || malformed())) });
    },
    destroy: () => {
      stopWaiting?.();
      stopLeaving?.();
      stopClosing?.();
      handle?.off("change", guard);
      presence?.stop();
      view?.destroy();
      view = undefined;
    },
  };
}

/**
 * A text too big for a document (ADR 0028), shown as it is: one plain string, no Automerge, no
 * colours, read-only but selectable and copiable. CodeMirror keeps its lines in a balanced tree
 * and only draws what is on screen, so a text of tens of megabytes scrolls smoothly.
 */
export function createReadOnlyEditor(
  parent: HTMLElement,
  text: string,
  {
    onState,
    onView,
    support,
    at,
  }: Pick<EditorOptions, "onState" | "onView" | "support" | "at"> = {},
): {
  setSupport: (support: LanguageSupport | undefined) => void;
  destroy: () => void;
} {
  const language = new Compartment();
  const view = new EditorView({
    parent,
    doc: text,
    // The caret where the other view of the same file was (a table's cell), as the editor does.
    ...(at !== undefined ? { selection: { anchor: Math.max(0, Math.min(at, text.length)) } } : {}),
    extensions: [
      cspNonce(),
      diagnosticMarks,
      lineNumbers(),
      EditorState.readOnly.of(true),
      language.of(withPalette(support)),
      EditorView.lineWrapping,
      keymap.of(defaultKeymap),
      editorTexts(true),
      EditorView.updateListener.of((u) => {
        if (u.selectionSet) onState?.(u.state, u.transactions);
      }),
      theme,
    ],
  });
  onView?.(view);
  onState?.(view.state, []);
  return {
    setSupport: (next) => view.dispatch({ effects: language.reconfigure(withPalette(next)) }),
    destroy: () => view.destroy(),
  };
}
