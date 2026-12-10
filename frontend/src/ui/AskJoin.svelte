<script lang="ts">
import { parseEntry } from "@inkwell/protocol";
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

type State =
  | "idle"
  | "searching"
  | "list"
  | "empty"
  | "verify"
  | "asking"
  | "stopped"
  | "cancelled";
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
/** What the person typed from the screen of the device they reached: the four words of the host (spec §8.9.6, AV-2). */
let entry = $state("");
/** What the typed words are read as, shown before « Send »; the device that sends decides, by the same rule. */
const reading = $derived(parseEntry(entry));
/** Whether the field was left once: a word that is not one of the list is told then, not while it is being typed. */
let left = $state(false);
/** Whether Enter was pressed on an entry that does not read as four words: what is missing is then told. */
let tried = $state(false);
/** The person asked, as their row named them when they were chosen: the name stays when the list is searched again. */
let askedName = $state("");
/** Why the last request was not sent: the words are not the connected device's (the entry is kept to be corrected). */
let verifyError = $state("");
let entryField = $state<HTMLInputElement | undefined>();
let askOperation: { cancel?: () => void } | undefined;
let turn = 0;

$effect(() => {
  asking = phase === "asking";
});

$effect(() => {
  if (!dialogOpen && (phase === "asking" || phase === "verify")) cancelAsk();
});

$effect(() => {
  if (phase === "verify") entryField?.focus();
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

/** The person is chosen: before anything is sent, they type the four words the host reads from its screen. */
function choose(person: NearbyPerson) {
  askPeer = person.peer;
  askedName = shownName(person);
  entry = "";
  left = false;
  tried = false;
  verifyError = "";
  error = "";
  phase = "verify";
}

/** Sends the request to the person chosen, once the entry reads as four words. */
function send() {
  if (!reading.ok) {
    tried = true;
    left = true;
    return;
  }
  if (askPeer) void ask(askPeer);
}

/** Leaves the verification: nothing was sent. */
function leaveVerify() {
  entry = "";
  phase = nearby.length ? "list" : "idle";
}

async function ask(peer: string) {
  const myTurn = ++turn;
  phase = "asking";
  workspace.joining = true;
  askPeer = peer;
  words = undefined;
  error = "";
  verifyError = "";
  let own: string[];
  let result: JoinResult;
  try {
    own = await Session.OwnWords();
    if (myTurn !== turn) return;
    words = own;
    const operation = Session.Ask(peer, name, entry);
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

/** Ends the current Ask on error e: the reason is shown and the workspace stops waiting. */
function stop(e: unknown) {
  // A silence is told with the name the row showed (the coded error carries none, rule L-9); a refusal keeps its text.
  const shown = askedName;
  askOperation = undefined;
  workspace.joining = false;
  const code = errorCode(e);
  if (code === "ask-words-differ" || code === "ask-words-illegible") {
    // The words are wrong, not the connection: back to the field, the entry kept, nothing was sent.
    verifyError =
      code === "ask-words-differ" ? t("join.verify.differ", { name: shown }) : errorText(e);
    phase = "verify";
    return;
  }
  error =
    code === "ask-no-answer" && shown ? t("join.ask.no-answer", { name: shown }) : errorText(e);
  phase = "stopped";
}

function cancelAsk() {
  if (phase === "verify") {
    leaveVerify();
    return;
  }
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
            <button data-el="ask.person" type="button" class="btn" data-testid={`ask-peer-${person.peer}`} onclick={() => choose(person)}>{t("share.nearby.ask")}</button>
          </li>
        {/each}
      </ul>
    {/if}
    <div class="actions"><button data-el="ask.search" type="button" class="btn" data-testid="ask-search" onclick={() => void search()}>{t("share.nearby.search")}</button></div>
  {:else if phase === "searching"}
    <p data-el="ask.searching" role="status">{t("share.nearby.searching")}</p>
  {:else if phase === "verify"}
    <div class="stack">
      <h4>{t("join.verify.title", { name: askedName })}</h4>
      <p>{t("join.verify.help", { name: askedName })}</p>
    </div>
    <label class="entry">
      <span>{t("join.verify.label")}</span>
      <input data-el="ask.entry" class="field" data-testid="ask-entry" bind:this={entryField} bind:value={entry}
        spellcheck="false" autocomplete="off" autocapitalize="none" aria-describedby="ask-entry-feedback"
        aria-invalid={verifyError !== "" || (left && !reading.ok && reading.cause !== "count")}
        oninput={() => (verifyError = "")} onblur={() => (left = true)}
        onkeydown={(e) => { if (e.key === "Enter") send(); }} />
    </label>
    <div data-el="ask.feedback" id="ask-entry-feedback" class="stack" data-testid="ask-feedback" aria-live="polite">
      {#if reading.words.length}<p data-el="ask.read" data-testid="ask-reading">{t("join.verify.read", { words: reading.words.join(" ") })}</p>{/if}
      {#if tried && !reading.ok && reading.cause === "count"}<p data-el="ask.count" class="error" data-testid="ask-count">{t("join.verify.count", { read: reading.words.length })}</p>{/if}
      {#if left && !reading.ok && reading.word !== undefined}<p data-el="ask.not-a-word" class="error" data-testid="ask-not-a-word">{t("join.verify.notAWord", { word: reading.word, name: askedName })}</p>{/if}
      {#if verifyError}<p data-el="ask.differ" class="error" role="alert" data-testid="ask-differ">{verifyError}</p>{/if}
    </div>
    <div class="actions">
      <button data-el="ask.verify-cancel" type="button" class="btn" data-testid="ask-verify-cancel" onclick={leaveVerify}>{t("join.verify.cancel")}</button>
      <button data-el="ask.send" type="button" class="sug" data-testid="ask-send" disabled={!reading.ok} onclick={send}>{t("join.verify.send")}</button>
    </div>
  {:else if phase === "asking"}
    <p data-el="ask.sent" role="status">{t("join.ask.sent", { machine: askedName })}</p>
    <WordList title={t("join.ask.words")} words={words ?? ["…"]} testid="own-words" />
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
  .stack { display: grid; gap: var(--space-1); }
  .stack:empty { display: none; }
  .entry { justify-content: space-between; }
  .actions { justify-content: flex-end; }
  .people { display: grid; margin: 0; padding: 0; list-style: none; }
  .people li { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); min-height: var(--target-min); padding: var(--space-2) var(--space-3); }
  .people li + li { box-shadow: inset 0 1px var(--card-shade); }
  .error { color: var(--warning); }
</style>
