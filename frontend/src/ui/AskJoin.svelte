<script lang="ts">
import { Session } from "../../bindings/github.com/oioio-space/inkwell/internal/app/index";
import type {
  JoinResult,
  NearbyPerson,
} from "../../bindings/github.com/oioio-space/inkwell/internal/app/models";
import { t } from "../i18n";
import { errorCode, errorText } from "../i18n/errors";
import { workspace } from "../workspace/workspace.svelte";
import { notice } from "./notice.svelte";
import WordList from "./WordList.svelte";

type State = "idle" | "searching" | "list" | "empty" | "asking" | "stopped" | "cancelled";
let {
  dialogOpen = true,
  asking = $bindable(false),
  name = "",
  onJoined = () => {},
  onClose = () => {},
}: {
  dialogOpen?: boolean;
  /** Whether a request is waiting for its answer: the dialog then puts this card first. */
  asking?: boolean;
  name?: string;
  onJoined?: (result: JoinResult) => void | Promise<void>;
  onClose?: () => void;
} = $props();
let phase = $state<State>("idle");
let nearby = $state<NearbyPerson[]>([]);
let askPeer = $state<string | undefined>();
let words = $state<string[] | undefined>();
let error = $state("");
let askOperation: { cancel?: () => void } | undefined;
let turn = 0;

$effect(() => {
  asking = phase === "asking";
});

$effect(() => {
  if (!dialogOpen && phase === "asking") cancelAsk();
});

async function search() {
  phase = "searching";
  error = "";
  try {
    nearby = (await Session.Nearby()) ?? [];
    phase = nearby.length ? "list" : "empty";
  } catch (e) {
    error = errorText(e);
    phase = "stopped";
  }
}

async function ask(person: NearbyPerson) {
  const myTurn = ++turn;
  phase = "asking";
  workspace.joining = true;
  askPeer = person.peer;
  words = undefined;
  error = "";
  let own: string[];
  let result: JoinResult;
  try {
    own = await Session.OwnWords();
    if (myTurn !== turn) return;
    words = own;
    const operation = Session.Ask(person.peer, name);
    askOperation = operation;
    result = await operation;
  } catch (e) {
    if (myTurn === turn) stop(e);
    return;
  }
  if (myTurn !== turn) return;
  phase = "idle";
  onClose();
  try {
    await onJoined(result);
  } catch {
    workspace.listPending = false;
    workspace.error = t("error.join");
    notice.show(t("error.join"), "alert");
  } finally {
    if (myTurn === turn) {
      askOperation = undefined;
      workspace.joining = false;
    }
  }
}

/** What a row calls the person: the name they chose, else their machine (spec §8.9.1). */
function shownName(person: NearbyPerson): string {
  return person.name || person.machine;
}

/** The person this Ask went to, as the row showed them; empty when the list no longer has them. */
const askedName = $derived.by(() => {
  const person = nearby.find((p) => p.peer === askPeer);
  return person ? shownName(person) : "";
});

/** Ends the current Ask on error e: the reason is shown and the workspace stops waiting. */
function stop(e: unknown) {
  // A silence is told with the name the row showed (the coded error carries none, rule L-9); a refusal keeps its text.
  const shown = askedName;
  error =
    errorCode(e) === "ask-no-answer" && shown
      ? t("join.ask.no-answer", { name: shown })
      : errorText(e);
  phase = "stopped";
  askOperation = undefined;
  workspace.joining = false;
}

function cancelAsk() {
  if (phase !== "asking") return;
  turn++;
  askOperation?.cancel?.();
  askOperation = undefined;
  workspace.joining = false;
  phase = "cancelled";
}
</script>

<section data-el="ask.card" class="boxed card" data-testid="ask-join">
  <h3>{t("share.nearby.title")}</h3>
  {#if phase === "idle" || phase === "empty" || phase === "list" || phase === "stopped" || phase === "cancelled"}
    {#if phase === "empty"}<p>{t("share.nearby.none")}</p>{/if}
    {#if phase === "stopped"}<p data-el="ask.error" class="error" role="alert">{error}</p>{/if}
    {#if phase === "cancelled"}<p data-el="ask.cancelled" role="status">{t("join.ask.cancelled")}</p>{/if}
    {#if phase === "list"}
      <ul class="people">
        {#each nearby as person (person.peer)}
          <li>
            <span>{t("share.nearby.item", { title: person.title, machine: shownName(person) })}</span>
            <button data-el="ask.person" type="button" class="btn" data-testid={`ask-peer-${person.peer}`} onclick={() => void ask(person)}>{t("share.nearby.ask")}</button>
          </li>
        {/each}
      </ul>
    {/if}
    <div class="actions"><button data-el="ask.search" type="button" class="btn" data-testid="ask-search" onclick={() => void search()}>{t("share.nearby.search")}</button></div>
  {:else if phase === "searching"}
    <p data-el="ask.searching" role="status">{t("share.nearby.searching")}</p>
  {:else if phase === "asking"}
    <p data-el="ask.sent" role="status">{t("join.ask.sent", { machine: askedName })}</p>
    <div class="words">
      <h4>{t("join.ask.words")}</h4>
      <WordList words={words ?? ["…"]} testid="own-words" />
    </div>
    <p>{t("join.ask.next")}</p>
    <ul class="people">
      {#each nearby as person (person.peer)}
        <li>
          <span>{t("share.nearby.item", { title: person.title, machine: shownName(person) })}</span>
          <button data-el="ask.person-waiting" type="button" class="btn" disabled data-testid={`ask-peer-${person.peer}`}>{t("share.nearby.ask")}</button>
        </li>
      {/each}
    </ul>
    <div class="actions"><button data-el="ask.cancel" type="button" class="btn" data-testid="ask-cancel" onclick={cancelAsk}>{t("join.ask.cancel")}</button></div>
  {/if}
</section>

<style>
  h3, h4, p { margin: 0; }
  h3, h4 { font: 600 14px/1.4 var(--font-ui); }
  /* The card's children are its rows (.boxed > *): a list sits inside one, never directly in the card. */
  .words { justify-content: space-between; }
  .actions { justify-content: flex-end; }
  .people { display: grid; margin: 0; padding: 0; list-style: none; }
  .people li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); min-height: var(--target-min); padding: var(--space-2) var(--space-3); }
  .people li + li { box-shadow: inset 0 1px var(--card-shade); }
  .error { color: var(--warning); }
</style>
