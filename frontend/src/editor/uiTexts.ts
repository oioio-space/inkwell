/**
 * The editor's own texts (its placeholder and accessible name) follow a change of language (I18N1-b rule L-7): they
 * live in a compartment that every open editor reconfigures when the language changes.
 */
import { Compartment, type Extension } from "@codemirror/state";
import { EditorView, placeholder, ViewPlugin } from "@codemirror/view";
import { onLanguageChange, t } from "../i18n";

const texts = new Compartment();

function textsOf(readOnly: boolean): Extension {
  return readOnly
    ? EditorView.contentAttributes.of({ "aria-label": t("editor.label"), "aria-readonly": "true" })
    : [
        placeholder(t("editor.placeholder")),
        EditorView.contentAttributes.of({ "aria-label": t("editor.label") }),
      ];
}

/** The editor's texts in the language in force, rewritten at each change of language. */
export function editorTexts(readOnly = false): Extension {
  const follow = ViewPlugin.define((view) => ({
    destroy: onLanguageChange(() =>
      view.dispatch({ effects: texts.reconfigure(textsOf(readOnly)) }),
    ),
  }));
  return [texts.of(textsOf(readOnly)), follow];
}
