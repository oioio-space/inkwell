<script lang="ts">
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";

// A sealed project blocks writing: one of the states the banner host lists (L-8).
useBanner("sealed", "blocking", () =>
  workspace.sealed ? { text: t("sealed.message"), tone: "warning" } : null,
);
</script>
