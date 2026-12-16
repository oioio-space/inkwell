/**
 * The window states of spec §3.4 and what each decides (E2E4g, plan docs/plans/2026-12-16-e2e4g-header-and-sides-fit.md
 * §2): pure functions, so the rules are proved without a browser.
 */

/** `wide` from 1200 px, `medium` 900 to 1199, `narrow` 560 to 899, `tiny` below 560. */
export type WindowState = "wide" | "medium" | "narrow" | "tiny";

export function windowState(width: number): WindowState {
  if (width >= 1200) return "wide";
  if (width >= 900) return "medium";
  if (width >= 560) return "narrow";
  return "tiny";
}

/** Below 900 px the files side and the drawer are overlays (`AdwOverlaySplitView` collapsed). */
export const overlaid = (state: WindowState): boolean => state === "narrow" || state === "tiny";

/** The header's status text, a candidate of the fit like a command. */
export const STATUS_TEXT = "header.status";
/** The people button, a header widget with its own command. */
export const PEOPLE = "app.people";

/** A command drawn in the header's end location. */
export interface HeaderItem {
  id: string;
  group: string;
}

const fromEnd = (items: readonly HeaderItem[], group: string): string[] =>
  items
    .filter((i) => i.group === group)
    .map((i) => i.id)
    .reverse();

/**
 * What the header's fit may hide, in the order it hides it (the first goes first): the `view` group from its
 * end (Present, then Preview), people, the `review` group, then the status text. The files button, the title,
 * Share and the main menu are not in it: they never go. `items` are the end location's commands in drawing order.
 */
export function headerOrder(items: readonly HeaderItem[]): string[] {
  const view = fromEnd(items, "view");
  const review = fromEnd(items, "review");
  return [...view, PEOPLE, ...review, STATUS_TEXT];
}

/**
 * The very narrow header (§3.4, below 560 px): every command of `order` is hidden whatever the measure; only the
 * status text is left to the fit.
 */
export function forcedHidden(state: WindowState, order: readonly string[]): string[] {
  return state === "tiny" ? order.filter((id) => id !== STATUS_TEXT) : [];
}

/**
 * The hidden header commands the main menu gets at its top: those it does not list itself (Preview and Present
 * are in its groups), each once. The status text is no command.
 */
export function headerExtras(hidden: readonly string[], mainIds: readonly string[]): string[] {
  return [...new Set(hidden)].filter((id) => id !== STATUS_TEXT && !mainIds.includes(id));
}

/** Which of the two overlays are open. */
export interface Overlays {
  files: boolean;
  drawer: boolean;
}

/** Opening `which`: below 900 px the other closes (§3.4, one overlay at a time); from 900 px it stays. */
export function openOverlay(open: Overlays, which: keyof Overlays, state: WindowState): Overlays {
  if (overlaid(state))
    return which === "files" ? { files: true, drawer: false } : { files: false, drawer: true };
  return { ...open, [which]: true };
}

/**
 * What a press on the files button changes: the person's per-project setting from 900 px; below, the session's
 * overlay, which never writes the setting.
 */
export function sidebarToggle(state: WindowState): "setting" | "session" {
  return overlaid(state) ? "session" : "setting";
}
