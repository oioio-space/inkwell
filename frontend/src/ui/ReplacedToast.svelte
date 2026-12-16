<script lang="ts">
import { t } from "../i18n";
import { workspace } from "../workspace/workspace.svelte";
import { openPanel, PANEL } from "./command/panelSelection.svelte";
import Toast from "./Toast.svelte";

/**
 * BN-11: a file replaced outside Inkwell was published as a new version for everyone; BN-13: she went back to an
 * earlier version of a file. The toast says so and offers « Annuler » while it is still that version and for a few
 * seconds (the workspace withdraws the offer). Otherwise, the toast of a binary file (BN-13, BN-14): another person
 * replaced her version (« Versions précédentes » opens them), several of her files at once (« Voir l'activité »),
 * or « Annuler » found the earlier version no longer on this device.
 */
const replaced = $derived(workspace.replaced);
const told = $derived(replaced ? undefined : workspace.blobToast);
/** The one sentence the toast says. */
const message = $derived.by(() => {
  if (replaced)
    return t(replaced.restored ? "files.restored" : "files.replaced", { name: replaced.path });
  switch (told?.kind) {
    case "replacedBy":
      return t("files.replacedBy", { name: told.name, file: told.path });
    case "replacedMany":
      return t("files.replacedMany", { count: told.count });
    case "gone":
      return t("files.versionGone", { name: told.path });
  }
  return undefined;
});
const close = () => workspace.closeBlobToast();

/** « Versions précédentes »: the file opens, with « Relire › Historique » on its versions. */
function versions(path: string) {
  close();
  void workspace.showVersions(path);
}

function activity() {
  close();
  openPanel(PANEL.activity);
}
</script>

{#if message !== undefined}
  <Toast role={told?.kind === "gone" ? "alert" : "status"} life={replaced ? workspace.undoLife : workspace.toastLife} {...told ? { onclose: close } : {}}>
    {message}
    {#snippet actions()}
      {#if replaced}
        <button type="button" data-el="files.undo" class="fb lbl" onclick={() => workspace.undoReplace()}>
          {t("external.undo")}
        </button>
      {:else if told?.kind === "replacedBy"}
        {@const path = told.path}
        <button type="button" data-el="files.versions-toast" class="fb lbl" onclick={() => versions(path)}>
          {t("files.versions")}
        </button>
      {:else if told?.kind === "replacedMany"}
        <button type="button" data-el="files.activity" class="fb lbl" onclick={activity}>
          {t("files.seeActivity")}
        </button>
      {/if}
    {/snippet}
  </Toast>
{/if}
