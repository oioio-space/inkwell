<script lang="ts">
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";

// A large file still edits, but others' changes may arrive late: information for the banner host.
useBanner("largeFile", "information", () =>
  workspace.tier === "large" && !workspace.big ? { text: t("limit.slow") } : null,
);
</script>
