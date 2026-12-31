<script lang="ts">
import type { NativeViewerProps } from "../../../extensions/context";
import { t } from "../../../i18n";
import ArrivalStanding from "../../../ui/ArrivalStanding.svelte";
import { arrivalRow } from "../../../workspace/arrival";
import { workspace } from "../../../workspace/workspace.svelte";

/**
 * The file card: what shows a file no other viewer can, its name and why there is no preview; for a file on its way or
 * refused, where it stands (AR-7).
 */
let { opening, path, failed, large }: NativeViewerProps = $props();
const coming = $derived(arrivalRow(workspace.arrival, path));
const why = $derived(
  failed ? "file.unavailable" : opening.notice && !large ? "file.notText" : "file.info",
);
</script>

<ArrivalStanding name={path} row={coming} otherwise={t(why)} />
