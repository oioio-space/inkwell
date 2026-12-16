/**
 * The status bar's host side (EX0c1, plan §1): what every item is given, its component loaded
 * once from its extension's entry (`status[id]`), and the layout of the extensions' group.
 */
import type { EditorState } from "@codemirror/state";
import type { Component } from "svelte";
import type { Lang } from "../../editor/format";
import { commandRegistry } from "../../extensions/commands";
import { STATUS, type StatusGroupSpec } from "../../extensions/manifest";
import type { StatusItem } from "../../extensions/registry";
import { builtinStatusEntry } from "../../extensions/statusEntries";
import type { Diagnostic } from "../../preview/protocol";
import type { FileInfo } from "../../store/files";
import type { Status } from "../../workspace/workspace.svelte";

/** What the window knows that the items show: one object, the same for every item. */
export interface StatusBarProps {
  /** The file's formatting language; undefined is plain text. */
  lang: Lang | undefined;
  status: Status;
  /** People connected besides this one. */
  peerCount: number;
  editorState: EditorState | undefined;
  info: FileInfo | undefined;
  /** The person chose a problem in the list: go to its place. */
  onProblem: (d: Diagnostic) => void;
  /** The counter steps through the problems (`app.problem-next`): the main window's status bar. */
  problemsNav: boolean;
  /** The text is not in the file yet (saving with Ctrl+S, or a write that failed). */
  unsaved: boolean;
}

/** An item's component receives its contribution and the bar's values. */
export interface StatusItemProps {
  item: StatusItem;
  bar: StatusBarProps;
}

const loaded: Record<string, Component<StatusItemProps>> = $state({});
const pending = new Set<string>();

const componentIn = (m: unknown, id: string): Component<StatusItemProps> | undefined =>
  (m as { status?: Record<string, Component<StatusItemProps>> } | undefined)?.status?.[id];

/**
 * An item's component. A built-in's entry is part of the start (`builtinStatusEntry`), so its item draws
 * with the first paint; any other entry is asked for once and draws when it is there (L-9).
 */
export function componentOf(item: StatusItem): Component<StatusItemProps> | undefined {
  if (item.origin === "builtin") {
    const eager = componentIn(builtinStatusEntry(item.folder, item.entry), item.id);
    if (eager) return eager;
  }
  const c = loaded[item.id];
  if (!c) start(item);
  return c;
}

function start(item: StatusItem): void {
  const r = commandRegistry();
  if (!r || pending.has(item.id)) return;
  pending.add(item.id);
  void r
    .loadStatus(item)
    .then((m) => {
      const c = componentIn(m, item.id);
      if (c) loaded[item.id] = c;
      else console.warn(`status ${item.id}: its entry has no component`);
    })
    .catch((error: unknown) => console.warn(`status ${item.id}:`, error));
}

/** How many items of the extensions' group show in the bar before ⋯ (§4.31 row 5). */
export const EXTENSION_ITEMS = 3;

/** A status group's spec, by side. */
export const groupOf = (item: StatusItem): StatusGroupSpec | undefined =>
  (STATUS[item.side].groups as readonly StatusGroupSpec[]).find((g) => g.id === item.group);

/**
 * The bar's layout: each item in the bar, or in ⋯ when its group says `more` and either the bar
 * is narrow (640 px or less), more than {@link EXTENSION_ITEMS} of them show (L-4), or the fit dropped
 * it (`dropped`, E2E4f). A dropped item of another group stays in the bar, hidden by its slot.
 */
export function statusLayout(
  items: readonly StatusItem[],
  narrow: boolean,
  dropped: ReadonlySet<string> = new Set(),
): { start: StatusItem[]; end: StatusItem[]; more: StatusItem[] } {
  const out = { start: [] as StatusItem[], end: [] as StatusItem[], more: [] as StatusItem[] };
  let extensions = 0;
  for (const x of items) {
    const more = groupOf(x)?.narrow === "more";
    if (more && (narrow || ++extensions > EXTENSION_ITEMS || dropped.has(x.id))) {
      out.more.push(x);
      continue;
    }
    out[x.side].push(x);
  }
  return out;
}

/**
 * The items of the bar in the order the fit drops them: by their group's `drop` rank, each group from
 * its end (the words before the position). An item whose group has no rank is not in it: it never goes.
 */
export function dropOrder(bar: readonly StatusItem[]): StatusItem[] {
  const ranked = bar.flatMap((x, i) => {
    const rank = groupOf(x)?.drop;
    return rank === undefined ? [] : [{ x, rank, i }];
  });
  return ranked.sort((a, b) => a.rank - b.rank || b.i - a.i).map((r) => r.x);
}

/** The room kept beyond a hidden item's width before it shows again, so that it does not come and go (px). */
export const RESHOW_MARGIN = 8;

/**
 * Which items of the bar the fit hides (E2E4f, « priority+ »). `order` is the present items in drop
 * order (the first goes first), `hidden` those hidden now, `widths` each item's width from its last
 * visible layout (an unknown one counts for 0), `deficit` how far the content goes past the bar and
 * `slack` the spacer's width. With a deficit it hides from the front of the order until the deficit is
 * covered, no more; without one it shows items again from the back of the hidden while their width
 * plus {@link RESHOW_MARGIN} fits the slack. The result is a fixed point: fitting it with the widths it
 * produces gives it back. What is not in `order` (the problems, the unsaved text, ⋯) is never hidden.
 */
export function fitStatus(
  order: readonly string[],
  hidden: readonly string[],
  widths: Readonly<Record<string, number>>,
  deficit: number,
  slack: number,
): string[] {
  const out = new Set(order.filter((id) => hidden.includes(id)));
  const width = (id: string) => widths[id] ?? 0;
  if (deficit > 0) {
    let left = deficit;
    for (const id of order) {
      if (left <= 0) break;
      if (out.has(id)) continue;
      out.add(id);
      left -= width(id);
    }
  } else {
    let room = slack;
    for (const id of order.filter((x) => out.has(x)).reverse()) {
      if (width(id) + RESHOW_MARGIN > room) break;
      room -= width(id);
      out.delete(id);
    }
  }
  return order.filter((id) => out.has(id));
}
