<script lang="ts">
import type { NativeViewerProps } from "../../../extensions/context";
import { t } from "../../../i18n";
import ArrivalStanding from "../../../ui/ArrivalStanding.svelte";
import { arrivalRow } from "../../../workspace/arrival";
import { arrivalContent } from "../../../workspace/arrivalText";
import { workspace } from "../../../workspace/workspace.svelte";

/** A picture of the project. Bytes that do not decode as one get the file card's words (ND-7). */
let { path, readImage }: NativeViewerProps = $props();
let src = $state<string | undefined>();
let failed = $state(false);
/** A picture on its way or refused says where it stands (AR-7); read again once it stops being so. */
const coming = $derived(arrivalRow(workspace.arrival, path));
const awaited = $derived(coming !== undefined);

/** The path `src` is the picture of: a new version keeps the old one on screen until it is read. */
let shown: string | undefined;

$effect(() => {
  const p = path;
  void awaited;
  let live = true;
  if (p !== shown) src = undefined;
  shown = p;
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

{#snippet picture()}
  <!-- AR-7, AR-9: what is on its way stands above the picture still here; no live region for a percentage. -->
  {#if coming}<p role={coming.kind === "receiving" ? undefined : "status"}>{arrivalContent(coming)}</p>{/if}
  <img {src} alt={path} onerror={() => (failed = true)} />
{/snippet}

<ArrivalStanding
  name={path}
  row={coming}
  otherwise={t(failed ? "file.unavailable" : "file.loading")}
  children={src && !failed ? picture : undefined}
/>

<style>
  img {
    max-width: 100%;
    max-height: 100%;
    object-fit: contain;
  }
</style>
