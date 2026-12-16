<script lang="ts">
import type { Snippet } from "svelte";
import { t } from "../i18n";
import Icon from "./icons/Icon.svelte";
import type { ToastLife } from "./toastLife";

/**
 * An AdwToast: a dark pill at the bottom of the window with one sentence and its actions.
 * `role="alert"` interrupts a screen reader (something needs an answer); "status" waits its turn.
 */
let {
  role = "status",
  children,
  actions,
  onclose,
  life,
}: {
  role?: "alert" | "status";
  children: Snippet;
  actions?: Snippet;
  /** Shows the close button when given. */
  onclose?: () => void;
  /**
   * How long the toast lives. While the pointer is on it or the focus is inside it, the toast holds this life, and
   * lets go when both end (AdwToast: it cannot disappear while hovered or focused).
   */
  life?: ToastLife | undefined;
} = $props();

let root = $state<HTMLElement>();
let hovered = $state(false);
let focused = $state(false);
const kept = $derived(hovered || focused);

// One hold per life while kept; a new life under a kept toast is held, the old one released, and so is the last at unmount.
$effect(() => {
  const l = life;
  if (!l || !kept) return;
  l.hold();
  return () => l.release();
});

// WebKit fires no focusout when the focused element is removed (MDN « blur »; WebKit bug 243749): a button that goes
// while the toast stays (« Annuler » withdrawn) would keep the toast held for good. Any change inside it checks the focus.
$effect(() => {
  const el = root;
  if (!el) return;
  const watch = new MutationObserver(() => {
    if (!el.contains(document.activeElement)) focused = false;
  });
  watch.observe(el, { childList: true, subtree: true });
  return () => watch.disconnect();
});

/** Whether `e` moves the focus between the toast and the rest of the page (not from one of its buttons to another). */
const leaves = (e: FocusEvent) =>
  !(e.currentTarget as Element).contains(e.relatedTarget as Node | null);
</script>

<!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
<div
  class="toast"
  bind:this={root}
  {role}
  onpointerenter={() => (hovered = true)}
  onpointerleave={() => (hovered = false)}
  onfocusin={(e) => {
    if (leaves(e)) focused = true;
  }}
  onfocusout={(e) => {
    if (leaves(e)) focused = false;
  }}
>
  <span class="msg">{@render children()}</span>
  {#if actions}{@render actions()}{/if}
  {#if onclose}
    <button type="button" class="fb dismiss" aria-label={t("toast.close")} onclick={onclose}>
      <Icon name="close" size={12} />
    </button>
  {/if}
</div>

<style>
  .toast {
    position: fixed;
    inset-block-end: 56px;
    inset-inline: 0;
    z-index: 40;
    margin-inline: auto;
    width: fit-content;
    max-width: calc(100vw - 32px);
    box-sizing: border-box;
    display: flex;
    align-items: center;
    gap: 6px;
    padding: 6px 6px 6px 18px;
    border-radius: 999px;
    background: rgb(0 0 6 / 84%);
    color: #fff;
    box-shadow: 0 4px 16px rgb(0 0 6 / 25%);
  }
  .msg {
    margin-inline-end: 6px;
  }
  .toast :global(.fb) {
    height: 32px;
    padding: 0 12px;
    color: #fff;
    font-weight: 700;
  }
  .toast :global(.fb:hover:not(:disabled)) {
    background: rgb(255 255 255 / 14%);
  }
  .toast :global(.fb.dismiss) {
    min-width: 32px;
    padding: 0;
    border-radius: 50%;
  }
</style>
