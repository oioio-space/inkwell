import { tick } from "svelte";
import { minimalSplice } from "../editor/splice";
import { session } from "./editorSession.svelte";

/** Gives the keyboard to what the window shows: the editor, else the file's view or the table. */
export function focusContent(): void {
  const other = document.querySelector<HTMLElement>(".file-view, [role=grid]");
  if (other && !session.view) other.focus();
  else session.focus();
}

/**
 * GF-4: around a view of the open file made anew: called before it is, the function it returns after. The selection and
 * the scroll are where they were, moved with what changed in the text. The keyboard is in the new view when it was in
 * the old one, and not otherwise (an editor takes a keyboard that nothing holds).
 */
export function holdPlace(): () => Promise<void> {
  const inView = () => !!document.activeElement?.closest(".side-source");
  const had = inView();
  const was = session.view;
  const state = was?.state;
  const scroll = was?.scrollSnapshot();
  return async () => {
    await tick();
    const view = session.view;
    if (state && scroll && view && view !== was) {
      const s = minimalSplice(0, state.doc.toString(), view.state.doc.toString());
      const changes = state.changes(s ? { from: s.pos, to: s.pos + s.del, insert: s.ins } : []);
      view.dispatch({
        selection: state.selection.map(changes, 1),
        effects: scroll.map(changes) ?? [],
      });
    }
    if (had) focusContent();
    else if (inView()) (document.activeElement as HTMLElement).blur();
  };
}
