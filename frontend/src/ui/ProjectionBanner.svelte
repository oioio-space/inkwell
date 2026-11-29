<script lang="ts">
import { t } from "../i18n";
import { codeText } from "../i18n/errors";
import { workspace } from "../workspace/workspace.svelte";
import Banner from "./Banner.svelte";
</script>

{#if workspace.projectionFailed}
  <Banner tone="warning" role="alert">
    {workspace.projectionReason
      ? t("projection.failed.reason", { reason: codeText(workspace.projectionReason) })
      : t("projection.failed")}
  </Banner>
{/if}
