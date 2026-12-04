<script lang="ts">
import { t } from "../i18n";
import { codeText } from "../i18n/errors";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";

// The disk cannot be written: critical for the writing in progress (L-8), shown by the banner host.
useBanner("projection", "critical", () =>
  workspace.projectionFailed
    ? {
        text: workspace.projectionReason
          ? t("projection.failed.reason", { reason: codeText(workspace.projectionReason) })
          : t("projection.failed"),
        tone: "warning",
      }
    : null,
);
</script>
