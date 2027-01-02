<script lang="ts">
import { untrack } from "svelte";
import { t } from "../i18n";

/**
 * Asks before an act that cannot be undone (design spec §4.9): a question, one sentence on what follows, and the verb.
 * « Annuler » comes first, so it has the focus; Escape says no too.
 *
 * @param el the name of the question, before « -dialog », « -cancel » and « -confirm ».
 * @param danger whether the act destroys something.
 */
let {
  el,
  title,
  body,
  verb,
  danger = false,
  answer,
}: {
  el: string;
  title: string;
  body: string;
  verb: string;
  danger?: boolean;
  answer: (yes: boolean) => void;
} = $props();

// The answer of the question first asked, for the dialog's whole life: `close` comes in a later task, when `answer`
// may already be another question's. A caller whose question can change while it is open keys the dialog by question.
const answered = untrack(() => answer);

const uid = $props.id();
let dialog: HTMLDialogElement | undefined = $state();

// Every answer closes the dialog first and is given by `close`: the browser has put the focus back where it was,
// and nothing is left that could fire after the question is gone.

$effect(() => {
  if (dialog && !dialog.open) dialog.showModal();
});
</script>

<dialog
  bind:this={dialog}
  data-el={`${el}-dialog`}
  aria-labelledby={`${uid}-title`}
  aria-describedby={`${uid}-body`}
  onclose={(e) => answered(e.currentTarget.returnValue === "yes")}
>
  <h2 id={`${uid}-title`}>{title}</h2>
  <p id={`${uid}-body`}>{body}</p>
  <div class="foot">
    <button type="button" class="btn" data-el={`${el}-cancel`} onclick={() => dialog?.close()}>
      {t("people.cancel")}
    </button>
    <button
      type="button"
      class={danger ? "btn danger" : "sug"}
      data-el={`${el}-confirm`}
      onclick={() => dialog?.close("yes")}
    >
      {verb}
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
  .foot button {
    min-height: var(--target-min);
  }
  /* As « Suspendre » (people/PeopleDialog.svelte): the act destroys something. */
  .danger {
    background: var(--error);
    color: light-dark(#fff, #1e1e1e);
  }
  .danger:hover {
    background: color-mix(in srgb, var(--error) 88%, #000);
  }
</style>
