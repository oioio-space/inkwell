/**
 * Where the focus goes back after a menu or a dialog closes (E2E4g). Below 900 px a side or the drawer is an overlay
 * over the text: the text is covered, and focus moving into it closes the overlay. So the focus goes back into the
 * open overlay, and to the text only when none is open. Opening a file still focuses the text (`session.focus()`),
 * which closes the overlay on purpose.
 */
import { session } from "../editorSession.svelte";

const CONTROLS =
  'button:not([disabled]), [href], input, select, textarea, [tabindex]:not([tabindex="-1"])';

/** Focuses a side's selected tab, or its first control. Returns whether something took the focus. */
export function focusInto(side: HTMLElement): boolean {
  const target =
    side.querySelector<HTMLElement>('[role="tab"][aria-selected="true"]') ??
    side.querySelector<HTMLElement>(CONTROLS);
  target?.focus();
  return target !== null && document.activeElement === target;
}

/** Gives the focus back after a menu or a dialog: into the open overlay, else to the text. */
export function focusBack(): void {
  const overlay = document.querySelector<HTMLElement>("aside.overlay");
  if (!overlay || !focusInto(overlay)) session.focus();
}
