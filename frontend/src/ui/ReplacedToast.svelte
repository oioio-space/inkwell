<script lang="ts">
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import Toast from "./Toast.svelte";

/**
 * BN-11: a file replaced outside Inkwell was published as a new version for everyone. The toast says so and offers
 * « Annuler » while it is still her version and for a few seconds (the workspace withdraws the offer).
 */
const replaced = $derived(workspace.replaced);
</script>

{#if replaced}
  <Toast role="status">
    {t("files.replaced", { name: replaced.path })}
    {#snippet actions()}
      <button type="button" data-el="files.undo" class="fb lbl" onclick={() => workspace.undoReplace()}>
        {t("external.undo")}
      </button>
    {/snippet}
  </Toast>
{/if}
