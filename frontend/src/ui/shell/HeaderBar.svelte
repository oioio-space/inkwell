<script lang="ts">
import { menuOf } from "../../extensions/commands";
import { t } from "../../i18n";
import { statusLabel } from "../../net/syncLabel";
import type { Status } from "../../workspace/workspace.svelte";
import LocationBar from "../command/LocationBar.svelte";
import LocationMenu from "../command/LocationMenu.svelte";
import { fitStatus } from "../command/status.svelte";
import Icon from "../icons/Icon.svelte";
import PeopleStack from "../PeopleStack.svelte";
import {
  forcedHidden,
  headerExtras,
  headerOrder,
  PEOPLE,
  STATUS_TEXT,
  type WindowState,
} from "./windowState";

/**
 * The header bar (EX0c1): the `header/start` location, then the sync state; the title; the
 * `header/end` location around its fixed widgets (view, ‹people›, document, review, ‹main menu›,
 * today's order);
 * the main menu is the `main` location. Every button is a command of the registry (ADR 0027).
 * It fits its room by priority (E2E4g): what the window cannot hold is hidden in `headerOrder`, each
 * hidden command goes to the top of the main menu, and the status text goes to its dot's `title`.
 */
let {
  title,
  subtitle,
  unsaved = false,
  status,
  sending = 0,
  slow = false,
  me,
  peers,
  windowState: wstate = "wide",
}: {
  title: string;
  /** The file being edited, under the title. */
  subtitle: string;
  /** A dot before the file name: its text is not in the file yet. */
  unsaved?: boolean;
  status: Status;
  /** n of « Envoi en cours (n) »: the connected people who lack some of my changes. */
  sending?: number;
  /** A link has held a message for more than 2 s: « Lien lent » is added. */
  slow?: boolean;
  me: { id: string; name: string };
  peers: string[];
  /** The window state (spec §3.4): `tiny` forces the very narrow header. */
  windowState?: WindowState;
} = $props();

const statusText = $derived(statusLabel(status, sending, slow));
const endItems = $derived(
  menuOf("header/end").flatMap((g) => g.items.map((c) => ({ id: c.id, group: g.group }))),
);
/** What the fit may hide, in its order. */
const order = $derived(headerOrder(endItems));
/** The very narrow header hides its commands whatever the measure; the fit decides the rest. */
const forced = $derived(forcedHidden(wstate, order));
let fitHidden: string[] = $state([]);
const hidden = $derived(new Set([...forced, ...fitHidden]));
const mainIds = $derived(menuOf("main").flatMap((g) => g.items.map((c) => c.id)));
const extras = $derived(
  headerExtras(
    order.filter((id) => hidden.has(id)),
    mainIds,
  ),
);

let bar: HTMLElement | undefined = $state();
let start: HTMLElement | undefined = $state();
let end: HTMLElement | undefined = $state();
/** Each item's width (and the gap after it) from its last visible layout. */
const widths: Record<string, number> = {};
/** The title's floor, `minmax(6em, …)` of the grid: what the title keeps whatever the room (L-6). */
const FLOOR_EM = 6;

/** The id the fit knows a child of the start or end group by. */
const idOf = (c: HTMLElement) => (c.classList.contains("status") ? STATUS_TEXT : c.dataset.cmd);

/**
 * Measures the header and fits it: reruns when the header or any drawn control changes size. What is
 * measured is the groups' drawn children (the groups' own boxes stretch with their columns), the title's
 * floor, the gaps and the padding, so that what shows never depends on the file name.
 */
function refit(el: HTMLElement, groups: HTMLElement[]) {
  const css = getComputedStyle(el);
  const gap = Number.parseFloat(css.columnGap) || 0;
  const pad =
    (Number.parseFloat(css.paddingLeft) || 0) + (Number.parseFloat(css.paddingRight) || 0);
  const floor = FLOOR_EM * (Number.parseFloat(css.fontSize) || 16);
  const shown = new Set<string>();
  let used = 0;
  for (const g of groups) {
    const inner = Number.parseFloat(getComputedStyle(g).columnGap) || 0;
    let n = 0;
    for (const c of g.children as HTMLCollectionOf<HTMLElement>) {
      const w = c.getBoundingClientRect().width;
      if (w <= 0) continue;
      const id = idOf(c);
      used += w + (n++ > 0 ? inner : 0);
      if (id === undefined) continue;
      shown.add(id);
      // The status text hidden keeps its dot: that is not its width.
      if (!(id === STATUS_TEXT && fitHidden.includes(id))) widths[id] = w + inner;
    }
  }
  const need = used + floor + 2 * gap + pad;
  const deficit = Math.max(0, el.scrollWidth - el.clientWidth, need - el.clientWidth);
  const slack = el.clientWidth - need;
  // A command the narrow form forces out frees nothing and is no candidate: its old width is no room made.
  const candidates = order.filter(
    (id) => !forced.includes(id) && (shown.has(id) || fitHidden.includes(id)),
  );
  const next = fitStatus(candidates, fitHidden, widths, deficit, slack);
  if (next.join() !== fitHidden.join()) fitHidden = next;
}

$effect(() => {
  const el = bar;
  const groups = [start, end].filter((g): g is HTMLElement => g !== undefined);
  if (!el || groups.length < 2) return;
  // The fit changes the header's layout: done in the next frame, outside the observer's delivery, or the browser
  // fires « ResizeObserver loop completed with undelivered notifications » (MDN, « Observation errors »; E2E4f2).
  let frame = 0;
  const ro = new ResizeObserver(() => {
    if (frame === 0)
      frame = requestAnimationFrame(() => {
        frame = 0;
        refit(el, groups);
      });
  });
  // The header and what has a box in its groups, observed again whenever those change (a command comes or goes).
  const observe = () => {
    ro.disconnect();
    ro.observe(el);
    for (const g of groups) for (const c of g.children) ro.observe(c);
  };
  const mo = new MutationObserver(observe);
  for (const g of groups) mo.observe(g, { childList: true });
  observe();
  return () => {
    cancelAnimationFrame(frame);
    mo.disconnect();
    ro.disconnect();
  };
});
</script>

<header data-el="header.bar" class="hb" bind:this={bar}>
  <div class="start" bind:this={start}>
    <LocationBar location="header/start" />
    <span data-el="header.status" class="status" data-status={status} data-fit={hidden.has(STATUS_TEXT) ? "hidden" : undefined} role="status">
      <span class="dot" title={statusText}></span><span class={hidden.has(STATUS_TEXT) ? "sr-only" : undefined}>{statusText}</span>
    </span>
  </div>
  <div class="ttl">
    <h1 data-el="header.title" title={title}>{title}</h1>
    <small data-el="header.subtitle" title={subtitle}>{#if unsaved}<span class="unsaved" data-testid="unsaved-dot" role="img" aria-label={t("save.unsaved")} title={t("save.unsaved")}></span>{/if}{subtitle}</small>
  </div>
  <div class="end" bind:this={end}>
    <LocationBar location="header/end" groups={["view"]} {hidden} />
    <PeopleStack {me} {peers} hidden={hidden.has(PEOPLE)} />
    <LocationBar location="header/end" groups={["document", "review"]} {hidden} />
    <LocationMenu location="main" label={t("menu.main")} name={t("menu.main")} {extras}>
      {#snippet trigger()}<Icon name="menu" />{/snippet}
    </LocationMenu>
  </div>
</header>

<style>
  .hb {
    box-sizing: border-box;
    display: grid;
    /* The button groups never shrink below their content; the title takes what is left and ends in an ellipsis,
       whatever the font and the language (UX1-0b2: with `1fr auto 1fr` the groups spilled over a long title). */
    grid-template-columns: minmax(max-content, 1fr) minmax(6em, max-content) minmax(max-content, 1fr);
    align-items: center;
    gap: 6px;
    height: var(--hb-h);
    padding: 0 6px;
    background: var(--headerbar-bg);
    /* Above the files overlay and its scrim, which sit under it in the column, so its popovers stay hit (E2E4g). */
    position: relative;
    z-index: 20;
  }
  /* What the fit hides (E2E4g): a command has no box; the status text keeps speaking (`.sr-only`), only its dot is
     seen. */
  .hb :global([data-fit="hidden"]:not(.status)) {
    display: none;
  }
  .start,
  .end {
    display: flex;
    align-items: center;
    gap: 6px;
    min-width: 0;
  }
  .end {
    justify-content: flex-end;
  }
  .ttl {
    min-width: 0;
    text-align: center;
    line-height: 1.25;
    white-space: nowrap;
  }
  h1,
  small {
    overflow: hidden;
    text-overflow: ellipsis;
  }
  h1 {
    margin: 0;
    font: 700 14.5px/1.25 var(--font-ui);
  }
  small {
    display: block;
    color: var(--fg-dim);
    font-size: 12px;
  }
  .unsaved {
    display: inline-block;
    width: 8px;
    height: 8px;
    margin-inline-end: 6px;
    border-radius: 50%;
    background: var(--fg);
    vertical-align: 0.5px;
  }
  .status {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    padding: 0 8px;
    color: var(--fg-dim);
    font-size: 13px;
    white-space: nowrap;
  }
  .dot {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--fg-dim);
  }
  [data-status="synced"] .dot {
    background: var(--success);
  }
  [data-status="connecting"] .dot,
  [data-status="checking"] .dot {
    background: var(--accent-bg);
    animation: pulse 1.2s ease-in-out infinite;
  }
  [data-status="sending"] .dot {
    background: var(--accent-bg);
  }
  [data-status="behind"] .dot {
    background: var(--warning);
  }
  @keyframes pulse {
    50% {
      opacity: 0.3;
    }
  }
  @media (prefers-reduced-motion: reduce) {
    [data-status="connecting"] .dot,
    [data-status="checking"] .dot {
      animation: none;
    }
  }
</style>
