<script lang="ts">
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type { JoinRequest } from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { t } from "../i18n";
import { errorCode, errorText } from "../i18n/errors";
import { inviteRequests } from "./inviteRequests.svelte";
import WordList from "./WordList.svelte";

/** The requests still waiting: one that has an outcome is replaced by it; one whose answer failed keeps its row. */
const waiting = $derived(
  inviteRequests.rows.filter(
    (row) => !inviteRequests.outcomes.some((o) => o.id === row.id && !o.alert),
  ),
);
const polite = $derived(inviteRequests.outcomes.filter((o) => !o.alert));
let answering = $state<number | undefined>();

async function answer(
  event: MouseEvent,
  request: JoinRequest,
  decision: "refuse" | "reader" | "writer",
) {
  if (answering !== undefined) return;
  answering = request.id;
  inviteRequests.unsay(request.id);
  try {
    const row = (event.currentTarget as HTMLElement).closest("li[data-request-id]");
    const shown = [...(row?.querySelectorAll("[data-testid^='request-words-'] li") ?? [])].map(
      (word) => word.textContent ?? "",
    ) as [string, string, string, string];
    await Session.Answer(request.id, decision, shown);
    const key = decision === "refuse" ? "share.request.declined" : "share.request.accepted";
    inviteRequests.say(request.id, () => t(key, { name: request.name }));
  } catch (e) {
    if (errorCode(e) === "request-gone") {
      inviteRequests.remove(request.id);
      inviteRequests.say(request.id, () => t("share.request.gone"));
    } else {
      inviteRequests.say(request.id, () => errorText(e), true);
    }
  } finally {
    answering = undefined;
  }
}
</script>

{#if inviteRequests.visible}
  <section data-el="requests.card" class="boxed card" data-testid="join-requests">
    <h3>{t("share.requests.title")}</h3>
    <ul>
      {#each waiting as request (request.id)}
        <li data-request-id={request.id}>
          <p>{t("share.request.who", { name: request.name })}</p>
          <p>{t("share.request.compare", { name: request.name })}</p>
          <div class="words">
            <h4>{t("share.request.words", { name: request.name })}</h4>
            <WordList words={request.words} testid={`request-words-${request.id}`} />
          </div>
          <div class="actions">
            <button data-el="requests.refuse" type="button" class="btn" disabled={answering !== undefined} data-testid={`refuse-${request.id}`} onclick={(event) => void answer(event, request, "refuse")}>{t("share.request.refuse")}</button>
            <button data-el="requests.reader" type="button" class="btn" disabled={answering !== undefined} data-testid={`reader-${request.id}`} onclick={(event) => void answer(event, request, "reader")}>{t("share.request.reader")}</button>
            <button data-el="requests.writer" type="button" class="btn" disabled={answering !== undefined} data-testid={`writer-${request.id}`} onclick={(event) => void answer(event, request, "writer")}>{t("share.request.writer")}</button>
          </div>
          {#each inviteRequests.outcomes.filter((o) => o.alert && o.id === request.id) as failure (failure.id)}
            <p data-el="requests.failure" role="alert" class="error">{failure.text()}</p>
          {/each}
        </li>
      {/each}
    </ul>
    <!-- The answer to a request replaces its row: a toast would be under this dialog. -->
    <div data-el="requests.outcomes" class="outcomes" aria-live="polite">
      {#each polite as outcome (outcome.id)}
        <p>{outcome.text()}</p>
      {/each}
    </div>
  </section>
{/if}

<style>
  h3, h4, p { margin: 0; }
  h3, h4 { font: 600 14px/1.4 var(--font-ui); }
  /* The card's children are its rows (.boxed > *): the list and its rows carry the same padding as theirs. */
  ul { display: grid; margin: 0; padding: 0; list-style: none; }
  ul > li { display: grid; }
  ul > li + li { box-shadow: inset 0 1px var(--card-shade); }
  li > * { padding: var(--space-2) var(--space-3); }
  .outcomes { display: grid; min-height: 0; padding: 0; }
  .outcomes > p { padding: var(--space-2) var(--space-3); }
  .outcomes:empty { display: none; }
  .error { color: var(--warning); }
  .words { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); }
  .actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); }
</style>
