import { session } from "./editorSession.svelte";

/** Gives the keyboard to what the window shows: the editor, else the file's view or the table. */
export function focusContent(): void {
  if (session.view) session.focus();
  else document.querySelector<HTMLElement>(".file-view, [role=grid]")?.focus();
}
