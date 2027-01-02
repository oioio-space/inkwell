<script lang="ts">
import { t } from "../i18n";
import type { ResyncQuestion } from "../workspace/files.svelte";
import ConfirmDialog from "./ConfirmDialog.svelte";

/**
 * Asks before lifting a folder's « Ne pas synchroniser » shares its files (FM1A5-3): the folder, how many files
 * and that it cannot be undone.
 */
let { ask }: { ask: ResyncQuestion & { answer(yes: boolean): void } } = $props();
</script>

<ConfirmDialog
  el="files.resync"
  title={t("files.resync.confirm.title", { name: ask.folder })}
  body={t("files.resync.confirm", { count: ask.count })}
  verb={t("files.resync")}
  answer={ask.answer}
/>
