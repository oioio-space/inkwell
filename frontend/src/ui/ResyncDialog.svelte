<script lang="ts">
import { untrack } from "svelte";
import { t } from "../i18n";
import type { ResyncQuestion } from "../workspace/files.svelte";

/**
 * Asks before lifting a folder's « Ne pas synchroniser » shares its files (FM1A5-3): the folder, how many files
 * and that it cannot be undone. « Annuler » comes first, so it has the focus; Escape says no too.
 */
let { ask }: { ask: ResyncQuestion & { answer(yes: boolean): void } } = $props();

// The question of this dialog, for its whole life (the caller keys it by question): `close` comes in a later task,
// when `ask` may already be the next question, which the answer given here must not reach.
const asked = untrack(() => ask);

let dialog: HTMLDialogElement | undefined = $state();

// Every answer closes the dialog first and is given by `close`: the browser has put the focus back where it was,
// and nothing is left that could fire after the question is gone.

$effect(() => {
  if (dialog && !dialog.open) dialog.showModal();
});
</script>

<dialog
  bind:this={dialog}
  data-el="files.resync-dialog"
  aria-labelledby="resync-title"
  aria-describedby="resync-body"
  onclose={(e) => asked.answer(e.currentTarget.returnValue === "yes")}
>
  <h2 id="resync-title">{t("files.resync.confirm.title", { name: ask.folder })}</h2>
  <p id="resync-body">{t("files.resync.confirm", { count: ask.count })}</p>
  <div class="foot">
    <button type="button" class="btn" data-el="files.resync-cancel" onclick={() => dialog?.close()}>
      {t("people.cancel")}
    </button>
    <button type="button" class="sug" data-el="files.resync-confirm" onclick={() => dialog?.close("yes")}>
      {t("files.resync")}
    </button>
  </div>
</dialog>

<style>
  /* As the question of an accepted invitation (JoinConfirmDialog.svelte). */
  dialog {
    border: 0;
    border-radius: var(--radius);
    padding: 20px;
    background: var(--popover-bg);
    color: var(--fg);
    box-shadow: var(--shadow-popover);
    max-width: min(480px, calc(100vw - 32px));
  }
  /* Forced colours drop the shadow and the background: the dialog keeps an edge. */
  @media (forced-colors: active) {
    dialog {
      border: 1px solid CanvasText;
    }
  }
  dialog::backdrop {
    background: rgb(0 0 6 / 35%);
  }
  h2 {
    margin: 0 0 8px;
    font-size: 17px;
    overflow-wrap: anywhere;
  }
  p {
    margin: 0;
    line-height: 1.45;
  }
  .foot {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    margin-top: 16px;
    min-height: var(--target-min);
    align-items: center;
  }
  .foot :global(.btn),
  .foot :global(.sug) {
    min-height: var(--target-min);
  }
</style>
