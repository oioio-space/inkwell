<script lang="ts">
import { t } from "../../../../i18n";
import { byteSize } from "../../../../i18n/bytes";
import { type ArrivalBar, arrivalBar } from "../../../../workspace/arrival";
import { workspace } from "../../../../workspace/workspace.svelte";

/**
 * The files on their way or not received (AR-5, AR-10): one item, there only while there is something to say. Its
 * words are not announced as they change (AR-9). A pause opens the quota question again (AR-8).
 */
const item = $derived(arrivalBar(workspace.arrival));

function words(bar: Exclude<ArrivalBar, { kind: "paused" }>): string {
  switch (bar.kind) {
    case "receiving":
      return t("status.arrival", {
        stored: bar.stored,
        files: bar.files,
        size: byteSize(bar.bytes),
      });
    case "waiting":
      return t("status.arrival.waiting", { count: bar.count });
    case "failed":
      return t("status.arrival.failed");
    case "notReceived":
      return t("status.arrival.notReceived", { count: bar.count });
  }
}
</script>

{#if item?.kind === "paused"}
  <button type="button" class="fb" data-el="status.arrival" onclick={() => (workspace.quotaLater = false)}>
    {t("status.arrival.paused", { count: item.count, size: byteSize(item.bytes) })}
  </button>
{:else if item}
  <span class="fb" data-el="status.arrival">{words(item)}</span>
{/if}
