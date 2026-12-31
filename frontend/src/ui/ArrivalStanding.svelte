<script lang="ts">
import type { Snippet } from "svelte";
import type { ArrivalRow } from "../workspace/arrival";
import { arrivalContent } from "../workspace/arrivalText";

/**
 * The view of a file that may have no content to show (AR-7): its name, then where it stands, or `otherwise` when
 * nothing of it is coming; `children`, its content, once there is some. One element for all of these, so that the
 * keyboard focus stays on it when the content arrives.
 */
let {
  row,
  name,
  otherwise = "",
  children,
}: {
  row?: ArrivalRow | undefined;
  name: string;
  otherwise?: string;
  children?: Snippet | undefined;
} = $props();
const text = $derived(row ? arrivalContent(row) : otherwise);
</script>

<!-- AR-9: a percentage changes up to 4 times a second, so no live region while it is shown. -->
<div
  class="file-view"
  tabindex="-1"
  data-el="file.view"
  role={children || row?.kind === "receiving" ? undefined : "status"}
>
  {#if children}
    {@render children()}
  {:else}
    <h2>{name}</h2>
    <p>{text}</p>
  {/if}
</div>

<style>
  .file-view {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 24px;
    color: var(--fg-dim);
    background: var(--view-bg);
  }
</style>
