import { session } from "./editorSession.svelte";

/** Gives the keyboard to what the window shows: the editor, else the file's view or the table. */
export function focusContent(): void {
  const other = document.querySelector<HTMLElement>(".file-view, [role=grid]");
  if (other && !session.view) other.focus();
  else session.focus();
}
