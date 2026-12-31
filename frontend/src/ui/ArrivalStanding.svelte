<script lang="ts">
import type { ArrivalRow } from "../workspace/arrival";
import { arrivalContent } from "../workspace/arrivalText";

/**
 * The view of a file that has no content to show (AR-7): its name, then where it stands, or `otherwise` when nothing
 * of it is coming.
 */
let {
  row,
  name,
  otherwise = "",
}: { row?: ArrivalRow | undefined; name: string; otherwise?: string } = $props();
const text = $derived(row ? arrivalContent(row) : otherwise);
</script>

<!-- AR-9: a percentage changes up to 4 times a second, so no live region while it is shown. -->
<div class="file-view" tabindex="-1" data-el="file.view" role={row?.kind === "receiving" ? undefined : "status"}>
  <h2>{name}</h2>
  <p>{text}</p>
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
