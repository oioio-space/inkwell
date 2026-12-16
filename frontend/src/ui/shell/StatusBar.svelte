<script lang="ts">
import type { EditorState } from "@codemirror/state";
import type { Lang } from "../../editor/format";
import { statusOf } from "../../extensions/commands";
import { t } from "../../i18n";
import type { Diagnostic } from "../../preview/protocol";
import type { FileInfo } from "../../store/files";
import type { Status } from "../../workspace/workspace.svelte";
import StatusMore from "../command/StatusMore.svelte";
import StatusSlot from "../command/StatusSlot.svelte";
import { dropOrder, fitStatus, type StatusBarProps, statusLayout } from "../command/status.svelte";

/**
 * The status bar: the `status` point of the registry (EX0c1). On the left the problems, then who
 * is here (the problems come first so that nothing before them changes their x, E2E4d); on the
 * right, by their groups' fixed order, the page of the preview, the unsaved text,
 * the caret, the words, the zoom, the encoding and the language, then the extensions' items
 * (3 at most, the rest in ⋯). What shows is each item's `when` on the live context.
 */
let {
  lang,
  status,
  peerCount,
  editorState,
  info,
  onProblem = () => {},
  problemsNav = false,
  unsaved = false,
}: {
  lang: Lang | undefined;
  status: Status;
  peerCount: number;
  editorState: EditorState | undefined;
  info: FileInfo | undefined;
  onProblem?: (d: Diagnostic) => void;
  problemsNav?: boolean;
  unsaved?: boolean;
} = $props();

let width = $state(1200);
const bar: StatusBarProps = $derived({
  lang,
  status,
  peerCount,
  editorState,
  info,
  onProblem,
  problemsNav,
  unsaved,
});
/** Squeezed by the side panels (640 px or less), the extensions' items go to ⋯ (L-4). */
const narrow = $derived(width <= 640);
/** What the fit may drop, in its order (E2E4f, priority+; the ranks are the manifest's `drop`). */
const order = $derived.by(() => {
  const bar = statusLayout(statusOf(), narrow);
  return dropOrder([...bar.start, ...bar.end]).map((x) => x.id);
});
/** The items the fit hides now: a dropped extension item goes to ⋯, a dropped built-in stays in its slot, hidden. */
let fitHidden: string[] = $state([]);
const dropped = $derived(new Set(fitHidden));
const layout = $derived(statusLayout(statusOf(), narrow, dropped));

let barEl: HTMLElement | undefined = $state();
/** Each item's width (and the gap after it) from its last visible layout. */
const widths: Record<string, number> = {};

/**
 * Measures the bar and fits it: reruns when the bar or any item changes size. `pad` is the bar's end
 * padding and `gap` the space between items, read once.
 */
function refit(el: HTMLElement, pad: number, gap: number) {
  const bar = el.getBoundingClientRect();
  let right = 0;
  /** The items drawn now: only they, or those the fit hid itself, can make room. */
  const shown = new Set<string>();
  for (const c of el.children as HTMLCollectionOf<HTMLElement>) {
    if (c.classList.contains("sp")) continue;
    const id = c.dataset.statusItem;
    if (id === undefined) {
      right = Math.max(right, c.getBoundingClientRect().right);
      continue;
    }
    // The slot has no box of its own: its width is that of its children together (a zoom has three).
    let left = Number.POSITIVE_INFINITY;
    let end = Number.NEGATIVE_INFINITY;
    for (const x of c.children) {
      const box = x.getBoundingClientRect();
      if (box.width <= 0) continue;
      left = Math.min(left, box.left);
      end = Math.max(end, box.right);
    }
    if (end <= left) continue;
    shown.add(id);
    widths[id] = end - left + gap;
    right = Math.max(right, end);
  }
  const deficit = Math.max(0, right + pad - bar.right);
  const slack = el.querySelector<HTMLElement>(":scope > .sp")?.getBoundingClientRect().width ?? 0;
  // An item another rule already hides (the narrow form, an empty slot) frees nothing: counting its old width
  // would take the deficit for covered while the bar still overflows (UX-E2E4f-2).
  const candidates = order.filter((id) => shown.has(id) || fitHidden.includes(id));
  const next = fitStatus(candidates, fitHidden, widths, deficit, slack);
  if (next.join() !== fitHidden.join()) fitHidden = next;
}

$effect(() => {
  const el = barEl;
  if (!el) return;
  const style = getComputedStyle(el);
  const pad = Number.parseFloat(style.paddingRight) || 0;
  const gap = Number.parseFloat(style.columnGap) || 0;
  // The fit changes the bar's layout: done in the next frame, outside the observer's delivery, or the browser
  // fires « ResizeObserver loop completed with undelivered notifications » (MDN, « Observation errors »; E2E4f2).
  let frame = 0;
  const ro = new ResizeObserver(() => {
    if (frame === 0)
      frame = requestAnimationFrame(() => {
        frame = 0;
        refit(el, pad, gap);
      });
  });
  // The bar and what has a box in it: a slot wrapper has none (`display: contents`), its children do.
  // Observed again whenever the bar's tree changes (an item comes or goes, a slot's content is replaced).
  const observe = () => {
    ro.disconnect();
    ro.observe(el);
    for (const c of el.children) {
      if (c.classList.contains("sp")) continue;
      if (c.hasAttribute("data-status-item")) for (const x of c.children) ro.observe(x);
      else ro.observe(c);
    }
  };
  const mo = new MutationObserver(observe);
  mo.observe(el, { childList: true, subtree: true });
  observe();
  return () => {
    cancelAnimationFrame(frame);
    mo.disconnect();
    ro.disconnect();
  };
});
</script>

<footer data-el="status.bar" class="bot" aria-label={t("status.bar")} bind:clientWidth={width} bind:this={barEl}>
  {#each layout.start as item (item.id)}<StatusSlot {item} {bar} fitHidden={dropped.has(item.id)} />{/each}
  <span class="sp"></span>
  {#each layout.end as item (item.id)}<StatusSlot {item} {bar} fitHidden={dropped.has(item.id)} />{/each}
  {#if layout.more.length > 0}<StatusMore items={layout.more} />{/if}
</footer>

<style>
  .bot {
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 2px;
    height: 36px;
    padding: 0 6px;
    background: var(--headerbar-bg);
    box-shadow: 0 -1px var(--shade);
    color: var(--fg-dim);
    font-size: 12.5px;
    position: relative;
    z-index: 2;
    white-space: nowrap;
  }
  .bot :global(.fb) {
    height: 28px;
    padding: 0 10px;
    color: var(--fg);
    font-variant-numeric: tabular-nums;
    opacity: 0.8;
  }
  .bot :global(.fb.encoding),
  .bot :global(.fb.unsaved) {
    opacity: 1;
  }
  .bot :global(.fb.unsaved) {
    display: inline-flex;
    align-items: center;
    font-weight: 700;
  }
  /* Items never shrink: a bar short of room reads as a deficit the fit answers, not as an overlap (E2E4f). */
  .bot > :global(*),
  .bot :global([data-status-item] > *) {
    flex-shrink: 0;
  }
  /* What the fit hides: its slot's content has no box. */
  .bot :global([data-fit="hidden"] > *) {
    display: none;
  }
  .sp {
    flex: 1;
  }
  /* Each group's narrow-width rule (manifest.ts STATUS). In a narrow window the tick says it:
     the words come back with the room. */
  @media (max-width: 900px) {
    .bot :global([data-narrow="text"] .ptext) {
      display: none;
    }
    /* …and the width it reserves goes with them (ST-3 before ST-4: the tick alone is the narrow form). */
    .bot :global([data-narrow="text"] [data-reserve]::after) {
      content: none;
    }
  }
  /* Squeezed by the side panels, the bar keeps what matters: the rest would overlap. A squeezed bar
     is as short of room as a narrow window's, so the narrow form above holds there too (E2E4d: the
     problems counter's reserved width overlapped the caret and the words, panel open). */
  @container (max-width: 640px) {
    .bot :global([data-narrow="hide"] > *) {
      display: none;
    }
    .bot :global([data-narrow="text"] .ptext) {
      display: none;
    }
    .bot :global([data-narrow="text"] [data-reserve]::after) {
      content: none;
    }
  }
</style>
