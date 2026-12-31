<script lang="ts">
import { t } from "../i18n";
import { byteSize } from "../i18n/bytes";
import { arrivalQuestion } from "../workspace/arrival";
import { workspace } from "../workspace/workspace.svelte";
import { useBanner } from "./banners/banners.svelte";
import { focusContent } from "./focusContent";

/** Where she was before she went to the banner. */
let before: HTMLElement | undefined;

function seen({ target }: FocusEvent) {
  if (!(target instanceof HTMLElement)) return;
  if (!target.closest('[data-el^="banner"], [data-el="status.arrival"]')) before = target;
}

/** An answer closes the banner under her focus: it goes back to where she was, never to the page (AR-8). */
function back() {
  before?.focus();
  // Gone from the page or hidden (a closed side), it takes nothing: to the content then.
  if (!before || document.activeElement !== before) focusContent();
}

/** « Plus tard »: the focus goes to the status item that brings the question back. */
function later() {
  // The item is there already: the question and it say the same pause.
  const item = document.querySelector<HTMLElement>('button[data-el="status.arrival"]');
  item?.focus();
  if (!item || document.activeElement !== item) back();
  workspace.quotaLater = true;
}

// PRJ-11: the files over the project's quota wait for an answer, a question in L-8's order (AR-8).
useBanner("quota", "question", () => {
  const question = arrivalQuestion(workspace.arrival, workspace.quotaLater);
  if (!question) return null;
  return {
    text: t("quota.banner", { limit: byteSize(question.limit) }),
    actions: [
      {
        label: t("quota.receive"),
        suggested: true,
        run: () => {
          back();
          return workspace.receiveRest();
        },
      },
      { label: t("quota.later"), run: later },
    ],
  };
});
</script>

<svelte:document onfocusin={seen} />
