<script lang="ts">
import type { NativeViewerProps } from "../../../extensions/context";
import { t } from "../../../i18n";
import ArrivalStanding from "../../../ui/ArrivalStanding.svelte";
import { arrivalRow } from "../../../workspace/arrival";
import { workspace } from "../../../workspace/workspace.svelte";

/** A picture of the project. Bytes that do not decode as one get the file card's words (ND-7). */
let { path, readImage }: NativeViewerProps = $props();
let src = $state<string | undefined>();
let failed = $state(false);
/** A picture on its way or refused says where it stands (AR-7); read again once it stops being so. */
const coming = $derived(arrivalRow(workspace.arrival, path));
const awaited = $derived(coming !== undefined);

$effect(() => {
  const p = path;
  void awaited;
  let live = true;
  src = undefined;
  failed = false;
  void readImage(p).then((url) => {
    if (!live) return;
    if (url) src = url;
    else failed = true;
  });
  return () => {
    live = false;
  };
});
</script>

{#if failed || (coming && !src)}
  <ArrivalStanding name={path} row={coming} otherwise={t("file.unavailable")} />
{:else if src}
  <div class="file-view" tabindex="-1"><img {src} alt={path} onerror={() => (failed = true)} /></div>
{:else}
  <ArrivalStanding name={path} otherwise={t("file.loading")} />
{/if}

<style>
  .file-view {
    flex: 1;
    min-height: 0;
    overflow: auto;
    padding: 24px;
    color: var(--fg-dim);
    background: var(--view-bg);
  }
  .file-view img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
</style>
